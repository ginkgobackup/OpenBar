package main

import (
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestStops gives the panel one long position that carries both stops, and
// hands it back: the tests act on the position, not on a slot of the list.
func mt5TestStops(a *application) mt5trade.Position {
	p := mt5trade.Position{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
		PriceOpen: 3780.00, PriceNow: 3782.55, SL: 3770.00, TP: 3800.00, Profit: 112.2,
	}
	a.mt5View().Positions = []mt5trade.Position{p}
	return p
}

// A position's stops are its own: the dialog opens for the ticket that was
// clicked, filled with what that position carries now, so a stop is changed
// from where it is rather than typed from memory.
func TestMT5StopsDialogOpensForThePositionClicked(t *testing.T) {
	a, _ := mt5TestOpen(t)
	p := mt5TestStops(a)
	a.reviewMT5Stops(p)
	s := a.mt5View()
	if s.StopsFor == nil || s.StopsFor.Ticket != p.Ticket {
		t.Fatalf("the dialog is not for #%d: %+v", p.Ticket, s.StopsFor)
	}
	if s.StopsSL != "3770.00" || s.StopsTP != "3800.00" {
		t.Fatalf("the dialog does not start from the stops the position has: %q %q", s.StopsSL, s.StopsTP)
	}
}

// One dialog at a time: asking about stops while an order waits would leave
// two asks on one screen, and neither would be the one read.
func TestMT5StopsShutTheOrderDialog(t *testing.T) {
	a, _ := mt5TestOpen(t)
	p := mt5TestStops(a)
	s := a.mt5View()
	s.Pending = &mt5Pending{Account: s.Account, Spec: s.Spec}
	a.reviewMT5Stops(p)
	if s.Pending != nil {
		t.Fatal("the order's confirmation is still up beside the stops dialog")
	}
}

// Without a ticket there is nothing to set stops on, and no dialog opens to
// pretend otherwise.
func TestMT5StopsRefuseNoTicket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	a.reviewMT5Stops(mt5trade.Position{Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44})
	s := a.mt5View()
	if s.StopsFor != nil {
		t.Fatal("a dialog opened for a position with no ticket")
	}
	if s.Message != lang.T("没有持仓的 ticket，无法设置止损止盈") {
		t.Fatalf("it does not say why: %q", s.Message)
	}
}

// Confirming what the position already has sends nothing: a round trip that
// changes nothing is a round trip that can still fail.
func TestMT5StopsUnchangedSendNothing(t *testing.T) {
	a, _ := mt5TestOpen(t)
	mt5TestStops(a)
	a.reviewMT5Stops(mt5trade.Position{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
		PriceOpen: 3780.00, PriceNow: 3782.55, SL: 3770.00, TP: 3800.00,
	})
	s := a.mt5View()
	a.confirmMT5Stops()
	if s.StopsFor != nil || s.Writing {
		t.Fatalf("the dialog is still up or a request went out: %v %v", s.StopsFor, s.Writing)
	}
	if s.Message != lang.T("止损止盈没有改动") {
		t.Fatalf("it does not say the stops are unchanged: %q", s.Message)
	}
}

// A long position is closed at the bid, so its stop is measured from the bid:
// a stop the server would refuse is refused here, before the round trip, and
// what was typed stays in the dialog to be corrected.
func TestMT5StopsOnALongAreMeasuredFromTheBid(t *testing.T) {
	a, _ := mt5TestOpen(t)
	p := mt5TestStops(a)
	s := a.mt5View()
	s.Spec.StopsLevel = 100 // a whole dollar on gold
	a.reviewMT5Stops(p)
	s.StopsSL = "3782.50" // 5 cents under the bid: inside the stops level
	a.confirmMT5Stops()
	if s.Writing {
		t.Fatal("a stop the server would refuse was sent")
	}
	if s.StopsFor == nil {
		t.Fatal("the dialog closed on a refusal: what was typed is gone")
	}
	if s.Message == "" {
		t.Fatal("the refusal says nothing")
	}
}

// A short one is closed at the ask, which is the other side of the quote: a
// stop measured from the bid would pass here and be refused by the server.
func TestMT5StopsOnAShortAreMeasuredFromTheAsk(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	p := mt5trade.Position{
		Ticket: 765468805, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.49,
		PriceOpen: 3784.00, PriceNow: 3782.86, Profit: 55.9,
	}
	s.Positions = []mt5trade.Position{p}
	s.Spec.StopsLevel = 100
	a.reviewMT5Stops(p)
	s.StopsSL = "3783.00" // 14 cents over the ask: inside the stops level
	a.confirmMT5Stops()
	if s.Writing {
		t.Fatal("a stop the server would refuse was sent")
	}
}

// The list says what each position carries, and offers the stops of each: a
// trader reads the stops before deciding to change them.
func TestMT5PanelShowsWhatEachPositionCarries(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestStops(a)
	a.mt5View().Open = true
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("止损 %s · 止盈 %s", "3770.00", "3800.00")) {
		t.Fatalf("the position's stops are not shown: %v", tt.Texts())
	}
	if !tt.HasText(lang.T("止损止盈")) {
		t.Fatalf("the position has no stops button: %v", tt.Texts())
	}
}

// The stops of the next order are drawn on the chart and named for what they
// are, so they cannot be taken for the stops of a position already held: the
// toolbar offers the lines, and a position keeps a button of its own.
func TestMT5EntryStopsAreNamedForTheOrder(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestStops(a)
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("画线下单")) {
		t.Fatalf("the toolbar does not offer the lines for the next order: %v", tt.Texts())
	}
	if tt.HasText(lang.T("新单止损止盈")) {
		t.Fatal("the toolbar still types the next order's stops beside the lines")
	}
	if !tt.HasText(lang.T("止损止盈")) {
		t.Fatalf("a position lost its own stops button: %v", tt.Texts())
	}
}

// A position with no stops says so, rather than showing two zeroes that read
// as prices.
func TestMT5StopsLineSaysWhatIsMissing(t *testing.T) {
	digits := 2
	for _, c := range []struct {
		name string
		p    mt5trade.Position
		want string
	}{
		{"both", mt5trade.Position{SL: 3770, TP: 3800}, lang.F("止损 %s · 止盈 %s", "3770.00", "3800.00")},
		{"stop only", mt5trade.Position{SL: 3770}, lang.F("止损 %s · 无止盈", "3770.00")},
		{"target only", mt5trade.Position{TP: 3800}, lang.F("无止损 · 止盈 %s", "3800.00")},
		{"neither", mt5trade.Position{}, lang.T("没有止损止盈")},
	} {
		if got := mt5StopsLine(c.p, digits); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
