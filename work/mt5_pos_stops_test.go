package main

import (
	"fmt"
	"math"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestPillY is where the frame put a position's pill: the place the paint
// worked out, stepped aside from the tags laid out before it by the one pass a
// frame lays its tags out with (mt5LinePass).
func mt5TestPillY(a *application, ticket int64) (float32, bool) {
	line, ok := a.mt5View().mt5LineOf(mt5LineEntry, fmt.Sprintf("mt5-pill-%d", ticket))
	if !ok || line.TagY < 0 {
		return 0, false
	}
	return line.TagY, true
}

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
	a.publishUI()
	p := mt5trade.Position{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
		PriceOpen: mid - 1, PriceNow: mid, SL: mid - 2, TP: mid + 4, Profit: 12.5,
	}
	s.Positions = []mt5trade.Position{p}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	return a, tt, p
}

// mt5TestStopOpen opens the padlock on one of a position's stop lines the way
// its tag's button does, without hunting for the button: the tests below are
// about the line, and the lock has tests of its own further down.
func mt5TestStopOpen(t *testing.T, a *application, ticket int64, which int) {
	t.Helper()
	s := a.mt5View()
	s.StopLock = mt5StopLock{Ticket: ticket, Which: which, At: time.Now()}
	a.publishUI()
	if !s.StopLock.holds(ticket, which) {
		t.Fatalf("the lock did not open for %d %d", ticket, which)
	}
}

// A short is closed at the ask and the chart is drawn in the bid, so a stop
// line put down at a price has to reach the server a spread above it: it then
// stands where the line stands, and takes the position out there rather than a
// spread early. A long's is sent as the chart draws it, and the protective
// price that is not being moved is what the server already holds.
func TestMT5ShortStopIsSentASpreadHigher(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.Bid, s.Spec.Ask = 2000.00, 2000.30
	a.publishUI()
	short := p
	short.Side, short.SL, short.TP = mt5trade.Sell, 0, 0
	if sl, tp := mt5StopSendPrices(s.Spec, short, mt5StopSL, 2010.00); sl != 2010.30 || tp != 0 {
		t.Fatalf("a short's stop was sent as %v, target %v: want 2010.30 and no target", sl, tp)
	}
	if sl, tp := mt5StopSendPrices(s.Spec, short, mt5StopTP, 1990.00); sl != 0 || tp != 1990.30 {
		t.Fatalf("a short's target was sent as %v, stop %v: want 1990.30 and no stop", tp, sl)
	}
	long := p
	long.Side, long.SL, long.TP = mt5trade.Buy, 0, 0
	if sl, tp := mt5StopSendPrices(s.Spec, long, mt5StopTP, 2010.00); sl != 0 || tp != 2010.00 {
		t.Fatalf("a long's target was sent as %v, stop %v: want the price the chart draws", tp, sl)
	}
	// With no spread to add there is nothing to add, and a price the server
	// already holds is handed back untouched.
	s.Spec.Ask = s.Spec.Bid
	a.publishUI()
	if sl, _ := mt5StopSendPrices(s.Spec, short, mt5StopSL, 2010.00); sl != 2010.00 {
		t.Fatalf("a stop was moved to %v in a market with no spread", sl)
	}
}

// A stop is drawn where it takes the position out, so a short's line stands a
// spread below the price the server holds. Read back the other way round, the
// line would sit a spread from where it acts, and a press that put it back
// would carry the stop a spread further out every time.
func TestMT5ShortStopLineStandsWhereItIsPutDown(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	bid := s.Spec.Bid
	// The line stands two units over the bid, at the digits the market
	// quotes; the server holds it a spread above that.
	line := mt5LinePrice(s.Spec, bid+2)
	short := p
	short.Side, short.TP = mt5trade.Sell, 0
	short.SL = mt5LinePrice(s.Spec, line+mt5LineSpread(s.Spec))
	s.Positions = []mt5trade.Position{short}
	a.publishUI()
	tt.Frame()
	tt.Frame()

	var drawn float64
	for _, lv := range s.StopLevels {
		if lv.Ticket == short.Ticket && lv.Which == mt5StopSL {
			drawn = lv.Price
		}
	}
	if math.Abs(drawn-line) > 1e-9 {
		t.Fatalf("a short's stop held at %v is drawn at %v, want the bid it acts at, %v",
			short.SL, drawn, line)
	}

	// A press that takes the line and a release that puts it back asks the
	// server for nothing: the line and the price it was taken from are the
	// same price, which they were not while the server's own was drawn.
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(drawn)+a.bounds.Y
	mt5TestStopOpen(t, a, short.Ticket, mt5StopSL)
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil {
		t.Fatalf("a press on the line took nothing: %v", s.StopLevels)
	}
	if math.Abs(s.StopCarry.From-drawn) > 1e-9 || math.Abs(s.StopCarry.Price-drawn) > 1e-9 {
		t.Fatalf("the line was taken from %v at %v, want %v both ways",
			s.StopCarry.From, s.StopCarry.Price, drawn)
	}
	s.Writing = false
	a.publishUI()
	tt.Release(testPoint(x, y))
	if s.Writing {
		t.Fatal("a short's stop put back where it was was sent again")
	}

	// And a line standing at drawn is the price the server already holds.
	if sl, _ := mt5StopSendPrices(s.Spec, short, mt5StopSL, drawn); math.Abs(sl-short.SL) > 1e-9 {
		t.Fatalf("a line at %v is sent as %v, want the %v the server holds", drawn, sl, short.SL)
	}
}

// Every stop a position carries is a line, and a stop it does not carry is
// not: a line for something that is not there is a line to distrust.
func TestMT5StopLinesAreTheStopsThePositionsCarry(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	other := mt5trade.Position{
		Ticket: 776215999, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.10,
		PriceOpen: p.PriceOpen, PriceNow: p.PriceNow, TP: p.SL - 1,
	}
	s.Positions = []mt5trade.Position{p, other}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-stop-lines")
	// The lines the frame drew, not the ones asked for before it: a read of
	// the account lands when it lands, and a tag is judged against the line
	// under it, which is what this frame painted.
	drawn := s.StopLevels
	// Each tag says which stop it is and whose: a stop and a target are both
	// lines, and a trader reads which is which before moving one.
	for _, want := range []string{
		lang.F("止损 #%d %s", p.Ticket, mt5PriceText(p.SL, s.Spec.Digits)),
		lang.F("止盈 #%d %s", p.Ticket, mt5PriceText(p.TP, s.Spec.Digits)),
		lang.F("止盈 #%d %s", other.Ticket,
			mt5PriceText(mt5ChartPrice(s.Spec, other, other.TP), s.Spec.Digits)),
	} {
		if !tt.HasText(want) {
			t.Fatalf("no tag says %q: %v", want, tt.Texts())
		}
	}
	// And what the stop is worth if it is the price that closes the
	// position: a loss at the stop, a gain at the target, in the account's
	// own currency, since the figure is read against a balance. A short's is
	// read a spread beyond its line, because the ask is what closes it.
	for _, lv := range drawn {
		est, ok := mt5ProfitAtChart(s.Spec, lv.Pos, lv.Price)
		if !ok {
			t.Fatalf("a stop line nobody can put a price on: %+v", lv)
		}
		if lv.Which == mt5StopSL && est >= 0 {
			t.Fatalf("a stop at %v worth %v, want a loss", lv.Price, est)
		}
		if lv.Which == mt5StopTP && est <= 0 {
			t.Fatalf("a target at %v worth %v, want a gain", lv.Price, est)
		}
		if want := mt5SignedMoney(est, s.Account.Currency); !tt.HasText(want) {
			t.Fatalf("no tag says a stop at %v is worth %q: %v", lv.Price, want, tt.Texts())
		}
	}
	if len(drawn) != 3 {
		t.Fatalf("%d stop lines, want the three stops the two positions carry: %+v", len(drawn), drawn)
	}
	for _, lv := range drawn {
		if lv.Price <= 0 {
			t.Fatalf("a stop line without a price: %+v", lv)
		}
	}
	// Two positions of one market say which is which at rest: the side and
	// the size alone can be the same for both.
	for _, want := range []string{lang.F("#%d", p.Ticket), lang.F("#%d", 776215999)} {
		if !saysExactly(tt, want) {
			t.Fatalf("neither pill says %q at rest: %v", want, tt.Texts())
		}
	}
}

// saysExactly reports whether the last frame shows want as a text of its own.
// HasText would also accept it inside a tag's label, which names a stop and
// so prints the ticket whether or not a pill does.
func saysExactly(tt *ui.Tester, want string) bool {
	for _, text := range tt.Texts() {
		if text == want {
			return true
		}
	}
	return false
}

// A short is closed at the ask, so what its stop is worth is the money at the
// price the server holds — a spread beyond the line the tag stands on. Read at
// the line the figure promises that spread back, and the tag disagrees with the
// terminal at the very price it names.
func TestMT5ShortStopTagCountsTheSpreadItPays(t *testing.T) {
	a, tt, _ := mt5TestStopLines(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	// A short stopped out two above the quote: the server holds the stop on
	// the ask, a spread above the line the chart draws for it.
	short := mt5trade.Position{
		Ticket: 765468805, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.49,
		PriceOpen: mid, PriceNow: mid, SL: mid + 2,
	}
	s.Positions = []mt5trade.Position{short}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	lines := a.mt5PosStops()
	if len(lines) != 1 {
		t.Fatalf("%d stop lines, want the one the short carries: %+v", len(lines), lines)
	}
	lv := lines[0]
	// The line is drawn where the position would be taken out here, which is
	// the server's price less the spread.
	if want := mid + 2 - 0.30; math.Abs(lv.Price-want) > 0.01 {
		t.Fatalf("the stop is drawn at %v, want %v", lv.Price, want)
	}
	// The two figures are a spread of money apart, and the tag is the one the
	// terminal will show at the price it will act on.
	served := mt5ServerPrice(s.Spec, short, lv.Price)
	atLine, okLine := mt5ProfitAt(s.Spec, short, lv.Price)
	atServer, okServer := mt5ProfitAt(s.Spec, short, served)
	if !okLine || !okServer {
		t.Fatalf("a short's stop nobody can put a price on: %+v", lv)
	}
	spreadCost := (s.Spec.Ask - s.Spec.Bid) * short.Volume * mt5TickWorth(s.Spec)
	if gap := atLine - atServer; gap <= 0 || math.Abs(gap-spreadCost) > 1e-9 {
		t.Fatalf("the line is worth %v and the server %v: a gap of %v, want the spread cost %v",
			atLine, atServer, gap, spreadCost)
	}
	if want := mt5SignedMoney(atServer, s.Account.Currency); !tt.HasText(want) {
		t.Fatalf("no tag says the short's stop is worth %q: %v", want, tt.Texts())
	}
	if promised := mt5SignedMoney(atLine, s.Account.Currency); tt.HasText(promised) {
		t.Fatalf("the tag promises %q, the spread the terminal will take back", promised)
	}
}

// A press within reach of a stop takes it, the pointer travelling with the
// button down moves it, and the release puts it down and sends it. A press that
// never travels takes nothing and sends nothing: a stop is read by clicking on
// it, and reading a stop must not cost a modification.
func TestMT5StopLineIsDraggedAndLetGo(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL || s.StopCarry.Ticket != p.Ticket {
		t.Fatalf("a press on the stop line took %+v", s.StopCarry)
	}
	// Pressed and shifted by a pixel or two, the stop has not moved.
	tt.MoveTo(testPoint(x, y+2))
	if math.Abs(s.StopCarry.Price-p.SL) > 1e-9 {
		t.Fatalf("the stop moved to %v under a press that did not travel", s.StopCarry.Price)
	}
	tt.MoveTo(testPoint(x, y+40))
	want := mt5LinePrice(s.Spec, m.sc.at(y+40-a.bounds.Y, m.ax))
	if math.Abs(s.StopCarry.Price-want) > 1e-9 {
		t.Fatalf("the stop is at %v, want the price under the pointer, %v", s.StopCarry.Price, want)
	}
	// A line in hand says what letting go does, and how to let go of it
	// instead of sending it.
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("松开落定，Esc 放弃")) {
		t.Fatalf("the tag does not say what letting go does: %v", tt.Texts())
	}
	// Letting go puts the stop down, and putting it down is sending it.
	tt.Release(testPoint(x, y+40))
	if s.StopCarry != nil {
		t.Fatal("letting go left the stop in hand")
	}
	if !s.Writing {
		t.Fatalf("a stop dragged to %v was not sent", want)
	}
}

// A click on a stop is how the price is read: the press takes the line and the
// release gives it back, the server is not asked for anything, and the pointer
// wandering afterwards moves nothing.
func TestMT5AClickOnAStopLineChangesNothing(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	tt.Release(testPoint(x, y))
	if s.StopCarry != nil {
		t.Fatalf("a click left %+v in hand", s.StopCarry)
	}
	// A hand that travels with the button up is a hand over the chart.
	tt.MoveTo(testPoint(x, y+40))
	tt.MoveTo(testPoint(x, y-40))
	tt.Frame()
	if s.StopCarry != nil {
		t.Fatal("the pointer wandering took the stop")
	}
	if s.Writing {
		t.Fatal("a click on the stop sent something")
	}
	for _, lv := range a.mt5PosStops() {
		if lv.Which == mt5StopSL && math.Abs(lv.Price-p.SL) > 1e-9 {
			t.Fatalf("a click moved the stop to %v, want %v", lv.Price, p.SL)
		}
	}
}

// Taking a line sends nothing, so a send already on its way is no reason to
// refuse the hand: a trader who moves a stop twice in a row must not have to
// press until the last modify has come back.
func TestMT5StopTagTakesTheLineWhileASendIsInFlight(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	tt.Frame()
	tag, ok := tt.Find(lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits)))
	if !ok {
		t.Fatalf("no tag drawn for the stop: %v", tt.Texts())
	}
	s.Writing = true
	a.publishUI()
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2), 0)
	m := a.mapper()
	tt.MoveTo(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2+40))
	if s.StopCarry == nil {
		t.Fatalf("the tag took nothing while a send was in flight: %q", s.Message)
	}
	if s.StopCarry.Ticket != p.Ticket || s.StopCarry.Which != mt5StopSL {
		t.Fatalf("the tag took %+v", s.StopCarry)
	}
	// And it follows the pointer, which is the whole point of taking it.
	want := mt5LinePrice(s.Spec, m.sc.at(tag.Y+tag.H/2+40-a.bounds.Y, m.ax))
	if !closeEnough(s.StopCarry.Price, want) {
		t.Fatalf("the line is at %v, want the price under the pointer, %v", s.StopCarry.Price, want)
	}
	s.Writing = false
	a.publishUI()
	tt.Key(0, ui.KeyEscape)
	tt.Release(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2+40))
}

// A send already on its way is the one refusal that costs the line nothing: it
// is not this line the server is busy with, and the press can be made again.
// Any other refusal is a price the line may not keep, and the line goes.
func TestMT5StopKeepsTheLineWhenTheSendIsBusy(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil {
		t.Fatal("the press took nothing")
	}
	tt.MoveTo(testPoint(x, y+40))
	s.Writing = true
	a.publishUI()
	tt.Release(testPoint(x, y+40))
	if s.StopCarry == nil {
		t.Fatal("a send already on its way put the line down")
	}
	if s.Message != lang.T("上一笔交易还没回来") {
		t.Fatalf("the refusal is %q", s.Message)
	}
	// The line is still the trader's at the price it was left at, and letting
	// go of it again sends it.
	s.Writing, s.Message = false, ""
	a.publishUI()
	tt.Press(testPoint(x, y+40), 0)
	tt.Release(testPoint(x, y+40))
	if s.StopCarry != nil {
		t.Fatal("the line is still in hand after a send that was let through")
	}
	if !s.Writing {
		t.Fatal("the stop was not sent")
	}
}

// A stop must sit on the side its position needs: a long's stop dragged over
// the price is refused here, before the round trip, and the position keeps the
// stops it has.
func TestMT5StopLineRefusesTheWrongSide(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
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
	a.publishUI()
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
	a.publishUI()
	s.StopCarry = &mt5StopCarry{
		Ticket: p.Ticket, Which: mt5StopSL, Price: s.Spec.Bid + 1, From: p.SL, Symbol: p.Symbol,
	}
	a.publishUI()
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
	a.publishUI()
	s.Positions = nil
	a.publishUI()
	if !a.mt5StopStale() || s.StopCarry != nil {
		t.Fatal("the carried stop outlived its position")
	}
	// And a chart switched to another market drops it too.
	s.Positions = []mt5trade.Position{p}
	a.publishUI()
	s.StopCarry = &mt5StopCarry{Ticket: p.Ticket, Which: mt5StopSL, Price: p.SL, From: p.SL, Symbol: p.Symbol}
	a.publishUI()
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
	a.publishUI()
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry != nil {
		t.Fatal("a stop was taken while the drawn pair was being placed")
	}
	if s.Line.Placing {
		t.Fatal("the press did not reach the pair being placed")
	}
}

// A press on a stop's tag is a press on the line it names, and a line is moved
// by dragging it: a click on the number reads the price and moves nothing, and
// the pointer wandering afterwards moves nothing either — a line that answers a
// click is a line edited by every stray movement of the hand.
func TestMT5StopTagIsMovedByADragAndNothingElse(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	tt.Frame()
	tag, ok := tt.Find(lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits)))
	if !ok {
		t.Fatalf("no tag drawn for the stop: %v", tt.Texts())
	}
	cx, cy := tag.X+tag.W/2, tag.Y+tag.H/2
	// The pointer over the number is the chart's own, not a hand: a hand on
	// it says "press me", and a press is the one thing that must not move a
	// line.
	tt.MoveTo(testPoint(cx, cy))
	tt.Frame()
	if got := tt.Cursor(); got != mygostyle.CursorCrosshair {
		t.Fatalf("the pointer on the tag is %v, want the chart's own", got)
	}
	// A click: pressed on the number and let go without travelling.
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(cx, cy), 0)
	if s.StopCarry == nil {
		t.Fatal("a press on the tag took no line")
	}
	// Two pixels is a hand shifting on the button, not a drag.
	tt.MoveTo(testPoint(cx, cy+2))
	if !closeEnough(s.StopCarry.Price, p.SL) {
		t.Fatalf("a click on the tag moved the stop to %v", s.StopCarry.Price)
	}
	tt.Release(testPoint(cx, cy+2))
	if s.StopCarry != nil {
		t.Fatalf("letting go of the tag left the line in hand: %+v", s.StopCarry)
	}
	if s.Writing {
		t.Fatal("a click on the tag sent something")
	}
	// And the line is not the pointer's once the button is up: the pointer
	// going where the line is not moves nothing.
	tt.MoveTo(testPoint(cx, cy+80))
	if s.StopCarry != nil {
		t.Fatalf("the pointer took the line after the click: %+v", s.StopCarry)
	}
	for _, lv := range a.mt5PosStops() {
		if lv.Which == mt5StopSL && !closeEnough(lv.Price, p.SL) {
			t.Fatalf("the click moved the stop to %v", lv.Price)
		}
	}
	// The same press, travelling, moves it: the drag is the whole gesture,
	// and letting go of it is what sends the stop.
	m := a.mapper()
	// The click put the line down, and a line put down is a line locked
	// again: the padlock on the tag is pressed for the drag that sends it.
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(cx, cy), 0)
	tt.MoveTo(testPoint(cx, cy+40))
	want := mt5LinePrice(s.Spec, m.sc.at(cy+40-a.bounds.Y, m.ax))
	if s.StopCarry == nil || !closeEnough(s.StopCarry.Price, want) {
		t.Fatalf("a drag from the tag left the stop at %+v, want %v", s.StopCarry, want)
	}
	tt.Release(testPoint(cx, cy+40))
	if s.StopCarry != nil {
		t.Fatal("letting go left the stop in hand")
	}
	if !s.Writing {
		t.Fatalf("a stop dragged to %v was not sent", want)
	}
}

// Escape lets a carried stop go, and sends nothing: a line under the pointer
// is not yet the price meant.
func TestMT5StopLineIsLetGoWithEscape(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(x, y), 0)
	tt.MoveTo(testPoint(x, y+40))
	if s.StopCarry == nil {
		t.Fatal("the line was not taken")
	}
	shot(t, tt, "mt5-stop-carried")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.StopCarry != nil {
		t.Fatalf("Escape left the line in hand: %+v", s.StopCarry)
	}
	tt.Release(testPoint(x, y+40))
	if s.Writing {
		t.Fatal("Escape sent something")
	}
}

// A stop is taken off the server from its own tag — which used to mean taking
// the line in hand and then pressing another button. A stop the server does
// not hold has nothing to take, and a blocked panel says why instead.
func TestMT5StopTagTakesTheStopOffTheServer(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	bare := p
	bare.SL = 0
	a.mt5StopRemoveAt(bare, mt5StopSL)
	if s.Writing {
		t.Fatal("a removal of nothing was sent")
	}
	s.Writing = true
	a.publishUI()
	a.mt5StopRemoveAt(p, mt5StopSL)
	if s.Message == "" {
		t.Fatal("the refusal says nothing")
	}
	s.Writing, s.Message = false, ""
	a.publishUI()

	// The ✕ is on the tag under the pointer, and not before it.
	off := lang.F("把 #%d 的%s从服务器上删掉", p.Ticket, lang.T("止损"))
	tt.Frame()
	if tt.HasText(off) {
		t.Fatalf("the tag offers its ✕ at rest: %v", tt.Texts())
	}
	// The tag itself says where it is: a tag that stepped aside from a pill
	// is drawn where it sits, not where its line is.
	tag, ok := tt.Find(lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits)))
	if !ok {
		t.Fatalf("no tag drawn for the stop: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(tag.X+tag.W-12, tag.Y+tag.H/2))
	tt.Frame()
	tt.Frame()
	if !tt.HasText(off) {
		t.Fatalf("the tag has no ✕ under the pointer: %v", tt.Texts())
	}
	// One press, one thing: the ✕ takes the stop off the server, it does not
	// also take the line into the pointer's hand.
	tt.Press(testPoint(tag.X+tag.W-12, tag.Y+tag.H/2), 0)
	if s.StopCarry != nil {
		t.Fatalf("the press on the ✕ also took the line: %+v", s.StopCarry)
	}
	tt.Release(testPoint(tag.X+tag.W-12, tag.Y+tag.H/2))
	if !s.Writing && s.Message == "" {
		t.Fatal("the press on the ✕ asked nothing of the server")
	}
}

// hoverPill puts the pointer on the pill of the one position the chart shows,
// and says where it put it.
func hoverPill(t *testing.T, tt *ui.Tester, a *application) {
	t.Helper()
	s := a.mt5View()
	if len(s.Positions) == 0 {
		t.Fatal("no position to put the pointer on")
	}
	pill, ok := mt5TestPillY(a, s.Positions[0].Ticket)
	if !ok {
		t.Fatal("no pill was drawn")
	}
	tt.MoveTo(testPoint(chartLeft(a)+a.plotW-60, a.bounds.Y+pill+11))
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("平仓 #%d", s.Positions[0].Ticket)) {
		t.Fatal("the pointer on the pill did not offer its actions")
	}
}

// The pill is laid over the market, and the lines a position has drawn run
// under it: a stop a few points from the entry stands inside the pill's own
// figures. A pill that took the pointer wherever it is painted took those
// lines with it — the trader pressed the stop they could see and nothing was
// taken, and the tag that would have followed the pointer never lit.
func TestMT5PillLetsTheChartTakeTheLineUnderIt(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	lineY := m.y(p.SL) + a.bounds.Y
	pill, ok := tt.Find(lang.F("#%d %s %s", p.Ticket, lang.T("多"), mt5Num(p.Volume)))
	if !ok {
		t.Fatalf("no pill drawn for #%d: %v", p.Ticket, tt.Texts())
	}
	if lineY < pill.Y || lineY > pill.Y+pill.H {
		t.Fatalf("the stop's line at %v is not under the pill %+v, so nothing is proven", lineY, pill)
	}
	// The side of the pill, where its own reading is rather than a button.
	x := pill.X + 4
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(x, lineY), 0)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL || s.StopCarry.Ticket != p.Ticket {
		t.Fatalf("a press on the stop's line under the pill took %+v", s.StopCarry)
	}
	// And the drag carries it across the pill, since that is where the
	// figures are that used to hold it.
	tt.MoveTo(testPoint(pill.X+pill.W/2, lineY+20))
	want := mt5LinePrice(s.Spec, m.sc.at(lineY+20-a.bounds.Y, m.ax))
	if s.StopCarry == nil || math.Abs(s.StopCarry.Price-want) > 1e-9 {
		t.Fatalf("the stop is not at %v, want the price under the pointer, %v", s.StopCarry, want)
	}
	// Escape lets it go, and nothing is sent for a line abandoned mid-drag.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.StopCarry != nil {
		t.Fatal("Escape left the stop in hand")
	}
	if s.Writing {
		t.Fatal("a stop abandoned over the pill was sent")
	}
	tt.Release(testPoint(pill.X+pill.W/2, lineY+20))
}

// The pill says at rest only what a trader reads at a glance — direction, the
// size and the gain — and offers the three things that change the position
// only while the pointer is on it.
func TestMT5PillOffersItsActionsOnHover(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	tt.Frame()
	tt.Frame()
	closing := lang.F("平仓 #%d", p.Ticket)
	if tt.HasText(closing) {
		t.Fatalf("the pill offers its actions at rest: %v", tt.Texts())
	}
	// One position in the market needs no ticket to be told from another.
	if saysExactly(tt, lang.F("#%d", p.Ticket)) {
		t.Fatalf("a lone pill says its ticket at rest: %v", tt.Texts())
	}
	hoverPill(t, tt, a)
	if !saysExactly(tt, lang.F("#%d", p.Ticket)) {
		t.Fatalf("the pill under the pointer does not say its ticket: %v", tt.Texts())
	}
	for _, want := range []string{
		closing,
		lang.F("反手 #%d：平掉这一仓，反向开同样多", p.Ticket),
		lang.F("减半 #%d：平掉一半", p.Ticket),
		lang.F("#%d", p.Ticket),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the pill under the pointer does not offer %q: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "mt5-pill-hover")
}

// The pill under the hand is not built again, and it still follows its line.
// The tags are asked for on every read of the terminal — several times a second
// while the market moves — and a pill built again is a pill whose buttons are
// new elements: the hover that lit them goes with the frame they were built in
// and comes back on the one after, so the strip opens and shuts under a hand
// that can never press it. What a pill is not built for is where it stands; the
// paint says that, and the row is given it again every time the paint moves.
func TestMT5APillUnderThePointerIsNotBuiltAgain(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	hoverPill(t, tt, a)
	pill, ok := tt.Find(lang.F("#%d %s %s", p.Ticket, lang.T("多"), mt5Num(p.Volume)))
	if !ok {
		t.Fatalf("no pill drawn for #%d: %v", p.Ticket, tt.Texts())
	}
	// The hand stays where it is and the line under it moves a little: a read
	// lands with the entry six pixels lower, which the pill has to follow
	// without being built for it.
	m := a.mapper()
	below := mt5LinePrice(s.Spec, m.sc.at(pill.Y+pill.H/2+6-a.bounds.Y, m.ax))
	built := a.mt5Tags.Peek()
	s.Positions[0].PriceOpen = below
	a.publishUI()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if now := a.mt5Tags.Peek(); now != built {
		t.Fatalf("the strip was built %d times with the hand on it", now-built)
	}
	if a.mt5BumpHeld == 0 {
		t.Fatal("nothing was published for the hand to hold: the read is not landing")
	}
	if !tt.HasText(lang.F("平仓 #%d", p.Ticket)) {
		t.Fatalf("the pill shut under a hand that did not move: %v", tt.Texts())
	}
	moved, ok := tt.Find(lang.F("#%d %s %s", p.Ticket, lang.T("多"), mt5Num(p.Volume)))
	if !ok {
		t.Fatalf("the pill is gone: %v", tt.Texts())
	}
	if math.Abs(float64(moved.Y-pill.Y)) < 3 {
		t.Fatalf("the pill stayed at %v while its line went to %v", pill.Y, moved.Y)
	}
	// Off it, and the read it held is made.
	tt.MoveTo(testPoint(chartLeft(a)+a.plotW/2, a.bounds.Y+a.plotH/2))
	tt.Frame()
	if a.mt5BumpHeld != 0 {
		t.Fatalf("the hand left the strip and it is still held: held=%d", a.mt5BumpHeld)
	}
	if a.mt5Tags.Peek() == built {
		t.Fatal("the read held for the hand was never built")
	}
}

// And a stop's tag is the same bargain: it is where its line is, the paint is
// what says where that is, and the hand on it is not a reason to build it
// again — the ✕ under the pointer has to be the button the press will reach.
func TestMT5AStopTagUnderThePointerIsNotBuiltAgain(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	m := a.mapper()
	// The stop is put well clear of the entry so its tag stands on its own
	// line rather than stepping aside from the pill over it.
	far := p
	far.SL = mt5LinePrice(s.Spec, m.sc.at(80, m.ax))
	s.Positions = []mt5trade.Position{far}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	name := lang.F("%s #%d %s", lang.T("止损"), far.Ticket, mt5PriceText(far.SL, s.Spec.Digits))
	tag, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no tag drawn for the stop: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(tag.X+tag.W-12, tag.Y+tag.H/2))
	tt.Frame()
	tt.Frame()
	off := lang.F("把 #%d 的%s从服务器上删掉", far.Ticket, lang.T("止损"))
	if !tt.HasText(off) {
		t.Fatalf("the tag has no ✕ under the pointer: %v", tt.Texts())
	}
	built := a.mt5Tags.Peek()
	// The hand stays, the stop moves six pixels down.
	s.Positions[0].SL = mt5LinePrice(s.Spec, m.sc.at(tag.Y+tag.H/2+6-a.bounds.Y, m.ax))
	a.publishUI()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if now := a.mt5Tags.Peek(); now != built {
		t.Fatalf("the tag was built %d times with the hand on it", now-built)
	}
	if !tt.HasText(off) {
		t.Fatalf("the tag shut under a hand that did not move: %v", tt.Texts())
	}
	moved, ok := tt.Find(name)
	if !ok {
		t.Fatalf("the tag is gone: %v", tt.Texts())
	}
	if math.Abs(float64(moved.Y-tag.Y)) < 3 {
		t.Fatalf("the tag stayed at %v while its stop went to %v", tag.Y, moved.Y)
	}
}

// The rail says which of the two protective prices the server holds, in the
// pill itself: the state is read without opening anything, and a position that
// has neither is named differently from one that has half of it — four states,
// four names, and no state mistaken for another.
func TestMT5PillRailNamesWhatProtectsThePosition(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	states := []struct {
		what   string
		sl, tp float64
		want   string
	}{
		{"neither", 0, 0, lang.T("未设止损和止盈")},
		{"a stop", p.SL, 0, lang.T("只设了止损")},
		{"a target", 0, p.TP, lang.T("只设了止盈")},
		{"both", p.SL, p.TP, lang.T("止损和止盈都已设")},
	}
	for _, st := range states {
		pos := p
		pos.SL, pos.TP = st.sl, st.tp
		s.Positions = []mt5trade.Position{pos}
		a.publishUI()
		tt.Frame()
		tt.Frame()
		if _, ok := tt.Find(st.want); !ok {
			t.Fatalf("a position with %s does not say %q: %v", st.what, st.want, tt.Texts())
		}
		for _, other := range states {
			if other.want != st.want && tt.HasText(other.want) {
				t.Fatalf("a position with %s also says %q", st.what, other.want)
			}
		}
	}
}

// The four states as they stand on a market with several positions at once:
// amber for neither, one tick lit for half the protection, both lit for a
// position that cannot lose more than it agreed to.
func TestMT5PillRailFourStates(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	mid := s.Spec.Bid
	positions := make([]mt5trade.Position, 0, 4)
	for i, st := range []struct{ sl, tp float64 }{
		{0, 0}, {-2, 0}, {0, 4}, {-2, 4},
	} {
		q := p
		q.Ticket = p.Ticket + int64(i)
		q.PriceOpen = mid - 3 + float64(i)
		q.PriceNow = q.PriceOpen
		q.SL, q.TP = 0, 0
		if st.sl != 0 {
			q.SL = q.PriceOpen + st.sl
		}
		if st.tp != 0 {
			q.TP = q.PriceOpen + st.tp
		}
		positions = append(positions, q)
	}
	s.Positions = positions
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-pill-rail")
}

// A position with neither stop offers one rail to draw a line with, and says
// nothing else about it: not a handle for each stop it lacks, which is two
// prices nobody set, and not a dot for the stops in general, which is a mark
// on every position that has yet to be given one.
func TestMT5PillDrawsTheLineItLacks(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	bare := p
	bare.SL, bare.TP = 0, 0
	s.Positions = []mt5trade.Position{bare}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if s.Place.Price > 0 {
		t.Fatalf("a line is drawn with nothing asked for: %+v", s.Place)
	}
	// The rail is on the pill at rest, so it can be reached: a handle that
	// only exists while the pointer is on something else is a handle nobody
	// can press.
	mark, ok := tt.Find(mt5Protection(bare))
	if !ok {
		t.Fatalf("the pill offers no rail to draw a line with: %v", tt.Texts())
	}
	// The market's own minimum is out of the way of what this test reads: the
	// line the press draws is read at the press, so the write is not built
	// into the pill and needs no frame of its own.
	s.Spec.StopsLevel = 0
	tt.Press(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2), 0)
	tt.Release(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2))
	if s.StopCarry == nil || !s.StopCarry.Fresh || s.StopCarry.Ticket != bare.Ticket {
		t.Fatalf("a press on the mark drew %+v", s.StopCarry)
	}
	// It arrives on a stop's side, clear of the price: a stop is what a
	// trader reaches for first, and a line drawn on the price cannot be read.
	if s.StopCarry.Which != mt5StopSL {
		t.Fatalf("the line arrives as %s, want the stop", mt5StopName(s.StopCarry.Which))
	}
	if s.StopCarry.Price >= s.Spec.Bid {
		t.Fatalf("the line arrived at %v, not under the price %v", s.StopCarry.Price, s.Spec.Bid)
	}
	m := a.mapper()
	x := chartLeft(a) + a.plotW*0.3
	over := a.bounds.Y + m.y(bare.PriceOpen) - 40
	under := a.bounds.Y + m.y(bare.PriceOpen) + 40
	// Crossing the position's own price changes what the line says, not
	// which mark was pressed: over it a target, under it a stop.
	tt.MoveTo(testPoint(x, over))
	if s.StopCarry.Which != mt5StopTP {
		t.Fatalf("a line over the opening price is a %s, want the target", mt5StopName(s.StopCarry.Which))
	}
	tt.MoveTo(testPoint(x, under))
	if s.StopCarry.Which != mt5StopSL {
		t.Fatalf("a line under the opening price is a %s, want the stop", mt5StopName(s.StopCarry.Which))
	}
	// The tag on it says which it is and where it stands, so the press that
	// puts it down is made knowing what it sends.
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("%s %s", mt5StopName(mt5StopSL), mt5PriceText(s.StopCarry.Price, s.Spec.Digits))) {
		t.Fatalf("the line says nothing about itself: %v", tt.Texts())
	}
	tt.Frame()
	shot(t, tt, "mt5-line-placing")
	// A press puts it down, and the server is asked for it.
	tt.Press(testPoint(x, under), 0)
	tt.Release(testPoint(x, under))
	if s.StopCarry != nil {
		t.Fatalf("the line is still in hand after the press: %+v", s.StopCarry)
	}
	if !s.Writing && s.Message == "" {
		t.Fatal("the press on the line asked nothing of the server")
	}
}

// The side a drawn line is on is the trade's own geometry, not a fixed
// layout: over a short's opening price is the stop and under it the target,
// the mirror of a long's, so which one is being set is read while the line
// moves rather than from a press that already happened.
func TestMT5PlacedLineIsTheSideItLandsOn(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	short := p
	short.Side, short.SL, short.TP = mt5trade.Sell, 0, 0
	s.Positions = []mt5trade.Position{short}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	mark, ok := tt.Find(mt5Protection(short))
	if !ok {
		t.Fatalf("the pill of a short offers no rail: %v", tt.Texts())
	}
	tt.Press(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2), 0)
	tt.Release(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2))
	if s.StopCarry == nil || !s.StopCarry.Fresh {
		t.Fatalf("a press on the mark drew %+v", s.StopCarry)
	}
	// A short's stop is over what it sold at, so that is where the line
	// arrives.
	if s.StopCarry.Which != mt5StopSL || s.StopCarry.Price <= s.Spec.Ask {
		t.Fatalf("the line arrives at %v as %s, want the stop over the price %v",
			s.StopCarry.Price, mt5StopName(s.StopCarry.Which), s.Spec.Ask)
	}
	m := a.mapper()
	x := chartLeft(a) + a.plotW*0.3
	tt.MoveTo(testPoint(x, a.bounds.Y+m.y(short.PriceOpen)-40))
	if s.StopCarry.Which != mt5StopSL {
		t.Fatalf("over a short's opening price the line is a %s, want the stop",
			mt5StopName(s.StopCarry.Which))
	}
	tt.MoveTo(testPoint(x, a.bounds.Y+m.y(short.PriceOpen)+40))
	if s.StopCarry.Which != mt5StopTP {
		t.Fatalf("under a short's opening price the line is a %s, want the target",
			mt5StopName(s.StopCarry.Which))
	}
	tt.Frame()
	shot(t, tt, "mt5-line-placing-short")
}

// A trade that has run into profit leaves a band between where it was opened
// and where the price is now, and the one line a trader drags into that band
// is the stop that locks the trade in at the entry. It is a stop: a line is
// read against the quote the server acts on, the same quote the refusal is
// read against. Read from the opening price instead, every price in that band
// is a target set under the market, which nothing accepts — the band takes no
// line at all, and the stop a position most needs is the one it cannot be
// given.
func TestMT5ALineInTheBandBetweenEntryAndPriceIsAStop(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	m := a.mapper()
	// An entry a hand's width under the price: the trade has run, and the band
	// between the two is wide enough to aim at.
	run := p
	run.PriceOpen = mt5LinePrice(s.Spec, m.sc.at(m.y(s.Spec.Bid)+120, m.ax))
	run.SL, run.TP = 0, 0
	s.Positions = []mt5trade.Position{run}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if run.PriceOpen <= 0 || run.PriceOpen >= s.Spec.Bid {
		t.Fatalf("the fixture is not a long in profit: opened at %v, price %v", run.PriceOpen, s.Spec.Bid)
	}
	mark, ok := tt.Find(mt5Protection(run))
	if !ok {
		t.Fatalf("the pill offers no rail to draw a line with: %v", tt.Texts())
	}
	tt.Press(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2), 0)
	tt.Release(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2))
	if s.StopCarry == nil || !s.StopCarry.Fresh {
		t.Fatalf("a press on the mark drew %+v", s.StopCarry)
	}
	x := chartLeft(a) + a.plotW*0.3
	// Under the quote and well over the entry: nothing here is a target, and
	// nothing here may be refused as one.
	for _, dy := range []float32{40, 80} {
		tt.MoveTo(testPoint(x, a.bounds.Y+m.y(s.Spec.Bid)+dy))
		if s.StopCarry == nil {
			t.Fatalf("%v px into the band lost the line", dy)
		}
		if s.StopCarry.Price >= s.Spec.Bid || s.StopCarry.Price <= run.PriceOpen {
			t.Fatalf("%v px into the band put the line at %v, outside %v..%v",
				dy, s.StopCarry.Price, run.PriceOpen, s.Spec.Bid)
		}
		if got := s.StopCarry.Which; got != mt5StopSL {
			t.Fatalf("a line at %v in the band is a %s, want the stop",
				s.StopCarry.Price, mt5StopName(got))
		}
		if why := a.mt5StopRefusal(run, s.StopCarry.Which, s.StopCarry.Price); why != "" {
			t.Fatalf("the stop at %v in the band is refused: %s", s.StopCarry.Price, why)
		}
	}
}

// The two-step actions on the pill are armed once and run on the second press:
// a press that turns a position inside out costs more than the press that
// opens one.
func TestMT5HalveIsAskedTwice(t *testing.T) {
	a, _, p := mt5TestStopLines(t)
	s := a.mt5View()
	a.mt5ReduceArm("half", p, armFromPill)
	if s.Reduce.Armed != "half" || s.Reduce.ArmedTicket != p.Ticket {
		t.Fatalf("the first press armed %q for %d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	// The account closes the oldest first, so half of a chosen one is refused
	// before anything is sent — which is also what tells the second press ran
	// the halve and not the panel's own size.
	s.Account.FIFO = true
	a.publishUI()
	a.mt5ReduceArm("half", p, armFromPill)
	if s.Reduce.Armed != "" {
		t.Fatal("the second press left the button armed")
	}
	if want := lang.T("这个账户按最老的持仓先平：不能指定某一笔部分平仓，只能全平"); s.Message != want {
		t.Fatalf("the second press said %q, want %q", s.Message, want)
	}
	if s.Writing {
		t.Fatal("a refused halve was sent")
	}
	s.Account.FIFO = false
	a.publishUI()
}

// The lines drawn for the next order keep the pointer while they are being
// placed or carried: a press on a stop's tag is a press on the line under it,
// so the pair takes that press and the stop is not put in hand over it.
func TestMT5StopTagIsNotTakenOverTheDrawnOrder(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	tt.Frame()
	tag, ok := tt.Find(lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits)))
	if !ok {
		t.Fatalf("no tag drawn for the stop: %v", tt.Texts())
	}
	s.Line = &mt5LineOrder{SL: p.SL, TP: p.TP, Symbol: "XAUUSD", Placing: true}
	a.publishUI()
	tt.Press(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2), 0)
	if s.StopCarry != nil {
		t.Fatalf("a stop was taken while the drawn pair was being placed: %+v", s.StopCarry)
	}
	if s.Line.Placing {
		t.Fatal("the press did not reach the pair being placed")
	}
}

// The pointer names one position, and both drawings of it say so: the stops
// of the pill under the pointer light up, and the pill of a stop under the
// pointer lights up along with the position's other stop. A chart with a few
// positions otherwise shows stops nobody can attribute without reading a
// ticket off two places at once.
func TestMT5HoverNamesTheSamePositionOnBothHalves(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Positions = []mt5trade.Position{p, {
		Ticket: 776215999, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.10,
		PriceOpen: p.PriceOpen, PriceNow: p.PriceNow, TP: p.SL - 1,
	}}
	a.publishUI()
	tt.Frame()
	tt.Frame()

	// On the pill: the tags are read against it, so its two stops are the two
	// the pointer is naming.
	hoverPill(t, tt, a)
	if s.HoverPill != p.Ticket {
		t.Fatalf("the pointer on the pill named %d, want #%d", s.HoverPill, p.Ticket)
	}
	if got := mt5Named(s); got != p.Ticket {
		t.Fatalf("the stops are read against %d, want the pill's own position #%d", got, p.Ticket)
	}
	shot(t, tt, "mt5-hover-linked")

	// On one of its stops: the pill is named by the tag a frame later, since
	// the pills are built before the tags. That frame is asked for — the
	// pointer resting on a tag sends no other event to draw it with.
	tag, ok := tt.Find(lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits)))
	if !ok {
		t.Fatalf("the stop's tag is drawn but not found: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2))
	tt.Frame()
	tt.Frame()
	if s.HoverStop != p.Ticket {
		t.Fatalf("the pointer on the tag named %d, want #%d", s.HoverStop, p.Ticket)
	}
	if s.HoverPill != 0 {
		t.Fatalf("a pill is still named with the pointer off it: %d", s.HoverPill)
	}
	if got := mt5Named(s); got != p.Ticket {
		t.Fatalf("the pill is read against %d, want the tag's own position #%d", got, p.Ticket)
	}
	shot(t, tt, "mt5-tag-linked")
}

// A stop priced off the pane is not on the chart: no line held at the edge, no
// price written against the axis, no tag — and no handle on the edge either.
// The line is the price, so a handle where no line is drawn would take a price
// the chart is not showing.
func TestMT5AStopOffTheChartIsNotDrawnOrTaken(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	// Far above anything the pane shows, which is where a stop ends up after
	// a rally rather than by anything the trader did.
	p.SL, p.TP = a.shown.hi*1.05, 0
	s.Positions = []mt5trade.Position{p}
	a.publishUI()
	tt.Frame()
	tt.Frame()

	off, price, found := 0, 0.0, false
	for _, l := range s.StopLevels {
		if l.Ticket == p.Ticket && l.Which == mt5StopSL {
			off, price, found = l.Off, l.Price, true
		}
	}
	if !found {
		t.Fatalf("the stop is not a level at all: %+v", s.StopLevels)
	}
	if off != -1 {
		t.Fatalf("a stop above the pane is marked %d, want -1", off)
	}
	shot(t, tt, "mt5-stop-off-chart")
	if text := lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(price, s.Spec.Digits)); tt.HasText(text) {
		t.Fatalf("a stop the chart does not show still has a tag: %q", text)
	}

	// The top edge of the pane is where the line used to be pinned, and a
	// press there used to take it.
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, a.bounds.Y+2
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry != nil {
		t.Fatalf("a press at the top edge took %+v, a stop the chart does not show", s.StopCarry)
	}
	tt.Release(testPoint(x, y))
}

// The line drawn from a pill follows the pointer with no button held, and a
// press is what puts it down. The press has to work where its own tag stands:
// the tag is drawn on the line under the pointer, so the click a trader makes
// to place it lands on the number, and a tag that swallowed it would leave the
// line following a pointer that has already pressed twice.
func TestMT5PlacedLineStandsWhereItsTagIsPressed(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	bare := p
	bare.SL, bare.TP = 0, 0
	s.Positions = []mt5trade.Position{bare}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	mark, ok := tt.Find(mt5Protection(bare))
	if !ok {
		t.Fatalf("the pill offers no rail to draw a line with: %v", tt.Texts())
	}
	tt.Press(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2), 0)
	tt.Release(testPoint(mark.X+mark.W/2, mark.Y+mark.H/2))
	if s.StopCarry == nil || !s.StopCarry.Fresh {
		t.Fatalf("a press on the mark drew %+v", s.StopCarry)
	}
	m := a.mapper()
	tt.MoveTo(testPoint(m.w*0.5+a.bounds.X, a.bounds.Y+m.y(bare.PriceOpen)+40))
	tt.Frame()
	tt.Frame()
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL {
		t.Fatalf("the line being drawn is %+v, want a stop under the price", s.StopCarry)
	}
	tag, ok := tt.Find(lang.F("%s %s", mt5StopName(mt5StopSL), mt5PriceText(s.StopCarry.Price, s.Spec.Digits)))
	if !ok {
		t.Fatalf("the line being drawn has no tag: %v", tt.Texts())
	}
	// The pointer on the tag is the chart's own, not a hand: the tag comes to
	// the pointer rather than the pointer to the tag, so there is no spot on
	// the chart a press could land on that the tag is not on.
	tt.MoveTo(testPoint(tag.X+tag.W/3, tag.Y+tag.H/2))
	tt.Frame()
	if got := tt.Cursor(); got != mygostyle.CursorCrosshair {
		t.Fatalf("the pointer on the tag being placed is %v, want the chart's own", got)
	}
	tag, ok = tt.Find(lang.F("%s %s", mt5StopName(mt5StopSL), mt5PriceText(s.StopCarry.Price, s.Spec.Digits)))
	if !ok {
		t.Fatalf("the line being drawn has no tag: %v", tt.Texts())
	}
	// On the number itself, clear of the tag's end.
	tt.Press(testPoint(tag.X+tag.W/3, tag.Y+tag.H/2), 0)
	tt.Release(testPoint(tag.X+tag.W/3, tag.Y+tag.H/2))
	if s.StopCarry != nil {
		t.Fatalf("a press on the tag left the line in hand: %+v", s.StopCarry)
	}
	if !s.Writing && s.Message == "" {
		t.Fatal("the press on the tag asked nothing of the server")
	}
}

// A stop at rest is not the pointer's: a press within reach of a line is how
// the chart is panned, and a stop sent by a hand that meant to pan is a trade
// ended by accident. The press finds the line and the line refuses it, so the
// chart gets the press and pans, and the stop stays where the server holds it.
func TestMT5ShutStopTakesNoPress(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry != nil {
		t.Fatalf("a shut stop was taken: %+v", s.StopCarry)
	}
	// The press is the chart's, which is what a press on the market is: the
	// line it found is a line that refused it.
	if a.drag != dragChart {
		t.Fatalf("the press on a shut stop did %v, want the chart panned", a.drag)
	}
	shot(t, tt, "mt5-stop-locked")
	tt.MoveTo(testPoint(x, y+40))
	tt.Release(testPoint(x, y+40))
	if s.Writing {
		t.Fatal("a press on a shut stop sent something")
	}
	for _, lv := range a.mt5PosStops() {
		if lv.Which == mt5StopSL && math.Abs(lv.Price-p.SL) > 1e-9 {
			t.Fatalf("a shut stop moved to %v, want %v", lv.Price, p.SL)
		}
	}
}

// The lock is on the tag and only on the tag: it is there for the pointer that
// reads the line, and gone with it. A padlock printed on every tag all the time
// would be a row of padlocks across the market.
func TestMT5StopLockIsShownByReadingTheTag(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	m := a.mapper()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	tt.MoveTo(testPoint(m.w-300+a.bounds.X, a.plotH/2))
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(shut); ok {
		t.Fatalf("the lock is shown with the pointer away from the tag: %v", tt.Texts())
	}
	tagText := lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits))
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
	shot(t, tt, "mt5-stop-lock-shown")
	// Away again: the lock goes with the pointer.
	tt.MoveTo(testPoint(m.w-300+a.bounds.X, a.plotH/2))
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(shut); ok {
		t.Fatal("the lock stayed after the pointer left the tag")
	}
}

// Pressing the padlock opens the line, and only then does a press take it: the
// gesture is read the line, unlock it, drag it, and putting it down locks it
// again without being asked.
func TestMT5StopLockOpensOnItsTagAndTakesThePress(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	open := lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")
	tagText := lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits))
	r, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the stop's tag, %q, is not drawn", tagText)
	}
	// The pointer on the tag is what puts the padlock there to be pressed.
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	if s.StopLock.Ticket != 0 {
		t.Fatalf("reading the tag opened the lock: %+v", s.StopLock)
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
	if !s.StopLock.holds(p.Ticket, mt5StopSL) {
		t.Fatalf("the padlock did not open the stop: %+v", s.StopLock)
	}
	if _, ok := tt.Find(open); !ok {
		t.Fatalf("the open lock does not say it is open: %v", tt.Texts())
	}
	shot(t, tt, "mt5-stop-lock-open")
	// The line is the pointer's now, and the drag that takes it is the drag
	// that sends it.
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL {
		t.Fatalf("an open stop took no press: %+v", s.StopCarry)
	}
	tt.MoveTo(testPoint(x, y+40))
	tt.Release(testPoint(x, y+40))
	if s.StopCarry != nil {
		t.Fatal("letting go left the stop in hand")
	}
	if !s.Writing {
		t.Fatal("the dragged stop was not sent")
	}
	// 落线自动上锁: the line put down is the line locked again.
	if s.StopLock.Ticket != 0 {
		t.Fatalf("the lock stayed open after the line was put down: %+v", s.StopLock)
	}
	tt.Press(testPoint(x, y+40), 0)
	if s.StopCarry != nil {
		t.Fatalf("a stop put down took a press again: %+v", s.StopCarry)
	}
	tt.Release(testPoint(x, y+40))
}

// The lock is per line, never per position: a stop and its target are a key
// apart on the chart and a hand apart in what moving them costs, so opening
// one says nothing about the other.
func TestMT5StopLockHoldsOnlyItsOwnLine(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	x, y := m.w*0.3+a.bounds.X, m.y(p.TP)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry != nil {
		t.Fatalf("the target was taken by the stop's lock: %+v", s.StopCarry)
	}
	tt.Release(testPoint(x, y))
	// A press on another line does not shut the lock either: an open lock is
	// the trader's until the clock takes it, and the press that finds another
	// line is the press that pans.
	if !s.StopLock.holds(p.Ticket, mt5StopSL) {
		t.Fatalf("a press on the other line shut the lock: %+v", s.StopLock)
	}
	// Its own line is the one its own lock takes.
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	y = m.y(p.SL) + a.bounds.Y
	tt.Advance(time.Second)
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL {
		t.Fatalf("the stop's own lock did not let the press through: %+v", s.StopCarry)
	}
	tt.Release(testPoint(x, y))
}

// A lock outlives the pointer leaving the tag: unlocking is the first half of a
// drag, and the walk from the tag down to the line is the second. A lock shut
// on the way folds the tag back and takes the line with it, so the trader opens
// it again — several times for one drag.
func TestMT5StopLockOutlivesThePointerLeaving(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	m := a.mapper()
	tagText := lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits))
	r, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the stop's tag, %q, is not drawn", tagText)
	}
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Frame()
	tt.Frame()
	// Off the tag, onto the line it names: still the line's.
	tt.MoveTo(testPoint(m.w-300+a.bounds.X, a.plotH/2))
	tt.Frame()
	tt.Frame()
	if !s.StopLock.holds(p.Ticket, mt5StopSL) {
		t.Fatalf("the lock shut with the pointer off the tag: %+v", s.StopLock)
	}
	if _, ok := tt.Find(lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")); !ok {
		t.Fatalf("the tag folded back with its lock still open: %v", tt.Texts())
	}
	// And the line is still the pointer's press.
	tt.Advance(time.Second)
	x, y := m.w*0.35+a.bounds.X, m.y(p.SL)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopSL {
		t.Fatalf("the line opened away from the tag took no press: %+v", s.StopCarry)
	}
	tt.Release(testPoint(x, y))
}

// A lock left alone shuts itself. A drag takes seconds, so the clock is a
// backstop rather than the rule: what holds a lock is the pointer reading the
// tag, and a line left open with the mouse resting would stand open all
// morning.
func TestMT5StopLockShutsWhenItIsLeftAlone(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	s.StopLock.At = time.Now().Add(-mt5LineUnlockFor - time.Second)
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if s.StopLock.Ticket != 0 {
		t.Fatalf("a lock left alone for %v is still open: %+v", mt5LineUnlockFor, s.StopLock)
	}
}

// Reading the tag is what keeps a lock open: the clock runs from the last
// frame that found the pointer on it, so a trader reading a price does not
// have the lock shut under the hand.
func TestMT5StopLockIsHeldByThePointerOnTheTag(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	m := a.mapper()
	tagText := lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits))
	r, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the stop's tag, %q, is not drawn", tagText)
	}
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	tt.Frame()
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	// Wound back past the clock, the frame that reads the tag puts it right.
	s.StopLock.At = time.Now().Add(-mt5LineUnlockFor - time.Second)
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if !s.StopLock.holds(p.Ticket, mt5StopSL) {
		t.Fatalf("the pointer on the tag did not hold its lock: %+v", s.StopLock)
	}
	// And the press it was opened for is the press that takes the line.
	tt.Advance(time.Second)
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil {
		t.Fatal("a held lock did not let the press through")
	}
	tt.Release(testPoint(x, y))
}

// The press of a hand is not a click the tester can hand over whole: the
// button goes down, a frame is built with the pointer a button held down and
// no longer a pointer on a tag — the padlock is drawn only while it is on the
// tag — and the button comes up on a tag that no longer holds it. Read as a
// button, the lock answers nothing, which is what a hand that presses it sees.
func TestMT5StopLockTakesThePressItIsDrawnUnder(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	shut := lang.T("解锁：按下这把锁，之后才能拖动这条线")
	tagText := lang.F("%s #%d %s", lang.T("止损"), p.Ticket, mt5PriceText(p.SL, s.Spec.Digits))
	tag, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the stop's tag, %q, is not drawn", tagText)
	}
	tt.MoveTo(testPoint(tag.X+tag.W/2, tag.Y+tag.H/2))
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
	if !s.StopLock.holds(p.Ticket, mt5StopSL) {
		t.Fatalf("the press on the padlock did not open the stop: %+v", s.StopLock)
	}
}

// A stop's tag the column stepped aside from its line is a handle all the same:
// the press on the number takes the line it names, wherever the line itself has
// ended up. The stops have had that second handle from the start — this is what
// says so for a tag that no longer stands on its own price.
func TestMT5ASteppedAsideStopTagTakesItsLine(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	m := a.mapper()
	s.Spec.StopsLevel = 0
	// The target eight pixels under the stop: the two tags cannot both stand on
	// their own lines, and the later one is stepped aside.
	tp := mt5LinePrice(s.Spec, m.sc.at(m.y(p.SL)+8, m.ax))
	s.Positions[0].TP = tp
	a.publishUI()
	tt.Frame()
	tt.Frame()
	tagText := lang.F("%s #%d %s", lang.T("止盈"), p.Ticket, mt5PriceText(tp, s.Spec.Digits))
	tag, ok := tt.Find(tagText)
	if !ok {
		t.Fatalf("the target's tag, %q, is not drawn: %v", tagText, tt.Texts())
	}
	// The tag is the fixture only if it really was stepped aside: a press on it
	// must be further from the price than the line's own reach.
	if d := tag.Y + tag.H/2 - (m.y(tp) + a.bounds.Y); math.Abs(float64(d)) <= hitTolerance {
		t.Fatalf("the two tags both stand on their own lines (%v pixels apart): nothing was stepped aside", d)
	}
	mt5TestStopOpen(t, a, p.Ticket, mt5StopTP)
	x, y := tag.X+tag.W*0.7, tag.Y+tag.H/2
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	if s.StopCarry == nil || s.StopCarry.Which != mt5StopTP {
		t.Fatalf("a press on the stepped-aside tag took %+v", s.StopCarry)
	}
	tt.Release(testPoint(x, y))
}

// A pill is not shut by a read that found nothing: the column the pointer is
// read against is the last paint's, and a build landing between a move and the
// paint under it drops the pill's box for that frame (mt5DropPointerBoxes).
// Read as a hand that has gone, the pill was built collapsed, and built the
// frame after with its buttons — the pill shimmered under a pointer that never
// moved, once for every read the market sent.
func TestMT5PillIsNotShutByAReadThatFoundNothing(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	hoverPill(t, tt, a)
	if s.HoverPill != p.Ticket {
		t.Fatalf("the pointer on the pill named %d, want #%d", s.HoverPill, p.Ticket)
	}
	key := fmt.Sprintf("mt5-pill-%d", p.Ticket)
	if _, ok := a.mt5Boxes[key]; !ok {
		t.Fatalf("the pill painted no box to read the pointer against")
	}
	// The box goes, the pointer does not: the read that follows must leave
	// the pill as it is.
	delete(a.mt5Boxes, key)
	a.mt5UpdateHover()
	tt.Frame()
	if s.HoverPill != p.Ticket {
		t.Fatalf("the pill was shut by a read that found no box: %d", s.HoverPill)
	}
	if !tt.HasText(lang.F("平仓 #%d", p.Ticket)) {
		t.Fatal("the pill was built collapsed under a pointer that is still on it")
	}
	// And a pointer that has walked off it still shuts it.
	tt.MoveTo(testPoint(chartLeft(a)+a.plotW-60, a.bounds.Y+a.plotH/2))
	tt.Frame()
	tt.Frame()
	if s.HoverPill != 0 {
		t.Fatalf("a pill is still named with the pointer off it: %d", s.HoverPill)
	}
}

// A second chart of a layout builds the same overlay and lays none of it out,
// and it must not take the pill's hover away from the chart the bar stands on.
// The hover is one figure for the whole app, and cleared by every cell that
// drew nothing it was the pointer on: a cell cleared it on every build, so the
// pill under a hand that never moved was built collapsed once per read of the
// terminal — the strip opened and shut for as long as the pointer rested on it.
func TestMT5SecondChartDoesNotShutThePillsHover(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	a.set.Layout = "2v"
	other := newCell(a.cells[0].saved(), a.set.Chart)
	other.symbol = "BTCUSDT"
	other.bars = a.bars
	a.cells = append(a.cells, other)
	a.spawn = func(func()) {}
	a.setActive(0)
	tt.Frame()
	tt.Frame()

	s := a.mt5View()
	pill, ok := tt.Find(lang.F("#%d %s %s", p.Ticket, lang.T("多"), mt5Num(p.Volume)))
	if !ok {
		t.Fatalf("no pill on the chart the bar stands on: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(pill.X+pill.W/2, pill.Y+pill.H/2))
	tt.Frame()
	tt.Frame()
	closing := lang.F("平仓 #%d", p.Ticket)
	if s.HoverPill != p.Ticket || !tt.HasText(closing) {
		t.Fatalf("the pointer on the pill named %d and offered %v", s.HoverPill, tt.Texts())
	}
	// The terminal's read lands with the hand still on the pill, and the other
	// chart builds the overlay to lay nothing out.
	for i := 0; i < 20; i++ {
		a.post(func() {})
		tt.Frame()
		if s.HoverPill != p.Ticket {
			t.Fatalf("read %d shut the pill: %d", i, s.HoverPill)
		}
		if !tt.HasText(closing) {
			t.Fatalf("read %d took the pill's actions away: %v", i, tt.Texts())
		}
	}
}

// The chart is drawn straight into the window while it is dragged and into a
// layer of its own while it is at rest, and that layer counts from its own top
// rather than from the window's. A tag placed against the window stood a
// chart's height above its line in the layer: it sat on the line while a
// button was held down and jumped off it as soon as it came up.
func TestMT5TagsFollowTheirLinesInTheChartLayer(t *testing.T) {
	for _, layer := range []bool{false, true} {
		name := "straight"
		if layer {
			name = "layer"
		}
		t.Run(name, func(t *testing.T) {
			testChartCanvas = layer
			defer func() { testChartCanvas = false }()
			a, tt, _ := mt5TestStopLines(t)
			defer tt.Close()
			if layer && a.renderState().paints == 0 {
				t.Fatal("the chart was never drawn into its layer")
			}
			m := a.mapper()
			s := a.mt5View()
			seen := 0
			for _, lv := range s.Levels {
				if lv.Off != 0 {
					continue
				}
				seen++
				if want := m.y(lv.Price) - 11; math.Abs(float64(lv.Y-want)) > 0.5 {
					t.Fatalf("the pill of #%d stands at %v, its line at %v", lv.Ticket, lv.Y, want+11)
				}
			}
			for _, lv := range s.StopLevels {
				if lv.Off != 0 {
					continue
				}
				seen++
				if want := m.y(lv.Price) - 11; math.Abs(float64(lv.Y-want)) > 0.5 {
					t.Fatalf("stop #%d %d stands at %v, its line at %v", lv.Ticket, lv.Which, lv.Y, want+11)
				}
			}
			if seen < 2 {
				t.Fatalf("%d of the position's lines reached the pane, want the pill and both stops", seen)
			}
		})
	}
}

// 拖拽中的止损线每一帧都要跟着手走：价格写进状态之后要有帧把它画出来，否则
// 线停在终端上一次读取的位置上，一秒跳一次；而标签要站在线上，不能为了给旁边
// 的信息条让位而一格一格地跳，那是另一种抖动。
func TestMT5StopLineFollowsTheHandFrameByFrame(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt, p := mt5TestStopLines(t)
	defer tt.Close()
	s := a.mt5View()
	s.Spec.StopsLevel = 0
	a.publishUI()
	tt.Frame()
	tt.Frame()
	state := a.renderState()
	if !state.active {
		t.Fatal("图表的保留层没有启用")
	}
	m := a.mapper()
	x, y := m.w*0.3+a.bounds.X, m.y(p.SL)+a.bounds.Y
	mt5TestStopOpen(t, a, p.Ticket, mt5StopSL)
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	key := fmt.Sprintf("mt5-stop-%d-%d", p.Ticket, mt5StopSL)
	last, paints := float32(-1), state.paints
	for i := 1; i <= 8; i++ {
		tt.MoveTo(testPoint(x, y+float32(i*7)))
		tt.Frame()
		painted := paints != state.paints
		paints = state.paints
		if !painted {
			t.Fatalf("第 %d 次移动之后基图没有重画：手上的止损是 %v，画上的是上一次的 %v",
				i, s.StopCarry.Price, s.StopLevels[0].Price)
		}
		var lv mt5PosStop
		for _, q := range s.StopLevels {
			if q.Which == mt5StopSL {
				lv = q
			}
		}
		if !closeEnough(lv.Price, s.StopCarry.Price) {
			t.Fatalf("画上的止损在 %v，手上的是 %v", lv.Price, s.StopCarry.Price)
		}
		line, ok := s.mt5LineOf(mt5LineStop, key)
		if !ok || line.TagY < 0 {
			t.Fatalf("第 %d 次移动之后这条线没有标签", i)
		}
		if math.Abs(float64(line.TagY-line.Y)) > 0.5 {
			t.Fatalf("第 %d 次移动：标签站在 %v，线在 %v —— 标签给旁边的信息条让位了", i, line.TagY, line.Y)
		}
		if last >= 0 && line.TagY <= last {
			t.Fatalf("第 %d 次移动：线一直往下拖，标签却从 %v 跳到 %v", i, last, line.TagY)
		}
		last = line.TagY
	}
	tt.Release(testPoint(x, y+56))
}
