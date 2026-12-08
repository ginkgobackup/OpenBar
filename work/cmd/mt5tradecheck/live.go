//go:build windows && amd64

package main

import (
	"context"
	"fmt"

	"candle/market"
	"candle/mt5trade"
)

// probeLiveRefusal checks that the client itself turns a live account away: a
// Send that reaches the server would be a real order, so the answer must come
// back without one.
func probeLiveRefusal(ctx context.Context) {
	for _, t := range market.MT5Terminals() {
		if isDemoTitle(t.Title) {
			continue
		}
		c := mt5trade.New(t.Title)
		defer c.Disconnect()
		acct, err := c.Account(ctx)
		if err != nil {
			fmt.Printf("\nlive %q: account ERR %v\n", t.Title, err)
			continue
		}
		fmt.Printf("\nlive check: terminal %q is login %d (%s)\n", t.Title, acct.Login, acct.Server)
		_, err = c.Send(ctx, mt5trade.Request{
			Symbol: "XAUUSD", Side: mt5trade.Sell, Kind: mt5trade.Market,
			Volume: 0.01, Deviation: 20, Comment: "must-not-trade",
		})
		if err == nil {
			fmt.Println("  DANGER: a live order was accepted")
			return
		}
		fmt.Printf("  refused as it should be: %v\n", err)
	}
}

func isDemoTitle(title string) bool {
	for _, s := range []string{"demo", "模拟"} {
		if contains(title, s) {
			return true
		}
	}
	return false
}

func contains(s, sub string) bool {
	ls, lsub := toLower(s), toLower(sub)
	for i := 0; i+len(lsub) <= len(ls); i++ {
		if ls[i:i+len(lsub)] == lsub {
			return true
		}
	}
	return false
}

func toLower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}
