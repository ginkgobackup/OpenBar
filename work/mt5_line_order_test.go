package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestBox is a long or short box as a trader draws one: the entry, the
// target and the stop, with the right edge at the entry's price.
func mt5TestBox(kind string, entry, tp, sl float64) drawing {
	return drawing{ID: 9001, Kind: kind, Pts: []point{
		{T: 1_700_000_000, P: entry},
		{T: 1_700_000_000, P: tp},
		{T: 1_700_000_000, P: sl},
		{T: 1_700_000_000 + 20*3_600_000, P: entry},
	}}
}

// mt5TestLine is a panel on a market whose spread is 0.30, sized by the lots
// typed.
func mt5TestLine(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec = mt5TestSized()
	a.publishUI()
	s.Account.Balance, s.Account.Equity = 10000, 10000
	a.publishUI()
	s.Volume = "0.10"
	a.publishUI()
	return a, tt
}

// The kind of order follows from where the box's entry sits against the quote
// the server acts on: at it a market order, beyond it a stop, short of it a
// limit. A box drawn somewhere is an order for that price.
func TestMT5LineKindFollowsTheEntry(t *testing.T) {
	sp := mt5TestSized() // bid 2000.00, ask 2000.30
	for _, tc := range []struct {
		name  string
		side  mt5trade.Side
		entry float64 // as the server would fill at
		want  mt5trade.Kind
	}{
		{"a buy at the ask", mt5trade.Buy, 2000.30, mt5trade.Market},
		{"a buy under it", mt5trade.Buy, 1999.30, mt5trade.Limit},
		{"a buy over it", mt5trade.Buy, 2001.30, mt5trade.Stop},
		{"a sell at the bid", mt5trade.Sell, 2000.00, mt5trade.Market},
		{"a sell over it", mt5trade.Sell, 2001.00, mt5trade.Limit},
		{"a sell under it", mt5trade.Sell, 1999.00, mt5trade.Stop},
	} {
		got, ok := mt5LineOrderKind(sp, tc.side, tc.entry)
		if !ok {
			t.Errorf("%s: no kind worked out", tc.name)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: kind %q, want %q", tc.name, got, tc.want)
		}
	}
	if _, ok := mt5LineOrderKind(sp, mt5trade.Buy, 0); ok {
		t.Error("a kind was worked out without a quote or an entry")
	}
}

// The chart is drawn in the bid. A buy fills at the ask and a sell's stops
// are reached by the ask, so those prices are a spread beyond the line drawn.
func TestMT5LinePricesMoveToTheSideTheServerActsOn(t *testing.T) {
	sp := mt5TestSized() // a spread of 0.30
	entry, sl, tp := mt5LinePrices(sp, mt5trade.Buy, 2000.00, 1995.00, 2005.00)
	if entry != 2000.30 || sl != 1995.00 || tp != 2005.00 {
		t.Fatalf("a buy became %v / %v / %v, want the entry alone moved to 2000.30", entry, sl, tp)
	}
	entry, sl, tp = mt5LinePrices(sp, mt5trade.Sell, 2000.00, 2005.00, 1995.00)
	if entry != 2000.00 || sl != 2005.30 || tp != 1995.30 {
		t.Fatalf("a sell became %v / %v / %v, want the stops alone moved by the spread", entry, sl, tp)
	}
	// A sell with no target keeps none: there is no price to move.
	_, _, tp = mt5LinePrices(sp, mt5trade.Sell, 2000.00, 2005.00, 0)
	if tp != 0 {
		t.Fatalf("a sell without a target was given %v", tp)
	}
	// A market with no spread moves nothing.
	flat := sp
	flat.Ask = flat.Bid
	entry, sl, tp = mt5LinePrices(flat, mt5trade.Buy, 2000.00, 1995.00, 2005.00)
	if entry != 2000.00 || sl != 1995.00 || tp != 2005.00 {
		t.Fatalf("a market with no spread moved its prices: %v / %v / %v", entry, sl, tp)
	}
}

// A long box under the market is a buy limit at the line, with the box's own
// stop and target, in the size the panel holds.
func TestMT5LineOrderFromALongBox(t *testing.T) {
	a, _ := mt5TestLine(t)
	s := a.mt5View()
	d := mt5TestBox("long", 1999.00, 2005.00, 1995.00)
	req, err := a.mt5LineRequest(&d)
	if err != nil {
		t.Fatal(err)
	}
	if req.Side != mt5trade.Buy || req.Kind != mt5trade.Limit {
		t.Fatalf("side %q kind %q, want a buy limit", req.Side, req.Kind)
	}
	if req.Price != 1999.30 { // the line's 1999.00, at the ask it fills at
		t.Fatalf("order price %v, want 1999.30", req.Price)
	}
	if req.SL != 1995.00 || req.TP != 2005.00 {
		t.Fatalf("stops %v / %v, want the box's 1995.00 / 2005.00", req.SL, req.TP)
	}
	if req.Volume != 0.10 || req.Symbol != "XAUUSD" {
		t.Fatalf("volume %v symbol %q, want 0.10 XAUUSD", req.Volume, req.Symbol)
	}
	if req.Magic != mt5Magic {
		t.Fatalf("magic %d, want this app's own", req.Magic)
	}
	// The confirmation says the prices were moved, and only then.
	if note := mt5LineNote(s.Spec); note == "" {
		t.Fatal("the confirmation does not say the prices were moved by the spread")
	}
	flat := s.Spec
	flat.Ask = flat.Bid
	if note := mt5LineNote(flat); note != "" {
		t.Fatalf("a market with no spread was said to have moved prices: %q", note)
	}
}

// A short box over the market is a sell limit at the line, and its stops are
// the spread further, since the ask reaches them.
func TestMT5LineOrderFromAShortBox(t *testing.T) {
	a, _ := mt5TestLine(t)
	d := mt5TestBox("short", 2001.00, 1995.00, 2005.00)
	req, err := a.mt5LineRequest(&d)
	if err != nil {
		t.Fatal(err)
	}
	if req.Side != mt5trade.Sell || req.Kind != mt5trade.Limit {
		t.Fatalf("side %q kind %q, want a sell limit", req.Side, req.Kind)
	}
	if req.Price != 2001.00 {
		t.Fatalf("order price %v, want the line's 2001.00", req.Price)
	}
	if req.SL != 2005.30 || req.TP != 1995.30 {
		t.Fatalf("stops %v / %v, want the box's own a spread further", req.SL, req.TP)
	}
}

// A box drawn at the market is sent at market: the line the trader drew is
// where price is, so waiting for it would be waiting for nothing.
func TestMT5LineOrderAtTheMarketGoesAtMarket(t *testing.T) {
	a, _ := mt5TestLine(t)
	d := mt5TestBox("long", 2000.00, 2005.00, 1995.00) // the bid; the ask is 2000.30
	req, err := a.mt5LineRequest(&d)
	if err != nil {
		t.Fatal(err)
	}
	if req.Kind != mt5trade.Market || req.Price != 0 {
		t.Fatalf("kind %q price %v, want a market order", req.Kind, req.Price)
	}
}

// Only a long or a short box is an order, and only on an MT5 chart.
func TestMT5LineOrderRefusesWhatIsNotABoxOnMT5(t *testing.T) {
	a, _ := mt5TestLine(t)
	trend := mt5TestBox("trend", 2000.00, 2005.00, 1995.00)
	if _, err := a.mt5LineRequest(&trend); err == nil {
		t.Fatal("a trend line placed an order")
	}
	short := mt5TestBox("long", 2000.00, 2005.00, 1995.00)
	short.Pts = short.Pts[:1]
	if _, err := a.mt5LineRequest(&short); err == nil {
		t.Fatal("a box without a stop and a target placed an order")
	}
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	if _, err := a.mt5LineRequest(&short); err == nil {
		t.Fatal("a box placed an order off an MT5 chart")
	}
}

// A stop dragged to the wrong side of the price is refused before it is sent,
// whatever the market's own minimum distance is.
func TestMT5LineOrderRefusesAStopOnTheWrongSide(t *testing.T) {
	a, _ := mt5TestLine(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 0 // no minimum distance: only the side can be wrong
	a.publishUI()
	// A long whose stop is above the entry, as a box dragged out of shape.
	d := mt5TestBox("long", 1999.00, 2005.00, 2001.00)
	if _, err := a.mt5LineRequest(&d); err == nil {
		t.Fatal("a long with its stop above the entry was accepted")
	}
	// And a long whose target is below it.
	d = mt5TestBox("long", 1999.00, 1997.00, 1995.00)
	if _, err := a.mt5LineRequest(&d); err == nil {
		t.Fatal("a long with its target below the entry was accepted")
	}
}

// The box's bar carries the button, and says the lots it would send.
func TestMT5LineOrderButtonSitsOnTheBox(t *testing.T) {
	a, tt := mt5TestLine(t)
	d := mt5TestBox("long", 1999.00, 2005.00, 1995.00)
	a.add(d)
	tt.Frame()
	tt.Frame()
	want := lang.T("买入") + " 0.1"
	if !tt.HasText(want) {
		t.Fatalf("the box's bar does not offer %q: %v", want, tt.Texts())
	}
	// With the panel shut there is no terminal to send to, and no button.
	a.mt5View().On = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if tt.HasText(want) {
		t.Fatal("the box offers an order with the MT5 panel shut")
	}
}

// Sending from a box goes through the confirmation like any other order: a
// drawn line is a trade that spends money.
func TestMT5LineOrderAsksFirst(t *testing.T) {
	a, tt := mt5TestLine(t)
	d := mt5TestBox("long", 1999.00, 2005.00, 1995.00)
	a.add(d)
	tt.Frame()
	tt.Frame()
	a.reviewMT5Line(cloneDrawing(d))
	tt.Frame()
	tt.Frame()
	s := a.mt5View()
	if s.Pending == nil {
		t.Fatal("the order from the box was not put up for confirmation")
	}
	if s.Pending.Request.Price != 1999.30 {
		t.Fatalf("the confirmation holds %v, want the box's line at the ask", s.Pending.Request.Price)
	}
	if !tt.HasText(lang.T("确认 MT5 下单")) {
		t.Fatalf("the confirmation did not open: %v", tt.Texts())
	}
}
