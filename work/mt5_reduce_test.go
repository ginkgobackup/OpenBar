package main

import (
	"fmt"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// 持仓管理: what can be done to each position, the one size every manual
// close goes out with, and which positions the panel may act on at all.

// mt5TestReduce gives the panel two positions of the chart's market: one
// this app opened and one opened by hand, so that both kinds are in the list.
func mt5TestReduce(t *testing.T) (*application, *ui.Tester, mt5trade.Position, mt5trade.Position) {
	t.Helper()
	a, tt := mt5TestOpen(t)
	tt.Frame()
	tt.Frame()
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	s.Spec.Point, s.Spec.TickSize, s.Spec.TickValue = 0.01, 0.01, 1
	a.publishUI()
	own := mt5trade.Position{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
		PriceOpen: mid - 1, PriceNow: mid, SL: mid - 2, TP: mid + 4, Profit: 12.5,
		Magic: mt5Magic, OpenTime: 1,
	}
	manual := mt5trade.Position{
		Ticket: 776215999, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.20,
		PriceOpen: mid + 1, PriceNow: mid, Profit: -3.25, Magic: 0, OpenTime: 2,
	}
	s.Positions = []mt5trade.Position{own, manual}
	a.publishUI()
	a.mt5ReduceOpen(true)
	tt.Frame()
	tt.Frame()
	return a, tt, own, manual
}

// The size a close takes follows the old toolbar's rules: 100% is the whole
// position, anything else is cut to the market's step, a size under the
// minimum is raised to it, and a size that comes to the whole position is a
// full close. Nought is no close at all.
func TestMT5ReduceVolumeFollowsTheOldRules(t *testing.T) {
	sp := mt5trade.Spec{VolumeStep: 0.01, MinVolume: 0.01, MaxVolume: 80}
	if vol, full, err := mt5ReduceVolume(sp, 0.44, 100, true); err != nil || !full || vol != 0.44 {
		t.Fatalf("100%% took %v, full=%v, err=%v; want the whole 0.44", vol, full, err)
	}
	if vol, full, err := mt5ReduceVolume(sp, 0.44, 50, true); err != nil || full || vol != 0.22 {
		t.Fatalf("50%% took %v, full=%v, err=%v; want 0.22", vol, full, err)
	}
	// 10% of 0.44 is 0.044, cut down to the market's step.
	if vol, full, err := mt5ReduceVolume(sp, 0.44, 10, true); err != nil || full || vol != 0.04 {
		t.Fatalf("10%% took %v, full=%v, err=%v; want 0.04", vol, full, err)
	}
	// 1% of 0.44 is under the market's minimum: the trader asked for a
	// close, so the smallest one there is is taken.
	if vol, full, err := mt5ReduceVolume(sp, 0.44, 1, true); err != nil || full || vol != 0.01 {
		t.Fatalf("1%% took %v, full=%v, err=%v; want the 0.01 minimum", vol, full, err)
	}
	// More than the position holds is the whole of it, not an error.
	if vol, full, err := mt5ReduceVolume(sp, 0.44, 0.9, false); err != nil || !full || vol != 0.44 {
		t.Fatalf("0.9 lots of 0.44 took %v, full=%v, err=%v; want the whole position", vol, full, err)
	}
	// A size cut to the step leaves no float tail behind.
	if vol, _, err := mt5ReduceVolume(sp, 0.44, 0.3, false); err != nil || vol != 0.3 {
		t.Fatalf("0.3 lots took %v, err=%v", vol, err)
	}
	if _, _, err := mt5ReduceVolume(sp, 0.44, 0, false); err == nil {
		t.Fatal("a close of nought was allowed")
	}
}

// Every position may be acted on, whoever opened it. The old toolbar was an
// EA sharing a terminal with other experts and had a takeover scope to keep
// out of their trades; this app is the only thing talking to the terminal, so
// a position opened by hand or by another program is as much the trader's to
// cut as one opened here.
func TestMT5ReduceTakesEveryPositionOver(t *testing.T) {
	a, _, _, manual := mt5TestReduce(t)
	s := a.mt5View()
	a.mt5ReduceArm("reduce", manual, armFromPanel)
	if s.Reduce.Armed != "reduce" || s.Reduce.ArmedTicket != manual.Ticket {
		t.Fatalf("a position opened by hand was not armed: %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	// A position from another program is taken over as well.
	foreign := mt5trade.Position{Ticket: 776216111, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.10, Magic: 12345}
	s.Positions = append(s.Positions, foreign)
	a.publishUI()
	a.mt5ReduceArm("reduce", foreign, armFromPanel)
	if s.Reduce.ArmedTicket != foreign.Ticket {
		t.Fatalf("a position from another program was not armed: %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	// And the source still says who opened each, as a note and not a switch.
	if mt5SourceText(foreign.Magic) != "#12345" || mt5SourceText(mt5Magic) != lang.T("本工具") {
		t.Fatalf("the source column reads %q and %q", mt5SourceText(foreign.Magic), mt5SourceText(mt5Magic))
	}
}

// What is typed is read in the mode the panel is in unless it says otherwise,
// so 50 typed without a sign is not silently half the position in lots.
func TestMT5ReduceParseKeepsTheMode(t *testing.T) {
	if v, pct, ok := mt5ReduceParse("50", true); !ok || !pct || v != 50 {
		t.Fatalf("50 in percentage mode gave %v, pct=%v, ok=%v", v, pct, ok)
	}
	if v, pct, ok := mt5ReduceParse("50", false); !ok || pct || v != 50 {
		t.Fatalf("50 in lots mode gave %v, pct=%v, ok=%v", v, pct, ok)
	}
	if v, pct, ok := mt5ReduceParse("25%", false); !ok || !pct || v != 25 {
		t.Fatalf("25%% gave %v, pct=%v, ok=%v", v, pct, ok)
	}
	if v, pct, ok := mt5ReduceParse("0.3手", true); !ok || pct || v != 0.3 {
		t.Fatalf("0.3手 gave %v, pct=%v, ok=%v", v, pct, ok)
	}
	// A percentage is kept between 1 and 100, and lots above nought.
	if v, _, _ := mt5ReduceParse("0.2", true); v != 1 {
		t.Fatalf("a percentage under 1 became %v", v)
	}
	if v, _, _ := mt5ReduceParse("250", true); v != 100 {
		t.Fatalf("a percentage over 100 became %v", v)
	}
	if _, _, ok := mt5ReduceParse("abc", true); ok {
		t.Fatal("letters were read as a number")
	}
	// A number is read as written: keeping only the digits of "1e3" made it
	// 13, and a minus sign in front of a size made it the smallest one.
	if v, _, ok := mt5ReduceParse("1e3", false); ok && v == 13 {
		t.Fatal("1e3 was read as 13")
	}
	if _, _, ok := mt5ReduceParse("-5", false); ok {
		t.Fatal("a negative size was read as a size")
	}
}

// An account that closes the oldest position first goes by the oldest whatever
// ticket it is handed, so the panel refuses to name another one — the pill's
// ✕, the panel's 平仓, a reverse and a line all go through this one answer.
func TestMT5FifoAccountClosesOnlyTheOldest(t *testing.T) {
	a, _, own, newer := mt5TestReduce(t)
	s := a.mt5View()
	s.Account.FIFO = true
	a.publishUI()
	if why := mt5FifoBlock(s, newer); why != lang.F("这个账户按最老的持仓先平：只能先平 #%d", own.Ticket) {
		t.Fatalf("a newer position was let through on a FIFO account: %q", why)
	}
	if why := mt5FifoBlock(s, own); why != "" {
		t.Fatalf("the oldest position was refused: %s", why)
	}
	s.Account.FIFO = false
	a.publishUI()
	if why := mt5FifoBlock(s, newer); why != "" {
		t.Fatalf("a hedge account refused a chosen position: %s", why)
	}
}

// − and + move a percentage by five and a lot by the market's own step, and
// neither goes below what the market or the panel takes.
func TestMT5ReduceStep(t *testing.T) {
	sp := mt5trade.Spec{VolumeStep: 0.01, MinVolume: 0.01}
	if v := mt5ReduceStep(50, true, true, sp); v != 55 {
		t.Fatalf("a percentage stepped up to %v", v)
	}
	if v := mt5ReduceStep(5, true, false, sp); v != 5 {
		t.Fatalf("a percentage stepped below its floor, to %v", v)
	}
	if v := mt5ReduceStep(100, true, true, sp); v != 100 {
		t.Fatalf("a percentage stepped past 100, to %v", v)
	}
	if v := mt5ReduceStep(0.10, false, true, sp); v != 0.11 {
		t.Fatalf("a lot stepped up to %v", v)
	}
	if v := mt5ReduceStep(0.01, false, false, sp); v != 0.01 {
		t.Fatalf("a lot stepped below the market's minimum, to %v", v)
	}
}

// The spread bar reads the quote itself, and says what the spread costs a
// lot in the account's own money.
func TestMT5ReduceSpread(t *testing.T) {
	sp := mt5trade.Spec{Point: 0.01, TickSize: 0.01, TickValue: 1, Bid: 2000.00, Ask: 2000.30}
	if pts := mt5SpreadPoints(sp); math.Abs(pts-30) > 1e-9 {
		t.Fatalf("the spread is %v points, want 30", pts)
	}
	if cost := mt5SpreadCostPerLot(sp); math.Abs(cost-30) > 1e-9 {
		t.Fatalf("the spread costs %v a lot, want 30", cost)
	}
	// No quote, no figures: a bar that showed nought would look like a
	// market with no spread.
	if mt5SpreadPoints(mt5trade.Spec{Point: 0.01}) != 0 || mt5SpreadCostPerLot(mt5trade.Spec{}) != 0 {
		t.Fatal("a spread was worked out without a quote")
	}
}

// The panel lists every position of the market whatever the scope says, and
// says who opened each: a position nobody may act on still has to be seen.
func TestMT5ReducePanelListsEveryPosition(t *testing.T) {
	a, tt, own, manual := mt5TestReduce(t)
	s := a.mt5View()
	for _, want := range []string{
		lang.T("持仓管理"),
		lang.F("%d", own.Ticket),
		lang.F("%d", manual.Ticket),
		mt5SourceText(own.Magic),
		mt5SourceText(manual.Magic),
		lang.T("手减"),
		lang.T("反手"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the panel does not say %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText(lang.T("接管:仅本EA")) || tt.HasText(lang.T("接管:全部")) {
		t.Fatalf("the panel still offers a takeover scope: %v", tt.Texts())
	}
	shot(t, tt, "mt5-reduce-panel")
	// The list is the chart's market alone.
	s.Positions = append(s.Positions, mt5trade.Position{Ticket: 5, Symbol: "EURUSD", Volume: 1})
	a.publishUI()
	if got := a.mt5ReducePositions(); len(got) != 2 {
		t.Fatalf("%d positions listed, want the two of this market", len(got))
	}
}

// The band of lines under a position's row is as wide as the panel, and the
// panel as wide as the chart it stands on: a chart of four in a window leaves
// a third of one, and the lines do not fit in a row of it. So the band wraps —
// each line's chip, its wait and its cancel being one block that is never cut
// in two — rather than running out of the panel and over the chart behind it.
func TestMT5ReduceChipsWrapInsideThePanel(t *testing.T) {
	a, tt, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	s.Reduce.Lines = nil
	for i := 0; i < 6; i++ {
		s.Reduce.Lines = append(s.Reduce.Lines, mt5ReduceLine{
			Key: fmt.Sprintf("wrap-%d", i), Ticket: own.Ticket, Symbol: own.Symbol,
			Price: own.PriceNow - float64(i)*0.5, Above: false,
			IsPercent: true, Volume: float64(50 + i),
		})
	}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	card, ok := tt.Find(lang.T("持仓管理"))
	if !ok {
		t.Fatal("the panel is not on the chart")
	}
	chip := func(l mt5ReduceLine) ui.Rect {
		t.Helper()
		text := lang.F("%s %s @ %s", mt5ReduceLineName(l), mt5ReduceLineSize(l),
			mt5PriceText(l.Price, s.Spec.Digits))
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("the line's chip %q is not in the panel: %v", text, tt.Texts())
		}
		return r
	}
	first := chip(s.Reduce.Lines[0])
	last := chip(s.Reduce.Lines[len(s.Reduce.Lines)-1])
	if last.X+last.W > card.X+card.W+0.5 {
		t.Fatalf("the last line's chip reaches %.1f, and the panel ends at %.1f", last.X+last.W, card.X+card.W)
	}
	if last.Y+last.H > card.Y+card.H+0.5 {
		t.Fatalf("the last line's chip reaches %.1f, and the panel ends at %.1f", last.Y+last.H, card.Y+card.H)
	}
	if last.Y <= first.Y {
		t.Fatalf("six lines stand in one row of %.1f: the first at %.1f, the last at %.1f",
			card.W, first.Y, last.Y)
	}
}

// The first press arms and the second sends; pressing the other button moves
// the arm rather than sending anything.
func TestMT5ReduceArmsBeforeItSends(t *testing.T) {
	a, _, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	a.mt5ReduceArm("reduce", own, armFromPanel)
	if s.Reduce.Armed != "reduce" || s.Reduce.ArmedTicket != own.Ticket {
		t.Fatalf("the first press left %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	if s.Writing {
		t.Fatal("the first press sent something")
	}
	a.mt5ReduceArm("reverse", own, armFromPanel)
	if s.Reduce.Armed != "reverse" {
		t.Fatalf("the second button did not take the arm: %q", s.Reduce.Armed)
	}
	if s.Writing {
		t.Fatal("moving the arm sent something")
	}
	a.mt5ReduceDisarm()
	if s.Reduce.Armed != "" {
		t.Fatal("the arm was not put back")
	}
}

// A short's protective price is held a spread above the chart, and the panel
// names the price its line stands at — the one the position is taken out at —
// rather than the one the server holds, or the same stop would read two ways.
func TestMT5ReduceStopsNamesThePriceTheLineStandsAt(t *testing.T) {
	a, tt, _, short := mt5TestReduce(t)
	s := a.mt5View()
	short.SL = mt5LinePrice(s.Spec, s.Spec.Bid+3+mt5LineSpread(s.Spec))
	s.Positions = []mt5trade.Position{s.Positions[0], short}
	a.publishUI()
	tt.Frame()
	tt.Frame()

	line := mt5ChartPrice(s.Spec, short, short.SL)
	if !tt.HasText(mt5PriceText(line, s.Spec.Digits)) {
		t.Fatalf("the panel does not name %s, the price the line stands at: %v",
			mt5PriceText(line, s.Spec.Digits), tt.Texts())
	}
	if tt.HasText(mt5PriceText(short.SL, s.Spec.Digits)) {
		t.Fatalf("the panel names the server's own price %s for a short",
			mt5PriceText(short.SL, s.Spec.Digits))
	}
	shot(t, tt, "mt5-reduce-short-stops")
}

// The stops the server holds are in the row, each with a ✕: a trader who works
// from this panel does not have to go back to the chart and find the tag to
// take one away. A position carrying neither says so with a dash.
func TestMT5ReduceRowShowsTheStopsAndClearsOne(t *testing.T) {
	a, tt, own, manual := mt5TestReduce(t)
	s := a.mt5View()
	for _, want := range []string{
		lang.T("止损"), lang.T("止盈"),
		mt5PriceText(own.SL, s.Spec.Digits), mt5PriceText(own.TP, s.Spec.Digits),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the row does not show %q: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "mt5-reduce-stops")
	// The ✕ beside the stop takes that one off the server, and says so.
	b, ok := tt.Find(lang.F("关闭 #%d 的%s", own.Ticket, mt5StopName(mt5StopSL)))
	if !ok {
		t.Fatalf("no ✕ on the stop: %v", tt.Texts())
	}
	clickAt(tt, b)
	if !s.Writing {
		t.Fatal("the ✕ sent nothing")
	}
	// The manual position carries no stops, so there is nothing to press.
	for _, which := range []int{mt5StopSL, mt5StopTP} {
		if _, ok := tt.Find(lang.F("关闭 #%d 的%s", manual.Ticket, mt5StopName(which))); ok {
			t.Fatalf("a %s that is not there can be pressed", mt5StopName(which))
		}
	}
}

// The two groups of buttons are named once, in the header, over the buttons
// they name: a list of positions does not say 画线 again on every line. The
// names come to the width of their buttons, so they sit on the group in any
// language, and the last button stays inside the panel.
func TestMT5ReduceGroupNamesHeadTheirButtons(t *testing.T) {
	_, tt, _, _ := mt5TestReduce(t)
	if n := countText(tt.Texts(), lang.T("画线")); n != 1 {
		t.Fatalf("画线 is written %d times, want once in the header: %v", n, tt.Texts())
	}
	for _, pair := range [][2]string{
		{lang.T("画线"), lang.T("减仓")},
		{lang.T("手动"), lang.T("手减")},
	} {
		name, ok := tt.Find(pair[0])
		if !ok {
			t.Fatalf("no heading %q: %v", pair[0], tt.Texts())
		}
		button, ok := tt.Find(pair[1])
		if !ok {
			t.Fatalf("no button %q under %q: %v", pair[1], pair[0], tt.Texts())
		}
		if d := name.X - button.X; d < -2 || d > 4 {
			t.Fatalf("%q starts %.1f from %q, want it over the group", pair[0], d, pair[1])
		}
	}
	// The panel's ✕ is at its right edge, so its right side is where the
	// panel's own padding begins: nothing of a row may pass it. (The word
	// 持仓管理 is also the toolbar's, so it cannot be looked up here.)
	shut, ok := tt.Find(lang.T("关闭持仓管理"))
	if !ok {
		t.Fatalf("no way out of the panel: %v", tt.Texts())
	}
	last, ok := tt.Find(lang.T("平仓"))
	if !ok {
		t.Fatalf("no 平仓: %v", tt.Texts())
	}
	if inner := shut.X + shut.W; last.X+last.W > inner-4 {
		t.Fatalf("平仓 ends at %.1f, past the panel's %.1f", last.X+last.W, inner)
	}
}

// countText is how many of texts are the same word.
func countText(texts []string, want string) int {
	n := 0
	for _, text := range texts {
		if text == want {
			n++
		}
	}
	return n
}

// Every surface asks its own two presses. A close armed in the list must not
// make the pill's ✕ a one-press close: the pill sits on the candles, where a
// press is also a press on the chart, and that is the whole reason it asks
// twice.
func TestMT5ReduceArmStaysOnTheSurfaceThatGaveIt(t *testing.T) {
	a, _, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	a.mt5ReduceArm("close", own, armFromPanel)
	if !s.Reduce.armed("close", own.Ticket, armFromPanel) {
		t.Fatalf("the list did not arm its own close: %q %d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	if s.Reduce.armed("close", own.Ticket, armFromPill) {
		t.Fatal("the list's arm shows on the pill as well, one press from a close")
	}
	// One press on the pill arms the pill; it does not spend the list's arm.
	a.mt5ReduceArm("close", own, armFromPill)
	if s.Writing {
		t.Fatal("one press on the pill closed what the list had armed")
	}
	if !s.Reduce.armed("close", own.Ticket, armFromPill) {
		t.Fatalf("the pill's own press did not arm it: %q", s.Reduce.ArmedFrom)
	}
	if s.Reduce.armed("close", own.Ticket, armFromPanel) {
		t.Fatal("the pill's arm still shows in the list")
	}
	// Its second press is the one that goes.
	a.mt5ReduceArm("close", own, armFromPill)
	if !s.Writing {
		t.Fatal("the second press on the pill sent nothing")
	}
}

// 平仓 is the whole of the position whatever the size above says, and it asks
// twice like the other two: the first press arms, the second sends.
func TestMT5ReduceCloseAsksTwice(t *testing.T) {
	a, tt, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	if !tt.HasText(lang.T("平仓")) {
		t.Fatalf("the row offers no whole close: %v", tt.Texts())
	}
	a.mt5ReduceArm("close", own, armFromPanel)
	if s.Reduce.Armed != "close" || s.Reduce.ArmedTicket != own.Ticket {
		t.Fatalf("the first press left %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	if s.Writing {
		t.Fatal("the first press closed the position")
	}
	a.mt5ReduceArm("close", own, armFromPanel)
	if !s.Writing {
		t.Fatal("the second press sent nothing")
	}
	if s.Message != lang.T("正在平仓…") {
		t.Fatalf("the panel says %q, want it to say it is closing", s.Message)
	}
}

// A panel that had positions and has none closes itself: an empty list left
// over the chart is a list nobody asked for.
func TestMT5ReducePanelClosesWhenTheMarketIsFlat(t *testing.T) {
	a, tt, _, _ := mt5TestReduce(t)
	s := a.mt5View()
	if !s.Reduce.Open || !s.Reduce.Had {
		t.Fatal("the panel did not open on its positions")
	}
	s.Positions = nil
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if s.Reduce.Open {
		t.Fatal("the panel stayed open with no position to show")
	}
}

// And a panel nobody has used for a long while goes too.
func TestMT5ReducePanelClosesWhenItIsIdle(t *testing.T) {
	a, tt, _, _ := mt5TestReduce(t)
	s := a.mt5View()
	s.Reduce.Activity = time.Now().Add(-mt5ReduceIdle - time.Minute)
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if s.Reduce.Open {
		t.Fatal("an idle panel stayed open over the chart")
	}
}

// A typed size is what a close goes out with; the mode's own number is used
// where nothing is typed.
func TestMT5ReduceValueIsWhatIsTyped(t *testing.T) {
	r := mt5ReduceNew()
	if v, pct, ok := r.mt5ReduceValue(); !ok || !pct || v != 50 {
		t.Fatalf("a new panel closes %v, pct=%v, ok=%v; want 50%%", v, pct, ok)
	}
	r.Input = "0.15手"
	if v, pct, ok := r.mt5ReduceValue(); !ok || pct || v != 0.15 {
		t.Fatalf("a typed size gave %v, pct=%v, ok=%v", v, pct, ok)
	}
	r.Input = "abc"
	if _, _, ok := r.mt5ReduceValue(); ok {
		t.Fatal("letters were taken as a size")
	}
}

// The MT5 toolbar is where the panel is opened from, and it says what is in
// it: a trader who has never seen it has to be able to find it. The account
// panel is the account and its settings, and offers nothing of the sort.
func TestMT5ReduceIsOpenedFromTheToolbar(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("打开持仓管理")) {
		t.Fatalf("the toolbar does not offer the position panel: %v", tt.Texts())
	}
	s.Open = true // the account panel, on top of the toolbar
	a.publishUI()
	tt.Frame()
	tt.Frame()
	offers := 0
	for _, text := range tt.Texts() {
		if text == lang.T("打开持仓管理") {
			offers++
		}
	}
	if offers != 1 {
		t.Fatalf("%d places offer the position panel, want the toolbar alone: %v", offers, tt.Texts())
	}
	a.mt5ReduceOpen(true)
	if !s.Reduce.Open {
		t.Fatal("the position panel did not open")
	}
}

// The panel sits over the chart, so the pointer moves it: a press on it that
// is not on a button drags it, and it stays inside the plot, so that its
// title can always be reached again.
func TestMT5ReducePanelIsDragged(t *testing.T) {
	a, tt, _, _ := mt5TestReduce(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	// A press on the panel's own count of positions: a text takes no press
	// of its own, so it is the panel that the pointer moves. The toolbar's
	// button of the same name is elsewhere entirely.
	pos := a.mt5ReducePositions()
	vol := 0.0
	for _, p := range pos {
		vol += p.Volume
	}
	count, ok := tt.Find(lang.F("%d 笔 · %s 手", len(pos), mt5Num2(vol)))
	if !ok {
		t.Fatalf("the panel's count of positions is not shown: %v", tt.Texts())
	}
	x, y := count.X+count.W/2, count.Y+count.H/2
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(x+60, y+40))
	tt.Frame()
	tt.Release(testPoint(x+60, y+40))
	tt.Frame()
	tt.Frame()
	if !s.Reduce.Open {
		t.Fatal("the press on the panel shut it")
	}
	moved := s.Reduce.PanelAt
	if moved.X == 0 && moved.Y == 0 {
		t.Fatalf("the panel did not move with the pointer: %+v", moved)
	}
	if moved.X > a.plotW || moved.Y > a.plotH {
		t.Fatalf("the panel was dragged out of the plot: %+v", moved)
	}
	// However far it is thrown, it stays where it can be caught again.
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(a.plotW*4, a.plotH*4))
	tt.Frame()
	tt.Release(testPoint(a.plotW*4, a.plotH*4))
	tt.Frame()
	tt.Frame()
	if at := s.Reduce.PanelAt; at.X > a.plotW || at.Y > a.plotH {
		t.Fatalf("the panel left the plot: %+v", at)
	}
}

// The panel is moved by its own numbers, not by a transform put on it as it
// paints: a tip is anchored to the box a button was laid out in, so a
// transformed panel moved while the boxes its tips hang on stayed where the
// panel had opened. The buttons have to move in the layout for a tip to
// follow them, and a press on one of them must not drag the panel.
func TestMT5ReducePanelMovesWhatIsPinnedToIt(t *testing.T) {
	a, tt, _, _ := mt5TestReduce(t)
	s := a.mt5View()
	before, ok := tt.Find(lang.T("平仓"))
	if !ok {
		t.Fatalf("no 平仓: %v", tt.Texts())
	}
	count, ok := tt.Find(lang.F("%d 笔 · %s 手", len(s.Positions), mt5Num2(0.64)))
	if !ok {
		t.Fatalf("no count of positions to take the panel by: %v", tt.Texts())
	}
	x, y := count.X+count.W/2, count.Y+count.H/2
	// Leftward: the panel opens beside 持仓管理, which stands at the bar's
	// right-hand end, so a panel 708 points wide in a plot of 800 has no room
	// to be put down further right than it opens.
	const dx, dy = -40.0, 16.0
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(x+dx, y+dy))
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find(lang.T("平仓"))
	if !ok {
		t.Fatalf("no 平仓 after the drag: %v", tt.Texts())
	}
	if gx, gy := float64(after.X-before.X), float64(after.Y-before.Y); math.Abs(gx-dx) > 2 || math.Abs(gy-dy) > 2 {
		t.Fatalf("the panel's buttons moved (%.1f, %.1f) for a drag of (%.0f, %.0f)", gx, gy, dx, dy)
	}
	tt.Release(testPoint(x+dx, y+dy))
	tt.Frame()
	// A tip is placed from the box its button was laid out in, so the boxes
	// having moved (above) is what carries the tips along. The pointer can
	// still find the button where it now is, and its tip is on it.
	if btn, ok := tt.Find(lang.T("减仓")); ok {
		tx, ty := btn.X+btn.W/2, btn.Y+btn.H/2
		tt.MoveTo(testPoint(tx, ty))
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		tt.Frame()
		if tip, ok := tt.Find(lang.T("在图上画一条减仓线：价格到线时按上面的手数或百分比减仓；点一下画线，再点一下图表落定")); ok {
			if gap := btn.Y - (tip.Y + tip.H); gap < -2 || gap > 24 {
				t.Fatalf("the tip sits %.1f from the button it belongs to", gap)
			}
			if mid, want := tip.X+tip.W/2, btn.X+btn.W/2; mid < want-40 || mid > want+40 {
				t.Fatalf("the tip is centred at %.0f, away from its button at %.0f", mid, want)
			}
			shot(t, tt, "mt5-reduce-tip")
		} else {
			t.Fatalf("no tip under the pointer: %v", tt.Texts())
		}
	}
	// A press on a button is the button's: the panel stays where it is.
	held := s.Reduce.PanelAt
	bx, by := after.X+after.W/2, after.Y+after.H/2
	tt.MoveTo(testPoint(bx, by))
	tt.Frame()
	tt.Press(testPoint(bx, by), 0)
	tt.Frame()
	tt.MoveTo(testPoint(bx+20, by+10))
	tt.Frame()
	if moved := s.Reduce.PanelAt; moved != held {
		t.Fatalf("a press on 平仓 moved the panel from %+v to %+v", held, moved)
	}
	tt.Release(testPoint(bx+20, by+10))
	tt.Frame()
}

// A button under the pointer is the colour itself; at rest it is a tint of
// that colour over the panel, which is a shade too near the rest state of a
// list to read. The two are told apart by how far apart the channels of the
// pixel are: a tint keeps them near each other, a fill does not.
func TestMT5ReduceButtonLightsUpUnderThePointer(t *testing.T) {
	a, tt, own, _ := mt5TestReduce(t)
	b, ok := tt.Find(lang.T("减仓"))
	if !ok {
		t.Fatalf("no 减仓: %v", tt.Texts())
	}
	x, y := b.X+b.W/2, b.Y+b.H-4
	rest := mt5Spread(mt5Pixel(tt, x, y))
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	hot := mt5Spread(mt5Pixel(tt, x, y))
	if rest > 40 {
		t.Fatalf("at rest the button already reads %d channels apart, not a tint", rest)
	}
	if hot < 90 {
		t.Fatalf("under the pointer the button reads %d channels apart against %d at rest", hot, rest)
	}
	shot(t, tt, "mt5-reduce-hover")
	// The same at the other end of the row, and then armed: a filled button
	// that has been pressed once must not look like one only pointed at.
	if flat, ok := tt.Find(lang.T("平仓")); ok {
		fx, fy := flat.X+flat.W/2, flat.Y+flat.H-4
		tt.MoveTo(testPoint(fx, fy))
		tt.Frame()
		tt.Frame()
		shot(t, tt, "mt5-reduce-hover-red")
		a.mt5ReduceArm("close", own, armFromPanel)
		tt.Frame()
		tt.Frame()
		// An arm given here is this list's: the pills over the chart drop
		// only their own when the pointer leaves them, and they used to
		// drop this one too, which left the second press unable to come.
		if got := a.mt5View().Reduce.Armed; got != "close" {
			t.Fatalf("the arm given in the panel became %q on the next frame", got)
		}
		if !tt.HasText(lang.T("确认?")) {
			t.Fatalf("an armed 平仓 does not ask again: %v", tt.Texts())
		}
		shot(t, tt, "mt5-reduce-armed")
	}
}

// mt5Pixel is what the frame painted at a point of the window.
func mt5Pixel(tt *ui.Tester, x, y float32) color.RGBA {
	return tt.Image().RGBAAt(int(x), int(y))
}

// mt5Spread is how far apart a colour's channels are: 0 for a grey, 255 for
// a colour at its purest.
func mt5Spread(c color.RGBA) int {
	lo, hi := c.R, c.R
	for _, v := range []uint8{c.G, c.B} {
		lo, hi = min(lo, v), max(hi, v)
	}
	return int(hi - lo)
}

// mt5Whites counts the near-white pixels of the frame inside r, inset points
// in from its edge: the ink a button that fills in its own colour puts its
// mark in. The inset keeps the rounded corners out, which show what is behind
// them — a field that is near white on the light themes.
func mt5Whites(tt *ui.Tester, r ui.Rect, inset float32) int {
	img := tt.Image()
	n := 0
	for y := int(r.Y + inset); y < int(r.Y+r.H-inset); y++ {
		for x := int(r.X + inset); x < int(r.X+r.W-inset); x++ {
			if c := img.RGBAAt(x, y); c.R > 232 && c.G > 232 && c.B > 232 {
				n++
			}
		}
	}
	return n
}

// TestMT5ReduceButtonTurnsItsWordWithItsFill is the button of the panel that
// fills solid in its own colour under the pointer: whether the word turns
// white has to be the button's answer and not the word's, since the word is
// six points narrower than the button on each side. Written as a hover on the
// word, the ink followed the pointer and not the button — a red button with
// red on it wherever the press was aimed off the letters.
func TestMT5ReduceButtonTurnsItsWordWithItsFill(t *testing.T) {
	_, tt, _, _ := mt5TestReduce(t)
	r, ok := tt.Find(lang.T("平仓"))
	if !ok {
		t.Fatalf("the panel has no 平仓: %v", tt.Texts())
	}
	// The pointer well off it: the word is the side's own red on a tint of the
	// same, and nothing in the button is white.
	tt.MoveTo(testPoint(r.X-24, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	if n := mt5Whites(tt, r, 1); n > 0 {
		t.Fatalf("%d white pixels in the button with the pointer away from it", n)
	}
	// On the button's own padding, three points in from its edge and off the
	// word: the fill is the button's, and the word has to turn with it.
	tt.MoveTo(testPoint(r.X+3, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	if n := mt5Whites(tt, r, 1); n == 0 {
		t.Fatalf("the button filled under the pointer but its word did not turn: nothing white in %v", r)
	}
}
