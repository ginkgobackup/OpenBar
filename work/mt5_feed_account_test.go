package main

import "testing"

// A broker's demo terminal and its live one quote one symbol at two prices,
// from two servers. A chart's feed must be keyed by the account as well as by
// the market: keyed by the market alone, a chart opened on the live account
// would be handed the bars still in memory from the demo one, and would draw
// one account's history followed by the other's ticks.
func TestMT5AFeedIsKeyedByTheAccount(t *testing.T) {
	a := testApp()
	const demo = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [BTCUSD,H1]"
	const live = "50152895 - TradeMaxGlobal-Live - Hedge - TradeMax Global Limited - [BTCUSD,H1]"

	a.set.MT5Terminal = demo
	demoKey := a.feedKey("MT5:BTCUSD", "4h")

	// The chart the terminal happens to be showing is not the account: a
	// click on another symbol there must not orphan what is loaded.
	a.set.MT5Terminal = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	if got := a.feedKey("MT5:BTCUSD", "4h"); got != demoKey {
		t.Fatalf("one terminal showing another chart is keyed %q, was %q", got, demoKey)
	}

	a.set.MT5Terminal = live
	if got := a.feedKey("MT5:BTCUSD", "4h"); got == demoKey {
		t.Fatalf("the live account's feed is keyed %q, the demo one's too", got)
	}

	// A market that is not the terminal's is keyed as it always was.
	if got := a.feedKey("BTCUSDT", "4h"); got != "BTCUSDT 4h" {
		t.Fatalf("BTCUSDT is keyed %q", got)
	}
}
