package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// 减仓线 / 全平线: the lines that close a position when the price gets there.

// mt5TestLines gives the panel one position of the chart's market, with the
// quote where the chart can show it, and keeps the lines out of this
// machine's own file.
func mt5TestLines(t *testing.T) (*application, *ui.Tester, mt5trade.Position) {
	t.Helper()
	mt5ReduceLinesPathOf = func() string { return "" }
	t.Cleanup(func() { mt5ReduceLinesPathOf = mt5ReduceLinesPath })
	a, tt, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	own.SL, own.TP = 0, 0
	s.Positions = []mt5trade.Position{own}
	s.Reduce.Lines = nil
	s.Reduce.Carry = nil
	// The panel sits over the chart and takes the pointer that is on it, so
	// it is shut here: these are the lines' own tests, and a press on the
	// chart must reach the chart.
	a.mt5ReduceOpen(false)
	tt.Frame()
	tt.Frame()
	return a, tt, own
}

// mt5TestShow puts the same market on another bar size, with bars of the same
// prices: the scale is the one the chart had, so a test can press on a price
// it pressed on before.
func mt5TestShow(t *testing.T, a *application, tt *ui.Tester, size string) {
	t.Helper()
	a.open("MT5:XAUUSD", size)
	iv, ok := intervalOf(size)
	if !ok {
		t.Fatalf("%q is not a bar size the chart knows", size)
	}
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, iv.ms), true, live
	tt.Frame()
	tt.Frame()
}

// A line is drawn from the panel, follows the pointer, and is stood on the
// chart by the next press: nothing is watched until it is put down.
func TestMT5ReduceLineIsDrawnAndStoodOnTheChart(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	if s.Reduce.Carry == nil {
		t.Fatal("the press on the panel did not put a line in the pointer's hand")
	}
	if len(s.Reduce.Lines) != 0 {
		t.Fatal("a line was watched before it was put down")
	}
	first := s.Reduce.Carry.Price
	tt.Move(100, 200)
	if s.Reduce.Carry.Price == first {
		t.Fatal("the line in hand did not follow the pointer")
	}
	tt.Press(100, 200)
	tt.Release(100, 200)
	tt.Frame()
	if len(s.Reduce.Lines) != 1 {
		t.Fatalf("%d lines are watched, want the one that was put down", len(s.Reduce.Lines))
	}
	l := s.Reduce.Lines[0]
	if l.Ticket != p.Ticket || l.Price <= 0 || l.IsStop {
		t.Fatalf("the line put down is %+v", l)
	}
	// A line that has left the panel's hand is not in it.
	if s.Reduce.Carry != nil {
		t.Fatal("the line stayed in the pointer's hand after being put down")
	}
}

// A line already on the chart is moved by a drag and by nothing else: the
// button goes down on the line, the pointer travels, and the release puts it
// down where it was left. A press that never moves takes nothing, so a click
// on the line — or on the tag that names its price — costs no price at all.
func TestMT5AReduceLineIsMovedByADragAndNothingElse(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Press(100, 220)
	tt.Release(100, 220)
	tt.Frame()
	tt.Frame()
	l := s.Reduce.Lines[0]
	m := a.mapper()
	// The tester presses where the window is, and the chart's own top is
	// a.bounds.Y down the window.
	y := m.y(l.Price) + a.bounds.Y
	// A click on the line, and the pointer wandering afterwards, is how a
	// line is read. Nothing follows the pointer, and no price changes.
	tt.Press(100, y)
	tt.Release(100, y)
	tt.Move(100, y-60)
	tt.Frame()
	if s.Reduce.Carry != nil {
		t.Fatalf("a click on the line left %+v in hand", s.Reduce.Carry)
	}
	if s.Reduce.Lines[0].Price != l.Price {
		t.Fatalf("a click moved the line to %v, want %v", s.Reduce.Lines[0].Price, l.Price)
	}
	// A press that travels less than grabSlop is still a click: the line does
	// not so much as wobble.
	tt.Press(100, y)
	tt.Move(100, y+2)
	tt.Release(100, y+2)
	tt.Frame()
	if s.Reduce.Carry != nil || s.Reduce.Lines[0].Price != l.Price {
		t.Fatalf("a press that did not travel moved the line to %v", s.Reduce.Lines[0].Price)
	}
	// The drag is the gesture: the line follows while the button is down, and
	// the release puts it down.
	tt.Press(100, y)
	tt.Move(100, y-60)
	if s.Reduce.Carry == nil {
		t.Fatal("the drag did not take the line")
	}
	if math.Abs(s.Reduce.Carry.Price-l.Price) < 1e-9 {
		t.Fatal("the line did not follow the pointer once the drag started")
	}
	tt.Release(100, y-60)
	tt.Frame()
	if s.Reduce.Carry != nil {
		t.Fatal("letting go left the line in the pointer's hand")
	}
	if math.Abs(s.Reduce.Lines[0].Price-l.Price) < 1e-9 {
		t.Fatal("the line was not moved")
	}
}

// A line closes on the bid the chart draws: one under the price when the bid
// comes down to it, one over it when the bid comes up to it.
func TestMT5ReduceLineClosesOnTheBid(t *testing.T) {
	a, _, p := mt5TestLines(t)
	under := mt5ReduceLine{Ticket: p.Ticket, Price: 100, Above: false}
	over := mt5ReduceLine{Ticket: p.Ticket, Price: 200, Above: true}
	if a.mt5ReduceReached(&under, 101, nil) {
		t.Fatal("a line under the price fired while the bid was above it")
	}
	if !a.mt5ReduceReached(&under, 100, nil) {
		t.Fatal("a line under the price did not fire when the bid came down to it")
	}
	if a.mt5ReduceReached(&over, 199, nil) {
		t.Fatal("a line over the price fired while the bid was under it")
	}
	if !a.mt5ReduceReached(&over, 200, nil) {
		t.Fatal("a line over the price did not fire when the bid came up to it")
	}
	// No quote, no fire: a line must not close on a bid nobody has.
	if a.mt5ReduceReached(&under, 0, nil) {
		t.Fatal("a line fired without a quote")
	}
}

// A line that waits for a bar to close is not closed on the first tick past
// it: a bar closing beyond the line arms it, and it fires when the price
// touches that bar's extreme — at once where the close itself was the
// extreme. The bar before the one being formed is the last closed one.
func TestMT5ReduceLineWaitsForAClose(t *testing.T) {
	a, _, p := mt5TestLines(t)
	l := mt5ReduceLine{Ticket: p.Ticket, Price: 100, Above: false, OnClose: true}
	// The last closed bar closed at 105, over a line that stands at 100.
	bars := []market.Bar{
		{T: 1, O: 120, H: 130, L: 110, C: 115},
		{T: 2, O: 115, H: 120, L: 100, C: 105},
		{T: 3, O: 105, H: 106, L: 100, C: 104},
	}
	if a.mt5ReduceReached(&l, 99, bars) {
		t.Fatal("the line fired on the first tick past it")
	}
	if l.Armed {
		t.Fatal("the line armed without a bar closing beyond it")
	}
	// The next bar closes at 95, under the line, and its low is lower still:
	// the line is armed, and waits for that low to be touched.
	bars = []market.Bar{
		{T: 2, O: 115, H: 120, L: 100, C: 105},
		{T: 3, O: 105, H: 106, L: 90, C: 95},
		{T: 4, O: 95, H: 96, L: 94, C: 95},
	}
	if a.mt5ReduceReached(&l, 96, bars) {
		t.Fatal("the line fired as soon as a bar closed beyond it")
	}
	if !l.Armed || l.Extreme != 90 {
		t.Fatalf("the line is armed=%v at %v, want it waiting for the bar's low, 90", l.Armed, l.Extreme)
	}
	// The same bar again changes nothing.
	if a.mt5ReduceReached(&l, 96, bars) {
		t.Fatal("the line fired on a bar it had already read")
	}
	if !a.mt5ReduceReached(&l, 90, bars) {
		t.Fatal("the armed line did not fire when the price touched the extreme")
	}

	// Where the close itself was the extreme there is nothing to wait for.
	m := mt5ReduceLine{Ticket: p.Ticket, Price: 100, Above: true, OnClose: true}
	up := []market.Bar{
		{T: 1, O: 90, H: 95, L: 89, C: 92},
		{T: 2, O: 92, H: 110, L: 91, C: 110},
		{T: 3, O: 110, H: 111, L: 109, C: 110},
	}
	if !a.mt5ReduceReached(&m, 105, up) {
		t.Fatal("a bar closing at its own high did not fire the line at once")
	}
}

// A short's price on the server is a spread above the chart's bid, since the
// server closes a short at the ask; a long's is the price the chart draws.
func TestMT5ReduceServerPriceCarriesAShortsSpread(t *testing.T) {
	sp := mt5trade.Spec{Digits: 2, Point: 0.01, Bid: 2000.00, Ask: 2000.30}
	long := mt5trade.Position{Side: mt5trade.Buy}
	short := mt5trade.Position{Side: mt5trade.Sell}
	if got := mt5ServerPrice(sp, long, 2010); got != 2010 {
		t.Fatalf("a long's price is sent as %v, want the price the chart draws", got)
	}
	if got := mt5ServerPrice(sp, short, 2010); got != 2010.30 {
		t.Fatalf("a short's price is sent as %v, want it a spread up, 2010.30", got)
	}
}

// Cancelling takes the line off the chart and stops watching it.
func TestMT5ReduceLineCancelTakesItOff(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Press(100, 220)
	tt.Release(100, 220)
	tt.Frame()
	if len(s.Reduce.Lines) != 1 {
		t.Fatal("the line was not put down")
	}
	key := s.Reduce.Lines[0].Key
	a.mt5ReduceLineCancel(key)
	if len(s.Reduce.Lines) != 0 {
		t.Fatal("the line was still watched after being cancelled")
	}
	if s.Message == "" {
		t.Fatal("cancelling said nothing")
	}
}

// A full-close line is watched here and nowhere else: putting it down sends
// nothing, so 收盘后平 can hold the close until a bar confirms, and cancelling
// it sends nothing either. A stop on the server would fire on the first tick
// through the line and make the wait meaningless.
func TestMT5ReduceStopLineStaysLocal(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	p.SL, p.TP = 1990, 2010
	s.Positions = []mt5trade.Position{p}
	a.mt5ReduceLineStart(p.Ticket, true)
	tt.Press(100, 220)
	tt.Release(100, 220)
	tt.Frame()
	if len(s.Reduce.Lines) != 1 || !s.Reduce.Lines[0].IsStop {
		t.Fatalf("the full-close line was not put down: %+v", s.Reduce.Lines)
	}
	if s.Writing {
		t.Fatal("putting a full-close line down wrote to the server")
	}
	shot(t, tt, "mt5-reduce-full-local")
	l := s.Reduce.Lines[0]
	a.mt5ReduceLineCancel(l.Key)
	if s.Writing {
		t.Fatal("cancelling a full-close line wrote to the server")
	}
	if len(s.Reduce.Lines) != 0 {
		t.Fatal("the line was not taken off the chart")
	}
	if s.Message == "" {
		t.Fatal("cancelling said nothing")
	}
}

// A line's tag says what its price is worth to the position: the whole
// position at that price and what the cut books there. The cut is the whole's
// share, not a second guess.
func TestMT5ReduceLinePnLSplitsThePosition(t *testing.T) {
	sp := mt5trade.Spec{Point: 0.01, TickSize: 0.01, TickValue: 1, VolumeStep: 0.01, MinVolume: 0.01}
	p := mt5trade.Position{
		Side: mt5trade.Buy, Volume: 1, PriceOpen: 2000, PriceNow: 2000,
		Swap: -2, Commission: -1,
	}
	half := mt5ReduceLine{Volume: 50, IsPercent: true}
	pnl := mt5ReduceLinePnLOf(sp, p, half, 2010)
	if !pnl.OK || pnl.Full {
		t.Fatalf("half the position at 2010 is %+v", pnl)
	}
	if math.Abs(pnl.Whole-997) > 1e-9 {
		t.Fatalf("the whole position at 2010 is %v, want 1000 less 3 of swap and commission", pnl.Whole)
	}
	left := pnl.Whole - pnl.Part
	if math.Abs(pnl.Part-498.5) > 1e-9 || math.Abs(left-498.5) > 1e-9 {
		t.Fatalf("the cut books %v and leaves %v, want 498.5 each", pnl.Part, left)
	}
	if math.Abs(pnl.Vol-0.5) > 1e-9 {
		t.Fatalf("the line closes %v lots, want 0.5", pnl.Vol)
	}
	// A full close books the whole of it and leaves nothing riding.
	full := mt5ReduceLinePnLOf(sp, p, mt5ReduceLine{IsStop: true}, 1990)
	if !full.Full || math.Abs(full.Whole-(-1003)) > 1e-9 || full.Part != full.Whole {
		t.Fatalf("a full close at 1990 is %+v", full)
	}
	// A short gains where the price falls.
	short := p
	short.Side = mt5trade.Sell
	if got := mt5ReduceLinePnLOf(sp, short, half, 1990); math.Abs(got.Whole-got.Part-498.5) > 1e-9 {
		t.Fatalf("a short at 1990 leaves %v, want 498.5", got.Whole-got.Part)
	}
	// A market that has not said what a tick is worth says no money at all.
	if got := mt5ReduceLinePnLOf(mt5trade.Spec{}, p, half, 2010); got.OK {
		t.Fatalf("a market with no tick worth claims %+v", got)
	}
}

// A full-close line's money stands alone: the line is already named 全平, so
// "全部" beside it said all of it twice.
func TestMT5ReduceFullClosePnLIsUnlabelled(t *testing.T) {
	full := mt5ReducePnLSpans(mt5ReduceLinePnL{OK: true, Full: true, Whole: 123.45, Part: 123.45}, "USD", palette{}, false)
	if len(full) != 1 || full[0].Text != "+123.45 USD" {
		t.Fatalf("a full close's money is %v, want one unlabelled figure", full)
	}
	part := mt5ReducePnLSpans(mt5ReduceLinePnL{OK: true, Whole: 200, Part: 100, Vol: 0.22}, "USD", palette{}, false)
	if len(part) != 2 || part[0].Text != "全部 +200.00 USD" || part[1].Text != "平掉 0.22 手 +100.00 USD" {
		t.Fatalf("a cut's money is %v", part)
	}
}

// A line being dragged is asking where it belongs, and that is a question
// about the whole position: the tag has to let that figure be read first. It
// leads by size and weight and stands on a tint of its own, so that the cut's
// sum beside it cannot be taken for the same number told twice — which is what
// two figures of one size, one weight and one colour were.
func TestMT5ReduceCarriedMoneyLeadsWithTheWhole(t *testing.T) {
	k := paletteFor(false)
	pnl := mt5ReduceLinePnL{OK: true, Whole: 200, Part: 100, Vol: 0.22}
	spans := mt5ReducePnLSpans(pnl, "USD", k, true)
	if len(spans) != 2 {
		t.Fatalf("a carried cut shows %d figures, want 2", len(spans))
	}
	whole, part := spans[0], spans[1]
	if !strings.Contains(whole.Text, "全部") || strings.Contains(part.Text, "全部") {
		t.Fatalf("the word is not on the whole figure alone: %q / %q", whole.Text, part.Text)
	}
	if whole.Size <= part.Size || whole.Weight <= part.Weight {
		t.Fatalf("the whole is %g/%d and the cut %g/%d: the cut is the one led",
			whole.Size, whole.Weight, part.Size, part.Weight)
	}
	if whole.Background.A == 0 || whole.Radius == 0 {
		t.Fatalf("the whole figure stands on no tint: %+v", whole)
	}
	if part.Background.A != 0 {
		t.Fatal("the cut's sum stands on a tint too: two tints lead nowhere")
	}
	// The room around the tint is padding the layout counts, not a space the
	// text carries: fixedText sizes the row by MeasureText, and drawing wider
	// than that measures would put the tint past the row's edge.
	if whole.PaddingX <= 0 {
		t.Fatalf("the tint hugs the glyphs with no room under it: %+v", whole)
	}
	if strings.HasPrefix(whole.Text, " ") {
		t.Fatalf("the room is in the text rather than in the padding: %q", whole.Text)
	}
	// Put down, the question is settled and the tag has a chart to keep clear
	// of: the lead is left to weight alone.
	still := mt5ReducePnLSpans(pnl, "USD", k, false)
	if still[0].Background.A != 0 || still[0].Radius != 0 {
		t.Fatalf("a line at rest still stands on the tint of one being placed: %+v", still[0])
	}
	if still[0].Weight <= still[1].Weight {
		t.Fatal("a line at rest does not lead with the whole figure")
	}
	if still[0].PaddingX != 0 {
		t.Fatalf("a line at rest keeps the room the tint needed: %+v", still[0])
	}
}

// The line in the pointer's hand says what it is worth while it moves, and the
// line it becomes keeps saying it once it is put down: the figures follow the
// price the pointer is at, and do not go away with the pointer.
func TestMT5ReduceLineTagShowsTheMoney(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	marker := func(format string) string { return strings.Split(lang.T(format), "%s")[0] }
	said := func(format string) string {
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, marker(format)) {
				return text
			}
		}
		return ""
	}
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Frame()
	tt.Frame()
	before := said("全部 %s")
	if before == "" {
		t.Fatalf("the line in hand says no total P/L: %v", tt.Texts())
	}
	reduce := said("平掉 %s 手 %s")
	if reduce == "" {
		t.Fatalf("the line in hand does not say what the cut is worth: %v", tt.Texts())
	}
	if !strings.Contains(reduce, "0.22") {
		t.Fatalf("the cut's money does not name the lots it closes: %q", reduce)
	}
	shot(t, tt, "mt5-reduce-pnl-carry")
	tt.Move(100, 280)
	tt.Frame()
	if got := said("全部 %s"); got == before {
		t.Fatalf("the total did not follow the pointer: %q at both prices", got)
	}
	tt.Press(100, 280)
	tt.Release(100, 280)
	tt.Frame()
	tt.Frame()
	if said("全部 %s") == "" || said("平掉 %s 手 %s") == "" {
		t.Fatalf("the line put down says no money: %v", tt.Texts())
	}
	shot(t, tt, "mt5-reduce-pnl-line")
}

// The watch drops the lines whose position is gone: a line has nothing to
// close once its position is closed.
func TestMT5ReduceTickDropsLinesWhosePositionIsGone(t *testing.T) {
	a, _, p := mt5TestLines(t)
	s := a.mt5View()
	s.Reduce.Lines = []mt5ReduceLine{
		{Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 1, Above: false},
		{Key: "b", Ticket: 999, Symbol: p.Symbol, Price: 1, Above: false},
	}
	s.Writing = true // nothing is sent from a test
	a.mt5ReduceTick()
	if len(s.Reduce.Lines) != 1 || s.Reduce.Lines[0].Key != "a" {
		t.Fatalf("the lines are %+v, want only the one whose position is open", s.Reduce.Lines)
	}
}

// What is left of a close that only partly filled gets a line of its own, in
// lots — and nothing at all where the market takes no less.
func TestMT5ReduceRemainder(t *testing.T) {
	sp := mt5trade.Spec{VolumeStep: 0.01, MinVolume: 0.01}
	if rest := mt5ReduceVolumeRest(sp, 0.20, 0.12); math.Abs(rest-0.08) > 1e-9 {
		t.Fatalf("the remainder is %v, want 0.08", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.20, 0.195); rest != 0 {
		t.Fatalf("a remainder of %v was left, want none under the market's minimum", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.20, 0.20); rest != 0 {
		t.Fatal("a close that filled has a remainder")
	}
}

// A remainder is cut at the market's own step, like every other size: on a
// market that trades in quarters, half a lot closed out of one leaves a
// quarter, not 0.5 rounded into something the server refuses.
func TestMT5ReduceRemainderKeepsAnOddStep(t *testing.T) {
	sp := mt5trade.Spec{VolumeStep: 0.25, MinVolume: 0.25}
	if rest := mt5ReduceVolumeRest(sp, 1.0, 0.6); rest != 0.25 {
		t.Fatalf("the remainder is %v, want 0.25", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.75, 0.25); rest != 0.5 {
		t.Fatalf("the remainder is %v, want 0.5", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.5, 0.5); rest != 0 {
		t.Fatal("a close that filled has a remainder")
	}
}

// The lines are kept between runs: a line drawn and left running is still a
// line when the app is opened again.
func TestMT5ReduceLinesAreKeptBetweenRuns(t *testing.T) {
	a, _, p := mt5TestLines(t)
	s := a.mt5View()
	file := filepath.Join(t.TempDir(), "lines.json")
	mt5ReduceLinesPathOf = func() string { return file }
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 2000.55, Above: false,
		Volume: 50, IsPercent: true, OnClose: true,
	}}
	a.mt5ReduceLinesSave()
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the lines were not written: %v", err)
	}
	s.Reduce.Lines, s.Reduce.loadedLines = nil, false
	a.mt5ReduceLinesLoad()
	if len(s.Reduce.Lines) != 1 {
		t.Fatalf("%d lines came back, want the one that was saved", len(s.Reduce.Lines))
	}
	got := s.Reduce.Lines[0]
	if got.Key != "a" || got.Price != 2000.55 || !got.OnClose || got.Volume != 50 {
		t.Fatalf("the line came back as %+v", got)
	}
}

// A file from before the lines were watched here says which of them left a
// stop on the server. Those stops are still held there and this version does
// not take them back, so the panel says how many: a stop nobody knows about
// fires at a price the line has since been moved away from.
func TestMT5ALinesFileFromBeforeSaysWhatItLeftOnTheServer(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	file := filepath.Join(t.TempDir(), "lines.json")
	mt5ReduceLinesPathOf = func() string { return file }
	old := fmt.Sprintf(`[
  {"key":"a","ticket":%d,"symbol":%q,"price":2000.5,"volume":50,"isStop":true,"sent":true,"sentSL":2000.5},
  {"key":"b","ticket":%d,"symbol":%q,"price":1990.5,"volume":50,"isStop":true,"sent":true,"sentSL":1990.5},
  {"key":"c","ticket":%d,"symbol":%q,"price":1980.5,"volume":50,"isStop":false}
]`, p.Ticket, p.Symbol, p.Ticket, p.Symbol, p.Ticket, p.Symbol)
	if err := os.WriteFile(file, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Reduce.Lines, s.Reduce.loadedLines = nil, false
	// The panel reads the file before it draws, so this is the whole of what
	// a trader does: open the panel on a machine that has one of the old ones.
	a.mt5ReduceOpen(true)
	tt.Frame()
	tt.Frame()
	if len(s.Reduce.Lines) != 3 {
		t.Fatalf("%d lines came back, want the three in the file", len(s.Reduce.Lines))
	}
	if s.Reduce.legacyStops != 2 {
		t.Fatalf("the file left %d stops on the server, want 2", s.Reduce.legacyStops)
	}
	note := lang.F("旧版有 %d 条全平线给服务器留过止损，本版不再管理：请到终端里核对这些持仓的止损", 2)
	if !tt.HasText(note) {
		t.Fatalf("the panel does not say what the old file left: %v", tt.Texts())
	}
	shot(t, tt, "mt5-reduce-legacy-stops")
	// Writing the lines again is what dismissing the note does, and it is
	// what keeps the note from coming back: the flag is not in what this
	// version writes, so the next load has nought to say.
	a.mt5ReduceLinesSave()
	s.Reduce.Lines, s.Reduce.loadedLines = nil, false
	a.mt5ReduceLinesLoad()
	if s.Reduce.legacyStops != 0 {
		t.Fatalf("the note came back with %d stops after the lines were written again", s.Reduce.legacyStops)
	}
}

// The panel offers the lines, and a line of a position is listed under its
// row with the two things that can be done to it.
func TestMT5ReducePanelOffersTheLines(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceOpen(true)
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 2000.55, Above: false,
		Volume: 50, IsPercent: true,
	}}
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-reduce-lines")
	for _, want := range []string{
		lang.T("减仓"), lang.T("全平"), lang.T("清空线"),
		lang.F("%s %s @ %s", lang.T("减仓"), mt5Num2(50)+"%", mt5PriceText(2000.55, s.Spec.Digits)),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the panel does not say %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText(lang.T("减仓线：下一阶段开放")) {
		t.Fatal("the panel still says the lines come with the next stage")
	}
}

// A line priced off the pane is not on the chart: no dash held at the edge, no
// price written against the axis, no tag — and nothing on the edge that would
// take it. The line is the price, so a handle where no line is drawn would
// take a price the chart is not showing. The panel's list still has it, and
// that is where it is read and cancelled.
func TestMT5AReduceLineOffTheChartIsNotDrawnOrTaken(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	line := mt5ReduceLine{
		Key: "off", Ticket: p.Ticket, Symbol: p.Symbol, Price: a.shown.hi * 1.05,
		Volume: 50, IsPercent: true,
	}
	s.Reduce.Lines = []mt5ReduceLine{line}
	tt.Frame()
	tt.Frame()

	if got := s.Reduce.Lines[0].Off; got != -1 {
		t.Fatalf("a line above the pane is marked %d, want -1", got)
	}
	if text := lang.F("%s #%d %s", mt5ReduceLineName(line), line.Ticket,
		mt5PriceText(line.Price, s.Spec.Digits)); tt.HasText(text) {
		t.Fatalf("a line the chart does not show still has a tag: %q", text)
	}

	// The top edge of the pane is where the line used to be pinned, and a
	// press there used to take it.
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, a.bounds.Y+2
	tt.Press(x, y)
	if s.Reduce.Carry != nil {
		t.Fatalf("a press at the top edge took %+v, a line the chart does not show", s.Reduce.Carry)
	}
	tt.Release(x, y)

	// And the panel still lists it: the list is where such a line is read.
	a.mt5ReduceOpen(true)
	tt.Frame()
	tt.Frame()
	if want := lang.F("%s %s @ %s", lang.T("减仓"), mt5Num2(50)+"%",
		mt5PriceText(line.Price, s.Spec.Digits)); !tt.HasText(want) {
		t.Fatalf("the panel does not list the line the chart cannot show: %v", tt.Texts())
	}
}

// A line belongs to the chart it was put down on: the same market on another
// bar size does not draw it, tag it or take it, and going back to the size it
// was drawn on brings it back where it was left. The other size is not a
// conflict of its own — a line that waits for a close is judged on its own
// bars, whichever chart is in front — but a line read against bars nobody
// drew it to says the wrong thing, and one taken by a press on another size's
// scale lands at a price nobody meant.
func TestMT5AReduceLineBelongsToTheChartItWasDrawnOn(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Move(100, 220)
	tt.Press(100, 220)
	tt.Release(100, 220)
	tt.Frame()
	tt.Frame()
	if len(s.Reduce.Lines) != 1 {
		t.Fatalf("%d lines are watched, want the one that was put down", len(s.Reduce.Lines))
	}
	l := s.Reduce.Lines[0]
	if l.Interval != "1h" {
		t.Fatalf("the line is kept on %q, want the size of the chart it was put down on", l.Interval)
	}
	tag := lang.F("%s #%d %s", mt5ReduceLineName(l), l.Ticket, mt5PriceText(l.Price, s.Spec.Digits))
	// grabbable presses on the line's price and reports whether the press
	// took it. A line the test cannot reach is a test that proves nothing, so
	// an off-pane price fails rather than passing quietly.
	grabbable := func(what string) bool {
		m := a.mapper()
		y := m.y(l.Price) + a.bounds.Y
		if y < a.bounds.Y || y > a.bounds.Y+a.plotH {
			t.Fatalf("%s: the line at %v is off the pane, so the press proves nothing", what, l.Price)
		}
		tt.Press(100, y)
		// A line is taken by a drag, not by a press: the pointer has to
		// travel before the line is the trader's.
		tt.Move(100, y+10)
		took := s.Reduce.Carry != nil
		if took {
			// Let go of where it was taken from: nothing is written for a
			// line taken and abandoned.
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
		}
		tt.Release(100, y+10)
		return took
	}
	if !tt.HasText(tag) {
		t.Fatalf("the line has no tag on the chart it was drawn on: %v", tt.Texts())
	}
	if !grabbable("1h") {
		t.Fatal("a press on the line did not take it on the chart it was drawn on")
	}

	mt5TestShow(t, a, tt, "5m")
	if tt.HasText(tag) {
		t.Fatalf("a line drawn on 1h still has a tag on the 5m chart: %q", tag)
	}
	if grabbable("5m") {
		t.Fatal("a press on the 5m chart took a line drawn on 1h")
	}

	mt5TestShow(t, a, tt, "1h")
	if !tt.HasText(tag) {
		t.Fatalf("the line did not come back on the chart it was drawn on: %v", tt.Texts())
	}
	if !grabbable("1h again") {
		t.Fatal("the line was not taken again on its own chart")
	}
}
