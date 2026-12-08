//go:build windows && amd64

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"candle/market"
)

// A live check of the MT5 feed against the terminal on this machine: bars
// of every kind of interval, the symbols' point values, and quotes.
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	m := &market.MT5{}
	defer m.Close()
	fmt.Println("terminals:", len(market.MT5Terminals()))
	for _, tm := range market.MT5Terminals() {
		fmt.Printf("  %q\n", tm.Title)
	}

	for _, iv := range []string{"1m", "5m", "30m", "1h", "4h", "1d", "1w", "1M"} {
		t0 := time.Now()
		bars, err := m.Klines(ctx, "MT5:XAUUSD", iv, 0, 300)
		if err != nil {
			fmt.Printf("%-3s ERR %v\n", iv, err)
			continue
		}
		if len(bars) == 0 {
			fmt.Printf("%-3s 0 bars\n", iv)
			continue
		}
		first, lastB := bars[0], bars[len(bars)-1]
		gaps := 0
		for i := 1; i < len(bars); i++ {
			if bars[i].T-bars[i-1].T > 3*intervalMs(iv) {
				gaps++
			}
		}
		fmt.Printf("%-3s %4d bars %-6v first=%s last=%s close=%v vol=%v gaps=%d\n",
			iv, len(bars), time.Since(t0).Round(time.Millisecond),
			time.UnixMilli(first.T).UTC().Format("2006-01-02 15:04"),
			time.UnixMilli(lastB.T).UTC().Format("2006-01-02 15:04"),
			lastB.C, lastB.V, gaps)
	}

	// The last bar's open time must be within the bar's length of now.
	now := time.Now().UnixMilli()
	bars, _ := m.Klines(ctx, "MT5:XAUUSD", "5m", 0, 2)
	if len(bars) == 2 {
		age := now - bars[1].T
		fmt.Printf("5m last open age=%v (under 5m0s is right)\n", time.Duration(age)*time.Millisecond)
	}

	for _, sym := range []string{"MT5:XAUUSD", "MT5:NAS100", "MT5:GER40", "MT5:EURUSD"} {
		t0 := time.Now()
		bars, err := m.Klines(ctx, sym, "1h", 0, 48)
		if err != nil {
			fmt.Printf("%-14s ERR %v\n", sym, err)
			continue
		}
		fmt.Printf("%-14s %d h1 bars in %v\n", sym, len(bars), time.Since(t0).Round(time.Millisecond))
	}

	syms, err := m.Symbols(ctx, "MT5:XAUUSD", "MT5:NAS100", "MT5:nope123")
	fmt.Printf("symbols: %v err=%v\n", syms, err)

	// Quotes, for 5 seconds.
	qctx, qstop := context.WithTimeout(ctx, 5*time.Second)
	defer qstop()
	seen := 0
	go func() {
		_ = m.Watch(qctx, []string{"MT5:XAUUSD", "MT5:NAS100"}, func(t market.Ticker) {
			seen++
			if seen <= 6 {
				fmt.Printf("  quote %s %v\n", t.Symbol, t.Last)
			}
		})
	}()
	<-qctx.Done()
	fmt.Println("quotes seen:", seen)

	// And the streams, briefly.
	sctx, sstop := context.WithTimeout(ctx, 6*time.Second)
	defer sstop()
	go func() {
		err := m.Stream(sctx, "MT5:XAUUSD", "1m", func(b market.Bar, closed bool, at int64) {
			if closed {
				fmt.Printf("  stream closed %s O=%v H=%v L=%v C=%v V=%v\n",
					time.UnixMilli(b.T).UTC().Format("15:04"), b.O, b.H, b.L, b.C, b.V)
			}
		})
		if err != nil && sctx.Err() == nil {
			fmt.Println("stream:", err)
		}
	}()
	<-sctx.Done()
	_ = os.Stdout
}

func intervalMs(key string) int64 {
	switch key {
	case "1m":
		return 60_000
	case "5m":
		return 300_000
	case "30m":
		return 1_800_000
	case "1h":
		return 3_600_000
	case "4h":
		return 4 * 3_600_000
	case "1d":
		return 86_400_000
	case "1w":
		return 7 * 86_400_000
	case "1M":
		return 30 * 86_400_000
	}
	return 60_000
}
