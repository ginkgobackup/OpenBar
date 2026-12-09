package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"candle/mt5trade"
)

// What the log is for: after the fact, with the terminal closed, being able to
// answer "what did this program send to that account, and what came back".
// Each line has to survive being read by a script that was not written here,
// which is why the keys are fixed and the time is RFC 3339.
func TestTheTradeLogHoldsWhatWasSentAndWhatCameBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trades.jsonl")
	at := time.Date(2026, 12, 9, 21, 30, 0, 0, time.Local)
	appendTradeLog(path, mt5trade.Write{
		At: at, Terminal: "MetaTrader 5 - TradeMaxGlobal-Live", Login: 60150934,
		Server: "TradeMaxGlobal-Live", Demo: false, Op: "open",
		Symbol: "XAUUSD", Volume: 0.01, Price: 4200.5, SL: 4190, Deviation: 90,
		Comment: "openbar", Retcode: 10009, Deal: 11, Ticket: 22,
		Filled: 0.01, Fill: 4200.62, Took: 42 * time.Millisecond,
	})
	appendTradeLog(path, mt5trade.Write{
		At: at, Terminal: "MetaTrader 5 - TradeMaxGlobal-Live", Login: 60150934,
		Demo: false, Op: "precheck", Symbol: "XAUUSD", Volume: 1,
		Retcode: 10019, Err: "no money",
	})

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the log was not written: %v", err)
	}
	lines := 0
	for _, raw := range strings.FieldsFunc(string(data), func(r rune) bool { return r == 10 }) {
		lines++
		var e map[string]any
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			t.Fatalf("line %d is not one object: %v\n%s", lines, err, raw)
		}
		for _, key := range []string{"at", "login", "live", "op", "symbol", "volume", "retcode", "err", "ms"} {
			if _, ok := e[key]; !ok {
				t.Errorf("line %d has no %q: %s", lines, key, raw)
			}
		}
		if lines == 1 {
			if e["live"] != true {
				t.Errorf("a real account is logged as live=false")
			}
			if e["deal"].(float64) != 11 || e["fill"].(float64) != 4200.62 {
				t.Errorf("the deal that came back is not in the line: %s", raw)
			}
			if e["deviation"].(float64) != 90 {
				t.Errorf("the slippage actually sent is not in the line: %s", raw)
			}
		}
	}
	if lines != 2 {
		t.Fatalf("wrote %d lines, want 2", lines)
	}
}

// A log that cannot be written must cost the line, not the trade: the write
// path calls this on the goroutine that is placing an order.
func TestATradeLogThatCannotBeWrittenIsSilent(t *testing.T) {
	appendTradeLog("", mt5trade.Write{Op: "open"})
	appendTradeLog(filepath.Join(t.TempDir(), "no-such-dir", "trades.jsonl"), mt5trade.Write{Op: "open"})
}
