package main

import (
	"strings"
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestLevels gives the chart two positions of its own market, at prices
// the fake bars actually show, and one of another market.
func mt5TestLevels(a *application) {
	s := a.mt5View()
	s.Positions = []mt5trade.Position{
		{Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
			PriceOpen: 80120.00, PriceNow: 80000.00, Profit: 3146.68},
		{Ticket: 765468805, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.49,
			PriceOpen: 79640.00, PriceNow: 80000.00, Profit: -1971.03},
		{Ticket: 700000001, Symbol: "EURUSD", Side: mt5trade.Buy, Volume: 1,
			PriceOpen: 1.0850, PriceNow: 1.0852, Profit: 20},
	}
}

// Every open position of the chart's market gets a line at the price it was
// opened at, and one of another market gets none: the panel reads positions
// for the market it was last refreshed for, and a chart must not draw
// another's.
func TestMT5ChartDrawsEachPositionAtItsOpen(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	tt.Frame()
	tt.Frame()
	s := a.mt5View()
	if len(s.Levels) != 2 {
		t.Fatalf("levels %d, want the two of this market: %+v", len(s.Levels), s.Levels)
	}
	for _, lv := range s.Levels {
		if lv.Price != lv.Pos.PriceOpen {
			t.Fatalf("#%d is drawn at %v, not where it opened (%v)", lv.Ticket, lv.Price, lv.Pos.PriceOpen)
		}
		if lv.Revision != s.Updated.UnixNano() {
			t.Fatalf("#%d is drawn for an older read of the positions", lv.Ticket)
		}
	}
	if s.Levels[0].Ticket != 765468805 || s.Levels[1].Ticket != 776215821 {
		t.Fatalf("levels are not oldest ticket first: %d then %d", s.Levels[0].Ticket, s.Levels[1].Ticket)
	}
}

// The tags sit on the lines: each names its own ticket, and each has a close
// of its own, so what is shut is read before it is shut.
func TestMT5ChartTagsEachPositionByTicket(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	tt.Frame()
	tt.Frame()
	for _, p := range a.mt5View().Positions {
		if p.Symbol != "XAUUSD" {
			continue
		}
		if !tt.HasText(lang.F("平仓 #%d", p.Ticket)) {
			t.Fatalf("position #%d has no tag of its own on the chart: %v", p.Ticket, tt.Texts())
		}
	}
	if tt.HasText(lang.F("平仓 #%d", 700000001)) {
		t.Fatal("a position of another market is tagged on this chart")
	}
}

// An exchange's chart has no MT5 positions, so nothing is drawn there even
// while the panel is on.
func TestMT5ChartDrawsNothingOffAnMT5Chart(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	tt.Frame()
	tt.Frame()
	if lv := a.mt5View().Levels; len(lv) != 0 {
		t.Fatalf("levels drawn off an MT5 chart: %+v", lv)
	}
}

// A position opened far from the price on screen has no line to draw, and its
// tag must say so: which way its entry price lies, and at what price. A tag
// with nothing under it is otherwise a mystery, and two positions of one
// market would look like one of them had lost its line.
func TestMT5ChartSaysWhereAnOffscreenPositionLies(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Positions = []mt5trade.Position{
		{Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.49,
			PriceOpen: 80120.00, PriceNow: 80000.00, Profit: 1709},
		{Ticket: 765468805, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.43,
			PriceOpen: 95000.00, PriceNow: 80000.00, Profit: -171},
	}
	tt.Frame()
	tt.Frame()
	levels := a.mt5View().Levels
	if len(levels) != 2 {
		t.Fatalf("levels %d, want both positions: %+v", len(levels), levels)
	}
	// Levels are oldest ticket first, which is not the order they were given.
	off := map[int64]int{}
	for _, lv := range levels {
		off[lv.Ticket] = lv.Off
	}
	if off[776215821] != 0 {
		t.Fatalf("#776215821 is on the chart but marked off it (%d)", off[776215821])
	}
	if off[765468805] != -1 {
		t.Fatalf("#765468805 opened above the chart is marked %d, want -1", off[765468805])
	}
	price := mt5PriceText(95000, s.Spec.Digits)
	if !tt.HasText("▲ " + price) {
		t.Fatalf("the tag does not say the entry price lies above: %v", tt.Texts())
	}
	// And the one on the chart says nothing of the kind.
	if tt.HasText("▼ " + mt5PriceText(80120, s.Spec.Digits)) {
		t.Fatal("a position drawn on the chart is marked as lying below it")
	}
}

// The gain is written in the account's own currency. The "$" the replay bar
// writes belongs to that account, not to a broker's: a figure labelled with
// the wrong unit is worse than none, and the panel's balance already says
// which one it is.
func TestMT5ChartMoneyIsTheAccountsOwnCurrency(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	s := a.mt5View()
	s.Account.Currency = "CNY"
	tt.Frame()
	tt.Frame()
	want := mt5SignedMoney(3146.68, "CNY")
	if !tt.HasText(want) {
		t.Fatalf("the gain is not written in CNY (%q): %v", want, tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "$") && strings.Contains(text, "3,146") {
			t.Fatalf("a gain is still written in dollars: %q", text)
		}
	}
}
