package main

import (
	"math"
	"path/filepath"
	"testing"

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
	s.Line = &mt5LineOrder{SL: 2005.00, TP: 1990.00, Symbol: "XAUUSD"}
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
	if _, err := a.mt5LineOrderRequest(); err == nil {
		t.Fatal("an order was built with the stop at the price")
	}
	// Off an MT5 chart the lines mean nothing.
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	s.Line = &mt5LineOrder{SL: 1995.00, TP: 2005.00, Symbol: "XAUUSD"}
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
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	if !s.Line.Placing {
		t.Fatal("the pair was put up already placed")
	}
	m := a.mapper()
	// The tester moves in the window; the chart's own input is in its box.
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	tt.Move(x, y-60)
	tt.Frame()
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
	entry := mt5LineEntry(s.Spec, side)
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
	tt.Press(x, y-60)
	if s.Line.Placing {
		t.Fatal("a press on the chart did not stand the pair")
	}
	if s.Line.Drag != mt5LineDragNone {
		t.Fatal("the press that placed the pair also took a line")
	}
	tt.Release(x, y-60)
	tt.Frame()
	tt.Frame()
	if s.Line == nil {
		t.Fatal("the pair went when it was placed")
	}
}

// Once placed, a line is taken by a press within reach of it and then follows
// the pointer with no button held, until the next press puts it down: a trader
// lets go of the mouse and reads the numbers while the line moves.
func TestMT5DrawnLinesAreCarriedByAPress(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	// The quote has to be where the chart is showing, or the lines would be
	// drawn off the pane and the pointer would have nothing to take hold of.
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	// The tester presses in the window; the chart's own input is in its box.
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	// Stand the pair first: a press while it follows the pointer places it.
	tt.Press(x, y)
	tt.Release(x, y)
	tt.Frame()
	tt.Frame()
	if s.Line.Placing {
		t.Fatal("the pair is still following the pointer")
	}
	// The pair followed the pointer to where it was stood, so the stop is
	// now under it.
	m = a.mapper()
	y = m.y(s.Line.SL) + a.bounds.Y
	// A press within reach of the stop takes it.
	tt.Press(x, y)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatal("a press on the stop line did not take it")
	}
	tt.Release(x, y)
	if s.Line.Drag != mt5LineDragSL {
		t.Fatal("letting go of the button put the line down")
	}
	// It follows the pointer with nothing held.
	tt.Move(x, y-60)
	want := mt5LinePrice(s.Spec, m.sc.at(y-60-a.bounds.Y, m.ax))
	if math.Abs(s.Line.SL-want) > 1e-9 {
		t.Fatalf("the stop is at %v, want the price under the pointer, %v", s.Line.SL, want)
	}
	// The target stands on the side the trade needs, whatever the stop is
	// carried to.
	side, ok := mt5LineSideOf(s.Spec, s.Line.SL)
	if !ok {
		t.Fatalf("the stop at %v is neither side of %v", s.Line.SL, s.Spec.Bid)
	}
	if (s.Line.TP-s.Spec.Bid)*direction(side) <= 0 {
		t.Fatalf("the target at %v is on the losing side of a %q", s.Line.TP, side)
	}
	// A line still carried is not the price the trader means: nothing is
	// sent from it, and the row says what the next press does.
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("再点一下图表，把这条线放下")) {
		t.Fatalf("the row does not say how to put the line down: %v", tt.Texts())
	}
	// The next press puts it down, and the line stays where it was put.
	tt.Press(x, y-60)
	if s.Line.Drag != mt5LineDragNone {
		t.Fatal("a press did not put the line down")
	}
	tt.Release(x, y-60)
	tt.Frame()
	tt.Frame()
	if math.Abs(s.Line.SL-want) > 1e-9 {
		t.Fatalf("the stop moved to %v when it was put down, want %v", s.Line.SL, want)
	}
}

// The target line is carried the same way, and a target switched off is not
// there to be taken.
func TestMT5DrawnTargetLineIsCarried(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.toggleMT5LineOrder()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	x, y := m.w-40+a.bounds.X, m.y(s.Line.SL)+a.bounds.Y
	// Stand the pair by pressing at the stop, as a trader would.
	tt.Press(x, y)
	tt.Release(x, y)
	tt.Frame()
	tt.Frame()
	// Then take the target where it now stands.
	m = a.mapper()
	y = m.y(s.Line.TP) + a.bounds.Y
	tt.Press(x, y)
	if s.Line.Drag != mt5LineDragTP {
		t.Fatalf("a press on the target line took %d", s.Line.Drag)
	}
	tt.Release(x, y)
	tt.Move(x, y+40)
	want := mt5LinePrice(s.Spec, m.sc.at(y+40-a.bounds.Y, m.ax))
	if math.Abs(s.Line.TP-want) > 1e-9 {
		t.Fatalf("the target is at %v, want the price under the pointer, %v", s.Line.TP, want)
	}
	tt.Press(x, y+40)
	tt.Release(x, y+40)
	tt.Frame()
	tt.Frame()
	// Switched off, there is no target line to take hold of.
	a.mt5LineSetTP(false)
	tt.Frame()
	tt.Frame()
	m = a.mapper()
	y = m.y(s.Line.TP) + a.bounds.Y
	tt.Press(x, y)
	if s.Line.Drag != mt5LineDragNone {
		t.Fatal("a target that is switched off was taken")
	}
	tt.Release(x, y)
}

// The target's switch takes the target off the order, and puts it back on the
// side the stop asks for at the pair's own ratio: a target the trader does
// not want must not be sent because a line happened to be there.
func TestMT5DrawnTargetSwitch(t *testing.T) {
	a, tt := mt5TestLine(t)
	s := a.mt5View()
	s.Line = &mt5LineOrder{SL: 1995.00, TP: 2005.00, Symbol: "XAUUSD", Ratio: 2}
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
	entry := mt5LineEntry(s.Spec, mt5trade.Buy)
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
		a.toggleMT5LineOrder()
		if s.Line == nil {
			t.Fatalf("no pair was drawn: %s", s.Message)
		}
		s.Line.Placing = false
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
