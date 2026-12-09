package main

import (
	"testing"

	"candle/market"
)

// Three terminals as a machine with two brokers' demo accounts and a live one
// has. Nothing is chosen on the chart, so the live one is here to prove a
// real account is not bound by itself: a chart that names it binds it, and
// every write to it still waits for the answer that unlocks it.
func mt5TestTerminals() []market.MT5Terminal {
	return []market.MT5Terminal{
		{Title: "11111111 - BrokerA-Demo: 模拟账户 - Hedge - Broker A - [XAUUSD,M5]"},
		{Title: "22222222 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [EURUSD,M5]"},
		{Title: "33333333 - BrokerC-Live: 真实账户 - Hedge - Broker C - [XAUUSD,M5]"},
	}
}

// withMT5Terminals puts a machine's terminals in place for one test: what is
// running on this computer is not a fixture, and a test that reads it passes
// or fails with whatever the user happens to have open.
func withMT5Terminals(t *testing.T, terms []market.MT5Terminal) {
	t.Helper()
	old := mt5TerminalsOf
	mt5TerminalsOf = func() []market.MT5Terminal { return terms }
	t.Cleanup(func() { mt5TerminalsOf = old })
}

// Two demo accounts are two brokers' money, so the panel binds the one orders
// last went to rather than whichever is listed first.
func TestMT5PanelBindsTheTerminalItLastTradedWith(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	want := "22222222 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [EURUSD,M5]"
	a.set.MT5TradeTerminal = want
	if got := autoMT5Terminal(a); got != want {
		t.Fatalf("bound %q, want the one orders last went to %q", got, want)
	}
}

// A terminal closed for the afternoon must not lose the choice, and must not
// bind a live account in its place: it falls back to a demo one, and the
// choice comes back when the terminal does.
func TestMT5PanelFallsBackWhenTheChosenTerminalIsGone(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	gone := "99999999 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [EURUSD,M5]"
	a.set.MT5TradeTerminal = gone
	got := autoMT5Terminal(a)
	if got != "11111111 - BrokerA-Demo: 模拟账户 - Hedge - Broker A - [XAUUSD,M5]" {
		t.Fatalf("bound %q, want the first demo terminal", got)
	}
	if !mt5IsDemoTitle(got) {
		t.Fatalf("bound %q, which is not a demo account", got)
	}
}

// A live terminal is never bound by itself where the charts name none, even
// when it is the one that was chosen: the client would refuse its orders
// until somebody unlocked it, and a panel that appears bound to an account it
// cannot trade is worse than one bound to another.
func TestMT5PanelNeverBindsALiveAccountByItself(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	live := "33333333 - BrokerC-Live: 真实账户 - Hedge - Broker C - [XAUUSD,M5]"
	a.set.MT5TradeTerminal = live
	got := autoMT5Terminal(a)
	if got == live {
		t.Fatalf("bound the live terminal %q by itself", got)
	}
	if !mt5IsDemoTitle(got) {
		t.Fatalf("bound %q, which is not a demo account", got)
	}
}

// An automatic bind records nothing. A preference written by a bind nobody
// chose would be overwritten the moment a terminal was closed, and the choice
// would be gone for good.
func TestMT5AnAutomaticBindRecordsNoChoice(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	a.set.MT5TradeTerminal = ""
	if got := autoMT5Terminal(a); got == "" {
		t.Fatal("bound no terminal where a demo one is running")
	}
	if a.set.MT5TradeTerminal != "" {
		t.Fatalf("an automatic bind wrote %q as the choice", a.set.MT5TradeTerminal)
	}
}

// A choice made by hand is kept, and the next run binds it.
func TestMT5PickingATerminalKeepsItForTheNextRun(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	want := "22222222 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [EURUSD,M5]"
	a.mt5RememberTerminal(want)
	if a.set.MT5TradeTerminal != want {
		t.Fatalf("kept %q, want %q", a.set.MT5TradeTerminal, want)
	}
	if got := autoMT5Terminal(a); got != want {
		t.Fatalf("the next run bound %q, want %q", got, want)
	}
}

// Nothing is kept for a terminal that is not one: an empty title would clear
// the choice, which is the opposite of what an unbind should do.
func TestMT5NothingIsKeptForNoTerminal(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals())
	want := "22222222 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [EURUSD,M5]"
	a.set.MT5TradeTerminal = want
	a.mt5RememberTerminal("")
	if a.set.MT5TradeTerminal != want {
		t.Fatalf("an empty title replaced the choice with %q", a.set.MT5TradeTerminal)
	}
}

// The bind nobody chose writes nothing. The chosen terminal is away for the
// afternoon and another demo one is bound in its place; the choice must still
// be there, or the account orders go to changes by itself the first time a
// terminal is closed.
func TestMT5AnAutomaticBindLeavesTheChoiceAlone(t *testing.T) {
	a := testApp()
	withMT5Terminals(t, mt5TestTerminals()[:2])
	s := a.mt5View()
	// The panel is one state for the whole process: what a test left in it
	// reaches the next one.
	*s = mt5TradeState{On: true}
	t.Cleanup(func() { *a.mt5View() = mt5TradeState{} })
	gone := "99999999 - BrokerB-Demo: 模拟账户 - Hedge - Broker B - [EURUSD,M5]"
	a.set.MT5TradeTerminal = gone
	a.mt5BindAuto()
	if s.Terminal == "" {
		t.Fatal("no terminal was bound where two demo ones are running")
	}
	if a.set.MT5TradeTerminal != gone {
		t.Fatalf("an automatic bind replaced the choice %q with %q", gone, a.set.MT5TradeTerminal)
	}
}
