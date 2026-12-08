package main

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestOpen shows a chart of an MT5 market with the panel on, without
// reaching a terminal: it is the frame the tests lay out, not a trade.
func mt5TestOpen(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	a := testApp()
	a.open("MT5:XAUUSD", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	tt := newTester(a, false)
	s := a.mt5View()
	s.On = true
	s.Terminal = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	s.Login = 60150934
	s.Account = mt5trade.Account{
		Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true,
		Currency: "USD", Balance: 15156.27, Equity: 15156.27, FreeMargin: 15000,
		Leverage: 500, Trading: true, Expert: true, Hedge: true,
	}
	s.Spec = mt5trade.Spec{
		Symbol: "XAUUSD", Digits: 2, Point: 0.01, MinVolume: 0.01, VolumeStep: 0.01,
		MaxVolume: 80, Bid: 3782.55, Ask: 3782.86, FillingMode: 2, TradeMode: 4,
	}
	s.Kind, s.Side, s.Volume, s.Confirm = mt5trade.Market, mt5trade.Buy, "0.01", true
	tt.Frame()
	tt.Frame()
	return a, tt
}

// The panel shows on an MT5 chart and its two buttons are there to press.
func TestMT5BarShowsOnMT5ChartOnly(t *testing.T) {
	a, tt := mt5TestOpen(t)
	if !tt.HasText(lang.T("MT5 买入")) || !tt.HasText(lang.T("MT5 卖出")) {
		t.Fatalf("the MT5 bar's buttons are missing: %v", tt.Texts())
	}
	// An exchange's chart has no MT5 terminal and no MT5 lot size: the bar
	// goes away rather than offering a button that can only fail.
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	tt.Frame()
	tt.Frame()
	if tt.HasText(lang.T("MT5 买入")) {
		t.Fatal("the MT5 bar stayed on a crypto chart")
	}
}

// A live account is not tradeable here: the buttons are disabled, and the
// panel says why instead of offering a button the client would refuse.
func TestMT5BarRefusesLiveAccount(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Account.Demo = false
	s.Account.Server = "TradeMaxGlobal-Live"
	tt.Frame()
	tt.Frame()
	if a.mt5CanWrite() {
		t.Fatal("a live account was writable")
	}
}

// The confirmation dialog shows what the server will be told, and cancelling
// it sends nothing.
func TestMT5ConfirmShowsTheOrder(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	req, err := a.mt5Request(mt5trade.Buy)
	if err != nil {
		t.Fatal(err)
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("确认 MT5 下单")) {
		t.Fatalf("the confirmation did not open: %v", tt.Texts())
	}
	if !tt.HasText("XAUUSD") || !tt.HasText("0.01") {
		t.Fatalf("the confirmation hides the symbol or the lot size: %v", tt.Texts())
	}
	click(t, tt, lang.T("取消"))
	if a.mt5View().Pending != nil {
		t.Fatal("cancelling left the order pending")
	}
}

// The panel speaks English with no Chinese left in it.
func TestMT5BarSpeaksEnglish(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	a := testApp()
	a.open("MT5:XAUUSD", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	s := a.mt5View()
	s.On = true
	s.Terminal = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	s.Login = 60150934
	s.Account = mt5trade.Account{Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true, Currency: "USD", Balance: 1, Equity: 1, Leverage: 500, Trading: true, Expert: true, Hedge: true}
	s.Spec = mt5trade.Spec{Symbol: "XAUUSD", Digits: 2, Point: 0.01, MinVolume: 0.01, VolumeStep: 0.01, Bid: 1, Ask: 1.01, TradeMode: 4}
	s.Kind, s.Volume = mt5trade.Market, "0.01"
	s.Open = true
	tt := newTester(a, false)
	tt.Frame()
	tt.Frame()
	for _, text := range tt.Texts() {
		if han(text) {
			t.Errorf("English MT5 panel showed Chinese: %q", text)
		}
	}
	// The panel's inputs hold the frame's focus; a later test's click would
	// land in them. Closing the panel and laying the frame out again lets
	// the focus go, as a trader's closing it does.
	s.Open = false
	tt.Frame()
	tt.Frame()
}

// A lot size under the market's minimum, or off its step, is refused here
// rather than by the server after the round trip.
func TestMT5LotSizeFollowsTheMarket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	for _, tc := range []struct {
		volume string
		ok     bool
	}{
		{"0.01", true},
		{"0.10", true},
		{"0.001", false}, // under the minimum
		{"-1", false},
		{"abc", false},
		{"", false},
	} {
		s.Volume = tc.volume
		_, err := a.mt5Request(mt5trade.Buy)
		if got := err == nil; got != tc.ok {
			t.Errorf("volume %q: accepted=%v, want %v (%v)", tc.volume, got, tc.ok, err)
		}
	}
}

// A stop closer than the server allows is caught before sending.
func TestMT5StopsRespectServerDistance(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 100 // 1.00 on gold
	s.Volume = "0.01"
	s.SL = "3782.40" // 0.46 below the ask, inside 1.00
	if _, err := a.mt5Request(mt5trade.Buy); err == nil {
		t.Fatal("a stop inside the server's distance was accepted")
	}
	s.SL = "3770.00" // far enough
	if _, err := a.mt5Request(mt5trade.Buy); err != nil {
		t.Fatalf("a stop at a legal distance was refused: %v", err)
	}
}

// A terminal's title names its account and whether it is a demo one: the
// panel reads both from it, and never trades a live one.
func TestMT5TerminalTitle(t *testing.T) {
	const demo = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	const live = "50152895 - TradeMaxGlobal-Live - Hedge - TradeMax Global Limited - [BTCUSD,M2]"
	if got := mt5LoginOf(demo); got != 60150934 {
		t.Errorf("demo login = %d", got)
	}
	if got := mt5LoginOf(live); got != 50152895 {
		t.Errorf("live login = %d", got)
	}
	if !mt5IsDemoTitle(demo) {
		t.Error("the demo terminal was not read as a demo one")
	}
	if mt5IsDemoTitle(live) {
		t.Error("the live terminal was read as a demo one")
	}
}

// Only an MT5 chart names an MT5 market.
func TestMT5SymbolOf(t *testing.T) {
	if got, ok := mt5SymbolOf("MT5:XAUUSD"); !ok || got != "XAUUSD" {
		t.Errorf("MT5:XAUUSD -> %q, %v", got, ok)
	}
	for _, chart := range []string{"BTCUSDT", "CME:ES", "HK:0700", "MT5:"} {
		if _, ok := mt5SymbolOf(chart); ok {
			t.Errorf("%s was read as an MT5 market", chart)
		}
	}
}

// TestMT5Shots saves what the panel looks like, for a person to look at,
// when CANDLE_SHOTS names a folder: the bar on a demo account, and the
// confirmation of the order it would send.
func TestMT5Shots(t *testing.T) {
	if os.Getenv("CANDLE_SHOTS") == "" {
		t.Skip("CANDLE_SHOTS names no folder")
	}
	a, tt := mt5TestOpen(t)
	shot(t, tt, "mt5-bar")
	req, err := a.mt5Request(mt5trade.Buy)
	if err != nil {
		t.Fatal(err)
	}
	s := a.mt5View()
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-confirm")
	s.Pending = nil
	s.Open = true
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-account")
}
