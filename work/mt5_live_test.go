package main

import (
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestReal turns the panel's account into a real one, locked: the state
// every test of the unlock starts from. The login and the server are the two
// halves of the key the answer is written under.
func mt5TestReal(a *application) {
	s := a.mt5View()
	s.Account.Demo = false
	a.publishUI()
	s.Account.Login = 60150934
	a.publishUI()
	s.Account.Server = "TradeMaxGlobal-Live"
	a.publishUI()
	s.Login = 60150934
	a.publishUI()
	s.Terminal = "60150934 - TradeMaxGlobal-Live - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	a.publishUI()
	s.LiveAsk = false
	a.publishUI()
	a.set.MT5LiveAccounts = nil
}

// A real account is read and not written to until somebody answers for it.
// The numbers on the panel are real money, and so is being wrong about them.
func TestMT5ARealAccountIsLockedUntilSomebodyAnswersForIt(t *testing.T) {
	a, _ := mt5TestOpen(t)
	mt5TestReal(a)
	if why := a.mt5WriteBlocked(); why != lang.T("实盘账户还没解锁：在「MT5 账户」面板里确认用这个账户交易") {
		t.Fatalf("a locked real account: %q", why)
	}
	a.mt5UnlockLive(a.mt5View().Account)
	if why := a.mt5WriteBlocked(); why != "" {
		t.Fatalf("an answered real account is still blocked: %q", why)
	}
}

// The answer is written under login@server, not the login alone: two brokers
// hand out the same number, and one broker's answer must not trade another
// broker's account.
func TestMT5AnAnswerNamesOneBrokersAccount(t *testing.T) {
	a, _ := mt5TestOpen(t)
	mt5TestReal(a)
	acct := a.mt5View().Account
	a.mt5UnlockLive(acct)
	if !a.mt5LiveUnlocked(acct) {
		t.Fatal("the account that was answered for is not unlocked")
	}
	other := acct
	other.Server = "AnotherBroker-Live"
	if a.mt5LiveUnlocked(other) {
		t.Fatal("a login number another broker also hands out was unlocked by this one's answer")
	}
}

// A real account asks before it sends, whatever the panel's switch says: that
// switch is about a panel somebody is learning, and a real order is not the
// place to learn it.
func TestMT5ARealAccountAlwaysAsks(t *testing.T) {
	a, _ := mt5TestOpen(t)
	mt5TestReal(a)
	s := a.mt5View()
	a.mt5UnlockLive(s.Account)
	s.Confirm = false
	a.publishUI()
	if !a.mt5AskBeforeSend() {
		t.Fatal("a real account would have sent on one press because the demo switch was off")
	}
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatal("the order went out without a confirmation")
	}
}

// On a netting account a market is held one way at a time: a sell while a
// long stands shrinks it instead of opening the trade the panel shows a size
// and a risk for, so the panel refuses it and names the row that can do it.
func TestMT5ANettingAccountWillNotOpenAgainstItself(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Account.Hedge = false
	a.publishUI()
	s.Positions = []mt5trade.Position{{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
	}}
	a.publishUI()
	if why := a.mt5NettingBlock(mt5trade.Sell); why == "" {
		t.Fatal("a netting account let a sell through over a long")
	}
	if why := a.mt5NettingBlock(mt5trade.Buy); why != "" {
		t.Fatalf("a netting account refused a buy beside a long: %q", why)
	}
	s.Account.Hedge = true
	a.publishUI()
	if why := a.mt5NettingBlock(mt5trade.Sell); why != "" {
		t.Fatalf("a hedging account refused an opposite position: %q", why)
	}
}

// The panel asks the question in the account window, and the button that
// answers it carries the account's own number: a terminal sits one menu click
// from the other login, and a bare "confirm" is how the wrong one is traded.
func TestMT5TheAccountPanelAsksByNameBeforeRealTrading(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestReal(a)
	s := a.mt5View()
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-live-locked")

	click(t, tt, lang.T("解锁实盘交易"))
	if !s.LiveAsk {
		t.Fatal("the panel did not open the question")
	}
	shot(t, tt, "mt5-live-ask")

	click(t, tt, lang.F("确认：用账户 %d", 60150934))
	if !a.mt5LiveUnlocked(s.Account) {
		t.Fatal("the answer was not written down")
	}
	if s.LiveAsk {
		t.Fatal("the question stayed open after it was answered")
	}
	shot(t, tt, "mt5-live-unlocked")

	click(t, tt, lang.T("锁定"))
	if a.mt5LiveUnlocked(s.Account) {
		t.Fatal("the account stayed unlocked after it was locked")
	}
}

// The confirmation is where the press happens, so it is where the account has
// to be named for what it is. A dialog reading "（MT5 模拟）" over a real login
// is a trader spending money they believed was practice.
func TestMT5TheConfirmationNamesARealAccountAsReal(t *testing.T) {
	demo := mt5trade.Account{Login: 60150934, Demo: true}
	real := mt5trade.Account{Login: 50152895, Demo: false}
	if got := mt5AccountBadge(demo); got != lang.T("MT5 模拟") {
		t.Fatalf("a demo account is badged %q", got)
	}
	if got := mt5AccountBadge(real); got != lang.T("MT5 实盘") {
		t.Fatalf("a real account is badged %q", got)
	}
}

// The whole of it seen at once: a real login, real money, and a dialog that
// says so in red. A trader who reads demo on a dialog about a real account
// has been told the one wrong thing that costs money.
func TestMT5ARealOrderIsAskedAboutAsLive(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestReal(a)
	s := a.mt5View()
	s.Pending = &mt5Pending{
		Request: mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Buy, Kind: mt5trade.Market, Volume: 0.44},
		Account: s.Account, Spec: s.Spec,
	}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-confirm-live")
	if _, ok := tt.Find(lang.F("账户 %d（%s）", 60150934, lang.T("MT5 实盘"))); !ok {
		t.Fatal("the dialog does not call a real account real")
	}
	if _, ok := tt.Find(lang.T("确认下单")); !ok {
		t.Fatal("the send button is not on the dialog")
	}
}

// The bar is the last thing read before the press. It said 模拟 over a live
// login — the one wrong label that spends money somebody thought was practice.
func TestMT5TheBarNamesARealAccountAsOne(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestReal(a)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.F("实盘 %d", 60150934)); !ok {
		t.Fatal("the bar calls a live login a demo one")
	}
	if _, ok := tt.Find(lang.F("模拟 %d", 60150934)); ok {
		t.Fatal("the bar still has a demo label for a live login")
	}
	shot(t, tt, "mt5-bar-live")
}

// A demo login keeps its own word, and the two say different things: a bar
// that called everything 实盘 would be the same mistake the other way round.
func TestMT5TheBarKeepsADemoAccountADemo(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Account.Demo, s.Account.Login = true, 60150934
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.F("模拟 %d", 60150934)); !ok {
		t.Fatal("the bar lost the demo label")
	}
}
