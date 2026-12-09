package main

import (
	"strings"
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// The check is a courtesy, not a gate: only a code whose meaning is known and
// whose verdict is "the server would refuse this" may stop an order. Anything
// else — a code nobody has seen, a check that could not run — has to let the
// send go and let the server answer properly.
func TestOnlyAKnownRefusalStopsTheOrder(t *testing.T) {
	for _, c := range []struct {
		why  string
		chk  mt5trade.CheckResult
		want string // a word the message must carry, "" for no message
	}{
		{"a good check says nought", mt5trade.CheckResult{Retcode: 0}, ""},
		{"a good check says done", mt5trade.CheckResult{Retcode: 10009}, ""},
		{"no money is named with the figures", mt5trade.CheckResult{Retcode: 10019, Margin: 320, MarginFree: 41.5}, "保证金"},
		{"a volume the server will not take", mt5trade.CheckResult{Retcode: 10014}, "手数"},
		{"stops the server will not take", mt5trade.CheckResult{Retcode: 10016}, "止损"},
		{"a market that is shut", mt5trade.CheckResult{Retcode: 10018}, "关闭"},
		{"a frozen price", mt5trade.CheckResult{Retcode: 10029}, "冻结"},
		{"a code nobody has seen", mt5trade.CheckResult{Retcode: 70001}, ""},
	} {
		got := mt5PrecheckText(&c.chk, "USD")
		switch {
		case c.want == "" && got != "":
			t.Errorf("%s: refused with %q, want to go on and send", c.why, got)
		case c.want != "" && !strings.Contains(got, c.want):
			t.Errorf("%s: got %q, want it to name %q", c.why, got, c.want)
		}
	}
}

// A check that named no money must not invent a figure: a failed check leaves
// every money field at nought, and a message that reads "needs 0.00" is worse
// than saying the check failed.
func TestARefusedCheckNamesTheFiguresItWasGiven(t *testing.T) {
	got := mt5PrecheckText(&mt5trade.CheckResult{Retcode: 10019, Margin: 320, MarginFree: 41.5}, "USD")
	if !strings.Contains(got, "320") || !strings.Contains(got, "41.5") {
		t.Fatalf("the message does not carry the money: %q", got)
	}
	if strings.Contains(got, "没有发单") == false {
		t.Fatalf("the message does not say the order was not sent: %q", got)
	}
}

// A refusal the trader cannot read is a refusal that did not happen. The bar's
// own line has an account, a size, a kind and two buttons in front of it and
// three characters left over, so a message with a figure in it is drawn above
// the bar instead: in full, and until it is put away.
func TestMT5APreTradeRefusalIsReadableAndCanBePutAway(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Message = lang.T("预检未通过")
	s.Notice = mt5PrecheckText(&mt5trade.CheckResult{Retcode: 10019, Margin: 320, MarginFree: 41.5}, "USD")
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-precheck-notice")
	card, ok := tt.Find(lang.T("下单消息"))
	if !ok {
		t.Fatal("the notice was not drawn")
	}
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatal("the bar was not drawn")
	}
	t.Logf("card y %.1f..%.1f, bar y %.1f..%.1f", card.Y, card.Y+card.H, bar.Y, bar.Y+bar.H)
	if card.Y+card.H > bar.Y {
		t.Fatalf("the notice covers the bar: card ends at %.1f, bar starts at %.1f", card.Y+card.H, bar.Y)
	}

	click(t, tt, lang.T("知道了"))
	if s.Notice != "" {
		t.Fatalf("the notice stayed after it was put away: %q", s.Notice)
	}
}
