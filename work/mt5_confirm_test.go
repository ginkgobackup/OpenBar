package main

import (
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// A dialog that has to be scrolled is a dialog whose last row is not read: the
// rows have to fit the box the panel opens, above the bar rather than over it.
// The dialog is placed from the bar up for this reason — a height guessed at
// the plot's middle grows downwards, and a row added later ends up under the
// toolbar.
func TestMT5TheConfirmDialogFitsItsBox(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Pending = &mt5Pending{
		Request: mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Sell, Kind: mt5trade.Market, Volume: 0.44},
		Account: s.Account, Spec: s.Spec,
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
	shot(t, tt, "mt5-confirm")
}
