package main

import (
	"strings"
	"testing"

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
	if req.Kind != mt5trade.Stop || req.Side != mt5trade.Buy || req.Price != s.PendLine.Price {
		t.Fatalf("the request is %+v, want a buy stop at the line", req)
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
	if _, err := a.mt5PendLineRequest(); err == nil {
		t.Fatal("a line on the quote was taken for a pending order")
	}
}

// The tag is the draft's face: the side, the kind the price makes, and the
// size it would send. Its button opens the confirmation and sends nothing.
func TestMT5PendLineTagOffersTheOrder(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	// The line starts a share of the view away from the quote, so the quote
	// has to be where the chart is: a fixture whose bars and quotes are two
	// different markets puts the line off the pane.
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.toggleMT5PendLine()
	tt.Frame()
	tt.Frame()
	// Stand it where it arrived, as a trader would: nothing is sent on a line
	// still following the pointer.
	y := a.mapper().y(s.PendLine.Price) + a.bounds.Y
	tt.Press(400, y)
	tt.Release(400, y)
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
	if s.Pending == nil {
		t.Fatalf("the tag did not open the confirmation: %v", s.Message)
	}
	if s.Pending.Request.Kind != mt5trade.Stop || s.Pending.Request.Price != s.PendLine.Price {
		t.Fatalf("the confirmation asks about %+v", s.Pending.Request)
	}
	if s.Writing {
		t.Fatal("the tag sent the order before it was confirmed")
	}
	// The line is not consumed by being asked about: it is still there to be
	// moved, and it goes when the order does.
	if s.PendLine == nil {
		t.Fatal("asking about the order took the line away")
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
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Spec.Bid, s.Spec.Ask = mid, mid+0.30
	a.toggleMT5PendLine()
	tt.Frame()
	tt.Frame()
	l := s.PendLine
	if l == nil || !l.Held {
		t.Fatalf("a drawn line is not in the pointer's hand: %+v", l)
	}
	// It follows the pointer with no button down.
	start := l.Price
	tt.Move(300, a.mapper().y(start)+a.bounds.Y-60)
	tt.Frame()
	if l.Price == start {
		t.Fatal("the line did not follow the pointer")
	}
	// Nothing is sent while it is in the air, even from the keyboard.
	a.reviewMT5PendLine()
	if s.Pending != nil {
		t.Fatal("a line still following the pointer was sent")
	}
	// A press stands it where it is.
	y := a.mapper().y(l.Price) + a.bounds.Y
	tt.Press(400, y)
	tt.Release(400, y)
	tt.Frame()
	if l.Held {
		t.Fatal("the press did not stand the line")
	}
	a.reviewMT5PendLine()
	if s.Pending == nil {
		t.Fatalf("a stood line did not open the confirmation: %v", s.Message)
	}
	s.Pending = nil
	// A press on the stood line takes it, and pressing alone moves nothing:
	// the line is read by clicking on it.
	stood := l.Price
	tt.Press(400, y)
	if !l.holding() || l.Placing {
		t.Fatalf("a press on the stood line took %+v", l)
	}
	tt.Release(400, y)
	tt.Move(400, y-60)
	if l.holding() {
		t.Fatal("a click left the line in the pointer's hand")
	}
	if !closeEnough(l.Price, stood) {
		t.Fatalf("a click moved the line to %v, want %v", l.Price, stood)
	}
	// The drag is the gesture: it follows while the button is down, and the
	// release stands it where it was left.
	tt.Press(400, y)
	tt.Move(400, y-60)
	if !l.holding() || closeEnough(l.Price, stood) {
		t.Fatalf("the drag did not carry the line: %+v", l)
	}
	want := mt5LinePrice(s.Spec, a.mapper().sc.at(y-60-a.bounds.Y, a.mapper().ax))
	tt.Release(400, y-60)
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
	if why := a.mt5PendingStillFits(req); why == "" {
		t.Fatal("an order the market had passed was still about to be sent")
	}
}

// Two lines of gold, one beyond the quote and one short of it, are the two
// kinds: the tag says which, and the row in the book matches.
func TestMT5PendLineSaysLimitOrStop(t *testing.T) {
	sp := mt5trade.Spec{Point: 0.01, Digits: 2, Bid: 2000.00, Ask: 2000.30, SpreadPoints: 30}
	if got, _ := mt5PendLineKind(sp, mt5trade.Sell, 2005.00); got != mt5trade.Limit {
		t.Fatalf("a sell over the quote is %q, want a limit", got)
	}
	if got, _ := mt5PendLineKind(sp, mt5trade.Sell, 1995.00); got != mt5trade.Stop {
		t.Fatalf("a sell under the quote is %q, want a stop", got)
	}
	if n := mt5PendLineNote(sp, mt5trade.Buy, 2005.00); n == "" || !strings.Contains(n, lang.T("止损单")) {
		t.Fatalf("the note for a buy stop is %q", n)
	}
}

// A stop and a target set on the draft are the order's own: the request
// carries them, and the server holds them from the moment it fills.
func TestMT5PendLineStopsTravelWithTheOrder(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec.Bid, s.Spec.Ask = 2000.00, 2000.30
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	s.PendLine.Price = 2010.00
	s.PendLine.SL, s.PendLine.TP = 2005.00, 2020.00
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.SL != 2005.00 || req.TP != 2020.00 {
		t.Fatalf("the order carries stops %v/%v, want 2005/2020", req.SL, req.TP)
	}
	// A stop on the wrong side is the server's refusal, caught here.
	s.PendLine.SL = 2015.00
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
	s.Spec.Bid, s.Spec.Ask = 2000.00, 2000.30
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	s.PendLine.Price = 2010.00
	if _, err := a.mt5PendLineRequest(); err == nil {
		t.Fatal("a risk-sized pending order without a stop was built")
	}
	// 1% of the 15,156.27 balance is 151.56; a stop 5.00 away is 500 a lot on
	// this contract, so the size is 0.30 lots.
	s.PendLine.SL = 2005.00
	req, err := a.mt5PendLineRequest()
	if err != nil {
		t.Fatal(err)
	}
	if req.Volume != 0.30 {
		t.Fatalf("the order is %v lots, want 0.30 sized from the stop", req.Volume)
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
	a.toggleMT5PendLine()
	s.PendLine.Held = false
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
	tt.Press(400, y)
	tt.Release(400, y)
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

// The draft speaks English with no Chinese left in it.
func TestMT5PendLineSpeaksEnglish(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5PendLine()
	s.PendLine.Held = false
	s.PendLine.SL, s.PendLine.TP = s.PendLine.Price-2, s.PendLine.Price+4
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
