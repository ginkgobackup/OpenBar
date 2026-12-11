package main

import (
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestStops gives the panel one long position that carries both stops, and
// hands it back: the tests act on the position, not on a slot of the list. Its
// prices are the chart's own, since a tag is drawn on its line and a position
// the chart does not show has no line to draw one on.
func mt5TestStops(a *application) mt5trade.Position {
	mid := (a.shown.lo + a.shown.hi) / 2
	p := mt5trade.Position{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
		PriceOpen: mid, PriceNow: mid, SL: mid - 10, TP: mid + 20, Profit: 112.2,
	}
	a.mt5View().Positions = []mt5trade.Position{p}
	a.publishUI()
	return p
}

// Each position's stops are drawn on the chart, named with the ticket they
// belong to: a trader reads the stops before deciding to change them. The
// account panel no longer lists positions — it is the account and its
// settings — and neither does the toolbar, so this is where they are read.
func TestMT5ChartShowsWhatEachPositionCarries(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestStops(a)
	tt.Frame()
	tt.Frame()
	p := a.mt5View().Positions[0]
	if !tt.HasText(lang.F("止损 #%d %s", p.Ticket, mt5PriceText(p.SL, 2))) ||
		!tt.HasText(lang.F("止盈 #%d %s", p.Ticket, mt5PriceText(p.TP, 2))) {
		t.Fatalf("the position's stops are not shown: %v", tt.Texts())
	}
}

// The stops of the next order are drawn on the chart and named for what they
// are, so they cannot be taken for the stops of a position already held: the
// toolbar offers the lines, and a position's own stops are its tag's.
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
	if tt.HasText(lang.T("止损止盈")) {
		t.Fatal("the toolbar still types a position's stops: they are drawn on its tag")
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
