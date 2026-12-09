package main

import (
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
	s.Spec.Point, s.Spec.TickSize, s.Spec.TickValue = 0.01, 0.01, 1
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
	a.mt5ReduceArm("reduce", manual)
	if s.Reduce.Armed != "reduce" || s.Reduce.ArmedTicket != manual.Ticket {
		t.Fatalf("a position opened by hand was not armed: %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	// A position from another program is taken over as well.
	foreign := mt5trade.Position{Ticket: 776216111, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.10, Magic: 12345}
	s.Positions = append(s.Positions, foreign)
	a.mt5ReduceArm("reduce", foreign)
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
	if got := a.mt5ReducePositions(); len(got) != 2 {
		t.Fatalf("%d positions listed, want the two of this market", len(got))
	}
}

// The first press arms and the second sends; pressing the other button moves
// the arm rather than sending anything.
func TestMT5ReduceArmsBeforeItSends(t *testing.T) {
	a, _, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	a.mt5ReduceArm("reduce", own)
	if s.Reduce.Armed != "reduce" || s.Reduce.ArmedTicket != own.Ticket {
		t.Fatalf("the first press left %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	if s.Writing {
		t.Fatal("the first press sent something")
	}
	a.mt5ReduceArm("reverse", own)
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

// 平仓 is the whole of the position whatever the size above says, and it asks
// twice like the other two: the first press arms, the second sends.
func TestMT5ReduceCloseAsksTwice(t *testing.T) {
	a, tt, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	if !tt.HasText(lang.T("平仓")) {
		t.Fatalf("the row offers no whole close: %v", tt.Texts())
	}
	a.mt5ReduceArm("close", own)
	if s.Reduce.Armed != "close" || s.Reduce.ArmedTicket != own.Ticket {
		t.Fatalf("the first press left %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	if s.Writing {
		t.Fatal("the first press closed the position")
	}
	a.mt5ReduceArm("close", own)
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
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x+60, y+40)
	tt.Frame()
	tt.Release(x+60, y+40)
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
	tt.Press(x, y)
	tt.Frame()
	tt.Move(a.plotW*4, a.plotH*4)
	tt.Frame()
	tt.Release(a.plotW*4, a.plotH*4)
	tt.Frame()
	tt.Frame()
	if at := s.Reduce.PanelAt; at.X > a.plotW || at.Y > a.plotH {
		t.Fatalf("the panel left the plot: %+v", at)
	}
}
