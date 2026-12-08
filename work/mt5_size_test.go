package main

import (
	"math"
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestSized is a market whose ticks are worth something: gold as a broker
// lists it, where a dollar's move on one lot is a hundred dollars.
func mt5TestSized() mt5trade.Spec {
	return mt5trade.Spec{
		Symbol: "XAUUSD", Digits: 2, Point: 0.01, TickSize: 0.01, TickValue: 1,
		MinVolume: 0.01, VolumeStep: 0.01, MaxVolume: 80,
		Bid: 2000.00, Ask: 2000.30, TradeMode: 4,
	}
}

// A risk is the money the stop loses, so the lots are exactly that: the
// distance to the stop, times what a move is worth to a lot.
func TestMT5RiskLotsLosesTheRiskAtTheStop(t *testing.T) {
	sp := mt5TestSized()
	lots, ok := mt5RiskLots(sp, 10000, 1, 2000, 1990) // 1% of 10000 is 100
	if !ok {
		t.Fatal("a size a stop can lose 1% with was refused")
	}
	if lots != 0.1 {
		t.Fatalf("lots = %v, want 0.1", lots)
	}
	lost := math.Abs(2000-1990) * mt5TickWorth(sp) * lots
	if math.Abs(lost-100) > 1e-6 {
		t.Fatalf("the stop loses %v, want 100", lost)
	}
}

// The size is cut down to the market's step and never up, so the stop can
// lose less than the risk but never more.
func TestMT5RiskLotsNeverExceedsTheRisk(t *testing.T) {
	sp := mt5TestSized()
	lots, ok := mt5RiskLots(sp, 10000, 1, 2000, 1997) // 0.3333… lots
	if !ok {
		t.Fatal("a size under the risk was refused")
	}
	if lots != 0.33 {
		t.Fatalf("lots = %v, want 0.33 cut down to the step", lots)
	}
	lost := 3 * mt5TickWorth(sp) * lots
	if lost > 100+1e-9 {
		t.Fatalf("the stop loses %v, more than the 100 risked", lost)
	}
}

// A size under the market's minimum is refused, not raised to it: the
// minimum would risk more than was asked for.
func TestMT5RiskLotsRefusesUnderTheMinimum(t *testing.T) {
	sp := mt5TestSized()
	if _, ok := mt5RiskLots(sp, 10000, 0.001, 2000, 1990); ok {
		t.Fatal("a size under the minimum was accepted")
	}
	if _, ok := mt5LotsFloor(0.009, sp); ok {
		t.Fatal("a size under the minimum was floored up to it")
	}
}

// No stop, no tick worth, no balance: there is nothing to size against, and
// an order is not sent rather than sent at a size nobody chose.
func TestMT5RiskLotsRefusesWhatItCannotMeasure(t *testing.T) {
	sp := mt5TestSized()
	for _, tc := range []struct {
		name                      string
		sp                        mt5trade.Spec
		balance, pct, entry, stop float64
	}{
		{"no stop", sp, 10000, 1, 2000, 2000},
		{"no balance", sp, 0, 1, 2000, 1990},
		{"no risk", sp, 10000, 0, 2000, 1990},
		{"risk over the whole balance", sp, 10000, 101, 2000, 1990},
	} {
		if _, ok := mt5RiskLots(tc.sp, tc.balance, tc.pct, tc.entry, tc.stop); ok {
			t.Errorf("%s: a size was worked out", tc.name)
		}
	}
	bare := sp
	bare.TickValue = 0
	if _, ok := mt5RiskLots(bare, 10000, 1, 2000, 1990); ok {
		t.Error("a size was worked out without a tick worth")
	}
}

// A leverage is the position's worth over the equity, so the lots that run
// at it are its inverse, and the size never runs above what was asked for.
func TestMT5LeverageLotsRunsAtTheLeverage(t *testing.T) {
	sp := mt5TestSized()
	lots, ok := mt5LeverageLots(sp, 10000, 10, 2000)
	if !ok {
		t.Fatal("a size at 10 times the equity was refused")
	}
	if lots != 0.5 {
		t.Fatalf("lots = %v, want 0.5", lots)
	}
	if got := mt5Leverage(sp, lots, 2000, 10000); math.Abs(got-10) > 1e-9 {
		t.Fatalf("the position runs at %v, want 10", got)
	}
	// Cut down to the step, the size runs under the leverage asked for and
	// never over it.
	lots, ok = mt5LeverageLots(sp, 10000, 7, 2000) // 0.35 exactly
	if !ok {
		t.Fatal("a size at 7 times the equity was refused")
	}
	lots, ok = mt5LeverageLots(sp, 10000, 6.7, 2000) // 0.335, cut to 0.33
	if !ok {
		t.Fatal("a size at 6.7 times the equity was refused")
	}
	if got := mt5Leverage(sp, lots, 2000, 10000); got > 6.7+1e-9 {
		t.Fatalf("the position runs at %v, above the 6.7 asked for", got)
	}
}

// The panel sizes by its mode: the lots typed, the risk, or the leverage.
func TestMT5PanelSizesByItsMode(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec = mt5TestSized()
	s.Account.Balance, s.Account.Equity = 10000, 10000
	s.Volume, s.SL = "0.25", "1990"

	if s.Size != mt5FixedLots && s.Size != "" {
		t.Fatalf("the panel starts in %q, not on the lots typed", s.Size)
	}
	vol, err := a.mt5SizeFor(mt5trade.Buy, 0, 1990)
	if err != nil || vol != 0.25 {
		t.Fatalf("fixed lots = %v, %v; want 0.25", vol, err)
	}

	s.Size, s.RiskPct = mt5ByRisk, "1"
	vol, err = a.mt5SizeFor(mt5trade.Buy, 0, 1990) // ask 2000.30, 10.30 away
	if err != nil {
		t.Fatal(err)
	}
	want := 100 / (10.30 * 100) // 0.097…, cut to 0.09
	if vol != 0.09 {
		t.Fatalf("risk lots = %v, want %v", vol, want)
	}

	s.Size, s.Leverage = mt5ByLev, "10"
	vol, err = a.mt5SizeFor(mt5trade.Buy, 0, 1990) // measured at the ask
	if err != nil {
		t.Fatal(err)
	}
	if vol != 0.49 { // 10×10000/(2000.30×100) = 0.4999…, cut to 0.49
		t.Fatalf("leverage lots = %v, want 0.49", vol)
	}
}

// Risk sizing without a stop is refused: an order whose size nobody can
// check is not sent rather than sent bare.
func TestMT5RiskSizingRefusesAnOrderWithoutAStop(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec = mt5TestSized()
	s.Account.Balance = 10000
	s.Size, s.RiskPct, s.SL, s.Volume = mt5ByRisk, "1", "", "0.25"
	if _, err := a.mt5Request(mt5trade.Buy); err == nil {
		t.Fatal("an order with no stop was sized by risk")
	}
	s.SL = "1990"
	if _, err := a.mt5Request(mt5trade.Buy); err != nil {
		t.Fatalf("an order with a stop was refused: %v", err)
	}
}

// The confirmation says what leverage the order runs at, beside the one the
// broker gives: a trader sizing by risk still wants to see it.
func TestMT5ConfirmationSaysTheLeverage(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec = mt5TestSized()
	s.Account.Balance, s.Account.Equity, s.Account.Leverage = 10000, 10000, 500
	s.Volume = "0.5"
	req, err := a.mt5Request(mt5trade.Buy)
	if err != nil {
		t.Fatal(err)
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("杠杆")) {
		t.Fatalf("the confirmation does not show the leverage: %v", tt.Texts())
	}
	want := lang.F("账户 1:%d · 这一单 %s", 500, mt5LeverageText(mt5Leverage(s.Spec, 0.5, 2000.30, 10000)))
	if !tt.HasText(want) {
		t.Fatalf("the confirmation does not say %q: %v", want, tt.Texts())
	}
}
