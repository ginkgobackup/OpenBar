package main

import (
	"context"
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// The lines' own watch: it reads every market a line stands in, whether or
// not the MT5 panel is open and whatever the chart is showing.

// mt5TestWatch gives the panel a chart of gold, the terminal bound, and no
// lines kept in this machine's own file.
func mt5TestWatch(t *testing.T) (*application, mt5trade.Position) {
	t.Helper()
	mt5ReduceLinesPathOf = func() string { return "" }
	t.Cleanup(func() { mt5ReduceLinesPathOf = mt5ReduceLinesPath })
	a, _, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	s.Reduce.Lines, s.Reduce.Carry = nil, nil
	s.Reduce.watchStop, s.Reduce.watching = nil, false
	return a, own
}

// The watch reads every market a line stands in, on the terminal the line was
// drawn on — not the market the chart happens to be showing.
func TestMT5ReduceWatchAsksForEveryMarketOfALine(t *testing.T) {
	a, p := mt5TestWatch(t)
	s := a.mt5View()
	other := "EURUSD"
	s.Reduce.Lines = []mt5ReduceLine{
		{Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login},
		{Key: "b", Ticket: 5, Symbol: other, Terminal: s.Terminal, Login: s.Login},
		{Key: "c", Ticket: 6, Symbol: other, Terminal: s.Terminal, Login: s.Login, OnClose: true, Interval: "5m"},
	}
	asks := a.mt5ReduceAsks(s.Reduce.Lines)
	if len(asks) != 2 {
		t.Fatalf("%d markets asked for, want the two the lines stand in: %+v", len(asks), asks)
	}
	bySymbol := map[string]mt5ReduceAsk{}
	for _, ask := range asks {
		bySymbol[ask.Symbol] = ask
	}
	if ask := bySymbol[p.Symbol]; ask.Term != s.Terminal || ask.Bars {
		t.Fatalf("gold is asked for as %+v, want the terminal's quote alone", ask)
	}
	// One line of the other market waits for a bar to close, so that market
	// is read with its bars — on the size the line carries.
	if ask := bySymbol[other]; !ask.Bars || ask.Interval != "5m" {
		t.Fatalf("the market with a line that waits is asked for as %+v, want its 5m bars", ask)
	}
}

// A line carries the terminal it was drawn on: a panel rebound to another
// terminal must not move the watch onto another account's positions.
func TestMT5ReduceWatchKeepsTheTerminalALineWasDrawnOn(t *testing.T) {
	a, p := mt5TestWatch(t)
	s := a.mt5View()
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: "60150934 - TradeMaxGlobal-Demo", Login: 60150934,
	}}
	s.Terminal, s.Login = "99999999 - AnotherBroker-Demo", 99999999
	term, login := a.mt5ReduceTermOf(s.Reduce.Lines[0])
	if term != "60150934 - TradeMaxGlobal-Demo" || login != 60150934 {
		t.Fatalf("the line is read on %q/%d, want the terminal it was drawn on", term, login)
	}
	// A line from a file written before the terminal was kept falls back to
	// the panel's own binding.
	s.Reduce.Lines[0].Terminal, s.Reduce.Lines[0].Login = "", 0
	if term, login := a.mt5ReduceTermOf(s.Reduce.Lines[0]); term != s.Terminal || login != s.Login {
		t.Fatalf("a line with no terminal of its own is read on %q/%d, want the panel's", term, login)
	}
}

// A line of a market the chart is not showing is watched all the same: the
// panel may be shut and the chart on another market, and the read still
// decides the line's fate. Here the price has reached it, and the account the
// watch read refuses the close — which says the decision was taken for a
// market nothing on screen is showing.
func TestMT5ReduceWatchDecidesALineOfAMarketTheChartIsNotShowing(t *testing.T) {
	a, p := mt5TestWatch(t)
	s := a.mt5View()
	s.On = false // the MT5 panel is shut
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login,
		Price: 100, Above: false,
	}}
	reads := []mt5LineRead{{
		Term: s.Terminal, Login: s.Login, Symbol: p.Symbol,
		Spec:      mt5trade.Spec{Symbol: p.Symbol, Digits: 2, Point: 0.01, Bid: 99, Ask: 99.3},
		Account:   mt5trade.Account{Demo: false, Trading: true, Expert: true},
		Positions: []mt5trade.Position{p},
	}}
	a.mt5ReduceWatchApply(s.Reduce.watchGen, reads)
	if s.Message != lang.T("终端登录的是实盘账户：本面板只做模拟账户，已拒绝交易") {
		t.Fatalf("the watch did not decide this line: %q", s.Message)
	}
	if s.Reduce.Lines[0].Fired {
		t.Fatal("a close was sent to an account that is not a demo one")
	}
}

// A market that could not be read leaves its lines exactly as they were: a
// terminal that did not answer is not a position that is gone.
func TestMT5ReduceWatchKeepsTheLinesOfAMarketItCouldNotRead(t *testing.T) {
	a, p := mt5TestWatch(t)
	s := a.mt5View()
	s.Writing = true
	s.Reduce.Lines = []mt5ReduceLine{
		{Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login, Price: 100},
		{Key: "b", Ticket: 5, Symbol: "EURUSD", Terminal: s.Terminal, Login: s.Login, Price: 1},
	}
	reads := []mt5LineRead{
		{Term: s.Terminal, Symbol: p.Symbol, Spec: mt5trade.Spec{Point: 0.01}, Positions: nil},
		{Term: s.Terminal, Symbol: "EURUSD", Err: mt5trade.Errf(mt5trade.CodeNoTerminal, nil)},
	}
	a.mt5ReduceWatchApply(s.Reduce.watchGen, reads)
	if len(s.Reduce.Lines) != 1 || s.Reduce.Lines[0].Key != "b" {
		t.Fatalf("the lines are %+v, want the unread market's line kept and the closed one's dropped", s.Reduce.Lines)
	}
	if s.Reduce.watchErr == "" {
		t.Fatal("a market that could not be read said nothing about it")
	}
}

// A line that failed to fire is left alone for a while rather than asked
// again every second.
func TestMT5ReduceWatchWaitsAfterAFailedClose(t *testing.T) {
	a, p := mt5TestWatch(t)
	s := a.mt5View()
	s.Writing = true
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login,
		Price: 100, Above: false, FailedAt: 1,
	}}
	reads := []mt5LineRead{{
		Term: s.Terminal, Symbol: p.Symbol, Spec: mt5trade.Spec{Point: 0.01, Bid: 99},
		Account: mt5trade.Account{Demo: true}, Positions: []mt5trade.Position{p},
	}}
	a.mt5ReduceWatchApply(s.Reduce.watchGen, reads)
	if s.Reduce.Lines[0].Fired {
		t.Fatal("a line that had just failed was tried again at once")
	}
}

// A read that was on its way when the watch was stopped belongs to nothing.
func TestMT5ReduceWatchDropsAReadFromBeforeItWasStopped(t *testing.T) {
	a, p := mt5TestWatch(t)
	s := a.mt5View()
	s.Writing = true
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login,
		Price: 100, Above: false,
	}}
	gen := s.Reduce.watchGen
	a.stopMT5ReduceWatch()
	a.mt5ReduceWatchApply(gen, []mt5LineRead{{
		Term: s.Terminal, Symbol: p.Symbol, Spec: mt5trade.Spec{Point: 0.01, Bid: 99},
		Account: mt5trade.Account{Demo: true}, Positions: []mt5trade.Position{p},
	}})
	if len(s.Reduce.Lines) != 1 {
		t.Fatal("a read from before the watch was stopped landed on the lines")
	}
}

// Nothing is read at all when there are no lines: the watch costs a machine
// that has never drawn one nothing.
func TestMT5ReduceWatchReadsNothingWithoutLines(t *testing.T) {
	a, _ := mt5TestWatch(t)
	s := a.mt5View()
	s.Reduce.Lines = nil
	asked := false
	a.spawn = func(func()) { asked = true }
	a.mt5ReduceWatchTick(context.Background())
	if asked || s.Reduce.watching {
		t.Fatal("the watch read a terminal with no line to keep")
	}
}

// Starting the watch twice makes one watcher, and stopping it lets go of
// everything it held.
func TestMT5ReduceWatchStartsOnceAndStops(t *testing.T) {
	a, _ := mt5TestWatch(t)
	s := a.mt5View()
	a.startMT5ReduceWatch()
	if s.Reduce.watchStop == nil {
		t.Fatal("the watch did not start")
	}
	first := s.Reduce.watchStop
	a.startMT5ReduceWatch()
	if s.Reduce.watchStop == nil {
		t.Fatal("the second start replaced the first watcher")
	}
	_ = first
	a.stopMT5ReduceWatch()
	if s.Reduce.watchStop != nil || s.Reduce.watching {
		t.Fatal("the watch was stopped and still holds a terminal")
	}
}

// The panel says the lines are watched in the background, and says why when
// the watch could not read a market.
func TestMT5ReducePanelSaysTheLinesAreWatched(t *testing.T) {
	a, tt, p, _ := mt5TestReduce(t)
	s := a.mt5View()
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 2000.55, Above: false,
		Volume: 50, IsPercent: true, Terminal: s.Terminal, Login: s.Login,
	}}
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("后台监控中：%d 条线", 1)) {
		t.Fatalf("the panel does not say the lines are watched: %v", tt.Texts())
	}
	s.Reduce.watchErr = lang.T("未选择终端")
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("后台监控中断：%s", lang.T("未选择终端"))) {
		t.Fatalf("the panel does not say the watch stopped: %v", tt.Texts())
	}
}
