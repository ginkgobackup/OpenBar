package main

import (
	"strings"
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// What the check answers goes on the dialog as a figure, never as a gate: a
// broker that will not take an order says so when the order arrives, and this
// reading is here so the trader knows the price of pressing before pressing.
func TestTheConfirmationNamesTheMoneyAndSaysWhenItIsShort(t *testing.T) {
	for _, c := range []struct {
		why             string
		chk             *mt5trade.CheckResult
		wantFigure      []string // words the money row must carry
		wantShortfall   []string // words the warning must carry, nil for none
		forbidShortfall bool
	}{
		{
			why:             "nothing answered yet",
			chk:             nil,
			wantFigure:      []string{lang.T("查询中…")},
			forbidShortfall: true,
		},
		{
			why:             "an order the account can pay for",
			chk:             &mt5trade.CheckResult{Retcode: 0, Margin: 63.02, MarginFree: 19597.11},
			wantFigure:      []string{"63.02", "19597.11"},
			forbidShortfall: true,
		},
		{
			why:           "not enough margin",
			chk:           &mt5trade.CheckResult{Retcode: 10019, Margin: 320, MarginFree: 41.5},
			wantFigure:    []string{"320.00", "41.50"},
			wantShortfall: []string{lang.T("保证金不够"), "278.50"},
		},
		{
			why:           "a volume the server will not take",
			chk:           &mt5trade.CheckResult{Retcode: 10014},
			wantFigure:    []string{"—"},
			wantShortfall: []string{lang.T("服务器会拒绝"), lang.T("手数")},
		},
		{
			why:           "a frozen price",
			chk:           &mt5trade.CheckResult{Retcode: 10029},
			wantFigure:    []string{"—"},
			wantShortfall: []string{lang.T("服务器会拒绝"), lang.T("冻结")},
		},
	} {
		p := &mt5Pending{Check: c.chk}
		figure, shortfall := mt5PendingMargin(p, "USD")
		for _, want := range c.wantFigure {
			if !strings.Contains(figure, want) {
				t.Errorf("%s: the money row is %q, want it to carry %q", c.why, figure, want)
			}
		}
		if c.forbidShortfall && shortfall != "" {
			t.Errorf("%s: warned anyway with %q", c.why, shortfall)
		}
		for _, want := range c.wantShortfall {
			if !strings.Contains(shortfall, want) {
				t.Errorf("%s: the warning is %q, want it to carry %q", c.why, shortfall, want)
			}
		}
	}
}

// A check that cannot run at all leaves every money field at nought. The row
// must say nothing rather than invent a figure: "0.00" beside an order is a
// price the trader would read as free.
func TestACheckThatCouldNotRunNamesNoMoney(t *testing.T) {
	figure, shortfall := mt5PendingMargin(&mt5Pending{Check: &mt5trade.CheckResult{}}, "USD")
	if strings.Contains(figure, "0.00") {
		t.Fatalf("a failed check printed a figure: %q", figure)
	}
	if shortfall != "" {
		t.Fatalf("a failed check warned: %q", shortfall)
	}
}

// Pressing a buy asks the server what it costs while the dialog is up. The
// stub answers instead of a terminal, which is the whole of what the dialog
// needs to know: the row is filled from the request that is about to be sent.
func TestMT5TheConfirmationPricesTheOrderBeforeItIsSent(t *testing.T) {
	a, tt := mt5TestOpen(t)
	a.spawn = func(f func()) { f() }
	var asked mt5trade.Request
	a.mt5Check = func(_ *mt5trade.Client, req mt5trade.Request) *mt5trade.CheckResult {
		asked = req
		return &mt5trade.CheckResult{Retcode: 10019, Margin: 320, MarginFree: 41.5}
	}
	s := a.mt5View()
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatal("the order went out without asking")
	}
	tt.Frame()
	tt.Frame()
	if asked.Symbol != "XAUUSD" || asked.Volume != 0.01 {
		t.Fatalf("the check was asked about %v %.2f lots, not the order in the dialog", asked.Symbol, asked.Volume)
	}
	if s.Pending.Check == nil || s.Pending.Check.Retcode != 10019 {
		t.Fatalf("the answer never reached the dialog: %+v", s.Pending.Check)
	}
	shot(t, tt, "mt5-confirm-margin-short")
}

// A dialog that has to be scrolled is a dialog whose last row is not read: the
// rows and the warning have to fit the box the panel opens.
func TestMT5TheConfirmDialogFitsItsBox(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Pending = &mt5Pending{
		Request: mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Sell, Kind: mt5trade.Market, Volume: 0.44},
		Account: s.Account, Spec: s.Spec,
		Check: &mt5trade.CheckResult{Retcode: 10019, Margin: 3200.5, MarginFree: 41.5},
	}
	tt.Frame()
	tt.Frame()
	dlg, ok := tt.Find(lang.T("确认 MT5 下单"))
	if !ok {
		t.Fatal("the dialog was not drawn")
	}
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatal("the bar was not drawn")
	}
	t.Logf("dialog y %.1f..%.1f, bar y %.1f..%.1f", dlg.Y, dlg.Y+dlg.H, bar.Y, bar.Y+bar.H)
	if dlg.Y+dlg.H > bar.Y {
		t.Fatalf("the dialog covers the bar: it ends at %.1f, the bar starts at %.1f", dlg.Y+dlg.H, bar.Y)
	}
	if dlg.Y < 0 {
		t.Fatalf("the dialog runs off the top of the window: it starts at %.1f", dlg.Y)
	}
	shot(t, tt, "mt5-confirm-margin")
}
