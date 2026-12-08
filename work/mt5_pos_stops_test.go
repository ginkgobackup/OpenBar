package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// A position's own stops, drawn on the chart and carried by the pointer: a
// press takes one, it follows with no button held, and the next press puts it
// down and sends it.

// mt5TestStopLines gives the panel one long position of the chart's market
// whose stops sit either side of the quote the chart is showing, so that both
// lines are in the pane and the pointer has something to take hold of.
func mt5TestStopLines(t *testing.T) (*application, *ui.Tester, mt5trade.Position) {
	t.Helper()
	a, tt := mt5TestOpen(t)
	tt.Frame()
	tt.Frame()
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	p := mt5trade.Position{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
		PriceOpen: mid - 1, PriceNow: mid, SL: mid - 2, TP: mid + 4, Profit: 12.5,
	}
	s.Positions = []mt5trade.Position{p}
	tt.Frame()
	tt.Frame()
	return a, tt, p
}

// Every stop a position carries is a line, and a stop it does not carry is
// not: a line for something that is not there is a line to distrust.
func TestMT5StopLinesAreTheStopsThePositionsCarry(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Positions = []mt5trade.Position{p, {
		Ticket: 776215999, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.10,
		PriceOpen: p.PriceOpen, PriceNow: p.PriceNow, TP: p.TP + 1,
	}}
	got := a.mt5PosStops()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-stop-lines")
	// Each tag says which stop it is and whose: a stop and a target are both
	// lines, and a trader reads which is which before moving one.
	for _, want := range []string{
		lang.F("止损 #%d %s", p.Ticket, mt5PriceText(p.SL, s.Spec.Digits)),
		lang.F("止盈 #%d %s", p.Ticket, mt5PriceText(p.TP, s.Spec.Digits)),
		lang.F("止盈 #%d %s", 776215999, mt5PriceText(p.TP+1, s.Spec.Digits)),
	} {
		if !tt.HasText(want) {
			t.Fatalf("no tag says %q: %v", want, tt.Texts())
		}
	}
	if len(got) != 3 {
		t.Fatalf("%d stop lines, want the three stops the two positions carry: %+v", len(got), got)
	}
	for _, lv := range got {
		if lv.Price <= 0 {
			t.Fatalf("a stop line without a price: %+v", lv)
		}
	}
}

// A press within reach of a stop takes it; it then follows the pointer with
// nothing held, and the next press puts it down. Putting it back where it was
// sends nothing: a round trip that changes nothing can still fail.
func TestMT5StopLineIsCarriedAndPutDown(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	tt.Press(x, y)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL || s.StopCarry.Ticket != p.Ticket {
		t.Fatalf("a press on the stop line took %+v", s.StopCarry)
	}
	tt.Release(x, y)
	if s.StopCarry == nil {
		t.Fatal("letting go of the button put the stop down")
	}
	tt.Move(x, y+40)
	want := mt5LinePrice(s.Spec, m.sc.at(y+40-a.bounds.Y, m.ax))
	if math.Abs(s.StopCarry.Price-want) > 1e-9 {
		t.Fatalf("the stop is at %v, want the price under the pointer, %v", s.StopCarry.Price, want)
	}
	// A line in hand says what the next press does.
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("再点一下放下并提交")) {
		t.Fatalf("the tag does not say how to put the stop down: %v", tt.Texts())
	}
	// Put back where it was: nothing is sent.
	s.Spec.StopsLevel = 0
	s.StopCarry.Price = s.StopCarry.From
	a.mt5StopCommit()
	if s.Writing {
		t.Fatal("a stop put back where it was was sent")
	}
}

// A stop must sit on the side its position needs: a long's stop dragged over
// the price is refused here, before the round trip, and the position keeps the
// stops it has.
func TestMT5StopLineRefusesTheWrongSide(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	if why := a.mt5StopRefusal(p, mt5StopSL, s.Spec.Bid+1); why == "" {
		t.Fatal("a long's stop over the price was allowed")
	}
	if why := a.mt5StopRefusal(p, mt5StopSL, s.Spec.Bid-1); why != "" {
		t.Fatalf("a long's stop under the price was refused: %s", why)
	}
	// A short is the other way round, and is measured from the ask. It
	// carries no target: a target over the ask would be refused on its own.
	short := p
	short.Side, short.TP = mt5trade.Sell, 0
	if why := a.mt5StopRefusal(short, mt5StopSL, s.Spec.Ask-1); why == "" {
		t.Fatal("a short's stop under the price was allowed")
	}
	if why := a.mt5StopRefusal(short, mt5StopSL, s.Spec.Ask+1); why != "" {
		t.Fatalf("a short's stop over the price was refused: %s", why)
	}
}

// A stop closer than the market's own stops level is refused before the round
// trip, for the side the server would act on.
func TestMT5StopLineRefusesWhatIsTooClose(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 100 // a whole dollar on gold
	if why := a.mt5StopRefusal(p, mt5StopSL, s.Spec.Bid-0.5); why == "" {
		t.Fatal("a stop inside the stops level was allowed")
	}
	if why := a.mt5StopRefusal(p, mt5StopSL, s.Spec.Bid-2); why != "" {
		t.Fatalf("a stop clear of the stops level was refused: %s", why)
	}
}

// A refused stop is not sent: the price the pointer left it at is not the
// price the server is told.
func TestMT5StopLineRefusedIsNotSent(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	s.StopCarry = &mt5StopCarry{
		Ticket: p.Ticket, Which: mt5StopSL, Price: s.Spec.Bid + 1, From: p.SL, Symbol: p.Symbol,
	}
	a.mt5StopCommit()
	if s.Writing {
		t.Fatal("a stop on the wrong side was sent")
	}
	if s.StopCarry != nil {
		t.Fatal("the line is still in hand after it was put down")
	}
	if s.Message == "" {
		t.Fatal("the refusal says nothing")
	}
}

// A stop carried for a position that is gone is dropped: a line for nothing
// must not stay on the chart waiting for a press.
func TestMT5StopLineGoesWithItsPosition(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.StopCarry = &mt5StopCarry{Ticket: p.Ticket, Which: mt5StopSL, Price: p.SL, From: p.SL, Symbol: p.Symbol}
	s.Positions = nil
	if !a.mt5StopStale() || s.StopCarry != nil {
		t.Fatal("the carried stop outlived its position")
	}
	// And a chart switched to another market drops it too.
	s.Positions = []mt5trade.Position{p}
	s.StopCarry = &mt5StopCarry{Ticket: p.Ticket, Which: mt5StopSL, Price: p.SL, From: p.SL, Symbol: p.Symbol}
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	if !a.mt5StopStale() || s.StopCarry != nil {
		t.Fatal("the carried stop stayed on another market's chart")
	}
}

// The lines drawn for the next order keep the pointer while they are being
// placed or carried: two lines in one hand is no line in hand.
func TestMT5StopLineLeavesThePointerToTheDrawnOrder(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	s.Line = &mt5LineOrder{SL: p.SL, TP: p.TP, Symbol: "XAUUSD", Placing: true}
	tt.Press(x, y)
	if s.StopCarry != nil {
		t.Fatal("a stop was taken while the drawn pair was being placed")
	}
	if s.Line.Placing {
		t.Fatal("the press did not reach the pair being placed")
	}
}

// A position's tag draws its own lines: a press on its 止损 or 止盈 puts that
// line in the pointer's hand, and it does so for a stop the position does not
// carry yet — the line is drawn from a price the chart shows and the server
// would accept, on the side that stop belongs.
func TestMT5StopButtonDrawsALine(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	bare := p
	bare.SL, bare.TP = 0, 0
	s.Positions = []mt5trade.Position{bare}
	tt.Frame()
	tt.Frame()
	if got := a.mt5PosStops(); len(got) != 0 {
		t.Fatalf("a position with no stops has %d lines: %+v", len(got), got)
	}
	a.mt5StopStart(bare, mt5StopSL)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL || s.StopCarry.Ticket != bare.Ticket {
		t.Fatalf("the stop button put %+v in hand", s.StopCarry)
	}
	if s.StopCarry.From != 0 {
		t.Fatalf("the line was taken from %v, which the server does not hold", s.StopCarry.From)
	}
	if s.StopCarry.Price <= 0 || s.StopCarry.Price >= s.Spec.Bid {
		t.Fatalf("a long's stop was drawn at %v, want it under the price %v", s.StopCarry.Price, s.Spec.Bid)
	}
	// Drawn, though the position carries none: it is being drawn for it.
	got := a.mt5PosStops()
	if len(got) != 1 || got[0].Which != mt5StopSL {
		t.Fatalf("the line in hand is not drawn: %+v", got)
	}
	// And the pointer carries it.
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(s.StopCarry.Price)+a.bounds.Y
	tt.Move(x, y+30)
	want := mt5LinePrice(s.Spec, m.sc.at(y+30-a.bounds.Y, m.ax))
	if math.Abs(s.StopCarry.Price-want) > 1e-9 {
		t.Fatalf("the stop is at %v, want the price under the pointer, %v", s.StopCarry.Price, want)
	}
	// The slot offers letting the line go, and — with nothing on the server —
	// not taking one off.
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("取消%s", lang.T("止损"))) {
		t.Fatalf("the tag does not offer letting the line go: %v", tt.Texts())
	}
	if tt.HasText(lang.F("移除%s", lang.T("止损"))) {
		t.Fatal("the tag offers to remove a stop the server does not hold")
	}
	if !tt.HasText(lang.F("给 #%d 画%s线", bare.Ticket, lang.T("止盈"))) {
		t.Fatalf("the tag lost its own target button: %v", tt.Texts())
	}
}

// Letting a line go sends nothing, and a stop the server holds can be taken
// off it — but not while the panel is blocked, which says why instead.
func TestMT5StopLineCanBeLetGoAndRemoved(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	a.mt5StopStart(p, mt5StopSL)
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("取消%s", lang.T("止损"))) {
		t.Fatalf("the tag does not offer letting the line go: %v", tt.Texts())
	}
	if !tt.HasText(lang.F("移除%s", lang.T("止损"))) {
		t.Fatalf("the tag does not offer taking a held stop off the server: %v", tt.Texts())
	}
	shot(t, tt, "mt5-stop-carried")
	a.mt5StopDrop()
	if s.StopCarry != nil || s.Writing {
		t.Fatalf("letting the line go left %+v, writing=%v", s.StopCarry, s.Writing)
	}
	// A stop the server does not hold has nothing to remove.
	s.StopCarry = &mt5StopCarry{Ticket: p.Ticket, Which: mt5StopTP, Price: p.TP, From: 0, Symbol: p.Symbol}
	a.mt5StopRemove()
	if s.Writing || s.StopCarry != nil {
		t.Fatalf("a removal of nothing was sent: writing=%v carry=%+v", s.Writing, s.StopCarry)
	}
	// A blocked panel says why, and the line is not left in the hand.
	s.StopCarry = &mt5StopCarry{Ticket: p.Ticket, Which: mt5StopSL, Price: p.SL, From: p.SL, Symbol: p.Symbol}
	s.Writing = true
	a.mt5StopRemove()
	if s.StopCarry != nil {
		t.Fatal("the line stayed in hand after a refused removal")
	}
	if s.Message == "" {
		t.Fatal("the refusal says nothing")
	}
	s.Writing = false
}

// The lines drawn for the next order keep the pointer while they are being
// placed or carried, and a stop is not put in the hand over them.
func TestMT5StopButtonWaitsForTheDrawnOrder(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Line = &mt5LineOrder{SL: p.SL, TP: p.TP, Symbol: "XAUUSD", Placing: true}
	a.mt5StopStart(p, mt5StopSL)
	if s.StopCarry != nil {
		t.Fatal("a stop was taken while the drawn pair was being placed")
	}
	if s.Message == "" {
		t.Fatal("the refusal says nothing")
	}
}
