package main

import (
	"testing"

	"candle/market"
	"candle/mt5trade"
)

// The bar trades where the candles come from. A chart read from a terminal and
// a bar bound to another are two accounts: the order is priced from one quote
// and sent to the other.
func TestMT5ThePanelBindsTheTerminalTheChartsRead(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	live := mt5TestTerminals()[2].Title
	a.set.MT5Terminal = live
	if got := autoMT5Terminal(a); got != live {
		t.Fatalf("bound %q, want the terminal the charts read %q", got, live)
	}
	// A real login is bound like any other: what keeps it from being written
	// to is the answer that unlocks it, not the binding.
	if !mt5IsDemoTitle(live) && mt5IsDemoTitle(autoMT5Terminal(a)) {
		t.Fatal("the chart's real terminal was passed over for a demo one")
	}
}

// A title is a caption, and the tail of it is whatever chart the terminal is
// showing. Saved one afternoon with gold in the window and compared as a whole
// title, the binding stopped naming its own terminal the next morning.
func TestMT5ATitleFromAnotherDayStillNamesItsTerminal(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	a.set.MT5TradeTerminal = "22222222 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [GBPUSD,M15]"
	if got := autoMT5Terminal(a); got != mt5TestTerminals()[1].Title {
		t.Fatalf("bound %q, want the terminal of that account %q", got, mt5TestTerminals()[1].Title)
	}
}

// A login is switched in the terminal's own menu, and neither its window nor a
// binding saved from it says so. The account read is the truth: the panel is
// bound to the account the terminal serves, and to the window that serves it.
func TestMT5AnAccountSwitchedInTheTerminalRebindsThePanel(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	withMT5Terminals(t, mt5TestTerminals())
	moved := mt5TestTerminals()[1].Title
	rd := mt5Read{
		Account: mt5trade.Account{Login: 22222222, Server: "BrokerB-Demo", Demo: true},
		Spec:    s.Spec,
	}
	if !a.mt5ApplyRead(s.Terminal, 0, s.applied+1, false, rd) {
		t.Fatal("a read of another account left the panel bound to the old one")
	}
	if s.Login != 22222222 || s.Terminal != moved {
		t.Fatalf("bound %d %q, want 22222222 %q", s.Login, s.Terminal, moved)
	}
}

// Where no window says which login it serves, the login is still corrected:
// a panel that kept the old one refuses every order with "not the account
// this was made for" while the terminal sits there serving another.
func TestMT5APanelBoundToTheWrongLoginIsReboundAnyway(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	// One terminal, and its window does not name the account in it.
	withMT5Terminals(t, []market.MT5Terminal{{Title: "MetaTrader 5"}})
	rd := mt5Read{
		Account: mt5trade.Account{Login: 22222222, Server: "BrokerB-Demo", Demo: true},
		Spec:    s.Spec,
	}
	if !a.mt5ApplyRead(s.Terminal, 0, s.applied+1, false, rd) {
		t.Fatal("the panel kept a login no terminal is logged into")
	}
	if s.Login != 22222222 {
		t.Fatalf("bound login %d, want the one the terminal serves", s.Login)
	}
}

// A read of the account the panel is already bound to moves nothing: the
// follow reads once a second, and a binding rewritten on each of them is a
// chart reloaded once a second.
func TestMT5AReadOfTheSameAccountMovesNothing(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	withMT5Terminals(t, mt5TestTerminals())
	rd := mt5Read{Account: s.Account, Spec: s.Spec}
	if a.mt5ApplyRead(s.Terminal, 0, s.applied+1, false, rd) {
		t.Fatal("a read of the same account moved the binding")
	}
}

// The charts read what the panel trades with: an account switched in the
// terminal is another account's quote, another account's history, and the one
// already on screen belongs to the terminal that is gone.
func TestMT5TheChartsFollowAnAccountSwitch(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	withMT5Terminals(t, mt5TestTerminals())
	var reopened int
	a.reopenMT5 = func() { reopened++ }
	moved := mt5TestTerminals()[1].Title
	rd := mt5Read{
		Account: mt5trade.Account{Login: 22222222, Server: "BrokerB-Demo", Demo: true},
		Spec:    s.Spec,
	}
	if !a.mt5ApplyRead(s.Terminal, 0, s.applied+1, false, rd) {
		t.Fatal("the panel did not follow the account the terminal serves")
	}
	a.mt5Relinked()
	if a.set.MT5Terminal != moved {
		t.Fatalf("the charts still read %q, want %q", a.set.MT5Terminal, moved)
	}
	if a.mt5.Terminal != moved {
		t.Fatalf("the feed is bound to %q, want %q", a.mt5.Terminal, moved)
	}
	if reopened != 1 {
		t.Fatalf("reopened %d charts, want the one on screen", reopened)
	}
}

// Picking a terminal in the account panel is picking the one the charts read:
// there is one binding, so the candles and the orders cannot be two accounts.
func TestMT5PickingATerminalMovesTheChartsToo(t *testing.T) {
	a, _ := mt5TestOpen(t)
	withMT5Terminals(t, mt5TestTerminals())
	var reopened int
	a.reopenMT5 = func() { reopened++ }
	want := mt5TestTerminals()[1].Title
	a.mt5PickTerminal(want, true)
	if a.set.MT5Terminal != want || a.mt5.Terminal != want {
		t.Fatalf("charts read %q, feed bound to %q, want %q", a.set.MT5Terminal, a.mt5.Terminal, want)
	}
	if reopened != 1 {
		t.Fatalf("reopened %d charts, want the one on screen", reopened)
	}
}

// "Whichever terminal answers" is what the charts read before anybody chose
// one, and a panel bound to another would price one account and send to the
// next: the automatic bind pins the charts to the terminal it bound. A chart
// that already names a terminal is a choice of its own and is left alone.
func TestMT5AnAutomaticBindPinsAnUnchosenChartOnly(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	s := a.mt5View()
	*s = mt5TradeState{On: true}
	t.Cleanup(func() { *a.mt5View() = mt5TradeState{} })
	a.set.MT5Terminal = ""
	a.mt5BindAuto()
	if a.set.MT5Terminal != s.Terminal || s.Terminal == "" {
		t.Fatalf("charts read %q, panel bound %q", a.set.MT5Terminal, s.Terminal)
	}

	// The chosen terminal is away for the afternoon: the panel falls back to
	// one that is running, and the choice is still there when it comes back.
	*s = mt5TradeState{On: true}
	gone := "99999999 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [EURUSD,M5]"
	a.set.MT5Terminal = gone
	a.mt5BindAuto()
	if s.Terminal == "" {
		t.Fatal("no terminal was bound while two demo ones are running")
	}
	if a.set.MT5Terminal != gone {
		t.Fatalf("an automatic bind replaced the chart's terminal %q with %q", gone, a.set.MT5Terminal)
	}
}

// A panel opened again after a terminal was chosen in the settings trades with
// the one the charts now read: the bar is shut for an afternoon, not for a
// different account.
func TestMT5AnOpenedBarFollowsTheChartsTerminal(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	withMT5Terminals(t, mt5TestTerminals())
	want := mt5TestTerminals()[1].Title
	a.set.MT5Terminal = want
	s.bindTried = false
	a.publishUI()
	a.mt5BindAuto()
	if s.Terminal != want {
		t.Fatalf("the bar is bound to %q, want the charts' %q", s.Terminal, want)
	}
}

// A terminal chosen in the settings is a change of the account the bar's
// orders go to as well, and an open panel is never left trading one the charts
// have stopped reading.
func TestMT5TheSettingsTerminalTakesThePanelWithIt(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	withMT5Terminals(t, mt5TestTerminals())
	want := mt5TestTerminals()[1].Title
	a.set.MT5Terminal = want
	a.mt5FollowChartTerminal()
	if s.Terminal != want {
		t.Fatalf("the panel is bound to %q, want the charts' %q", s.Terminal, want)
	}
	// "Whichever terminal answers" is no title to bind: the panel keeps the
	// one it has rather than being unbound behind the trader's back.
	a.set.MT5Terminal = ""
	a.mt5FollowChartTerminal()
	if s.Terminal != want {
		t.Fatalf("an automatic chart terminal unbound the panel: %q", s.Terminal)
	}
}
