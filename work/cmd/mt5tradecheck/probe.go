//go:build windows && amd64

package main

import (
	"context"
	"fmt"
	"time"

	"candle/mt5trade"
)

// probeTrade sends one tiny demo order and closes it again, printing every
// step's raw answer: the only proof that a trade really lands.
func probeTrade(ctx context.Context, c *mt5trade.Client, symbol string, sp mt5trade.Spec) {
	vol := sp.MinVolume
	fmt.Printf("\n--- market buy %g lots %s ---\n", vol, symbol)
	req := mt5trade.Request{
		Symbol: symbol, Side: mt5trade.Buy, Kind: mt5trade.Market,
		Volume: vol, Deviation: 50, Comment: "ob-check", Magic: 20261208,
		SL: sp.Ask - sp.Points(500), TP: sp.Ask + sp.Points(1000),
	}
	fmt.Printf("with sl %s tp %s\n", mt5trade.SymbolText(req.SL, sp.Digits), mt5trade.SymbolText(req.TP, sp.Digits))
	t0 := time.Now()
	res, err := c.Send(ctx, req)
	fmt.Printf("send took %v\n", time.Since(t0).Round(time.Millisecond))
	if err != nil {
		fmt.Printf("ERR %v\n", err)
		return
	}
	fmt.Printf("retcode %d deal %d order %d vol %.2f price %s bid %s ask %s\n",
		res.Retcode, res.Deal, res.Order, res.Volume,
		mt5trade.SymbolText(res.Price, sp.Digits),
		mt5trade.SymbolText(res.Bid, sp.Digits), mt5trade.SymbolText(res.Ask, sp.Digits))

	pos, err := c.Positions(ctx, symbol)
	if err != nil {
		fmt.Printf("positions ERR %v\n", err)
		return
	}
	fmt.Printf("positions now: %d\n", len(pos))
	var mine *mt5trade.Position
	for i := range pos {
		p := &pos[i]
		fmt.Printf("  #%d %s %s %.2f @ %s now %s sl %s tp %s pnl %.2f magic %d\n",
			p.Ticket, p.Symbol, p.Side, p.Volume,
			mt5trade.SymbolText(p.PriceOpen, sp.Digits), mt5trade.SymbolText(p.PriceNow, sp.Digits),
			mt5trade.SymbolText(p.SL, sp.Digits), mt5trade.SymbolText(p.TP, sp.Digits), p.Profit, p.Magic)
		if p.Magic == 20261208 {
			mine = p
		}
	}
	if mine == nil {
		fmt.Println("the order opened nothing: no position carries this run's magic")
		return
	}
	fmt.Printf("\nclosing #%d\n", mine.Ticket)
	cl, err := c.Close(ctx, *mine, 50)
	if err != nil {
		fmt.Printf("close ERR %v\n", err)
		return
	}
	fmt.Printf("close retcode %d deal %d price %s\n", cl.Retcode, cl.Deal, mt5trade.SymbolText(cl.Price, sp.Digits))
	after, _ := c.Positions(ctx, symbol)
	fmt.Printf("positions after: %d\n", len(after))
}
