package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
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

// The numbers the account panel offers are one line of text and a button for
// each number in it: a trader types the line once, presses what it makes, and
// the line is kept in the settings rather than thrown away with the panel. The
// line follows the way the order is being sized — the same number is lots in
// one way and a share of the balance in another.
func TestMT5PanelKeepsTheSizesItOffers(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open = true
	s.Size, s.Volume = mt5FixedLots, "0.01"
	s.Leverage, s.RiskPct = "2", "1"
	a.set.MT5Lots = "0.01 0.05 0.1"
	tt.Frame()
	tt.Frame()

	chip, ok := tt.Find(lang.F("%s %s", "0.05", lang.T("手")))
	if !ok {
		t.Fatalf("no 0.05 chip in the panel: %v", tt.Texts())
	}
	clickAt(tt, chip)
	if s.Volume != "0.05" || s.Size != mt5FixedLots {
		t.Fatalf("the chip left the order at %q in mode %q", s.Volume, s.Size)
	}
	// The box is the line: what is typed is what the buttons are, and a
	// number taken out of the line is not a button any more.
	a.set.MT5Lots = "2 4 6"
	tt.Frame()
	tt.Frame()
	if _, still := tt.Find(lang.F("%s %s", "0.05", lang.T("手"))); still {
		t.Fatalf("a number no longer in the box is still a button: %v", tt.Texts())
	}
	if _, ok := tt.Find(lang.F("%s %s", "6", lang.T("手"))); !ok {
		t.Fatalf("a number typed into the box made no button: %v", tt.Texts())
	}
	shot(t, tt, "mt5-account-panel")

	// Sized by the multiple, the panel shows the multiples: a number is the
	// mode and the figure together.
	s.Size, s.Leverage = mt5ByLev, "2"
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.F("%s %s", "0.05", lang.T("手"))); ok {
		t.Fatal("the lot row is still shown while the order is sized by the multiple")
	}
	multiples, ok := tt.Find(lang.F("%s %s", "5", lang.T("倍")))
	if !ok {
		t.Fatalf("no 5x chip in the panel: %v", tt.Texts())
	}
	clickAt(tt, multiples)
	if s.Size != mt5ByLev || s.Leverage != "5" {
		t.Fatalf("the multiple chip left %q at %q", s.Size, s.Leverage)
	}
	s.Size, s.RiskPct = mt5ByRisk, "1"
	tt.Frame()
	tt.Frame()
	risks, ok := tt.Find(lang.F("%s %s", "2", lang.T("%")))
	if !ok {
		t.Fatalf("no 2%% chip in the panel: %v", tt.Texts())
	}
	clickAt(tt, risks)
	if s.Size != mt5ByRisk || s.RiskPct != "2" {
		t.Fatalf("the risk chip left %q at %q", s.Size, s.RiskPct)
	}
}

// A line nobody has typed reads as the numbers the panel offers, so that the
// box and the buttons under it say the same thing the first time it is opened.
func TestMT5PanelFillsTheBoxFirst(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open = false
	tt.Frame()
	tt.Frame()
	pill, ok := tt.Find(lang.T("MT5 账户"))
	if !ok {
		t.Fatalf("no account pill on the bar: %v", tt.Texts())
	}
	clickAt(tt, pill)
	if !s.Open {
		t.Fatal("the pill did not open the panel")
	}
	if a.set.MT5Lots != mt5Presets[0].def {
		t.Fatalf("the box reads %q, want %q", a.set.MT5Lots, mt5Presets[0].def)
	}
	for _, w := range []string{"0.05", "1"} {
		if _, ok := tt.Find(lang.F("%s %s", w, lang.T("手"))); !ok {
			t.Fatalf("no %s chip by the box: %v", w, tt.Texts())
		}
	}
	shot(t, tt, "mt5-account-panel-default")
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
