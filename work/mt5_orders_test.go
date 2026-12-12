package main

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestOrders puts two waiting orders on the chart's market: a buy limit
// under the price with both stops, and a sell stop over it with none.
func mt5TestOrders(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	s.OrderLevels = nil
	a.publishUI()
	s.Orders = []mt5trade.Order{
		{Ticket: 776300001, Symbol: "XAUUSD", Side: mt5trade.Buy, Kind: mt5trade.Limit,
			Volume: 0.20, Price: mid - 2.00, SL: mid - 100.00, TP: mid + 100.00,
			SetupTime: 1_765_000_000_000},
		{Ticket: 776300002, Symbol: "XAUUSD", Side: mt5trade.Sell, Kind: mt5trade.Stop,
			Volume: 0.10, Price: mid + 3.00, SetupTime: 1_765_000_100_000},
	}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	return a, tt
}

// Each waiting order is a line with a tag on it: its side, kind, size, price
// and ticket, the ✕ that cancels it, and the stop and target the server holds
// for it.
func TestMT5OrdersAreDrawnWithTheirStops(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	if len(s.OrderLevels) != 2 {
		t.Fatalf("%d order lines were drawn, want 2", len(s.OrderLevels))
	}
	for _, want := range []string{
		lang.T("限价"), lang.T("止损单"),
		"#776300001", "#776300002",
		mt5PriceText(s.Spec.Bid-2.00, s.Spec.Digits),
		lang.F("%s %s", lang.T("止损"), mt5PriceText(s.Spec.Bid-100.00, s.Spec.Digits)),
		lang.F("%s %s", lang.T("止盈"), mt5PriceText(s.Spec.Bid+100.00, s.Spec.Digits)),
	} {
		if !tt.HasText(want) {
			t.Fatalf("%q is not on the chart: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "mt5-order-tags")
}

// The ✕ asks twice, on the tag where the order is drawn: the first press
// arms it, the second takes the order off the book.
func TestMT5OrderCancelAsksTwice(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	first, ok := tt.Find(lang.F("撤单 #%d（点两次）", 776300001))
	if !ok {
		t.Fatalf("no cancel on the first order: %v", tt.Texts())
	}
	clickAt(tt, first)
	if s.OrderArm != 776300001 {
		t.Fatalf("the first press did not arm the cancel: %d", s.OrderArm)
	}
	if s.Writing {
		t.Fatal("one press cancelled the order")
	}
	second, ok := tt.Find(lang.F("再点一次：撤单 #%d", 776300001))
	if !ok {
		t.Fatalf("the armed cancel does not say so: %v", tt.Texts())
	}
	clickAt(tt, second)
	if !s.Writing {
		t.Fatal("the second press did not cancel the order")
	}
	if want := lang.F("正在撤单 #%d…", 776300001); s.Message != want {
		t.Fatalf("the tag says %q, want %q", s.Message, want)
	}
}

// A waiting order's stop is a line on the chart: press it, carry it, put it
// down, and the modify goes out. What it was put back at sends nothing.
func TestMT5OrderStopsAreDragged(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	o := s.Orders[0]
	y := a.mapper().y(o.SL) + a.bounds.Y
	tt.MoveTo(testPoint(400, y))
	// A press that does not travel is a click: the line is read, nothing is
	// carried, and the server is not asked to modify anything.
	tt.Press(testPoint(400, y), 0)
	tt.Release(testPoint(400, y))
	if s.OrderCarry != nil || s.Writing {
		t.Fatalf("a click on the stop carried or sent it: %+v", s.OrderCarry)
	}
	tt.Press(testPoint(400, y), 0)
	if s.OrderCarry == nil || s.OrderCarry.Ticket != o.Ticket || s.OrderCarry.Which != mt5StopSL {
		t.Fatalf("the stop was not taken: %+v", s.OrderCarry)
	}
	// A buy's stop lives under its price: dragged further down it stays on
	// the side it belongs.
	mt5TestFollowedByAFrame(t, a, tt, "an order's stop dragged with the button down", func() {
		tt.MoveTo(testPoint(400, y+60))
	})
	tt.Release(testPoint(400, y+60))
	if s.OrderCarry != nil {
		t.Fatal("letting go did not put the stop down")
	}
	if !s.Writing {
		t.Fatalf("dropping the stop sent nothing: %v", s.Message)
	}
	if !strings.Contains(s.Message, "正在改") {
		t.Fatalf("the tag says %q", s.Message)
	}
}

// A short's protective prices are reached by the ask, and the chart draws the
// bid, so the price the terminal holds is a spread over the line the chart
// shows. Drawn raw, a short's stop would sit a spread above where it takes the
// order out and say the wrong number; sent raw, it would take the order out a
// spread early — so the line is drawn a spread down and sent a spread up.
func TestMT5SellOrderStopsCrossTheSpread(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	spread := mt5LineSpread(s.Spec)
	if spread <= 0 {
		t.Fatal("the fixture has no spread, so nothing can be seen to move")
	}
	o := s.Orders[1]
	if o.Side != mt5trade.Sell {
		t.Fatalf("the second order is a %v, want a sell", o.Side)
	}
	// The terminal holds the stop this far over the quote; the chart is to
	// show it a spread lower, which is where the ask reaches it.
	o.SL = mt5LinePrice(s.Spec, s.Spec.Bid+5.00)
	s.Orders = append([]mt5trade.Order{s.Orders[0]}, o)
	a.publishUI()
	held, drawn := o.SL, mt5LinePrice(s.Spec, o.SL-spread)
	tt.Frame()
	tt.Frame()
	if sl, tp := mt5OrderStops(s.Spec, o); sl != drawn || tp != 0 {
		t.Fatalf("the lines are %v/%v, want %v/none", sl, tp, drawn)
	}
	if !tt.HasText(lang.F("%s %s", lang.T("止损"), mt5PriceText(drawn, s.Spec.Digits))) {
		t.Fatalf("the chip does not read the drawn stop %v: %v", drawn, tt.Texts())
	}
	if tt.HasText(lang.F("%s %s", lang.T("止损"), mt5PriceText(held, s.Spec.Digits))) {
		t.Fatalf("the chip reads the held stop %v, which is not where the line is", held)
	}

	// Dragging the line and letting it go sends the price the server acts on:
	// the line where it was put down, carried up by the spread, so the stop
	// the terminal ends up holding is the one drawn and not one a spread early.
	moved := mt5LinePrice(s.Spec, drawn-1.00)
	wsl, wtp := mt5OrderStopsWire(s.Spec, o.Side, moved, 0)
	if want := mt5LinePrice(s.Spec, moved+spread); wsl != want {
		t.Fatalf("the stop is sent at %v, want %v: the line plus the spread", wsl, want)
	}
	if wtp != 0 {
		t.Fatalf("a target nobody set is sent as %v", wtp)
	}

	// And the drag itself goes through that pair: a line put down is sent, a
	// line put back where it was is not.
	s.OrderCarry = &mt5OrderStopCarry{
		Ticket: o.Ticket, Which: mt5StopSL, Price: moved, From: drawn, Symbol: o.Symbol,
	}
	a.publishUI()
	a.mt5OrderStopCommit()
	if !s.Writing {
		t.Fatalf("dropping the stop sent nothing: %v", s.Message)
	}
}

// Taking a stop off an order is one modify with nought on that side, and a
// chip with no line starts one that is drawn and then sent.
func TestMT5OrderStopsAreClearedAndStarted(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	if x, ok := tt.Find(lang.F("清掉%s", lang.T("止损"))); !ok {
		t.Fatalf("no clear on the stop: %v", tt.Texts())
	} else {
		clickAt(tt, x)
	}
	if !s.Writing {
		t.Fatal("clearing the stop sent nothing")
	}
	if want := lang.F("正在改 #%d 的止损止盈…", 776300001); s.Message != want {
		t.Fatalf("the tag says %q, want %q", s.Message, want)
	}
	s.Writing = false
	a.publishUI()

	// The second order carries no stops: its chip draws one from nothing.
	if x, ok := tt.Find(lang.F("画一条%s线：点一下图表放下", lang.T("止盈"))); !ok {
		t.Fatalf("no empty target chip: %v", tt.Texts())
	} else {
		clickAt(tt, x)
	}
	if s.OrderCarry == nil || !s.OrderCarry.Fresh || s.OrderCarry.Ticket != 776300002 {
		t.Fatalf("the chip did not put a fresh line in hand: %+v", s.OrderCarry)
	}
	y := a.mapper().y(s.OrderCarry.Price) + a.bounds.Y
	tt.Press(testPoint(400, y), 0)
	tt.Release(testPoint(400, y))
	if !s.Writing {
		t.Fatal("standing the fresh line sent nothing")
	}
}

// The book is read with every follow; the tag is on the chart without any
// panel being opened.
func TestMT5TheBookIsReadAndDrawn(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	r := mt5TestReader()
	r.ords = []mt5trade.Order{{Ticket: 776300009, Symbol: "XAUUSD", Side: mt5trade.Buy,
		Kind: mt5trade.Limit, Volume: 0.10, Price: mid - 2, SetupTime: 1_765_000_000_000}}

	mt5FollowRead(a, r, context.Background())
	if r.ordAsked != 1 {
		t.Fatalf("the book was not read: asked %d", r.ordAsked)
	}
	if len(s.Orders) != 1 || s.Orders[0].Ticket != 776300009 {
		t.Fatalf("the book did not land: %+v", s.Orders)
	}
	tt.Frame()
	tt.Frame()
	if len(s.OrderLevels) != 1 || s.OrderLevels[0].Off != 0 {
		t.Fatalf("the order is not drawn: %+v", s.OrderLevels)
	}
	if !tt.HasText(lang.T("限价")) || !tt.HasText(mt5Num(0.10)) {
		t.Fatalf("the order's tag is not on the chart: %v", tt.Texts())
	}
}

// The tags and chips speak English with no Chinese left in them.
func TestMT5OrdersSpeakEnglish(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	_, tt := mt5TestOrders(t)
	tt.Frame()
	for _, text := range tt.Texts() {
		if han(text) {
			t.Errorf("English order tags showed Chinese: %q", text)
		}
	}
}

// An order's tag takes the pointer itself — a press on it is not a press on the
// chart — so the chart never hears the hand that is on one. What does hear it
// is the tag's own hover, and it has to: the terminal reads itself once a
// second, and a tag built again by that read is a tag whose buttons are new
// elements. The one under the hand blinks as it is made anew, and a press taken
// in one build is a press the release never finds.
func TestMT5AnOrderTagWaitsForTheHandOnIt(t *testing.T) {
	a, tt := mt5TestOrders(t)
	x, ok := tt.Find(lang.F("撤单 #%d（点两次）", 776300001))
	if !ok {
		t.Fatalf("no ✕ on the order's tag: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(x.X+x.W/2, x.Y+x.H/2))
	tt.Frame()
	if !a.mt5PointerOnTags() {
		t.Fatal("the pointer on an order's tag is not the pointer on a tag")
	}
	built := a.mt5Tags.Get()
	// The read the follow makes, landing between two frames.
	a.refreshMT5View()
	tt.Frame()
	if got := a.mt5Tags.Get(); got != built {
		t.Fatalf("a read built the tag under the hand again: %d -> %d", built, got)
	}
}

// The armed ✕ says the next press cancels, and it says it on the element the
// first press was taken in. A tag built again while the pointer rests on it is
// a tag made anew under a hand that is still there: it shimmers, and the press
// that follows lands on the tag that replaced it.
func TestMT5TheArmedOrderTagHoldsStillUnderTheHand(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	first, ok := tt.Find(lang.F("撤单 #%d（点两次）", 776300001))
	if !ok {
		t.Fatalf("no cancel on the first order: %v", tt.Texts())
	}
	clickAt(tt, first)
	if s.OrderArm != 776300001 {
		t.Fatalf("the first press did not arm the cancel: %d", s.OrderArm)
	}
	built := a.mt5Tags.Get()
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if got := a.mt5Tags.Get(); got != built {
		t.Fatalf("the armed tag was built again %d times under the hand", got-built)
	}
	second, ok := tt.Find(lang.F("再点一次：撤单 #%d", 776300001))
	if !ok {
		t.Fatalf("the armed cancel is gone from under the pointer: %v", tt.Texts())
	}
	clickAt(tt, second)
	if !s.Writing {
		t.Fatal("the second press did not cancel the order")
	}
}

// The ✕ on an order's stop is pressed by a hand, not by a frame: it goes down,
// frames pass while the panel reads the terminal, and it comes up. A tag built
// again in one of them is a button the release never reaches, and the stop the
// trader cleared is still on the server.
func TestMT5ClearingAnOrdersStopTakesTheHandsTime(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	x, ok := tt.Find(lang.F("清掉%s", lang.T("止损")))
	if !ok {
		t.Fatalf("no ✕ on the stop: %v", tt.Texts())
	}
	c := testPoint(x.X+x.W/2, x.Y+x.H/2)
	tt.MoveTo(c)
	tt.Frame()
	tt.Press(c, 0)
	// A hand rests on a button for a frame or two, and the panel reads the
	// terminal while it does.
	a.refreshMT5View()
	tt.Frame()
	tt.Frame()
	tt.Release(c)
	tt.Frame()
	tt.Frame()
	if !s.Writing {
		t.Fatalf("the ✕ did nothing with the hand held on it: %q", s.Message)
	}
	if want := lang.F("正在改 #%d 的止损止盈…", 776300001); s.Message != want {
		t.Fatalf("the tag says %q, want %q", s.Message, want)
	}
}

// A waiting order is filled at its own price, not at the quote, so its stop and
// target are judged against that price: a stop on the side the order's price
// needs, and never nearer than the market's least distance. One rule, asked
// while the line is carried (mt5PaintCarryHint) and again when it is let go of.
func TestMT5AnOrdersStopIsJudgedAgainstItsOwnPrice(t *testing.T) {
	a, _ := mt5TestOrders(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 50 // half a dollar of gold
	a.publishUI()

	buy := mt5trade.Order{Ticket: 1, Symbol: "XAUUSD", Side: mt5trade.Buy,
		Kind: mt5trade.Limit, Volume: 0.10, Price: 3780.00}
	sell := buy
	sell.Side, sell.Price = mt5trade.Sell, 3790.00

	sl, tp := lang.T("止损"), lang.T("止盈")
	over := func(name string, o mt5trade.Order) string {
		return lang.F("%s 要高于挂单价 %s", name, mt5PriceText(o.Price, s.Spec.Digits))
	}
	under := func(name string, o mt5trade.Order) string {
		return lang.F("%s 要低于挂单价 %s", name, mt5PriceText(o.Price, s.Spec.Digits))
	}
	near := func(name string) string { return lang.F("%s 离挂单价不足 %d 点", name, s.Spec.StopsLevel) }

	for _, c := range []struct {
		why   string
		o     mt5trade.Order
		which int
		price float64
		want  string
	}{
		{why: "a buy's stop under its price", o: buy, which: mt5StopSL, price: 3779.00},
		{why: "a buy's stop over its price", o: buy, which: mt5StopSL, price: 3781.00, want: under(sl, buy)},
		{why: "a buy's stop on its price", o: buy, which: mt5StopSL, price: 3780.00, want: under(sl, buy)},
		{why: "a buy's stop too near", o: buy, which: mt5StopSL, price: 3779.60, want: near(sl)},
		{why: "a buy's target over its price", o: buy, which: mt5StopTP, price: 3781.00},
		{why: "a buy's target under its price", o: buy, which: mt5StopTP, price: 3779.00, want: over(tp, buy)},
		{why: "a buy's target too near", o: buy, which: mt5StopTP, price: 3780.40, want: near(tp)},
		{why: "a sell's stop over its price", o: sell, which: mt5StopSL, price: 3791.00},
		{why: "a sell's stop under its price", o: sell, which: mt5StopSL, price: 3789.00, want: over(sl, sell)},
		{why: "a sell's stop too near", o: sell, which: mt5StopSL, price: 3790.40, want: near(sl)},
		{why: "a sell's target under its price", o: sell, which: mt5StopTP, price: 3789.00},
		{why: "a sell's target over its price", o: sell, which: mt5StopTP, price: 3791.00, want: under(tp, sell)},
		{why: "no price at all", o: buy, which: mt5StopSL, price: 0},
		{why: "an order with no price", o: mt5trade.Order{Side: mt5trade.Buy}, which: mt5StopSL, price: 3781.00},
	} {
		if got := a.mt5OrderStopWhy(c.o, c.which, c.price); got != c.want {
			t.Errorf("%s: said %q, want %q", c.why, got, c.want)
		}
	}
}

// A stop dragged to the wrong side and let go of is not sent, the line goes
// back to the price the server holds, and the panel says why in the order's own
// terms — the price it is drawn against, not the quote.
func TestMT5AStopDroppedOnTheWrongSideIsNotSent(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	o := s.Orders[0] // a buy limit, its stop under it
	sl, _ := mt5OrderStops(s.Spec, o)
	m := a.mapper()
	y0 := m.y(sl) + a.bounds.Y
	tt.MoveTo(testPoint(400, y0))
	tt.Frame()
	tt.Press(testPoint(400, y0), 0)
	bad := o.Price + 1.00 // over the order's price, where a buy's stop may not be
	tt.MoveTo(testPoint(400, m.y(bad)+a.bounds.Y))
	tt.Frame()
	if s.OrderCarry == nil || s.OrderCarry.Ticket != o.Ticket {
		t.Fatalf("the drag did not take the stop: %+v", s.OrderCarry)
	}
	tt.Release(testPoint(400, m.y(bad)+a.bounds.Y))
	tt.Frame()
	tt.Frame()
	if s.Writing {
		t.Fatalf("a stop on the wrong side was sent: %q", s.Message)
	}
	if want := lang.F("%s 要低于挂单价 %s", lang.T("止损"), mt5PriceText(o.Price, s.Spec.Digits)); s.Message != want {
		t.Fatalf("the panel says %q, want %q", s.Message, want)
	}
	if got, _ := mt5OrderStops(s.Spec, o); got != sl {
		t.Fatalf("the order's stop is now at %.2f, want it still at %.2f", got, sl)
	}
	if s.OrderCarry != nil {
		t.Fatalf("the refused line is still in the hand: %+v", s.OrderCarry)
	}
}

// A line drawn from nothing has no price to go back to, so one dropped where it
// may not stand stays in the hand that drew it, to be put somewhere it may go.
func TestMT5AFreshStopThatMayNotStandStaysInTheHand(t *testing.T) {
	a, tt := mt5TestOrders(t)
	s := a.mt5View()
	o := s.Orders[1] // a sell stop with neither of its two prices
	a.mt5OrderStopStart(o, mt5StopSL)
	if s.OrderCarry == nil || !s.OrderCarry.Fresh {
		t.Fatalf("the chip did not draw a line from nothing: %+v", s.OrderCarry)
	}
	s.OrderCarry.Price = o.Price - 1.00 // a sell's stop is above its price
	a.publishUI()
	a.mt5OrderStopCommit()
	if s.Writing {
		t.Fatalf("a stop on the wrong side was sent: %q", s.Message)
	}
	if s.OrderCarry == nil || s.OrderCarry.Ticket != o.Ticket {
		t.Fatalf("a line drawn from nothing was dropped: %+v", s.OrderCarry)
	}
	if want := lang.F("%s 要高于挂单价 %s", lang.T("止损"), mt5PriceText(o.Price, s.Spec.Digits)); s.Message != want {
		t.Fatalf("the panel says %q, want %q", s.Message, want)
	}
	// Put where it may go, the same line is sent.
	s.OrderCarry.Price = o.Price + 1.00
	a.mt5OrderStopCommit()
	tt.Frame()
	if !s.Writing {
		t.Fatalf("the line was not sent from the right side either: %q", s.Message)
	}
	if want := lang.F("正在改 #%d 的止损止盈…", o.Ticket); s.Message != want {
		t.Fatalf("the panel says %q, want %q", s.Message, want)
	}
}
