package main

import (
	"testing"

	"candle/mt5trade"
)

// A confirmation outlives the account it was made on: the dialog can stand
// open while another terminal is bound in the account panel, and the order
// would then go to the account that is there now, with the figures of the one
// it was worked out on.
func TestMT5ChangingTerminalDropsTheOrderInTheDialog(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Size, s.Volume = mt5FixedLots, "0.01"
	a.publishUI()
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatalf("the order did not reach the confirmation: %v", s.Message)
	}
	// The empty title is unbinding: it is the same change of account, and it
	// is the one that reaches no terminal, so a test can make it.
	a.mt5PickTerminal("", true)
	if s.Pending != nil {
		t.Fatal("the order waiting on a confirmation outlived the terminal it was made for")
	}
}

// The dialog names an account and a market, and both are checked again when
// it is answered: a dialog answered after the account has changed sends an
// order the trader never priced.
func TestMT5APendingOrderKnowsTheAccountItWasMadeOn(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	pend := mt5Pending{
		Request: mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.01},
		Account: mt5trade.Account{Login: 111},
	}
	s.Account = mt5trade.Account{Login: 222}
	a.publishUI()
	if why := a.mt5PendingAboutThisMarket(pend); why == "" {
		t.Fatal("an order for another account was about to be sent")
	}
	s.Account = mt5trade.Account{Login: 111}
	a.publishUI()
	if why := a.mt5PendingAboutThisMarket(pend); why != "" {
		t.Fatalf("the order's own account was refused: %v", why)
	}
	// The chart moving to another market is the same answer: the order is for
	// the one that is no longer on screen.
	other := pend
	other.Request.Symbol = "EURUSD"
	if why := a.mt5PendingAboutThisMarket(other); why == "" {
		t.Fatal("an order for another market was about to be sent")
	}
}

// FIFO holds within a market: a position in another one is not in the way of
// this one, and an account that closes the oldest first has an oldest for
// every market it holds.
func TestMT5FifoIsPerMarket(t *testing.T) {
	gold := mt5trade.Position{Ticket: 1, Symbol: "XAUUSD", OpenTime: 100}
	goldLater := mt5trade.Position{Ticket: 2, Symbol: "XAUUSD", OpenTime: 200}
	euro := mt5trade.Position{Ticket: 3, Symbol: "EURUSD", OpenTime: 50}
	held := []mt5trade.Position{gold, goldLater, euro}
	if why := mt5FifoHolds(held, gold); why != "" {
		t.Fatalf("the oldest of its market was refused: %v", why)
	}
	if why := mt5FifoHolds(held, goldLater); why == "" {
		t.Fatal("a position behind the oldest of its market was let through")
	}
	// The euro position is older than both, and still not in the way: FIFO
	// is counted per symbol.
	if why := mt5FifoHolds(held, euro); why != "" {
		t.Fatalf("another market's position was counted as this one's oldest: %v", why)
	}
	if got := mt5OldestOf(held, "XAUUSD"); got.Ticket != 1 {
		t.Fatalf("the oldest of XAUUSD is #%d, want #1", got.Ticket)
	}
}
