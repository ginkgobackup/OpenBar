package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// 进入 MT5 品种就把下单栏带出来，面板里的选择留着。

// clickAt presses the middle of b and lets the frames that follow act on it.
func clickAt(tt *ui.Tester, b ui.Rect) {
	tt.Move(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	tt.Frame()
}

// A market the terminal trades opens with its bar: a trader who opens gold
// means to trade gold.
func TestMT5BarComesUpWithTheMarket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5Trade() // shut, as a trader leaves it
	if s.On {
		t.Fatal("the bar did not shut")
	}
	a.open("MT5:EURUSD", "1h")
	if !s.On {
		t.Fatal("another MT5 market did not bring the bar up")
	}
	// Closed on a chart, it stays closed on that chart: coming back to it is
	// not an arrival, and the button is still there for the trader who wants
	// it back.
	a.toggleMT5Trade()
	a.open("MT5:EURUSD", "1h")
	if s.On {
		t.Fatal("a bar closed on this chart came back by itself")
	}
	a.open("MT5:XAUUSD", "1h")
	if !s.On {
		t.Fatal("another MT5 market did not bring the bar up")
	}
	// A chart that is not the terminal's leaves it alone: it is shut, and
	// stays shut, for a market with no order to place.
	a.toggleMT5Trade()
	a.open("BTCUSDT", "1h")
	if s.On {
		t.Fatal("a chart with no MT5 order opened the bar")
	}
}

// The sizes the bar is set to come back beside the field: the caret opens the
// numbers last used, newest first, and one press puts one back in the field.
// Nothing is typed into a list — the bar writes it as it is used.
func TestMT5BarRecallsTheNumbersItWasSetTo(t *testing.T) {
	a, tt := mt5TestOpen(t)
	a.file = filepath.Join(t.TempDir(), "settings.json")
	s := a.mt5View()
	s.Size = mt5FixedLots
	for _, v := range []string{"0.07", "0.13"} {
		s.Volume = v
		a.mt5RememberSize()
	}
	if got := a.set.MT5LotSizes; len(got) < 2 || got[0] != 0.13 || got[1] != 0.07 {
		t.Fatalf("the sizes were kept as %v, want 0.13 then 0.07", got)
	}
	// Sending the same size again moves it to the front rather than adding a
	// second of it; the defaults it was set over trail it.
	s.Volume = "0.07"
	a.mt5RememberSize()
	if got := a.set.MT5LotSizes; got[0] != 0.07 || got[1] != 0.13 || slices.Index(got[1:], 0.07) >= 0 {
		t.Fatalf("a size used twice is kept as %v", got)
	}
	// And the list stops at what a menu can be read at.
	for i := 1; i <= mt5MaxRecall+3; i++ {
		a.mt5Remember(mt5Presets[0], float64(i)/10+0.01)
	}
	if got := len(a.set.MT5LotSizes); got != mt5MaxRecall {
		t.Fatalf("the list grew to %d, want %d", got, mt5MaxRecall)
	}

	// The menu is that list, and a row sets the field.
	s.Size, s.Volume = mt5FixedLots, "0.5"
	tt.Frame()
	tt.Frame()
	caret, ok := tt.Find(lang.F("最近用过的%s", lang.T("固定手数")))
	if !ok {
		t.Fatalf("no caret beside the lot field: %v", tt.Texts())
	}
	clickAt(tt, caret)
	if !s.Recall {
		t.Fatal("the caret did not open the numbers")
	}
	newest := mt5PresetText(a.set.MT5LotSizes[0])
	row, ok := tt.Find(lang.F("%s %s", newest, lang.T("手")))
	if !ok {
		t.Fatalf("no %s in the menu: %v", newest, tt.Texts())
	}
	shot(t, tt, "mt5-size-recall")
	clickAt(tt, row)
	if s.Size != mt5FixedLots || s.Volume != newest {
		t.Fatalf("the row left the order at %q in mode %q", s.Volume, s.Size)
	}
	if s.Recall {
		t.Fatal("the menu stayed open after a number was taken from it")
	}

	// The other two ways of sizing have their own numbers: the same figure
	// means a multiple in one and a share of the balance in another.
	s.Size, s.Leverage = mt5ByLev, "7"
	a.mt5RememberSize()
	if len(a.set.MT5LevSizes) == 0 || a.set.MT5LevSizes[0] != 7 {
		t.Fatalf("the multiple was kept as %v", a.set.MT5LevSizes)
	}
	if got := a.set.MT5LotSizes; len(got) != mt5MaxRecall || slices.Contains(got, 7) {
		t.Fatalf("a multiple went into the lots: %v", got)
	}
}

// A bar opened again starts at the numbers last set in it: the memory is the
// field's own, not a list kept elsewhere.
func TestMT5BarOpensAtTheSizeLastSent(t *testing.T) {
	a, _ := mt5TestOpen(t)
	a.file = filepath.Join(t.TempDir(), "settings.json")
	s := a.mt5View()
	s.Size, s.Volume = mt5FixedLots, "0.42"
	a.mt5RememberSize()
	s.Volume, s.Leverage, s.RiskPct = "", "", ""
	a.mt5Show()
	if s.Volume != "0.42" {
		t.Fatalf("the bar opened at %q lots, want 0.42", s.Volume)
	}
	if s.Leverage != mt5PresetText(mt5Presets[1].def[0]) || s.RiskPct != mt5PresetText(mt5Presets[2].def[0]) {
		t.Fatalf("the other fields opened at %q and %q", s.Leverage, s.RiskPct)
	}
}

// The size on the button is the size the server gets. The market's step used
// to be checked here and left off the number, so the bar offered 0.015 lots
// and the terminal bought 0.01 — and in fixed lots the box, which is where
// the size is read, kept saying 0.015.
func TestMT5SizeIsCutToTheStepBeforeItIsShown(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Size, s.Volume = mt5FixedLots, "0.015"
	if vol, err := a.mt5SizeFor(mt5trade.Buy, 0, 0); err != nil || vol != 0.01 {
		t.Fatalf("0.015 lots sized as %v (%v), want the 0.01 the step leaves", vol, err)
	}
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatalf("the order did not reach the confirmation: %v", s.Message)
	}
	if got := s.Pending.Request.Volume; got != 0.01 {
		t.Fatalf("the order went out as %v lots, want 0.01", got)
	}
	if s.Volume != "0.01" {
		t.Fatalf("the box still says %q after the step cut the size", s.Volume)
	}
}

// The multiples the bar offers out of the box: three is a size a stop is often
// put at, twenty is one nothing is, so the third replaces the fifth.
func TestMT5LeverageOffersThreeNotTwenty(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Size, s.Leverage = mt5ByLev, "1"
	s.Recall = true
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.F("%s %s", "3", lang.T("倍"))); !ok {
		t.Fatalf("no 3x in the menu: %v", tt.Texts())
	}
	if _, ok := tt.Find(lang.F("%s %s", "20", lang.T("倍"))); ok {
		t.Fatal("20x is still offered")
	}
	shot(t, tt, "mt5-lev-recall")
}

// The switch the panel keeps is kept: closing the bar and opening it again
// leaves it where the trader put it, and so does the next run.
func TestMT5ConfirmSwitchIsKept(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open, s.Confirm = true, true
	tt.Frame()
	tt.Frame()
	row, ok := tt.Find(lang.T("开启二次确认"))
	if !ok {
		t.Fatalf("no switch in the panel: %v", tt.Texts())
	}
	shot(t, tt, "mt5-account-panel")
	clickAt(tt, row)
	if s.Confirm {
		t.Fatal("the switch did not turn the confirmation off")
	}
	if !a.set.MT5SkipConfirm {
		t.Fatal("the switch was not written to the settings")
	}
	// Shut the bar and bring it back: the choice stands.
	a.toggleMT5Trade()
	a.toggleMT5Trade()
	if !s.On || s.Confirm {
		t.Fatalf("opening the bar again put the confirmation back: on %v, confirm %v", s.On, s.Confirm)
	}
}

// The drawn order's multiple is read beside the button that sends it, and it
// is read before the lines are put down: while they are still following the
// pointer the figure is worked out from them as they stand.
func TestMT5DrawnOrderReadsItsLeverage(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	// Sized by risk, so the figure moves with the stop the pointer carries.
	s.Size, s.RiskPct, s.Volume = mt5ByRisk, "1", "0.01"
	s.Line = &mt5LineOrder{SL: 3780.00, TP: 3790.00, Symbol: "XAUUSD", Placing: true}
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("杠杆")) {
		t.Fatalf("no multiple beside the button: %v", tt.Texts())
	}
	read := func() string {
		req, err := a.mt5LineOrderRequest()
		if err != nil {
			t.Fatalf("no request for the lines: %v", err)
		}
		at := mt5OrderRef(s.Spec, req.Side, 0)
		return mt5LeverageText(mt5Leverage(s.Spec, req.Volume, at, s.Account.Equity))
	}
	near := read()
	if !tt.HasText(near) {
		t.Fatalf("the multiple %q is not on the bar: %v", near, tt.Texts())
	}
	shot(t, tt, "mt5-line-leverage")

	// The stop comes halfway to the price: the size doubles, and the
	// multiple with it, with the lines still in the air.
	s.Line.SL = 3781.00
	tt.Frame()
	tt.Frame()
	far := read()
	if far == near {
		t.Fatalf("the multiple did not move with the stop: %q", far)
	}
	if !tt.HasText(far) {
		t.Fatalf("the moved multiple %q is not on the bar: %v", far, tt.Texts())
	}
}
