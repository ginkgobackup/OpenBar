package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// A line's price and side decide the order: beyond the quote it waits for the
// price to come to it (a stop), short of it it waits to be reached on the way
// back (a limit), and at the quote it is a market order and not a line at all.
func TestMT5PendLineKindFollowsSideAndPrice(t *testing.T) {
	sp := mt5trade.Spec{Symbol: "XAUUSD", Point: 0.01, Digits: 2, Bid: 2000.00, Ask: 2000.30, SpreadPoints: 30}
	for _, c := range []struct {
		side  mt5trade.Side
		price float64
		want  mt5trade.Kind
		ok    bool
		why   string
	}{
		{mt5trade.Buy, 2010.00, mt5trade.Stop, true, "a buy above the ask waits for the price to come up"},
		{mt5trade.Buy, 1990.00, mt5trade.Limit, true, "a buy below the ask waits for the price to come down"},
		{mt5trade.Sell, 1990.00, mt5trade.Stop, true, "a sell below the bid waits for the price to come down"},
		{mt5trade.Sell, 2010.00, mt5trade.Limit, true, "a sell above the bid waits for the price to come up"},
		{mt5trade.Buy, 2000.30, "", false, "at the ask: a market order"},
		{mt5trade.Sell, 2000.00, "", false, "at the bid: a market order"},
		{mt5trade.Buy, 2000.10, "", false, "inside the spread"},
		{mt5trade.Sell, 2000.20, "", false, "inside the spread"},
	} {
		got, ok := mt5PendLineKind(sp, c.side, c.price)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: kind %q ok %v, want %q %v", c.why, got, ok, c.want, c.ok)
		}
	}
}

// The request is the order the line says: the side chosen, the price it
// stands at, the kind those two make, and the panel's size.
func TestMT5PendLineRequestIsTheOrderTheLineSays(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5PendLine()
	if s.PendLine == nil {
		t.Fatalf("no line was drawn: %v", s.Message)
	}
	if s.PendLine.Side != mt5trade.Buy || s.PendLine.Price <= s.Spec.Ask {
		t.Fatalf("the line arrived as %+v, want a buy above the ask", s.PendLine)
	}
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	spread := mt5LineSpread(s.Spec)
	if spread <= 0 {
		t.Fatal("the fixture has no spread, so nothing can be seen to move")
	}
	// The line is drawn on the bid; the order it becomes waits on the ask.
	want := mt5LinePrice(s.Spec, s.PendLine.Price+spread)
	if req.Kind != mt5trade.Stop || req.Side != mt5trade.Buy || req.Price != want {
		t.Fatalf("the request is %+v, want a buy stop a spread over the line at %v", req, want)
	}
	if req.Volume != 0.01 || req.Symbol != "XAUUSD" {
		t.Fatalf("size %v of %q", req.Volume, req.Symbol)
	}

	// The same line on the sell side is a sell limit: it waits for the price
	// to come up to it.
	a.mt5PendLineSetSide(mt5trade.Sell)
	req, err = a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.Kind != mt5trade.Limit || req.Side != mt5trade.Sell {
		t.Fatalf("the request is %+v, want a sell limit", req)
	}

	// A line dragged to the quote is not an order: it would fill at once.
	s.PendLine.Price = s.Spec.Bid
	a.publishUI()
	if _, err := a.mt5PendLineRequest(); err == nil {
		t.Fatal("a line on the quote was taken for a pending order")
	}
}

// A line is drawn on the bid and sent on the side of the quote the server acts
// on: a buy's entry is carried a spread up to the ask, and a sell's stop and
// target are, because the ask is what reaches them. Sent as drawn, a buy would
// fill a spread before its line and a short's stop would take the position out
// a spread early — the tag would name one price and the terminal another.
func TestMT5PendLineCarriesItsPricesToTheSideTheServerActs(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	spread := mt5LineSpread(s.Spec)
	if spread <= 0 {
		t.Fatal("the fixture has no spread, so nothing can be seen to move")
	}
	a.toggleMT5PendLine()
	line := s.PendLine
	if line.Side != mt5trade.Buy {
		t.Fatalf("the line arrived as a %v, want a buy", line.Side)
	}
	line.SL = a.mt5PendLineStopPrice(line, mt5StopSL)
	line.TP = a.mt5PendLineStopPrice(line, mt5StopTP)
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if want := mt5LinePrice(s.Spec, line.Price+spread); req.Price != want {
		t.Fatalf("a buy is sent at %v, want %v: the line plus the spread", req.Price, want)
	}
	// A long is closed at the bid the chart draws, so its protective prices go
	// exactly where they were put down.
	if req.SL != line.SL || req.TP != line.TP {
		t.Fatalf("a long's stop and target moved: %v/%v, want %v/%v", req.SL, req.TP, line.SL, line.TP)
	}

	// The same line sold: it waits at the bid it stands on, and its stop and
	// target are reached by the ask, so those carry the spread.
	a.mt5PendLineSetSide(mt5trade.Sell)
	line = s.PendLine
	line.SL = a.mt5PendLineStopPrice(line, mt5StopSL)
	line.TP = a.mt5PendLineStopPrice(line, mt5StopTP)
	req, err = a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.Price != line.Price {
		t.Fatalf("a sell is sent at %v, want the line %v", req.Price, line.Price)
	}
	if want := mt5LinePrice(s.Spec, line.SL+spread); req.SL != want {
		t.Fatalf("a short's stop is sent at %v, want %v", req.SL, want)
	}
	if want := mt5LinePrice(s.Spec, line.TP+spread); req.TP != want {
		t.Fatalf("a short's target is sent at %v, want %v", req.TP, want)
	}

	// An order that carries neither carries none: a stop left empty must not
	// arrive at the server as the spread itself.
	line.SL, line.TP = 0, 0
	if req, err = a.mt5PendLineRequest(); err != nil {
		t.Fatal(err)
	}
	if req.SL != 0 || req.TP != 0 {
		t.Fatalf("a bare order carries %v/%v, want none", req.SL, req.TP)
	}
}

// The tag is the draft's face: the side, the kind the price makes, the size it
// would send, and the price the server will be told to wait at. Its button
// sends — a pending line is not asked about, because nothing fills on the
// press and the line comes off before the price ever arrives.
func TestMT5PendLineTagOffersTheOrder(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	// The line starts a share of the view away from the quote, so the quote
	// has to be where the chart is: a fixture whose bars and quotes are two
	// different markets puts the line off the pane.
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5PendLine()
	tt.Frame()
	tt.Frame()
	// Stand it where it arrived, as a trader would: nothing is sent on a line
	// still following the pointer.
	y := a.mapper().y(s.PendLine.Price) + a.bounds.Y
	tt.Press(testPoint(400, y), 0)
	tt.Release(testPoint(400, y))
	tt.Frame()
	tt.Frame()
	for _, want := range []string{
		lang.F("挂单 %s", mt5Num(0.01)),
		lang.T("止损单"),
		mt5PriceText(s.PendLine.Price, s.Spec.Digits),
	} {
		if !tt.HasText(want) {
			t.Fatalf("%q is not on the tag: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "mt5-pend-line")

	send, ok := tt.Find(lang.F("挂单 %s", mt5Num(0.01)))
	if !ok {
		t.Fatalf("no send on the tag: %v", tt.Texts())
	}
	clickAt(tt, send)
	if s.Pending != nil {
		t.Fatalf("the tag opened a confirmation for a pending order: %+v", *s.Pending)
	}
	if !s.Writing {
		t.Fatalf("the tag did not send the order: %q", s.Message)
	}
	// The dialog is the bar's. A trader who drew a line and pressed its tag
	// has named this price twice already.
	if tt.HasText(lang.T("确认 MT5 下单")) {
		t.Fatal("a dialog was drawn for an order that asks nothing")
	}
}

// A buy waits at its line plus the spread, since the server acts on the other
// side of the quote. The tag says so on the price it sends: pressed, it sends
// without a dialog, and a price the trader has not read is a price they did
// not choose.
func TestMT5PendLineTagNamesThePriceTheServerGets(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5PendLine()
	tt.Frame()
	tt.Frame()
	y := a.mapper().y(s.PendLine.Price) + a.bounds.Y
	tt.Press(testPoint(400, y), 0)
	tt.Release(testPoint(400, y))
	tt.Frame()
	tt.Frame()
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	drawn := mt5LinePrice(s.Spec, s.PendLine.Price)
	if req.Price == drawn {
		t.Fatalf("the fixture sends a buy at %v, the price its line stands at", req.Price)
	}
	if want := "→ " + mt5PriceText(req.Price, s.Spec.Digits); !tt.HasText(want) {
		t.Fatalf("%q is not on the tag: %v", want, tt.Texts())
	}
	// A sell waits at the bid it stands on: there is no other price to name,
	// and a second one printed there would be a price nothing acts on.
	a.mt5PendLineSetSide(mt5trade.Sell)
	tt.Frame()
	tt.Frame()
	req, err = a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if want := "→ " + mt5PriceText(req.Price, s.Spec.Digits); tt.HasText(want) {
		t.Fatalf("a sell was given a second price: %v", tt.Texts())
	}
}

// The second confirmation is the bar's, and a pending line is not the bar's:
// with the switch on, the tag sends on the one press. A real account is not
// the line's business either — locked, it is refused rather than asked, since
// a dialog over a price the trader drew can only read the tag back to them.
func TestMT5PendLineSendsWithTheConfirmationOn(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Confirm = true
	a.publishUI()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5PendLine()
	tt.Frame()
	tt.Frame()
	y := a.mapper().y(s.PendLine.Price) + a.bounds.Y
	tt.Press(testPoint(400, y), 0)
	tt.Release(testPoint(400, y))
	tt.Frame()
	tt.Frame()
	send, ok := tt.Find(lang.F("挂单 %s", mt5Num(0.01)))
	if !ok {
		t.Fatalf("no send on the tag: %v", tt.Texts())
	}
	clickAt(tt, send)
	if s.Pending != nil || !s.Writing {
		t.Fatalf("with the confirmation on the tag asked: pending %+v, writing %v, %q", s.Pending, s.Writing, s.Message)
	}

	// The same press on an account that has not been unlocked: the tag is
	// disabled and its tooltip says why, so nothing is asked and nothing goes.
	s.Writing, s.Message = false, ""
	a.publishUI()
	s.Account.Demo = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	send, ok = tt.Find(lang.F("挂单 %s", mt5Num(0.01)))
	if !ok {
		t.Fatalf("no send on the tag of a real account: %v", tt.Texts())
	}
	clickAt(tt, send)
	if s.Pending != nil || s.Writing {
		t.Fatalf("a locked real account asked or sent: pending %+v, writing %v", s.Pending, s.Writing)
	}
}

// The tag's ✕ takes the draft off the chart and sends nothing.
func TestMT5PendLineDropsWithoutSending(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5PendLine()
	tt.Frame()
	tt.Frame()
	off, ok := tt.Find(lang.T("放弃挂单"))
	if !ok {
		t.Fatalf("no cancel on the tag: %v", tt.Texts())
	}
	clickAt(tt, off)
	if s.PendLine != nil {
		t.Fatal("the line stayed after being dropped")
	}
	if s.Writing || s.Pending != nil {
		t.Fatal("dropping the line sent something")
	}
}

// A line just drawn follows the pointer until a click stands it, and a stood
// line is moved by a drag: the press takes it, the pointer has to travel
// before it follows, and the release puts it down. A press alone moves nothing.
func TestMT5PendLineFollowsThePointerUntilStood(t *testing.T) {
	testChartCanvas = true
	defer func() { testChartCanvas = false }()
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5PendLine()
	tt.Frame()
	tt.Frame()
	l := s.PendLine
	if l == nil || !l.Held {
		t.Fatalf("a drawn line is not in the pointer's hand: %+v", l)
	}
	// It follows the pointer with no button down.
	start := l.Price
	mt5TestFollowedByAFrame(t, a, tt, "a draft following the pointer", func() {
		tt.MoveTo(testPoint(300, a.mapper().y(start)+a.bounds.Y-60))
	})
	if l.Price == start {
		t.Fatal("the line did not follow the pointer")
	}
	// Its tag stands on the line it is being drawn on, rather than stepping
	// aside from the tags drawn before it.
	if line, ok := s.mt5LineOf(mt5LinePend, "mt5-pend-line"); ok && !line.Hold {
		t.Fatal("the draft's tag is not held on its line")
	}
	// Nothing is sent while it is in the air, even from the keyboard.
	a.reviewMT5PendLine()
	if s.Pending != nil {
		t.Fatal("a line still following the pointer was sent")
	}
	// A press stands it where it is.
	y := a.mapper().y(l.Price) + a.bounds.Y
	tt.Press(testPoint(400, y), 0)
	tt.Release(testPoint(400, y))
	tt.Frame()
	if l.Held {
		t.Fatal("the press did not stand the line")
	}
	a.reviewMT5PendLine()
	if !s.Writing || s.Pending != nil {
		t.Fatalf("a stood line did not go out: pending %+v, %q", s.Pending, s.Message)
	}
	s.Writing, s.Message = false, ""
	a.publishUI()
	// A press on the stood line takes it, and pressing alone moves nothing:
	// the line is read by clicking on it.
	stood := l.Price
	tt.Press(testPoint(400, y), 0)
	if !l.holding() || l.Placing {
		t.Fatalf("a press on the stood line took %+v", l)
	}
	tt.Release(testPoint(400, y))
	tt.MoveTo(testPoint(400, y-60))
	if l.holding() {
		t.Fatal("a click left the line in the pointer's hand")
	}
	if !closeEnough(l.Price, stood) {
		t.Fatalf("a click moved the line to %v, want %v", l.Price, stood)
	}
	// The drag is the gesture: it follows while the button is down, and the
	// release stands it where it was left.
	tt.Press(testPoint(400, y), 0)
	tt.MoveTo(testPoint(400, y-60))
	if !l.holding() || closeEnough(l.Price, stood) {
		t.Fatalf("the drag did not carry the line: %+v", l)
	}
	want := mt5LinePrice(s.Spec, a.mapper().sc.at(y-60-a.bounds.Y, a.mapper().ax))
	tt.Release(testPoint(400, y-60))
	if l.holding() {
		t.Fatal("letting go left the line in the pointer's hand")
	}
	if !closeEnough(l.Price, want) {
		t.Fatalf("the line stands at %v, want the price it was let go at, %v", l.Price, want)
	}
	shot(t, tt, "mt5-pend-line-follow")
}

// A confirmation outlives the market under it: if the price has moved past
// the line, the kind the order was drawn as no longer holds and it is not
// sent as something else.
func TestMT5APendingOrderStopsHoldingWhenThePriceCrossesIt(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5PendLine()
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if why := a.mt5PendingStillFits(req); why != "" {
		t.Fatalf("a fresh order was refused: %s", why)
	}
	// The market rallies through the buy stop: the same price is now short of
	// the ask, which would make it a limit order.
	s.Spec.Bid, s.Spec.Ask = req.Price+1, req.Price+1.30
	a.publishUI()
	if why := a.mt5PendingStillFits(req); why == "" {
		t.Fatal("an order the market had passed was still about to be sent")
	}
}

// A stop and a target set on the draft are the order's own: the request
// carries them, and the server holds them from the moment it fills.
func TestMT5PendLineStopsTravelWithTheOrder(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec.Bid, s.Spec.Ask = 2000.00, 2000.30
	a.publishUI()
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	a.publishUI()
	s.PendLine.Price = 2010.00
	a.publishUI()
	s.PendLine.SL, s.PendLine.TP = 2005.00, 2020.00
	a.publishUI()
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.SL != 2005.00 || req.TP != 2020.00 {
		t.Fatalf("the order carries stops %v/%v, want 2005/2020", req.SL, req.TP)
	}
	// A stop on the wrong side is the server's refusal, caught here.
	s.PendLine.SL = 2015.00
	a.publishUI()
	if _, err := a.mt5PendLineRequest(); err == nil {
		t.Fatal("a stop above a buy entry was accepted")
	}
}

// Risk is what the stop may lose, so the risk mode cannot size an order with
// no stop — and once the stop is there, the size comes from it.
func TestMT5RiskSizingNeedsTheStop(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Size, s.RiskPct = mt5ByRisk, "1"
	a.publishUI()
	s.Spec.Bid, s.Spec.Ask = 2000.00, 2000.30
	a.publishUI()
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	a.publishUI()
	s.PendLine.Price = 2010.00
	a.publishUI()
	if _, err := a.mt5PendLineRequest(); err == nil {
		t.Fatal("a risk-sized pending order without a stop was built")
	}
	// 1% of the 15,156.27 balance is 151.56. The order waits a spread over the
	// line it was drawn on — a buy fills at the ask — so what it risks runs
	// from 2010.30 to the stop at 2005.00: 530 a lot, and 0.28 lots spend the
	// 1%. Sized from the line instead it would be 0.30, which loses 159.
	s.PendLine.SL = 2005.00
	a.publishUI()
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.Volume != 0.28 {
		t.Fatalf("the order is %v lots, want 0.28 sized from the ask it fills at", req.Volume)
	}
	if req.SL != 2005.00 {
		t.Fatalf("the stop the size was measured from is not carried: %v", req.SL)
	}
}

// The chips under the order are its stop and target: one press draws the line
// in the pointer's hand, a press on the chart stands it, and the ✕ takes it
// away again.
func TestMT5PendStopChipsDrawAndClear(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("止损") + " +") {
		t.Fatalf("no stop chip: %v", tt.Texts())
	}
	chip, ok := tt.Find(lang.F("画一条%s线：点一下图表放下", lang.T("止损")))
	if !ok {
		t.Fatalf("the stop chip is not pressable: %v", tt.Texts())
	}
	clickAt(tt, chip)
	if s.PendLine.SL <= 0 || s.PendLine.Carry != mt5StopSL {
		t.Fatalf("the chip did not put a stop line in hand: %+v", s.PendLine)
	}
	// Stand it where it arrived, as a press on the chart does.
	y := a.mapper().y(s.PendLine.SL) + a.bounds.Y
	tt.Press(testPoint(400, y), 0)
	tt.Release(testPoint(400, y))
	tt.Frame()
	tt.Frame()
	if s.PendLine.Carry != mt5StopNone {
		t.Fatal("the press did not stand the stop line")
	}
	want := lang.F("%s %s", lang.T("止损"), mt5PriceText(s.PendLine.SL, s.Spec.Digits))
	if !tt.HasText(want) {
		t.Fatalf("the chip does not say %q: %v", want, tt.Texts())
	}
	// With the stop stood, the order is buildable: the send is no longer
	// waiting on a line in hand.
	if _, err := a.mt5PendLineRequest(); err != nil {
		t.Fatalf("an order with a stop was refused: %v", err)
	}
	shot(t, tt, "mt5-pend-stops")
	off, ok := tt.Find(lang.F("清掉%s", lang.T("止损")))
	if !ok {
		t.Fatalf("no clear on the stop chip: %v", tt.Texts())
	}
	clickAt(tt, off)
	if s.PendLine.SL != 0 {
		t.Fatalf("the stop stayed at %v", s.PendLine.SL)
	}
}

// While a line is being drawn the bar sends that line and not an order at the
// quote: the two buttons that fire at market are gone, and the press in their
// place sends what is on the chart, in the colour of the side the line is drawn
// for. A buy or a sell pressed there would be an order the trader is not
// drawing, and the colour is the only thing on the bar that says which way the
// press spends.
func TestMT5TheBarSendsTheDrawnPendingOrder(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	tt.Frame()
	tt.Frame()
	count := func(s string) (n int) {
		for _, tx := range tt.Texts() {
			if tx == s {
				n++
			}
		}
		return n
	}
	if count(lang.T("MT5 买入")) == 0 || count(lang.T("MT5 卖出")) == 0 {
		t.Fatalf("the bar has no send of its own to begin with: %v", tt.Texts())
	}
	a.toggleMT5PendLine()
	if s.PendLine == nil {
		t.Fatal("no line was drawn to send")
	}
	s.PendLine.Held, s.PendLine.Placing = false, false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if count(lang.T("MT5 买入")) > 0 || count(lang.T("MT5 卖出")) > 0 {
		t.Fatalf("the bar still fires at the quote with a line being drawn: %v", tt.Texts())
	}
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatalf("the drawn line cannot be sent: %v", err)
	}
	send, ok := tt.Find(lang.F("挂单 %s", mt5Num(req.Volume)))
	if !ok {
		t.Fatalf("the bar has no send for the line: %v", tt.Texts())
	}
	shot(t, tt, "mt5-pend-send-buy")
	// The other side of the same line, and the same button in its colour.
	s.PendLine.Side = mt5trade.Sell
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-pend-send-sell")
	s.PendLine.Side = req.Side
	a.publishUI()
	tt.Frame()
	clickAt(tt, send)
	if !s.Writing {
		t.Fatalf("the press did not send the line: %q", s.Message)
	}
	s.Writing, s.Message = false, ""
}

// A protective line dragged to the side the order could not be sent with is not
// left standing there: it goes back to the price it was taken from, and the bar
// says which rule it broke. A stop on the wrong side reads as a protection the
// order does not have, and the grey button was its only other sign — which is
// a sign the trader has to look away from the line to see.
func TestMT5APendStopDraggedToTheWrongSideGoesBack(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	span := a.shown.hi - a.shown.lo
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5PendLine()
	// A buy waiting under the price with its stop under the entry: the pair the
	// tag's button sends.
	s.PendLine.Price = mid - span*0.1
	s.PendLine.Side = mt5trade.Buy
	s.PendLine.Held, s.PendLine.Placing = false, false
	s.PendLine.SL = mid - span*0.2
	s.PendLine.TP = mid + span*0.05
	a.publishUI()
	tt.Frame()
	tt.Frame()
	kept := s.PendLine.SL
	m := a.mapper()
	x := 400 + a.bounds.X
	start := testPoint(x, m.y(kept)+a.bounds.Y)
	tt.Press(start, 0)
	if s.PendLine.Carry != mt5StopSL {
		t.Fatalf("the press did not take the stop: %+v", s.PendLine)
	}
	// Carried over the entry, where a buy's stop may not stand.
	over := testPoint(x, m.y(s.PendLine.Price)-30+a.bounds.Y)
	tt.MoveTo(over)
	tt.Frame()
	if s.PendLine.SL <= s.PendLine.Price {
		t.Fatalf("the stop did not follow the pointer over the entry: %v, entry %v",
			s.PendLine.SL, s.PendLine.Price)
	}
	// The line says why while the hand still holds it, in the words the bar
	// uses, and the release puts it back.
	if why := a.mt5PendStopWhy(s.PendLine, mt5StopSL); why != lang.T("止损在现价的错误一侧：多单的止损要低于现价，空单的止损要高于现价") {
		t.Fatalf("the line says %q", why)
	}
	shot(t, tt, "mt5-pend-stop-wrong-side")
	tt.Release(over)
	tt.Frame()
	if s.PendLine.SL != kept {
		t.Fatalf("the stop was left at %v, want the %v it was taken from", s.PendLine.SL, kept)
	}
	if want := lang.T("止损在现价的错误一侧：多单的止损要低于现价，空单的止损要高于现价"); s.Message != want {
		t.Fatalf("the bar says %q, want %q", s.Message, want)
	}
	// A drag that lands on the right side is left where it lands.
	lower := testPoint(x, m.y(kept)+40+a.bounds.Y)
	tt.Press(testPoint(x, m.y(s.PendLine.SL)+a.bounds.Y), 0)
	tt.MoveTo(lower)
	tt.Release(lower)
	tt.Frame()
	if s.PendLine.SL == kept {
		t.Fatal("a stop dragged to the right side was put back")
	}
	if s.PendLine.SL >= s.PendLine.Price {
		t.Fatalf("the stop landed at %v, over the entry at %v", s.PendLine.SL, s.PendLine.Price)
	}
}

// The first stop a draft is given is drawn from the panel's chip and follows
// the pointer with no button held, so the press is the moment it lands. A press
// over the entry is not a place it may land at: the line goes back to the price
// the chip gave, the bar says why, and the order is buildable again — the one
// price an order may be without a stop is none at all, not a stop on the wrong
// side of the entry.
func TestMT5APendStopFirstSetIsNotStoodOnTheWrongSide(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	span := a.shown.hi - a.shown.lo
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5PendLine()
	s.PendLine.Price = mid - span*0.1
	s.PendLine.Side = mt5trade.Buy
	s.PendLine.Held, s.PendLine.Placing = false, false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	chip, ok := tt.Find(lang.F("画一条%s线：点一下图表放下", lang.T("止损")))
	if !ok {
		t.Fatalf("the stop chip is not pressable: %v", tt.Texts())
	}
	clickAt(tt, chip)
	if s.PendLine.Carry != mt5StopSL {
		t.Fatalf("the chip did not put a stop line in hand: %+v", s.PendLine)
	}
	kept := s.PendLine.SL
	m := a.mapper()
	// The line follows the pointer, and over the entry is where a buy's stop
	// may not be put down.
	tt.MoveTo(testPoint(400, m.y(s.PendLine.SL)+a.bounds.Y))
	tt.MoveTo(testPoint(400, m.y(s.PendLine.Price)-20+a.bounds.Y))
	tt.Frame()
	if s.PendLine.SL <= s.PendLine.Price {
		t.Fatalf("the stop did not follow the pointer over the entry: %v, entry %v",
			s.PendLine.SL, s.PendLine.Price)
	}
	over := testPoint(400, m.y(s.PendLine.Price)-20+a.bounds.Y)
	tt.Press(over, 0)
	tt.Release(over)
	tt.Frame()
	if s.PendLine.Carry != mt5StopNone {
		t.Fatalf("the stop is still in hand: %+v", s.PendLine)
	}
	if s.PendLine.SL != kept {
		t.Fatalf("the stop was stood at %v, want the %v the chip gave", s.PendLine.SL, kept)
	}
	if s.Message == "" {
		t.Fatal("the bar says nothing about the stop that was put back")
	}
	if _, err := a.mt5PendLineRequest(); err != nil {
		t.Fatalf("the order is not buildable again: %v", err)
	}
}

// The draft speaks English with no Chinese left in it.
func TestMT5PendLineSpeaksEnglish(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	a.publishUI()
	s.PendLine.SL, s.PendLine.TP = s.PendLine.Price-2, s.PendLine.Price+4
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if s.PendLine == nil {
		t.Fatal("the line was not drawn")
	}
	for _, text := range tt.Texts() {
		if han(text) {
			t.Errorf("English 画线挂单 showed Chinese: %q", text)
		}
	}
}

// mt5TestDraftTag is a draft line stood on the chart, its tag built twice so
// that what the frame laid out is there to be read.
func mt5TestDraftTag(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.publishUI()
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if s.PendLine == nil {
		t.Fatal("the line was not drawn")
	}
	return a, tt
}

// The draft's tag takes the pointer itself, so the chart never hears the hand
// on it: its own hover has to say so, or every read of the terminal builds the
// tag again under the hand and its buttons blink as they are made anew.
func TestMT5TheDraftTagWaitsForTheHandOnIt(t *testing.T) {
	a, tt := mt5TestDraftTag(t)
	x, ok := tt.Find(lang.T("放弃挂单"))
	if !ok {
		t.Fatalf("no way out of the draft: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(x.X+x.W/2, x.Y+x.H/2))
	tt.Frame()
	if !a.mt5PointerOnTags() {
		t.Fatal("the pointer on the draft's tag is not the pointer on a tag")
	}
	built := a.mt5Tags.Get()
	a.refreshMT5View()
	tt.Frame()
	if got := a.mt5Tags.Get(); got != built {
		t.Fatalf("a read built the draft's tag under the hand again: %d -> %d", built, got)
	}
}
