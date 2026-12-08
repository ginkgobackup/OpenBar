package main

import (
	"slices"
	"testing"

	"candle/market"
)

// An MT5 market is not crypto: it has a section of its own, and its move
// counts from the close the broker reports rather than from a day's open it
// never sent.
func TestMT5SectionAndMove(t *testing.T) {
	for _, id := range []string{"MT5:XAUUSD", "MT5:NAS100", "MT5:EURUSD"} {
		if got := sectionOf(id); got != "mt5" {
			t.Errorf("%s in section %q, want mt5", id, got)
		}
	}
	if got := sectionOf("BTCUSDT"); got != "crypto" {
		t.Errorf("a coin in section %q", got)
	}

	set := defaultSettings()
	set.Watch = []string{"MT5:XAUUSD", "BTCUSDT"}
	a := testAppFrom(set)
	a.quotes["MT5:XAUUSD"] = market.Ticker{Symbol: "MT5:XAUUSD", Open: 3700, Last: 3773.62}
	if chg, ok := a.change("MT5:XAUUSD", a.quotes["MT5:XAUUSD"]); !ok || chg <= 0 {
		t.Fatalf("MT5 move %v, %v: the close it sent is not counted", chg, ok)
	}
	// A market with no close yet shows no move rather than a made-up one.
	if _, ok := a.change("MT5:XAUUSD", market.Ticker{Symbol: "MT5:XAUUSD", Last: 3773.62}); ok {
		t.Error("a move was made up without a close")
	}

	// The watchlist lists it under MT5, not under the coins.
	var seen []string
	for _, r := range a.watchRows() {
		if r.sym != "" {
			seen = append(seen, r.sym)
		}
	}
	if !slices.Equal(seen, []string{"BTCUSDT", "MT5:XAUUSD"}) {
		t.Fatalf("rows %v", seen)
	}
	var under string
	for _, r := range a.watchRows() {
		if r.sym == "" {
			under = r.sec.key
		}
		if r.sym == "MT5:XAUUSD" {
			break
		}
	}
	if under != "mt5" {
		t.Errorf("MT5:XAUUSD under %q, want mt5", under)
	}
}
