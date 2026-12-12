package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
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
	a.publishUI()
	s.Reduce.Lines = nil
	a.publishUI()
	s.Reduce.Carry = nil
	a.publishUI()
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
	// The frame reads the bars as it is built, and what is built is what the
	// view was told changed: a feed that lands a history says so.
	a.publishUI()
	tt.Frame()
	tt.Frame()
}

// mt5TestReduceOpen opens the padlock on one reduce line the way its tag's
// button does, without hunting for the button: the tests below are about the
// line, and the lock has tests of its own further down.
func mt5TestReduceOpen(t *testing.T, a *application, key string) {
	t.Helper()
	r := &a.mt5View().Reduce
	r.Lock = mt5ReduceLock{Key: key, At: time.Now()}
	if !r.Lock.holds(key) {
		t.Fatalf("the lock did not open for %q", key)
	}
}

// A line is drawn from the panel, follows the pointer, and is stood on the
// chart by the next press: nothing is watched until it is put down.
func TestMT5ReduceLineIsDrawnAndStoodOnTheChart(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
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
	tt.MoveTo(testPoint(100, 200))
	if s.Reduce.Carry.Price == first {
		t.Fatal("the line in hand did not follow the pointer")
	}
	tt.Frame()
	// Its tag stands on it while it is in hand, rather than stepping aside
	// from the tags drawn before it. (That it asked for this frame is the
	// full-close line's test: the same hand, and the same write.)
	if line, ok := s.mt5LineOf(mt5LineReduce, "mt5-reduce-carry"); ok && !line.Hold {
		t.Fatal("the line in hand's tag is not held on its line")
	}
	tt.Press(testPoint(100, 200), 0)
	tt.Release(testPoint(100, 200))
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

// 全平线 is a line of the same kind drawn the same way: it is watched for the
// whole position rather than a part of it, and while it is in the hand it
// follows the pointer — every move asks for the frame that draws it, and its
// tag stands on it — as a cut line does.
func TestMT5FullCloseLineFollowsThePointerUntilStood(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, true)
	tt.Frame()
	tt.Frame()
	c := s.Reduce.Carry
	if c == nil || c.Key != "" || !c.IsStop {
		t.Fatalf("a full-close line is not in the hand: %+v", c)
	}
	first := c.Price
	mt5TestFollowedByAFrame(t, a, tt, "a full-close line following the pointer", func() {
		tt.MoveTo(testPoint(100, 200))
	})
	if c.Price == first {
		t.Fatal("the full-close line did not follow the pointer")
	}
	if line, ok := s.mt5LineOf(mt5LineReduce, "mt5-reduce-carry"); ok && !line.Hold {
		t.Fatal("the full-close line's tag is not held on its line")
	}
	// A press stands it where it is: the line is watched from then on, and
	// nothing has been sent to the terminal.
	tt.Press(testPoint(100, 200), 0)
	tt.Release(testPoint(100, 200))
	tt.Frame()
	if s.Reduce.Carry != nil {
		t.Fatal("the press did not stand the full-close line")
	}
	if len(s.Reduce.Lines) != 1 || !s.Reduce.Lines[0].IsStop {
		t.Fatalf("the line put down is %+v", s.Reduce.Lines)
	}
	if s.Writing {
		t.Fatal("standing a full-close line sent something")
	}
}

// The two buttons under a close line's tag are what the hand reaches for while
// the terminal is read every second. A read builds the tags again, and a tag
// built again is one whose buttons are new elements: the hover that says which
// one the press will go to is the engine's, held by the element the pointer is
// on, so it goes for the length of the frame — the hand over the buttons comes
// and goes, and the button under it cannot be pressed.
//
// The buttons take the pointer themselves, so the chart hears nothing of the
// hand once it is on one; what hears it is the row under the tag (mt5TagButtons),
// and being on it is being on the tag: the build the market asks for waits for
// the hand to leave (mt5PointerOnTags).
func TestMT5CloseLineButtonsHoldTheBuildUnderTheHand(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, true)
	tt.Frame()
	tt.Frame()
	c := s.Reduce.Carry
	if c == nil {
		t.Fatal("no full-close line in the hand")
	}
	y := a.mapper().y(c.Price) + a.bounds.Y
	tt.Press(testPoint(100, y), 0)
	tt.Release(testPoint(100, y))
	tt.Frame()
	tt.Frame()
	if len(s.Reduce.Lines) != 1 {
		t.Fatalf("the line put down is %+v", s.Reduce.Lines)
	}
	if err := tt.Hover(lang.T("收盘后平")); err != nil {
		t.Fatalf("the line's 收盘后平 button is not on the chart: %v", err)
	}
	tt.Frame()
	if !s.HoverButtons {
		t.Fatal("the pointer on the buttons under the tag is not read as being on a tag")
	}
	if got := tt.Cursor(); got != mygostyle.CursorPointer {
		t.Fatalf("the pointer on the buttons is %v, want the hand", got)
	}
	// The terminal's own read, the one that rebuilt the row out from under the
	// hand: it waits for the hand to leave.
	a.refreshMT5View()
	if a.mt5BumpHeld == 0 {
		t.Fatal("the read built the tags again under the hand")
	}
	tt.Frame()
	if got := tt.Cursor(); got != mygostyle.CursorPointer {
		t.Fatalf("the hand went off the buttons on the read's frame: %v", got)
	}
	// Off the buttons, the build the read asked for is made.
	tt.MoveTo(testPoint(300, a.bounds.Y+320))
	tt.Frame()
	if s.HoverButtons {
		t.Fatal("the pointer off the buttons still reads a tag")
	}
	if a.mt5BumpHeld != 0 {
		t.Fatal("the build was never let go")
	}
}

// A line already on the chart is moved by a drag and by nothing else: the
// button goes down on the line, the pointer travels, and the release puts it
// down where it was left. A press that never moves takes nothing, so a click
// on the line — or on the tag that names its price — costs no price at all.
func TestMT5AReduceLineIsMovedByADragAndNothingElse(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Press(testPoint(100, 220), 0)
	tt.Release(testPoint(100, 220))
	tt.Frame()
	tt.Frame()
	l := s.Reduce.Lines[0]
	m := a.mapper()
	// The tester presses where the window is, and the chart's own top is
	// a.bounds.Y down the window.
	y := m.y(l.Price) + a.bounds.Y
	// A click on the line, and the pointer wandering afterwards, is how a
	// line is read. Nothing follows the pointer, and no price changes.
	tt.Press(testPoint(100, y), 0)
	tt.Release(testPoint(100, y))
	tt.MoveTo(testPoint(100, y-60))
	tt.Frame()
	if s.Reduce.Carry != nil {
		t.Fatalf("a click on the line left %+v in hand", s.Reduce.Carry)
	}
	if s.Reduce.Lines[0].Price != l.Price {
		t.Fatalf("a click moved the line to %v, want %v", s.Reduce.Lines[0].Price, l.Price)
	}
	// A press that travels less than grabSlop is still a click: the line does
	// not so much as wobble.
	tt.Press(testPoint(100, y), 0)
	tt.MoveTo(testPoint(100, y+2))
	tt.Release(testPoint(100, y+2))
	tt.Frame()
	if s.Reduce.Carry != nil || s.Reduce.Lines[0].Price != l.Price {
		t.Fatalf("a press that did not travel moved the line to %v", s.Reduce.Lines[0].Price)
	}
	// The drag is the gesture: the line follows while the button is down, and
	// the release puts it down. A line at rest is not the pointer's until its
	// padlock is pressed, so the drag is the one that follows an unlock.
	mt5TestReduceOpen(t, a, l.Key)
	tt.Press(testPoint(100, y), 0)
	mt5TestFollowedByAFrame(t, a, tt, "a close line dragged with the button down", func() {
		tt.MoveTo(testPoint(100, y-60))
	})
	if s.Reduce.Carry == nil {
		t.Fatal("the drag did not take the line")
	}
	if math.Abs(s.Reduce.Carry.Price-l.Price) < 1e-9 {
		t.Fatal("the line did not follow the pointer once the drag started")
	}
	// The tag of the line in hand stands on it, rather than stepping aside
	// from the tags drawn before it as the hand passes them.
	if line, ok := s.mt5LineOf(mt5LineReduce, l.Key); ok && !line.Hold {
		t.Fatal("the dragged close's tag is not held on its line")
	}
	tt.Release(testPoint(100, y-60))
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
	tt.Press(testPoint(100, 220), 0)
	tt.Release(testPoint(100, 220))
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
	a.publishUI()
	a.mt5ReduceLineStart(p.Ticket, true)
	tt.Press(testPoint(100, 220), 0)
	tt.Release(testPoint(100, 220))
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

// A line's price is the bid the chart draws, and a short is closed at the ask
// a spread above it: the money its tag names is the money at the price the
// server will act on, the same figure a stop's tag shows.
func TestMT5ReduceLinePnLReadsAShortAtTheAsk(t *testing.T) {
	sp := mt5trade.Spec{
		Point: 0.01, Digits: 2, TickSize: 0.01, TickValue: 1,
		VolumeStep: 0.01, MinVolume: 0.01, Bid: 2000.00, Ask: 2000.30,
	}
	short := mt5trade.Position{Side: mt5trade.Sell, Volume: 1, PriceOpen: 2000, PriceNow: 2000}
	// A full close ten below the entry, which the ask reaches a spread
	// early: a hundred of move less the thirty of spread, per lot.
	got := mt5ReduceLinePnLOf(sp, short, mt5ReduceLine{IsStop: true}, 1990)
	if !got.OK || !got.Full {
		t.Fatalf("a full close at 1990 is %+v", got)
	}
	if math.Abs(got.Whole-970) > 1e-9 {
		t.Fatalf("the line at 1990 is worth %v, want 970: the ask took the spread", got.Whole)
	}
	// A long's line is the price it is closed at, and it keeps its own
	// figure.
	long := short
	long.Side = mt5trade.Buy
	if got := mt5ReduceLinePnLOf(sp, long, mt5ReduceLine{IsStop: true}, 1990); math.Abs(got.Whole-(-1000)) > 1e-9 {
		t.Fatalf("a long's line at 1990 is worth %v, want -1000", got.Whole)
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
	figures := mt5ReduceFigures(pnl, "USD", k, true)
	if len(figures) != 2 {
		t.Fatalf("a carried cut shows %d figures, want 2", len(figures))
	}
	whole, part := figures[0], figures[1]
	if !strings.Contains(whole.Text, "全部") || strings.Contains(part.Text, "全部") {
		t.Fatalf("the word is not on the whole figure alone: %q / %q", whole.Text, part.Text)
	}
	if whole.Size <= part.Size || whole.Weight <= part.Weight {
		t.Fatalf("the whole is %g/%d and the cut %g/%d: the cut is the one led",
			whole.Size, whole.Weight, part.Size, part.Weight)
	}
	if whole.Tint.A == 0 || whole.Radius == 0 {
		t.Fatalf("the whole figure stands on no tint: %+v", whole)
	}
	if part.Tint.A != 0 {
		t.Fatal("the cut's sum stands on a tint too: two tints lead nowhere")
	}
	// The room around the tint is padding the layout counts, not a space the
	// text carries: fixedText sizes the row by MeasureText, and drawing wider
	// than that measures would put the tint past the row's edge.
	if whole.PadX <= 0 {
		t.Fatalf("the tint hugs the glyphs with no room under it: %+v", whole)
	}
	if strings.HasPrefix(whole.Text, " ") {
		t.Fatalf("the room is in the text rather than in the padding: %q", whole.Text)
	}
	// Put down, the question is settled and the tag has a chart to keep clear
	// of: the lead is left to weight alone.
	still := mt5ReduceFigures(pnl, "USD", k, false)
	if still[0].Tint.A != 0 || still[0].Radius != 0 {
		t.Fatalf("a line at rest still stands on the tint of one being placed: %+v", still[0])
	}
	if still[0].Weight <= still[1].Weight {
		t.Fatal("a line at rest does not lead with the whole figure")
	}
	if still[0].PadX != 0 {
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
	tt.MoveTo(testPoint(100, 280))
	tt.Frame()
	if got := said("全部 %s"); got == before {
		t.Fatalf("the total did not follow the pointer: %q at both prices", got)
	}
	tt.Press(testPoint(100, 280), 0)
	tt.Release(testPoint(100, 280))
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
	a.publishUI()
	s.Writing = true // nothing is sent from a test
	a.publishUI()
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
	a.publishUI()
	a.mt5ReduceLinesSave()
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the lines were not written: %v", err)
	}
	s.Reduce.Lines, s.Reduce.loadedLines = nil, false
	a.publishUI()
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
	a.publishUI()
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
	a.publishUI()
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
	a.publishUI()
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
	a.publishUI()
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
	tt.Press(testPoint(x, y), 0)
	if s.Reduce.Carry != nil {
		t.Fatalf("a press at the top edge took %+v, a line the chart does not show", s.Reduce.Carry)
	}
	tt.Release(testPoint(x, y))

	// And the panel still lists it: the list is where such a line is read.
	a.mt5ReduceOpen(true)
	a.publishUI()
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
	tt.MoveTo(testPoint(100, 220))
	tt.Press(testPoint(100, 220), 0)
	tt.Release(testPoint(100, 220))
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
		tt.Press(testPoint(100, y), 0)
		// A line is taken by a drag, not by a press: the pointer has to
		// travel before the line is the trader's.
		tt.MoveTo(testPoint(100, y+10))
		took := s.Reduce.Carry != nil
		if took {
			// Let go of where it was taken from: nothing is written for a
			// line taken and abandoned.
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
		}
		tt.Release(testPoint(100, y+10))
		return took
	}
	if !tt.HasText(tag) {
		t.Fatalf("the line has no tag on the chart it was drawn on: %v", tt.Texts())
	}
	mt5TestReduceOpen(t, a, l.Key)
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
	// Escape shut the lock when it gave the line back, so it is opened again
	// for the press that follows: 锁就是按下锁才开，落线/放弃都会关上。
	mt5TestReduceOpen(t, a, l.Key)
	if !grabbable("1h again") {
		t.Fatal("the line was not taken again on its own chart")
	}
}

// mt5TestReduceLine draws one line and stands it on the chart, the way the
// panel does: a line still following the pointer is nobody's, so it is pressed
// onto the chart before a test can take hold of it.
func mt5TestReduceLine(t *testing.T, a *application, tt *ui.Tester, ticket int64, isStop bool) mt5ReduceLine {
	t.Helper()
	a.mt5ReduceLineStart(ticket, isStop)
	tt.MoveTo(testPoint(100, 220))
	tt.Press(testPoint(100, 220), 0)
	tt.Release(testPoint(100, 220))
	tt.Frame()
	tt.Frame()
	r := &a.mt5View().Reduce
	if len(r.Lines) != 1 {
		t.Fatalf("%d lines are watched, want the one that was put down", len(r.Lines))
	}
	return r.Lines[0]
}

// A line at rest is not the pointer's, reduce and close-all alike: a press
// within reach of a line is how the chart is panned, and a line moved by a
// hand that meant to pan closes part of a position at a price nobody chose.
func TestMT5ShutReduceLineTakesNoPress(t *testing.T) {
	for _, isStop := range []bool{false, true} {
		a, tt, p := mt5TestLines(t)
		s := a.mt5View()
		l := mt5TestReduceLine(t, a, tt, p.Ticket, isStop)
		m := a.mapper()
		// Away from the point the line was put down at: a second press on the
		// same spot inside the double-click window is a double click, and the
		// chart answers that by putting its view back instead of taking a drag.
		x, y := m.w*0.3+a.bounds.X, m.y(l.Price)+a.bounds.Y
		tt.Press(testPoint(x, y), 0)
		if s.Reduce.Carry != nil {
			t.Fatalf("%s: a shut line was taken: %+v", mt5ReduceLineName(l), s.Reduce.Carry)
		}
		// The press is the chart's, which is what a press on the market is.
		if a.drag != dragChart {
			t.Fatalf("%s: the press on a shut line did %v, want the chart panned",
				mt5ReduceLineName(l), a.drag)
		}
		if !isStop {
			shot(t, tt, "mt5-reduce-line-locked")
		}
		tt.MoveTo(testPoint(x, y+40))
		tt.Release(testPoint(x, y+40))
		tt.Frame()
		if got := s.Reduce.Lines[0].Price; math.Abs(got-l.Price) > 1e-9 {
			t.Fatalf("%s: a shut line moved to %v, want %v", mt5ReduceLineName(l), got, l.Price)
		}
	}
}

// The lock is on the tag and only on the tag: it is there for the pointer that
// reads the line, and gone with it.
func TestMT5ReduceLockIsShownByReadingTheTag(t *testing.T) {
	// Both kinds of line carry it: a close-all line closes the whole position,
	// so it is the last line that should move under a hand that meant to pan.
	for _, isStop := range []bool{false, true} {
		a, tt, p := mt5TestLines(t)
		s := a.mt5View()
		l := mt5TestReduceLine(t, a, tt, p.Ticket, isStop)
		m := a.mapper()
		shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
		tt.MoveTo(testPoint(m.w-300, a.plotH/2))
		tt.Frame()
		tt.Frame()
		if _, ok := tt.Find(shut); ok {
			t.Fatalf("%s: the lock is shown with the pointer away from the tag: %v",
				mt5ReduceLineName(l), tt.Texts())
		}
		tagText := lang.F("%s #%d %s", mt5ReduceLineName(l), l.Ticket, mt5PriceText(l.Price, s.Spec.Digits))
		r, ok := tt.Find(tagText)
		if !ok {
			t.Fatalf("%s: the line's tag, %q, is not drawn", mt5ReduceLineName(l), tagText)
		}
		tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
		tt.Frame()
		tt.Frame()
		if _, ok := tt.Find(shut); !ok {
			t.Fatalf("%s: the pointer on the tag did not show its lock: %v",
				mt5ReduceLineName(l), tt.Texts())
		}
		if !isStop {
			shot(t, tt, "mt5-reduce-lock-shown")
		} else {
			shot(t, tt, "mt5-closeall-lock-shown")
		}
		tt.MoveTo(testPoint(m.w-300, a.plotH/2))
		tt.Frame()
		tt.Frame()
		if _, ok := tt.Find(shut); ok {
			t.Fatalf("%s: the lock stayed after the pointer left the tag", mt5ReduceLineName(l))
		}
	}
}

// A real press is not a click the tester can hand over whole: the button goes
// down, a frame is built without the pointer on the tag — the padlock is drawn
// only while the pointer is — and the button comes up on a tag that no longer
// holds it. Read as a button that is the lock answering nothing, which is what
// a hand that presses it sees. The press is the padlock's by where it was
// drawn, so the frame in between cannot take it away.
func TestMT5ReduceLockTakesThePressItIsDrawnUnder(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	l := mt5TestReduceLine(t, a, tt, p.Ticket, false)
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	open := lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")
	tagText := lang.F("%s #%d %s", mt5ReduceLineName(l), l.Ticket, mt5PriceText(l.Price, s.Spec.Digits))
	tag, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the line's tag, %q, is not drawn", tagText)
	}
	// The padlock is drawn while the pointer is on the tag, so the pointer
	// goes there first — which is what reading the line is.
	tt.MoveTo(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2))
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find(shut)
	if !ok {
		t.Fatalf("the shut padlock is not drawn: %v", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.Frame()
	tt.Release(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	if !s.Reduce.Lock.holds(l.Key) {
		t.Fatalf("the press on the padlock did not open the line: %+v", s.Reduce.Lock)
	}
	if _, ok := tt.Find(open); !ok {
		t.Fatalf("the open lock does not say it is open: %v", tt.Texts())
	}
	// And the other way: the same press on an open padlock shuts it again.
	r, ok = tt.Find(open)
	if !ok {
		t.Fatalf("the open padlock is not drawn: %v", tt.Texts())
	}
	x, y = r.X+r.W/2, r.Y+r.H/2
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.Frame()
	tt.Release(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	if s.Reduce.Lock.Key != "" {
		t.Fatalf("the press on the open padlock did not shut it: %+v", s.Reduce.Lock)
	}
}

// Pressing the padlock opens the line, and only then is a press within reach of
// it taken: the gesture is read the line, unlock it, drag it, and putting it
// down locks it again without being asked.
func TestMT5ReduceLockOpensOnItsTagAndTakesThePress(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	l := mt5TestReduceLine(t, a, tt, p.Ticket, false)
	m := a.mapper()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	open := lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")
	tagText := lang.F("%s #%d %s", mt5ReduceLineName(l), l.Ticket, mt5PriceText(l.Price, s.Spec.Digits))
	r, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the line's tag, %q, is not drawn", tagText)
	}
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	if s.Reduce.Lock.Key != "" {
		t.Fatalf("reading the tag opened the lock: %+v", s.Reduce.Lock)
	}
	// The padlock is a mark, not a button the pointer lands in: it is
	// pressed by where it is drawn, so the click is sent by coordinate.
	lock, ok := tt.Find(shut)
	if !ok {
		t.Fatalf("the shut padlock is not drawn: %v", tt.Texts())
	}
	tt.ClickAt(testPoint(lock.X+lock.W/2, lock.Y+lock.H/2))
	tt.Frame()
	tt.Frame()
	if !s.Reduce.Lock.holds(l.Key) {
		t.Fatalf("the padlock did not open the line: %+v", s.Reduce.Lock)
	}
	if _, ok := tt.Find(open); !ok {
		t.Fatalf("the open lock does not say it is open: %v", tt.Texts())
	}
	shot(t, tt, "mt5-reduce-lock-open")
	// The line is the pointer's now, and the drag that takes it is the drag
	// that puts it down at a new price.
	y := m.y(l.Price) + a.bounds.Y
	tt.Press(testPoint(100, y), 0)
	if s.Reduce.Carry == nil {
		t.Fatal("an open line took no press")
	}
	tt.MoveTo(testPoint(100, y-60))
	tt.Release(testPoint(100, y-60))
	tt.Frame()
	if s.Reduce.Carry != nil {
		t.Fatal("letting go left the line in hand")
	}
	if s.Reduce.Lines[0].Price == l.Price {
		t.Fatal("the drag did not move the line")
	}
	// 落线自动上锁: the line put down is the line locked again.
	if s.Reduce.Lock.Key != "" {
		t.Fatalf("the lock stayed open after the line was put down: %+v", s.Reduce.Lock)
	}
}

// The lock is per line: one position may carry several reduce lines and a
// close-all line besides, and opening one says nothing about the others.
func TestMT5ReduceLockHoldsOnlyItsOwnLine(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	l := mt5TestReduceLine(t, a, tt, p.Ticket, false)
	mt5TestReduceOpen(t, a, l.Key)
	// The press goes to another line of the same position: refused, and the
	// lock stays with the line it was opened for — a press elsewhere is not a
	// lock shut, it is a press elsewhere.
	x := l.Key + "-other"
	s.Reduce.Lines = append(s.Reduce.Lines, mt5ReduceLine{
		Key: x, Ticket: p.Ticket, Symbol: l.Symbol, Price: l.Price - 3, Volume: 20, IsPercent: true,
		Interval: l.Interval,
	})
	a.publishUI()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	y := m.y(l.Price-3) + a.bounds.Y
	tt.Press(testPoint(100, y), 0)
	if s.Reduce.Carry != nil {
		t.Fatalf("another line was taken by this one's lock: %+v", s.Reduce.Carry)
	}
	if !s.Reduce.Lock.holds(l.Key) {
		t.Fatalf("a press on another line shut the lock: %+v", s.Reduce.Lock)
	}
	tt.Release(testPoint(100, y))
	// Its own line is the one its own lock takes.
	mt5TestReduceOpen(t, a, l.Key)
	y = m.y(l.Price) + a.bounds.Y
	tt.Advance(time.Second)
	tt.Press(testPoint(100, y), 0)
	if s.Reduce.Carry == nil || s.Reduce.Carry.Key != l.Key {
		t.Fatalf("the line's own lock did not let the press through: %+v", s.Reduce.Carry)
	}
	tt.Release(testPoint(100, y))
}

// A pointer that walks off the tag does not shut the lock — the walk from the
// tag to the line is the first half of the drag the lock was opened for — and
// being left alone does: a line left open is a line the next press near it
// moves, so the clock is what shuts it.
func TestMT5ReduceLockOutlivesThePointerAndShutsOnItsClock(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	l := mt5TestReduceLine(t, a, tt, p.Ticket, false)
	mt5TestReduceOpen(t, a, l.Key)
	// Off the tag and onto the line it names, which is the move a drag starts
	// with: still the line's.
	tt.MoveTo(testPoint(100, a.mapper().y(l.Price)+a.bounds.Y))
	tt.Frame()
	tt.Frame()
	if !s.Reduce.Lock.holds(l.Key) {
		t.Fatalf("the lock shut with the pointer off the tag: %+v", s.Reduce.Lock)
	}
	// And a line left under a still pointer is shut by the clock.
	s.Reduce.Lock.At = time.Now().Add(-mt5LineUnlockFor - time.Second)
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if s.Reduce.Lock.Key != "" {
		t.Fatalf("a lock left alone for %v is still open: %+v", mt5LineUnlockFor, s.Reduce.Lock)
	}
}

// A tag the layout stepped aside from a pill — or from another line's tag —
// does not sit on the price it names. It is a handle all the same: the press
// on the number opens the line and takes it, and the lock is held by a pointer
// on the tag rather than by one within six pixels of the price. The stops have
// had that second handle from the start; without it here, the lock opened and
// shut again inside one frame, and the tag answered nothing at all.
func TestMT5ReduceLockOnATagSteppedAsideFromItsLine(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	l := mt5TestReduceLine(t, a, tt, p.Ticket, false)
	m := a.mapper()
	// A second line eight pixels under the first: the two tags cannot both
	// sit on their own lines, and the later one is stepped aside.
	near := mt5LinePrice(s.Spec, m.sc.at(m.y(l.Price)+8, m.ax))
	second := mt5ReduceLine{
		Key: l.Key + "-2", Ticket: p.Ticket, Symbol: l.Symbol, Price: near,
		Volume: 20, IsPercent: true, Interval: l.Interval,
	}
	s.Reduce.Lines = append(s.Reduce.Lines, second)
	a.publishUI()
	tt.Frame()
	tt.Frame()
	tagText := lang.F("%s #%d %s", mt5ReduceLineName(second), second.Ticket,
		mt5PriceText(second.Price, s.Spec.Digits))
	tag, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the second line's tag, %q, is not drawn: %v", tagText, tt.Texts())
	}
	// The tag is the fixture only if it really was stepped aside: a press on
	// it must be further from the price than the line's own reach.
	if d := tag.Y + tag.H/2 - (m.y(second.Price) + a.bounds.Y); math.Abs(float64(d)) <= hitTolerance {
		t.Fatalf("the two tags both stand on their own lines (%v pixels apart): nothing was stepped aside", d)
	}
	tt.MoveTo(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2))
	tt.Frame()
	tt.Frame()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	lock, ok := tt.Find(shut)
	if !ok {
		t.Fatalf("the shut padlock is not drawn: %v", tt.Texts())
	}
	x, y := lock.X+lock.W/2, lock.Y+lock.H/2
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.Frame()
	if !s.Reduce.Lock.holds(second.Key) {
		t.Fatalf("the press on the padlock of a tag stepped aside did not open it: %+v", s.Reduce.Lock)
	}
	// A hand that shifts on the tag with the button down is still a hand on
	// the line: the lock must not shut under it, a tag's height from the
	// price it names.
	tt.MoveTo(testPoint(x+2, y+2))
	tt.Frame()
	if s.Reduce.Lock.Key == "" {
		t.Fatalf("the lock shut with the pointer still on the tag: %+v", s.Reduce.Lock)
	}
	tt.Release(testPoint(x+2, y+2))
	tt.Frame()
	// And the tag is the handle: a press on it takes the line it names.
	tt.MoveTo(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2))
	tt.Frame()
	tt.Press(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2), 0)
	if s.Reduce.Carry == nil || s.Reduce.Carry.Key != second.Key {
		t.Fatalf("a press on the tag took %+v, want the line it names", s.Reduce.Carry)
	}
	tt.Release(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2))
}

// A position carries several lines, and a line whose lock is already open
// draws its padlock on every frame whether the pointer is near it or not. One
// record for all of them let that lock answer every press: the trader pressed
// one line's lock and another line's opened, which from the chart is a lock
// that does nothing.
func TestMT5ReducePadlockAnswersForItsOwnLine(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	l := mt5TestReduceLine(t, a, tt, p.Ticket, false)
	m := a.mapper()
	near := mt5LinePrice(s.Spec, m.sc.at(m.y(l.Price)+8, m.ax))
	other := mt5ReduceLine{
		Key: l.Key + "-2", Ticket: p.Ticket, Symbol: l.Symbol, Price: near,
		Volume: 20, IsPercent: true, Interval: l.Interval,
	}
	s.Reduce.Lines = append(s.Reduce.Lines, other)
	a.publishUI()
	// The later line's lock stands open, so its padlock is drawn whatever the
	// pointer is doing — it is drawn last, and it is the one that must not
	// answer for the line before it.
	mt5TestReduceOpen(t, a, other.Key)
	tt.Frame()
	tt.Frame()
	tagText := lang.F("%s #%d %s", mt5ReduceLineName(l), l.Ticket, mt5PriceText(l.Price, s.Spec.Digits))
	tag, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the first line's tag, %q, is not drawn: %v", tagText, tt.Texts())
	}
	tt.MoveTo(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2))
	tt.Frame()
	tt.Frame()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	lock, ok := tt.Find(shut)
	if !ok {
		t.Fatalf("the shut padlock is not drawn: %v", tt.Texts())
	}
	x, y := lock.X+lock.W/2, lock.Y+lock.H/2
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.Release(testPoint(x, y))
	tt.Frame()
	if !s.Reduce.Lock.holds(l.Key) {
		t.Fatalf("the press on the first line's padlock opened %+v, want its own line", s.Reduce.Lock)
	}
}

// The tags stand over the chart the lines are drawn on, and the overlay is
// built once per cell of a layout: a second chart, standing for another
// market, builds it too and lays none of them out. It must not take away the
// boxes the cell that does lay them out wrote — a tag painting into a map a
// later build had dropped is a panic out of the window procedure, and on
// Windows a panic there is a frame that never finishes: the window shows the
// busy pointer, and the process dies with it.
func TestMT5LinesTagSurvivesASecondChart(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	a.set.Layout = "2v"
	c2 := newCell(a.cells[0].saved(), a.set.Chart)
	c2.symbol = "BTCUSDT"
	c2.bars = a.bars
	a.cells = append(a.cells, c2)
	a.spawn = func(func()) {}
	a.setActive(0)
	tt.Frame()
	tt.Frame()

	// A line in hand, drawn on the cell the MT5 bar stands on, while the other
	// cell builds the same overlay with nothing to lay out.
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Frame()
	tt.Frame()

	s := a.mt5View()
	if s.Reduce.Carry == nil {
		t.Fatalf("the line in hand did not come up: %q", s.Message)
	}
	// The box is the paint's, and it is still there after the other cell
	// built the same overlay: a box one cell writes is not another's to drop.
	tag, ok := a.mt5Boxes["mt5-reduce-carry"]
	if !ok || tag.R.W <= 0 || tag.R.H <= 0 {
		t.Fatalf("the tag of the line in hand has no box to be pressed by: %+v", a.mt5Boxes)
	}
	if !tt.HasText(mt5PriceText(s.Reduce.Carry.Price, s.Spec.Digits)) {
		t.Fatalf("the tag does not say the line's price: %v", tt.Texts())
	}
}
