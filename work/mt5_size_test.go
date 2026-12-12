package main

import (
	"math"
	"strings"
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
	a.publishUI()
	s.Account.Balance, s.Account.Equity = 10000, 10000
	a.publishUI()
	s.Volume, s.SL = "0.25", "1990"
	a.publishUI()

	if s.Size != mt5FixedLots && s.Size != "" {
		t.Fatalf("the panel starts in %q, not on the lots typed", s.Size)
	}
	vol, err := a.mt5SizeFor(mt5trade.Buy, 0, 1990)
	if err != nil || vol != 0.25 {
		t.Fatalf("fixed lots = %v, %v; want 0.25", vol, err)
	}

	s.Size, s.RiskPct = mt5ByRisk, "1"
	a.publishUI()
	vol, err = a.mt5SizeFor(mt5trade.Buy, 0, 1990) // ask 2000.30, 10.30 away
	if err != nil {
		t.Fatal(err)
	}
	want := 100 / (10.30 * 100) // 0.097…, cut to 0.09
	if vol != 0.09 {
		t.Fatalf("risk lots = %v, want %v", vol, want)
	}

	s.Size, s.Leverage = mt5ByLev, "10"
	a.publishUI()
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
	a.publishUI()
	s.Account.Balance = 10000
	a.publishUI()
	s.Size, s.RiskPct, s.SL, s.Volume = mt5ByRisk, "1", "", "0.25"
	a.publishUI()
	if _, err := a.mt5Request(mt5trade.Buy); err == nil {
		t.Fatal("an order with no stop was sized by risk")
	}
	s.SL = "1990"
	a.publishUI()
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
	a.publishUI()
	s.Account.Balance, s.Account.Equity, s.Account.Leverage = 10000, 10000, 500
	a.publishUI()
	s.Volume = "0.5"
	a.publishUI()
	req, err := a.mt5Request(mt5trade.Buy)
	if err != nil {
		t.Fatal(err)
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	a.publishUI()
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

// A size cut to the step is the step's own decimals, not the tail a float
// multiply leaves behind: 727 steps of 0.01 is 7.27, and the button says so
// rather than 7.2700000000000005, which no broker would take.
func TestMT5LotsFloorLeavesNoFloatTail(t *testing.T) {
	sp := mt5TestSized()
	lots, ok := mt5LotsFloor(7.2799999, sp)
	if !ok {
		t.Fatal("a size over seven lots was refused")
	}
	if lots != 7.27 {
		t.Fatalf("lots = %v, want exactly 7.27", lots)
	}
	if got := mt5Num(lots); got != "7.27" {
		t.Fatalf("the size reads %q, want 7.27", got)
	}
	// And whatever arithmetic produced, the text never shows a tail.
	for _, v := range []float64{7.2700000000000005, 0.30000000000000004, 1.0000000000000002} {
		if got := mt5Num(v); strings.Contains(got, "0000") {
			t.Fatalf("%v reads %q, which still carries a float tail", v, got)
		}
	}
}

// A menu of the size hangs from a button of the bar, and the bar under it is
// built again by the terminal's own read: a menu built again is a menu whose
// rows the pointer is no longer on, and a choice that lands on a row the frame
// replaced takes nothing. It is the menu that took a choice only the first
// time. The menu waits for the hand to leave it, as the bar does.
func TestMT5TheSizeMenuIsNotBuiltAgainUnderTheHand(t *testing.T) {
	a, tt := mt5TestOpen(t)
	tt.Frame()
	tt.Frame()
	click(t, tt, lang.T("手数怎么定"))
	row, ok := tt.Find(lang.T("风控"))
	if !ok {
		t.Fatalf("the menu did not open on its rows: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(row.X+row.W/2, row.Y+row.H/2))
	tt.Frame()
	tt.Frame()
	for i := 0; i < 20; i++ {
		a.post(func() {})
		tt.Frame()
		if a.mt5BumpPosted || a.mt5BumpPending != 0 {
			t.Fatalf("frame %d built the menu under the hand: posted=%v pending=%d",
				i, a.mt5BumpPosted, a.mt5BumpPending)
		}
	}
	// And the row the hand is on is the row it presses: the choice is taken.
	click(t, tt, lang.T("风控"))
	if s := a.mt5View(); s.Size != mt5ByRisk {
		t.Fatalf("the menu did not take 风控 after the market wrote under it: %q", s.Size)
	}
}

// The menu of the size takes a choice, and takes the next one too: the
// button opens it, a row closes it, and opening it again still chooses.
func TestMT5SizeMenuTakesASecondChoice(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	if s.Size != mt5FixedLots && s.Size != "" {
		t.Fatalf("the panel starts in %q, not on the lots typed", s.Size)
	}
	pick := func(label string) {
		t.Helper()
		click(t, tt, lang.T("手数怎么定"))
		click(t, tt, lang.T(label))
	}
	pick("风控")
	if s.Size != mt5ByRisk {
		t.Fatalf("the menu did not take 风控: %q", s.Size)
	}
	if s.Sizes {
		t.Fatal("the menu stayed open after a row was chosen")
	}
	pick("杠杆")
	if s.Size != mt5ByLev {
		t.Fatalf("the menu did not take 杠杆 the second time: %q", s.Size)
	}
}

// A step that is not a power of ten keeps its own decimals: 0.25 sizes to
// hundredths, so a quarter lot is not rounded down to a tenth.
func TestMT5LotsFloorKeepsAnOddStepDecimals(t *testing.T) {
	sp := mt5TestSized()
	sp.VolumeStep, sp.MinVolume = 0.25, 0.25
	lots, ok := mt5LotsFloor(0.9, sp)
	if !ok {
		t.Fatal("a size of three steps was refused")
	}
	if lots != 0.75 {
		t.Fatalf("lots = %v, want 0.75", lots)
	}
	if mt5trade.StepDecimals(0.25) != 2 {
		t.Fatalf("a step of 0.25 has %d decimals, want 2", mt5trade.StepDecimals(0.25))
	}
}

// A price the position could be closed at is worth money, and the money is
// the move from its own entry in the direction it holds: a long gains where a
// short loses. Where the terminal has not said what a point is worth there is
// no figure to give, and none is given.
func TestMT5ProfitAtCountsTheMoveFromTheEntry(t *testing.T) {
	sp := mt5trade.Spec{TickSize: 0.01, TickValue: 1} // a hundred a point, a lot
	buy := mt5trade.Position{Side: mt5trade.Buy, Volume: 0.5, PriceOpen: 3400}
	sell := buy
	sell.Side = mt5trade.Sell
	for _, c := range []struct {
		what  string
		p     mt5trade.Position
		price float64
		want  float64
	}{
		{"a long ten higher", buy, 3410, 500},
		{"a long ten lower", buy, 3390, -500},
		{"a short ten lower", sell, 3390, 500},
		{"a short ten higher", sell, 3410, -500},
		{"a long where it opened", buy, 3400, 0},
	} {
		got, ok := mt5ProfitAt(sp, c.p, c.price)
		if !ok || got != c.want {
			t.Fatalf("%s is worth %v (%v), want %v", c.what, got, ok, c.want)
		}
	}
	if got, ok := mt5ProfitAt(mt5trade.Spec{}, buy, 3410); ok {
		t.Fatalf("a worth was worked out without a tick value: %v", got)
	}
}

// The market's own cap is a size the server takes; a cap its step does not
// divide is a size it refuses. The size stops at the largest step under the
// cap — never over what was asked for, and never a size the server throws out.
func TestMT5LotsFloorStopsAtAStepUnderTheCap(t *testing.T) {
	sp := mt5TestSized()
	sp.MaxVolume, sp.VolumeStep = 5.13, 0.1
	lots, ok := mt5LotsFloor(9, sp)
	if !ok {
		t.Fatal("a size over the cap was refused instead of cut down to it")
	}
	if lots != 5.1 {
		t.Fatalf("lots = %v, want 5.1 (the cap cut to the step)", lots)
	}
}

// A cap under the market's own minimum cannot be traded at all: rounding it
// down leaves nothing, and handing over the cap would be a size refused.
func TestMT5LotsFloorRefusesACapUnderTheMinimum(t *testing.T) {
	sp := mt5TestSized()
	sp.MaxVolume, sp.MinVolume, sp.VolumeStep = 0.05, 0.1, 0.1
	if _, ok := mt5LotsFloor(1, sp); ok {
		t.Fatal("a size was worked out on a market whose cap is under its minimum")
	}
}
