package main

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The lines a trader draws for the next order: the stop decides which way it
// goes, the target stands on the other side, and the order is sent at market.

// The stop says which way the trade goes: under the price it is a long, over
// it a short, and at the price it is neither.
func TestMT5DrawnStopDecidesTheSide(t *testing.T) {
	sp := mt5TestSized() // bid 2000.00, ask 2000.30
	for _, tc := range []struct {
		name string
		sl   float64
		want mt5trade.Side
		ok   bool
	}{
		{"a stop under the price", 1995.00, mt5trade.Buy, true},
		{"a stop over the price", 2005.00, mt5trade.Sell, true},
		{"a stop at the price", 2000.00, "", false},
		{"no stop", 0, "", false},
	} {
		got, ok := mt5LineSideOf(sp, tc.sl)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: side %q ok %v, want %q %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	// Without a quote there is no price to be either side of.
	flat := sp
	flat.Bid = 0
	if _, ok := mt5LineSideOf(flat, 1995.00); ok {
		t.Error("a side was worked out without a quote")
	}
}

// The pair starts either side of the price, both in sight, and never closer
// than the market's own minimum stop distance.
func TestMT5DrawnLinesStartEitherSideOfThePrice(t *testing.T) {
	sp := mt5TestSized()
	sl, tp, ok := mt5LineStart(sp, 100)
	if !ok {
		t.Fatal("no pair was put either side of the price")
	}
	if sl >= sp.Bid || tp <= sp.Bid {
		t.Fatalf("stop %v target %v, want them either side of %v", sl, tp, sp.Bid)
	}
	if want := sp.Bid - sp.Points(sp.StopsLevel)*2; sl > want {
		t.Fatalf("stop %v is nearer than the market's own minimum", sl)
	}
	// A market with no quote has nothing to draw around.
	flat := sp
	flat.Bid = 0
	if _, _, ok := mt5LineStart(flat, 100); ok {
		t.Error("a pair was put around a price that is not there")
	}
}

// Dragging the stop across the price turns the order over, and the target
// left where it was would stand on the losing side: it is mirrored across the
// entry at the same distance, so the pair stays a trade.
func TestMT5DrawnTargetMirrorsWhenTheStopCrosses(t *testing.T) {
	sp := mt5TestSized() // bid 2000.00, ask 2000.30
	// A long: stop under, target over. Nothing to do.
	sl, tp := mt5LineFix(sp, 1995.00, 2005.00)
	if sl != 1995.00 || tp != 2005.00 {
		t.Fatalf("a long's pair was moved: %v / %v", sl, tp)
	}
	// The stop dragged over the price: a short now, and the target must be
	// under the entry it fills at, as far as it was over it.
	sl, tp = mt5LineFix(sp, 2005.00, 2005.00)
	if sl != 2005.00 {
		t.Fatalf("the stop was moved to %v", sl)
	}
	if tp >= sp.Bid {
		t.Fatalf("the target stayed at %v, over the price a short fills at", tp)
	}
	if math.Abs((sp.Bid-tp)-5) > 1e-9 {
		t.Fatalf("the target is %v away, want it as far as it was", sp.Bid-tp)
	}
}

// The order the lines stand for goes at market, with the stops the lines
// carry — a short's a spread further, since the ask reaches them.
func TestMT5DrawnOrderIsAtMarketWithTheLinesStops(t *testing.T) {
	a, _ := mt5TestLine(t)
	s := a.mt5View()
	s.Line = &mt5LineOrder{SL: 1995.00, TP: 2005.00, Symbol: "XAUUSD"}
	a.publishUI()
	req, err := a.mt5LineOrderRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.Side != mt5trade.Buy || req.Kind != mt5trade.Market || req.Price != 0 {
		t.Fatalf("side %q kind %q price %v, want a buy at market", req.Side, req.Kind, req.Price)
	}
	if req.SL != 1995.00 || req.TP != 2005.00 {
		t.Fatalf("stops %v / %v, want the lines' own", req.SL, req.TP)
	}
	if req.Volume != 0.10 || req.Symbol != "XAUUSD" || req.Magic != mt5Magic {
		t.Fatalf("volume %v symbol %q magic %d", req.Volume, req.Symbol, req.Magic)
	}
	// The stop dragged over the price: a short, whose stops carry the spread.
	s.Line = &mt5LineOrder{SL: 2005.00, TP: 1995.00, Symbol: "XAUUSD"}
	a.publishUI()
	req, err = a.mt5LineOrderRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.Side != mt5trade.Sell {
		t.Fatalf("side %q, want a sell", req.Side)
	}
	if req.SL != 2005.30 || req.TP != 1995.30 {
		t.Fatalf("stops %v / %v, want the lines' own a spread further", req.SL, req.TP)
	}
}

// Sized by risk, the lots are what the stop would lose — and a short's stop
// is a spread further, so the risk is measured to the price the server acts
// on, not to the line drawn.
func TestMT5DrawnOrderSizesRiskFromTheStop(t *testing.T) {
	a, _ := mt5TestLine(t)
	s := a.mt5View()
	s.Size, s.RiskPct = mt5ByRisk, "1" // 1% of 10000 is 100
	a.publishUI()
	s.Line = &mt5LineOrder{SL: 2005.00, TP: 1990.00, Symbol: "XAUUSD"}
	a.publishUI()
	req, err := a.mt5LineOrderRequest()
	if err != nil {
		t.Fatal(err)
	}
	lost := math.Abs(s.Spec.Bid-req.SL) * mt5TickWorth(s.Spec) * req.Volume
	if lost > 100+1e-6 {
		t.Fatalf("the stop would lose %v, more than the 100 asked for", lost)
	}
	if req.Volume <= 0 {
		t.Fatalf("volume %v", req.Volume)
	}
}

// Without lines there is no order, and a stop left at the price is refused
// rather than sent as a trade with no side.
func TestMT5DrawnOrderRefusesWhatIsNotATrade(t *testing.T) {
	a, _ := mt5TestLine(t)
	s := a.mt5View()
	if _, err := a.mt5LineOrderRequest(); err == nil {
		t.Fatal("an order was built with no lines drawn")
	}
	s.Line = &mt5LineOrder{SL: s.Spec.Bid, TP: 2005.00, Symbol: "XAUUSD"}
	a.publishUI()
	if _, err := a.mt5LineOrderRequest(); err == nil {
		t.Fatal("an order was built with the stop at the price")
	}
	// Off an MT5 chart the lines mean nothing.
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	s.Line = &mt5LineOrder{SL: 1995.00, TP: 2005.00, Symbol: "XAUUSD"}
	a.publishUI()
	if _, err := a.mt5LineOrderRequest(); err == nil {
		t.Fatal("an order was built off an MT5 chart")
	}
}

// The panel's button puts the pair up and takes it away, and while they are
// up the panel sends the order they stand for — one button, since the side is
// the stop's and not a thing to press twice.
func TestMT5DrawnOrderButtonOnThePanel(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("画线下单")) {
		t.Fatalf("the panel does not offer the lines: %v", tt.Texts())
	}
	if tt.HasText(lang.T("新单止损止盈")) {
		t.Fatal("the typed stops are still on the panel beside the lines")
	}
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	if s.Line == nil {
		t.Fatal("no lines were put up")
	}
	if !tt.HasText(lang.T("买入") + " 0.1") {
		t.Fatalf("the panel does not offer the drawn order: %v", tt.Texts())
	}
	shot(t, tt, "mt5-draw-order")
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	if s.Line != nil {
		t.Fatal("the lines were not taken away")
	}
}

// Fresh lines follow the pointer until a press on the chart stands them: the
// pair is not the trader's until it is placed, and the press that places it
// is not the chart's to act on.
func TestMT5DrawnPairFollowsThePointerUntilPlaced(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	if !s.Line.Placing {
		t.Fatal("the pair was put up already placed")
	}
	m := a.mapper()
	// The tester moves in the window; the chart's own input is in its box.
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	mt5TestFollowedByAFrame(t, a, tt, "a pair following the pointer", func() {
		tt.MoveTo(testPoint(x, y-60))
	})
	want := mt5LinePrice(s.Spec, m.sc.at(y-60-a.bounds.Y, m.ax))
	if math.Abs(s.Line.SL-want) > 1e-9 {
		t.Fatalf("the stop stayed at %v, want the price under the pointer, %v", s.Line.SL, want)
	}
	// The target follows, on the side the trade needs and at the pair's own
	// ratio, so the trade keeps the shape it was drawn with.
	side, ok := mt5LineSideOf(s.Spec, s.Line.SL)
	if !ok {
		t.Fatalf("the stop at %v is neither side of %v", s.Line.SL, s.Spec.Bid)
	}
	entry := mt5LineEntryPrice(s.Spec, side)
	if (s.Line.TP-entry)*direction(side) <= 0 {
		t.Fatalf("the target at %v is on the losing side of a %q", s.Line.TP, side)
	}
	ratio := math.Abs(s.Line.TP-entry) / math.Abs(entry-s.Line.SL)
	// The lines are drawn at the market's own digits, so the pair's shape
	// comes back rounded to the tick rather than exactly.
	if math.Abs(ratio-s.Line.Ratio) > 1e-3 {
		t.Fatalf("the pair is at 1:%v, want the %v it was drawn with", ratio, s.Line.Ratio)
	}
	// A press stands the pair where it is, and takes the press: nothing is
	// left dragging and the chart does not pan under it.
	tt.Press(testPoint(x, y-60), 0)
	if s.Line.Placing {
		t.Fatal("a press on the chart did not stand the pair")
	}
	if s.Line.carried() {
		t.Fatal("the press that placed the pair also took a line")
	}
	tt.Release(testPoint(x, y-60))
	tt.Frame()
	tt.Frame()
	if s.Line == nil {
		t.Fatal("the pair went when it was placed")
	}
}

// The stop is moved by a drag, and by nothing less: a press within reach takes
// it, the pointer travelling with the button down moves it, and the release
// puts it down. A press that never travels takes the line and no more, so the
// click that reads a line is not the click that moves it. It is the line that
// says which way the order goes, so it is the one that has to be movable.
func TestMT5DrawnStopLineIsMovedByADrag(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	// The quote has to be where the chart is showing, or the lines would be
	// drawn off the pane and the pointer would have nothing to take hold of.
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	// The tester presses in the window; the chart's own input is in its box.
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	// Stand the pair first: a press while it follows the pointer places it.
	tt.Press(testPoint(x, y), 0)
	tt.Release(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	if s.Line.Placing {
		t.Fatal("the pair is still following the pointer")
	}
	stood := s.Line.SL
	mt5TestUnlock(t, a, tt)
	m = a.mapper()
	y = m.y(stood) + a.bounds.Y
	// A press on the stop takes it, and the button coming up where it went
	// down takes nothing further: the line is read by pressing on it.
	tt.Press(testPoint(x, y), 0)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatalf("a press on the landed stop took %d, want the stop", s.Line.Drag)
	}
	// The pointer has to travel before the line follows it: a hand that
	// shifts by a pixel while the button is down moves nothing.
	tt.MoveTo(testPoint(x, y+2))
	if !closeEnough(s.Line.SL, stood) {
		t.Fatalf("the stop moved to %v under a press that did not travel", s.Line.SL)
	}
	mt5TestFollowedByAFrame(t, a, tt, "a stop dragged with the button down", func() {
		tt.MoveTo(testPoint(x, y+40))
	})
	want := mt5LinePrice(s.Spec, m.sc.at(y+40-a.bounds.Y, m.ax))
	if math.Abs(s.Line.SL-want) > 1e-9 {
		t.Fatalf("the stop is at %v, want the price under the pointer, %v", s.Line.SL, want)
	}
	// The tag of the line in hand stands on it: one that stepped a row clear of
	// a pill would name a price a row away from where the line is, and would
	// jump as the hand went past the tags drawn before it.
	if line, ok := s.mt5LineOf(mt5LinePend, "mt5-line-sl"); ok && !line.Hold {
		t.Fatal("the dragged stop's tag is not held on its line")
	}
	// Letting go puts it down where it was left: one press and one drag are
	// the whole gesture, and nothing stays in hand afterwards.
	tt.Release(testPoint(x, y+40))
	tt.Frame()
	if s.Line.carried() {
		t.Fatal("letting go of a dragged stop left it in hand")
	}
	if math.Abs(s.Line.SL-want) > 1e-9 {
		t.Fatalf("the stop is at %v once it was put down, want %v", s.Line.SL, want)
	}
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-draw-order-stood")
}

// Escape lets a carried line go back to where it was taken from: a price moved
// by eye is not always the price meant, and a move abandoned must leave the
// pair as it stood — nothing sent, neither line moved.
func TestMT5DrawnLineIsLetGoWithEscape(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	tt.Release(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	stood, stoodTP := s.Line.SL, s.Line.TP
	mt5TestUnlock(t, a, tt)
	m = a.mapper()
	y = m.y(stood) + a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	tt.MoveTo(testPoint(x, y+60))
	if closeEnough(s.Line.SL, stood) {
		t.Fatal("the carried stop did not move, so there is nothing to abandon")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.Line.carried() {
		t.Fatalf("Escape left line %d in hand", s.Line.Drag)
	}
	if !closeEnough(s.Line.SL, stood) || !closeEnough(s.Line.TP, stoodTP) {
		t.Fatalf("Escape left the pair at %v / %v, want %v / %v",
			s.Line.SL, s.Line.TP, stood, stoodTP)
	}
	// The button was still down when Escape came: letting go afterwards is
	// the end of a gesture that has nothing left to move.
	tt.Release(testPoint(x, y+60))
	tt.Frame()
	if s.Line.carried() {
		t.Fatal("the release after Escape took the stop again")
	}
}

// Escape takes back a pair that is still following the pointer: it has not
// been stood anywhere, so there is nothing to put back, and nothing to send —
// the lines go and the module is left as it was before the button.
func TestMT5DrawnLineIsCancelledBeforeItIsStood(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	if s.Line == nil || !s.Line.Placing {
		t.Fatal("the pair is not following the pointer, so there is nothing to cancel")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.Line != nil {
		t.Fatalf("Escape left the pair at %v / %v", s.Line.SL, s.Line.TP)
	}
	if s.Pending != nil {
		t.Fatal("Escape sent the order the pair stood for")
	}
}

// A line dragged and let go stands where it was left, and Escape puts the pair
// back where it was taken from: the release is where the line was let go, not
// yet what the trader means, and one Escape says so without taking it again.
func TestMT5DrawnLineIsPutBackAfterItIsLetGo(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	stood, stoodTP := s.Line.SL, s.Line.TP
	m := a.mapper()
	x, y := m.w-40+a.bounds.X, m.y(stood)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	tt.MoveTo(testPoint(x, y+40))
	tt.Release(testPoint(x, y+40))
	tt.Frame()
	if s.Line.carried() {
		t.Fatal("letting go of a dragged line left it in hand")
	}
	if closeEnough(s.Line.SL, stood) {
		t.Fatal("the stop was let go where it was taken, so there is nothing to put back")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !closeEnough(s.Line.SL, stood) || !closeEnough(s.Line.TP, stoodTP) {
		t.Fatalf("Escape left the pair at %v / %v, want %v / %v",
			s.Line.SL, s.Line.TP, stood, stoodTP)
	}
	// One drop, one Escape: the pair is the trader's again, and a second
	// Escape has nothing left to undo.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.Line == nil {
		t.Fatal("a second Escape took the pair off the chart")
	}
	// A line put down by the press rather than by the release is the same
	// drop: taken, moved, stood with a press where it was left, and Escape
	// still takes that back.
	m = a.mapper()
	y = m.y(stood) + a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	tt.MoveTo(testPoint(x, y+40))
	tt.Press(testPoint(x, y+40), 0)
	tt.Frame()
	if s.Line.carried() {
		t.Fatal("the press did not put the stop down")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !closeEnough(s.Line.SL, stood) || !closeEnough(s.Line.TP, stoodTP) {
		t.Fatalf("Escape left the pair at %v / %v, want %v / %v",
			s.Line.SL, s.Line.TP, stood, stoodTP)
	}
}

// closeEnough says two drawn prices are the same price, at the market's own
// digits: the pair is rounded to the tick every time it is put back.
func closeEnough(got, want float64) bool {
	return math.Abs(got-want) <= 1e-6
}

// mt5TestStandPair draws the pair and stands it where the quote is, which is
// what every test of taking a line has to get past first: a fresh pair follows
// the pointer, and the press that stands it is not the press that takes it.
// It is left shut, as a pair just put on the chart is.
func mt5TestStandPair(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	tt.Release(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	if s.Line.Placing {
		t.Fatal("the pair is still following the pointer")
	}
	return a, tt
}

// mt5TestStoodPair is that pair with its lock opened, since a pair that is
// shut does not answer a press at all: the lock is the first thing every test
// of taking a line has to open.
func mt5TestStoodPair(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	a, tt := mt5TestStandPair(t)
	mt5TestUnlock(t, a, tt)
	return a, tt
}

// The press of a hand is not a click the tester can hand over whole: the
// button goes down, a frame is built with the pointer a button held down and
// no longer a pointer on a tag — the padlock is drawn only while it is on the
// tag — and the button comes up on a tag that no longer holds it.
func TestMT5DrawnLockTakesThePressItIsDrawnUnder(t *testing.T) {
	a, tt := mt5TestStandPair(t)
	s := a.mt5View()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	tag := lang.F("止损 %s", mt5PriceText(s.Line.SL, s.Spec.Digits))
	r, ok := tt.Find(tag)
	if !ok {
		t.Fatalf("the stop's tag, %q, is not drawn", tag)
	}
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	lock, ok := tt.Find(shut)
	if !ok {
		t.Fatalf("the shut padlock is not drawn: %v", tt.Texts())
	}
	x, y := lock.X+lock.W/2, lock.Y+lock.H/2
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.Frame()
	tt.Release(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	if !s.Line.Unlocked {
		t.Fatal("the press on the padlock did not open the pair")
	}
}

// mt5TestUnlock opens the pair's lock the way a trader does: the pointer on
// the stop's tag is what shows the padlock, and the padlock is pressed. The
// pointer is left on the tag, which is one of the two places that keeps the
// lock open, so a test may then walk to the line and press it.
func mt5TestUnlock(t *testing.T, a *application, tt *ui.Tester) {
	t.Helper()
	s := a.mt5View()
	if s.Line == nil || s.Line.Placing {
		t.Fatal("there is no pair on the chart to unlock")
	}
	tag := lang.F("止损 %s", mt5PriceText(s.Line.SL, s.Spec.Digits))
	r, ok := tt.Find(tag)
	if !ok {
		t.Fatalf("the stop's tag, %q, is not drawn", tag)
	}
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	if s.Line.Unlocked {
		// Already open, and the pointer is now on the tag, which is what
		// holds it open: there is nothing left to press.
		return
	}
	// The padlock is hidden while the pointer is away: it is the tag being
	// read that shows what can be done with the line it names.
	mark := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	lock, ok := tt.Find(mark)
	if !ok {
		t.Fatalf("the pointer on the tag did not show its lock: %q", tt.Texts())
	}
	// The padlock is a mark, not a button the pointer lands in: it is pressed
	// by where it is drawn, so the click is sent by coordinate.
	tt.ClickAt(testPoint(lock.X+lock.W/2, lock.Y+lock.H/2))
	tt.Frame()
	tt.Frame()
	if !s.Line.Unlocked {
		t.Fatal("the lock was pressed and the pair stayed shut")
	}
	if _, ok := tt.Find(lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")); !ok {
		t.Fatal("the open lock does not say it is open")
	}
}

// What the trader aims at is the tag on the line, not the pixel the line is
// drawn on: the tag is 22 tall and passes the pointer through to the line
// under it. So the band that takes a line is the tag's, and a press anywhere
// in it takes it — and the press on its own moves nothing, whatever it lands
// on: the price stands until the button has travelled.
func TestMT5DrawnLineIsTakenAnywhereOnItsTag(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	m := a.mapper()
	x := m.w - 40 + a.bounds.X
	stood, stoodTP := s.Line.SL, s.Line.TP
	for _, off := range []float32{0, -10, 10, -6, 6} {
		// One unlock, one press: putting the line down shuts the pair, so
		// each of these is the trader's whole gesture from the lock on.
		mt5TestUnlock(t, a, tt)
		y := m.y(s.Line.SL) + a.bounds.Y + off
		tt.Press(testPoint(x, y), 0)
		if s.Line.Drag != mt5LineDragSL {
			t.Fatalf("a press %+.0f from the stop's line took %d, want the stop", off, s.Line.Drag)
		}
		// A press, a hand that shifts by a pixel, and a release: the line is
		// where it stands, and it is no longer in hand afterwards.
		tt.MoveTo(testPoint(x, y+1))
		tt.Release(testPoint(x, y+1))
		tt.Frame()
		if s.Line.carried() {
			t.Fatalf("letting go %+.0f from the line left it in hand", off)
		}
		if !closeEnough(s.Line.SL, stood) || !closeEnough(s.Line.TP, stoodTP) {
			t.Fatalf("a click %+.0f from the line moved the pair to %v / %v", off, s.Line.SL, s.Line.TP)
		}
	}
	// A press clear of both lines is the chart's: the lines are two handles,
	// not a floor the whole pane stands on.
	m = a.mapper()
	y := m.y(s.Line.SL) + a.bounds.Y + 60
	tt.Press(testPoint(x, y), 0)
	if s.Line.carried() {
		t.Fatal("a press 60 below the stop took a line")
	}
	tt.Release(testPoint(x, y))
	shot(t, tt, "mt5-draw-line-tag")
}

// Pressed, dragged and let go is one gesture that moves a line: the release
// puts it down where it was left. It is not a second press, so a line can be
// moved twice without being taken again — the click is what stays in hand.
func TestMT5DrawnLineIsDraggedInOneGesture(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	m := a.mapper()
	x, down := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y+40
	tt.Press(testPoint(x, m.y(s.Line.SL)+a.bounds.Y), 0)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatalf("a press on the stop took %d, want the stop", s.Line.Drag)
	}
	tt.MoveTo(testPoint(x, down))
	want := mt5LinePrice(s.Spec, m.sc.at(down-a.bounds.Y, m.ax))
	tt.Release(testPoint(x, down))
	if s.Line.carried() {
		t.Fatal("letting go of a dragged line left it in hand")
	}
	if math.Abs(s.Line.SL-want) > 1e-9 {
		t.Fatalf("the stop landed at %v, want the price it was let go at, %v", s.Line.SL, want)
	}
	// 落线自动上锁: the pair shuts behind the line it just put down, so the
	// press that comes after the drag is the chart's and not the line's —
	// a drag costs one unlock, and a wrong press costs nothing.
	tt.Frame()
	tt.Frame()
	m = a.mapper()
	y := m.y(s.Line.SL) + a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.Line.carried() {
		t.Fatalf("a press after the drag took %d, so the lock did not shut", s.Line.Drag)
	}
	tt.Release(testPoint(x, y))
	// Opened again it is taken again: the lock is a gate, not a switch that
	// stays down once it has been used.
	mt5TestUnlock(t, a, tt)
	m = a.mapper()
	y = m.y(s.Line.SL) + a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatalf("a press after unlocking took %d, want the stop again", s.Line.Drag)
	}
	tt.Release(testPoint(x, y))
}

// Two lines a few points apart are two handles with a gap between them: the
// press takes the one it is nearest, not the first of the pair.
func TestMT5DrawnLineNearestToThePressIsTheOneTaken(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	m := a.mapper()
	// A stop and a target eight pixels apart, the target below, both inside
	// the one band a press can reach. The pixel is the unit; the price is
	// whatever the pane's own scale puts there, so the gap is measured back
	// from the mapper rather than assumed.
	s.Line.SL = mt5LinePrice(s.Spec, (a.shown.hi+a.shown.lo)/2)
	a.publishUI()
	s.Line.TP = mt5LinePrice(s.Spec, m.sc.at(m.y(s.Line.SL)+8, m.ax))
	a.publishUI()
	tt.Frame()
	tt.Frame()
	m = a.mapper()
	slY, tpY := m.y(s.Line.SL), m.y(s.Line.TP)
	gap := tpY - slY // pixels run down the pane, so the target below is the larger
	if gap <= 4 || gap >= 11 {
		t.Fatalf("the lines are %v apart, want about eight pixels", gap)
	}
	// A press a quarter of the way from the target back up to the stop is
	// nearer the target, and still inside the stop's own reach: the press
	// has two candidates and one of them is the line it is on.
	x := m.w - 40 + a.bounds.X
	y := tpY + (slY-tpY)/4 + a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.Line.Drag != mt5LineDragTP {
		t.Fatalf("a press nearer the target took %d, want the target", s.Line.Drag)
	}
	tt.Release(testPoint(x, y))
}

// A line near the floor of the pane has its tag pushed up to stay on the
// chart, so the tag no longer sits centred on the line. The handle is the tag
// as it was drawn: a press in it takes the line, even where the line itself is
// further away than half a tag.
func TestMT5DrawnLineAtThePaneEdgeIsTakenByItsTag(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	m := a.mapper()
	s.Line.SL = mt5LinePrice(s.Spec, m.sc.at(a.plotH-4, m.ax))
	a.publishUI()
	tt.Frame()
	tt.Frame()
	m = a.mapper()
	lineY := m.y(s.Line.SL)
	if lineY < a.plotH-8 {
		t.Fatalf("the stop is drawn at %v, want it at the floor of the pane", lineY)
	}
	// The tag is held inside the pane, so it spans the last mt5LineTagH
	// pixels, and the line is nearer its bottom edge than its middle.
	x := m.w - 40 + a.bounds.X
	y := lineY - (mt5LineTagH/2 + 4)
	if d := float64(lineY - y); d <= mt5LineTagH/2 {
		t.Fatalf("the press is %v from the line, and would be taken anyway", d)
	}
	tt.Press(testPoint(x, y+a.bounds.Y), 0)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatalf("a press in the tag took %d, want the stop", s.Line.Drag)
	}
	tt.Release(testPoint(x, y+a.bounds.Y))
}

// A pair that is shut does not take the pointer at all. This is the accident
// the lock is for: the two lines run across the whole chart, so a press a
// tag's height from one of them — the press that starts a pan, or the one that
// reads a candle — used to be the press that moved it.
func TestMT5DrawnShutPairDoesNotTakeThePress(t *testing.T) {
	a, tt := mt5TestStandPair(t)
	s := a.mt5View()
	if s.Line.Unlocked {
		t.Fatal("a pair just put on the chart is open to the pointer")
	}
	m := a.mapper()
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	stood := s.Line.SL
	// Off the double click the press that stood the pair would make: two
	// clicks in the same place are one gesture to the chart, and a double
	// click fits the prices instead of panning them.
	tt.Advance(time.Second)
	tt.Press(testPoint(x, y), 0)
	if s.Line.carried() {
		t.Fatalf("a press on the shut line took %d", s.Line.Drag)
	}
	// The press went to the chart, which starts the pan: that is the press
	// the lock has to leave where it was.
	if a.drag != dragChart {
		t.Fatalf("the press left the chart with drag %d, want a pan (pressX %v, plotW %v, x %v)", a.drag, a.pressX, a.plotW, x)
	}
	tt.MoveTo(testPoint(x+60, y))
	tt.Frame()
	tt.Release(testPoint(x+60, y))
	tt.Frame()
	if !closeEnough(s.Line.SL, stood) {
		t.Fatalf("the line moved to %v under a pan", s.Line.SL)
	}
	shot(t, tt, "mt5-draw-line-locked")
}

// The lock is hidden until the tag is read: what is printed on the chart is
// the price and what it is worth, and a button beside them would be pressed by
// the same hand that reads them.
func TestMT5DrawnLockIsShownByReadingTheTag(t *testing.T) {
	a, tt := mt5TestStandPair(t)
	s := a.mt5View()
	m := a.mapper()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	// The pointer is left where the pair was stood, which is on the tag: the
	// lock is there for it, so the test looks from away first.
	tt.MoveTo(testPoint(m.w-300+a.bounds.X, a.plotH/2))
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(shut); ok {
		t.Fatalf("the lock is shown with the pointer away from the tag: %v", tt.Texts())
	}
	tagText := lang.F("止损 %s", mt5PriceText(s.Line.SL, s.Spec.Digits))
	r, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the stop's tag, %q, is not drawn", tagText)
	}
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(shut); !ok {
		t.Fatalf("the pointer on the tag did not show its lock: %v", tt.Texts())
	}
	shot(t, tt, "mt5-draw-line-lock-shown")
	// Away again: the lock goes with the pointer, and the pair does not take
	// the press that follows.
	tt.MoveTo(testPoint(m.w-300+a.bounds.X, a.plotH/2))
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(shut); ok {
		t.Fatal("the lock stayed after the pointer left the tag")
	}
}

// Pressed, the lock opens and stays open — it has to be readable while the
// pointer walks from the tag down to the line it just opened. Pressed again,
// it shuts: a line left open is a line the next stray press moves.
func TestMT5DrawnLockOpensAndShutsOnItsOwnMark(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	open := lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	if !s.Line.Unlocked {
		t.Fatal("the pair did not open when its lock was pressed")
	}
	lock, ok := tt.Find(open)
	if !ok {
		t.Fatalf("the open lock does not read as open: %v", tt.Texts())
	}
	shot(t, tt, "mt5-draw-line-lock-open")
	tt.ClickAt(testPoint(lock.X+lock.W/2, lock.Y+lock.H/2))
	tt.Frame()
	tt.Frame()
	if s.Line.Unlocked {
		t.Fatal("the open lock did not shut when it was pressed")
	}
	if _, ok := tt.Find(shut); !ok {
		t.Fatalf("the shut lock does not read as shut: %v", tt.Texts())
	}
}

// A lock outlives the pointer leaving the tag: unlocking is the first half of a
// drag, and the walk from the tag down to the line is the second. A lock shut
// on the way folds the tag back and takes the line with it, so the trader opens
// it again — several times for one drag. What shuts a lock is the clock.
func TestMT5DrawnLockOutlivesThePointerLeavingTheTag(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	m := a.mapper()
	if !s.Line.Unlocked {
		t.Fatal("the pair is shut before the test has walked away from it")
	}
	// Off the tag, and near neither line: nothing here is a drag being walked
	// into, and the lock still stands.
	far := func() (float32, float32) {
		return m.w - 300 + a.bounds.X, m.y(s.Line.SL) + 80 + a.bounds.Y
	}
	x, y := far()
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.MoveTo(testPoint(x, y+1))
	tt.Frame()
	if !s.Line.Unlocked {
		t.Fatal("the lock shut with the pointer off the tag and off both lines")
	}
	// The tag still reads as open, which is what tells a trader who walked
	// back to it that the line can be taken.
	if _, ok := tt.Find(lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")); !ok {
		t.Fatalf("the tag folded back with its lock still open: %v", tt.Texts())
	}
	// And the press the lock was opened for is still the line's, wherever on
	// it the hand comes down.
	tt.Advance(time.Second)
	ly := m.y(s.Line.SL) + a.bounds.Y
	tt.Press(testPoint(m.w*0.35+a.bounds.X, ly), 0)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatalf("a line opened away from the tag took no press: drag %d", s.Line.Drag)
	}
	tt.Release(testPoint(m.w*0.35+a.bounds.X, ly))
}

// Left alone, the lock shuts itself: a pair opened and then walked away from
// must not stand open till the trader comes back to it, which is the whole
// hour in which the next stray press would move it. The clock is wound back
// rather than waited on.
func TestMT5DrawnLockShutsWhenItIsLeftAlone(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	m := a.mapper()
	s.Line.UnlockAt = time.Now().Add(-mt5LineUnlockFor - time.Second)
	a.publishUI()
	// One move out and a frame: the hover the move still read is gone, and
	// the frame is what finds the clock run out.
	tt.MoveTo(testPoint(m.w-300+a.bounds.X, a.plotH/2))
	tt.Frame()
	tt.Frame()
	if s.Line.Unlocked {
		t.Fatal("a lock left alone past its time did not shut")
	}
	y := m.y(s.Line.SL) + a.bounds.Y
	tt.Press(testPoint(m.w-40+a.bounds.X, y), 0)
	if s.Line.carried() {
		t.Fatalf("a lock run out of time still took the press, as line %d", s.Line.Drag)
	}
	tt.Release(testPoint(m.w-40+a.bounds.X, y))
}

// A line the pointer is still on keeps the lock open, and so does the line it
// opens: the clock counts from the last frame that found the pointer with the
// pair, so a gesture that takes ten seconds to aim is not one cut in half.
func TestMT5DrawnLockIsHeldByThePointerOnIt(t *testing.T) {
	a, tt := mt5TestStoodPair(t)
	s := a.mt5View()
	m := a.mapper()
	// The pointer is on the tag, so the frame holds it open however old the
	// clock is: reading the tag is what the lock is for.
	s.Line.UnlockAt = time.Now().Add(-mt5LineUnlockFor - time.Second)
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if !s.Line.Unlocked {
		t.Fatal("the lock shut under a pointer that was still reading its tag")
	}
	// The pointer walks down to the stop, which is the other thing that
	// holds it open, and the press there takes the line.
	y := m.y(s.Line.SL) + a.bounds.Y
	tt.MoveTo(testPoint(m.w-40+a.bounds.X, y))
	tt.Frame()
	tt.Press(testPoint(m.w-40+a.bounds.X, y), 0)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatalf("the line under the pointer was not taken, drag %d", s.Line.Drag)
	}
	tt.Release(testPoint(m.w-40+a.bounds.X, y))
	// Put down, it is shut: the drop is the end of the gesture, not the
	// start of an open season on the pair.
	if s.Line.Unlocked {
		t.Fatal("the pair stayed open after a line was let go")
	}
}

// The row the order is sent from is hung off the stop, not off the price the
// order fills at: the fill price is a live quote, and a row that moves with it
// is a button the hand chases across the chart instead of pressing. The stop
// moves only when the trader drags it, and the side of the order is read from
// it, so the row stands one row from the stop's tag, on the side of the fill
// price — the band between the two, where the chart prints nothing else.
func TestMT5TheSendRowHangsOffTheStop(t *testing.T) {
	a, tt := mt5TestStandPair(t)
	s := a.mt5View()
	span := a.shown.hi - a.shown.lo
	// A stop a third of the chart under the price: a long, and a band with room
	// for the row between the stop and the fill.
	s.Line.SL, s.Line.TP = s.Spec.Bid-span*0.3, s.Spec.Bid+span*0.3
	a.publishUI()
	tt.Frame()
	tt.Frame()
	row, laid := s.mt5LineOf(mt5LinePend, "mt5-line-order")
	if !laid || row.TagY < 0 {
		t.Fatalf("the row the order is sent from was not laid out: %+v", s.Lines)
	}
	stop, laid := s.mt5LineOf(mt5LinePend, "mt5-line-sl")
	if !laid || stop.TagY < 0 {
		t.Fatalf("the stop's tag was not laid out: %+v", s.Lines)
	}
	if row.TagY >= stop.TagY {
		t.Fatalf("the row of a long stands at or under its stop: row %v, stop %v", row.TagY, stop.TagY)
	}
	if gap := stop.TagY - row.TagY; math.Abs(float64(gap-mt5TagStep)) > 1 {
		t.Fatalf("the row is %v from the stop's tag, want one row (%v)", gap, mt5TagStep)
	}
	shot(t, tt, "mt5-draw-row-off-the-stop")
	// A tick moves the price the order fills at and leaves the row where it
	// is: that is the whole of hanging it off the stop.
	entry := s.Line.EY
	s.Spec.Bid += span * 0.02
	a.publishUI()
	a.mt5LineMoved() // the quote is a tick: the picture is painted again
	tt.Frame()
	tt.Frame()
	if s.Line.EY == entry {
		t.Fatal("the fill price's own line did not move with the quote, so nothing was ticked")
	}
	if again, _ := s.mt5LineOf(mt5LinePend, "mt5-line-order"); again.TagY != row.TagY {
		t.Fatalf("the row moved with the quote: %v -> %v", row.TagY, again.TagY)
	}
	// A band too thin for the row takes the far side of the stop, which is
	// empty chart, rather than printing over the price it fills at.
	s.Line.SL = s.Spec.Bid - span*0.005
	a.publishUI()
	tt.Frame()
	tt.Frame()
	row, _ = s.mt5LineOf(mt5LinePend, "mt5-line-order")
	stop, _ = s.mt5LineOf(mt5LinePend, "mt5-line-sl")
	if row.TagY <= stop.TagY {
		t.Fatalf("the row stayed in a band too thin for it: row %v, stop %v", row.TagY, stop.TagY)
	}
	shot(t, tt, "mt5-draw-row-turned-out")
}

// A tag the column stepped aside from its line is still a handle. The number is
// what a hand aims at: the line under it is a hairline, and one among the lines
// this module lays over the same price — a position's, another drawn pair's —
// is one a trader cannot be expected to find. The tag opens the pair and takes
// the line it names, wherever the column has put it.
func TestMT5APressOnASteppedAsidePairTagTakesItsLine(t *testing.T) {
	a, tt := mt5TestStandPair(t)
	s := a.mt5View()
	m := a.mapper()
	// Off the pair, since a build under a hand on a tag is held back: the row
	// has to be built again with the price the test gives it.
	tt.MoveTo(testPoint(m.w*0.4, a.plotH*0.25))
	tt.Frame()
	// A target eight pixels under the stop: the two tags cannot both stand on
	// their own lines, and the later one steps aside.
	s.Line.TP = mt5LinePrice(s.Spec, m.sc.at(m.y(s.Line.SL)+8, m.ax))
	a.publishUI()
	tt.Frame()
	tt.Frame()
	mt5TestUnlock(t, a, tt)
	tagText := lang.F("止盈 %s", mt5PriceText(s.Line.TP, s.Spec.Digits))
	tag, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the target's tag, %q, is not drawn: %v", tagText, tt.Texts())
	}
	// The tag is the fixture only if it really was stepped aside: a press on it
	// has to be further from the price than the line's own reach.
	if d := tag.Y + tag.H/2 - (m.y(s.Line.TP) + a.bounds.Y); math.Abs(float64(d)) <= mt5LineTagH/2 {
		t.Fatalf("the two tags both stand on their own lines (%v pixels apart): nothing was stepped aside", d)
	}
	// Off the padlock, which leads the row, and onto the number it prints.
	x, y := tag.X+tag.W*0.7, tag.Y+tag.H/2
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	if s.Line.Drag != mt5LineDragTP {
		t.Fatalf("a press on the tag of a stepped-aside target took drag %d", s.Line.Drag)
	}
	tt.Release(testPoint(x, y))
}

// The pair being drawn keeps its place in the column: a stop drawn on a
// position's price stands on its own line, and the pill that was already there
// is the one that steps aside. A tag a foot from the line it names is one the
// trader has to trace back, and the pair is the thing being put where the hand
// means it — while the pill only says where a position was opened, which the
// position's row in the panel says as well. The row that sends the order goes
// with the stop, one row apart, wherever the stop ends up.
func TestMT5TheDrawnStopKeepsItsPlaceInTheColumn(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	m := a.mapper()
	span := a.shown.hi - a.shown.lo
	s.Spec.Bid, s.Spec.Ask = p.PriceOpen+span*0.2, p.PriceOpen+span*0.2+0.30
	a.publishUI()
	a.toggleMT5LineOrder()
	tt.Frame()
	// A stop on the position's own price, where the pill's tag stands: only one
	// of the two can keep that row.
	s.Line.SL = p.PriceOpen
	s.Line.TP = p.PriceOpen + span*0.4
	s.Line.Placing = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	stop, laid := s.mt5LineOf(mt5LinePend, "mt5-line-sl")
	if !laid || stop.TagY < 0 {
		t.Fatalf("the stop's tag was not laid out: %+v", s.Lines)
	}
	if d := stop.TagY - (m.y(s.Line.SL) - 11); math.Abs(float64(d)) > 1 {
		t.Fatalf("the stop's tag stands %v from its own line", d)
	}
	row, laid := s.mt5LineOf(mt5LinePend, "mt5-line-order")
	if !laid || row.TagY < 0 {
		t.Fatalf("the row the order is sent from was not laid out: %+v", s.Lines)
	}
	if gap := stop.TagY - row.TagY; math.Abs(float64(gap-mt5TagStep)) > 0.5 {
		t.Fatalf("the row stands %v from the tag of its stop, want one row (%v)", gap, mt5TagStep)
	}
	pill, laid := s.mt5LineOf(mt5LineEntry, fmt.Sprintf("mt5-pill-%d", p.Ticket))
	if !laid || pill.TagY < 0 {
		t.Fatalf("the pill's tag was not laid out: %+v", s.Lines)
	}
	if math.Abs(float64(pill.TagY-(m.y(p.PriceOpen)-11))) <= 1 {
		t.Fatal("the pill's tag kept the row, so nothing stepped aside for the stop")
	}
	shot(t, tt, "mt5-draw-stop-keeps-its-line")
}

// A short's stop is carried a spread above the line, since the ask is what
// reaches it, so the price the terminal will hold is not the price drawn. The
// tag says both: the line the trader put down, and the price the terminal is
// given — the question is asked at the line, and the answer should be there.
func TestMT5ShortStopTagNamesThePriceTheTerminalHolds(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	// The quote has to be where the chart is showing, or the lines stand off
	// the pane and the tag has no line to sit on.
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	s.Line = &mt5LineOrder{SL: mid + 5, TP: mid - 5, Symbol: "XAUUSD"}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	held := mt5LinePrice(s.Spec, mid+5+mt5LineSpread(s.Spec))
	want := lang.F("终端 %s", mt5PriceText(held, s.Spec.Digits))
	if !tt.HasText(want) {
		t.Fatalf("the stop's tag does not say the price the terminal holds (%q): %v", want, tt.Texts())
	}
	shot(t, tt, "mt5-short-stop-tag")
	// A long's stop is the line itself: nothing was carried, and the tag says
	// nothing beyond it.
	s.Line = &mt5LineOrder{SL: mid - 5, TP: mid + 5, Symbol: "XAUUSD"}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if tt.HasText(want) {
		t.Fatalf("a long's tag names a price the terminal does not hold: %v", tt.Texts())
	}
}

// The target is moved the way the stop is: a press within reach takes it, the
// pointer travels with the button down, and the release puts it down. A target
// switched off is not there to be taken.
func TestMT5DrawnTargetLineIsMovedByADrag(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	// Stand the pair by pressing at the stop, as a trader would.
	tt.Press(testPoint(x, y), 0)
	tt.Release(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	// Then unlock it, as the tag says how to, and take the target where it
	// now stands.
	mt5TestUnlock(t, a, tt)
	m = a.mapper()
	y = m.y(s.Line.TP) + a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.Line.Drag != mt5LineDragTP {
		t.Fatalf("a press on the target line took %d, want the target", s.Line.Drag)
	}
	tt.MoveTo(testPoint(x, y+40))
	want := mt5LinePrice(s.Spec, m.sc.at(y+40-a.bounds.Y, m.ax))
	if math.Abs(s.Line.TP-want) > 1e-9 {
		t.Fatalf("the target is at %v, want the price under the pointer, %v", s.Line.TP, want)
	}
	tt.Release(testPoint(x, y+40))
	tt.Frame()
	if s.Line.carried() {
		t.Fatal("letting go of a dragged target left it in hand")
	}
	tt.Frame()
	// Switched off, there is no target line to take hold of.
	a.mt5LineSetTP(false)
	tt.Frame()
	tt.Frame()
	m = a.mapper()
	y = m.y(s.Line.TP) + a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.Line.carried() {
		t.Fatal("a target that is switched off was taken")
	}
	tt.Release(testPoint(x, y))
}

// The target's switch takes the target off the order, and puts it back on the
// side the stop asks for at the pair's own ratio: a target the trader does
// not want must not be sent because a line happened to be there.
func TestMT5DrawnTargetSwitch(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	s.Line = &mt5LineOrder{SL: 1995.00, TP: 2005.00, Symbol: "XAUUSD", Ratio: 2}
	a.publishUI()
	a.mt5LineSetTP(false)
	req, err := a.mt5LineOrderRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.TP != 0 {
		t.Fatalf("the order carries a target at %v with the switch off", req.TP)
	}
	if req.SL != 1995.00 {
		t.Fatalf("the stop was moved to %v with the switch off", req.SL)
	}
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-draw-no-tp")
	a.mt5LineSetTP(true)
	req, err = a.mt5LineOrderRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.TP <= s.Spec.Bid {
		t.Fatalf("the target came back at %v, on the losing side of a long", req.TP)
	}
	entry := mt5LineEntryPrice(s.Spec, mt5trade.Buy)
	ratio := math.Abs(req.TP-entry) / math.Abs(entry-req.SL)
	if math.Abs(ratio-2) > 1e-6 {
		t.Fatalf("the target came back at 1:%v, want the pair's own 1:2", ratio)
	}
}

// The target's switch is the trader's, and it stays where they left it: a
// pair drawn after a target was switched off comes with no target, so the
// switch does not have to be turned off again for every trade.
func TestMT5DrawnTargetSwitchIsKept(t *testing.T) {
	a, tt := mt5TestLine(t)
	a.file = filepath.Join(t.TempDir(), "settings.json")
	s := a.mt5View()
	// The pair as 画线下单 puts it on the chart.
	draw := func() {
		s.Line = nil
		a.publishUI()
		a.toggleMT5LineOrder()
		if s.Line == nil {
			t.Fatalf("no pair was drawn: %s", s.Message)
		}
		s.Line.Placing = false
		a.publishUI()
	}
	draw()
	if s.Line.NoTP {
		t.Fatal("the target started switched off")
	}
	a.mt5LineSetTP(false)
	if !s.Line.NoTP || !a.set.MT5NoTP {
		t.Fatalf("the switch was not kept: line %v, setting %v", s.Line.NoTP, a.set.MT5NoTP)
	}
	// The pair is dropped and drawn again: the target is still off, and the
	// order carries a stop only.
	draw()
	if !s.Line.NoTP {
		t.Fatal("drawing again put the target back")
	}
	if req, err := a.mt5LineOrderRequest(); err != nil || req.TP != 0 {
		t.Fatalf("the order carries a target at %v (%v)", req.TP, err)
	}
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-line-tp-off-kept")
	// Switched back on, the target comes back, and the next pair keeps it.
	a.mt5LineSetTP(true)
	if a.set.MT5NoTP {
		t.Fatal("the switch was turned on and the setting still says off")
	}
	draw()
	if s.Line.NoTP {
		t.Fatal("a pair drawn after the target was turned on came without one")
	}
	tt.Frame()
	tt.Frame()
}

// Sending the drawn order goes through the confirmation like any other: a
// drawn line is a trade that spends money.
func TestMT5DrawnOrderAsksFirst(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	s.Line = &mt5LineOrder{SL: 1995.00, TP: 2005.00, Symbol: "XAUUSD"}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	a.reviewMT5LineOrder()
	tt.Frame()
	tt.Frame()
	if s.Pending == nil {
		t.Fatal("the drawn order was not put up for confirmation")
	}
	if s.Pending.Request.Side != mt5trade.Buy || s.Pending.Request.Kind != mt5trade.Market {
		t.Fatalf("the confirmation holds %q %q", s.Pending.Request.Side, s.Pending.Request.Kind)
	}
	if !tt.HasText(lang.T("确认 MT5 下单")) {
		t.Fatalf("the confirmation did not open: %v", tt.Texts())
	}
	shot(t, tt, "mt5-draw-confirm")
}
