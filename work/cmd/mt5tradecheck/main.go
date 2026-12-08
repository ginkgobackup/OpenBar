//go:build windows && amd64

// Command mt5tradecheck looks at this computer's MetaTrader 5 terminals
// through package mt5trade: the login, the account, and a market's rules.
//
// It sends nothing unless -probe says so, and -probe is refused a live
// account by the client itself: one tiny demo order, opened and closed
// again, is the only proof that a trade really lands.
//
//	go run ./cmd/mt5tradecheck -symbol XAUUSD
//	go run ./cmd/mt5tradecheck -terminal "TradeMaxGlobal-Demo" -symbol XAUUSD
//	go run ./cmd/mt5tradecheck -symbol XAUUSD -probe
//	go run ./cmd/mt5tradecheck -live
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"candle/market"
	"candle/mt5trade"
)

// loginOf is the account a terminal's title starts with.
func loginOf(title string) int64 {
	end := strings.IndexByte(title, ' ')
	if end < 0 {
		return 0
	}
	n, err := strconv.ParseInt(title[:end], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func main() {
	symbol := flag.String("symbol", "XAUUSD", "the market, as the terminal names it")
	terminal := flag.String("terminal", "", "the terminal's window title, a part will do")
	probe := flag.Bool("probe", false, "send one tiny demo order and close it again")
	live := flag.Bool("live", false, "check that a live account is refused, and stop")
	flag.Parse()

	if *live {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		probeLiveRefusal(ctx)
		return
	}

	terms := market.MT5Terminals()
	fmt.Printf("terminals: %d\n", len(terms))
	var demo string
	for _, t := range terms {
		demoMark := ""
		if strings.Contains(strings.ToLower(t.Title), "demo") {
			demoMark = "  <- demo"
			if demo == "" {
				demo = t.Title
			}
		}
		fmt.Printf("  %q%s\n", t.Title, demoMark)
	}
	title := *terminal
	if title == "" {
		title = demo
	}
	if title == "" && len(terms) > 0 {
		title = terms[0].Title
	}
	// A part of a title, or one terminal's whole title, finds the account it
	// names: the login is the first word either way.
	if !strings.HasPrefix(title, string(rune('0'))) {
		for _, t := range terms {
			if strings.Contains(strings.ToLower(t.Title), strings.ToLower(title)) {
				title = t.Title
				break
			}
		}
	}
	if loginOf(title) == 0 && len(terms) > 0 && strings.Contains(strings.ToLower(title), "demo") {
		for _, t := range terms {
			if strings.Contains(strings.ToLower(t.Title), strings.ToLower(title)) {
				title = t.Title
				break
			}
		}
	}
	if title == "" {
		fmt.Println("no terminal is running: open and log in one first")
		os.Exit(1)
	}
	fmt.Printf("\ntrading against: %q\n", title)
	fmt.Printf("pipe:            %q\n", market.MT5Pipe(title))

	// Only a demo login is traded here: the account below must say so, and
	// the login must be the one the terminal titles.
	expected := loginOf(title)
	if expected == 0 {
		fmt.Println("this terminal's title names no account: refusing to touch it")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	_ = expected
	defer cancel()

	c := mt5trade.ForLogin(title, expected)
	defer c.Disconnect()

	t0 := time.Now()
	acct, err := c.Account(ctx)
	if err != nil {
		fmt.Println("account ERR:", err)
		os.Exit(1)
	}
	fmt.Printf("\naccount in %v\n", time.Since(t0).Round(time.Millisecond))
	fmt.Printf("  login %d  %s\n", acct.Login, acct.Name)
	fmt.Printf("  server %q  company %q\n", acct.Server, acct.Company)
	fmt.Printf("  demo=%v hedge=%v fifo=%v tradeAllowed=%v expert=%v\n",
		acct.Demo, acct.Hedge, acct.FIFO, acct.Trading, acct.Expert)
	fmt.Printf("  balance %.2f %s  equity %.2f  free %.2f  margin %.2f  level %.2f  leverage %d\n",
		acct.Balance, acct.Currency, acct.Equity, acct.FreeMargin, acct.Margin, acct.MarginLevel, acct.Leverage)

	t0 = time.Now()
	sp, err := c.Spec(ctx, *symbol)
	if err != nil {
		fmt.Println("spec ERR:", err)
		os.Exit(1)
	}
	fmt.Printf("\nspec %s in %v\n", *symbol, time.Since(t0).Round(time.Millisecond))
	fmt.Printf("  %s  (%s)\n", sp.Description, sp.Path)
	fmt.Printf("  digits %d  point %g  tickSize %g  tickValue %g  contract %g\n",
		sp.Digits, sp.Point, sp.TickSize, sp.TickValue, sp.ContractSize)
	fmt.Printf("  volume min %g step %g max %g\n", sp.MinVolume, sp.VolumeStep, sp.MaxVolume)
	fmt.Printf("  stops %d pts (%g)  freeze %d  spread %d pts  filling %d  tradeMode %d\n",
		sp.StopsLevel, sp.Points(sp.StopsLevel), sp.FreezeLevel, sp.SpreadPoints, sp.FillingMode, sp.TradeMode)
	fmt.Printf("  bid %s  ask %s  spread %d pts\n",
		mt5trade.SymbolText(sp.Bid, sp.Digits), mt5trade.SymbolText(sp.Ask, sp.Digits),
		int((sp.Ask-sp.Bid)/sp.Point+0.5))

	pos, err := c.Positions(ctx, "")
	if err != nil {
		fmt.Println("positions ERR:", err)
	} else {
		fmt.Printf("\npositions: %d\n", len(pos))
		for _, p := range pos {
			fmt.Printf("  #%d %s %s %.2f lots @ %s now %s  sl %s tp %s  pnl %.2f\n",
				p.Ticket, p.Symbol, p.Side, p.Volume,
				mt5trade.SymbolText(p.PriceOpen, sp.Digits), mt5trade.SymbolText(p.PriceNow, sp.Digits),
				mt5trade.SymbolText(p.SL, sp.Digits), mt5trade.SymbolText(p.TP, sp.Digits), p.Profit)
		}
	}
	ords, err := c.Orders(ctx, "")
	if err != nil {
		fmt.Println("orders ERR:", err)
	} else {
		fmt.Printf("\npending orders: %d\n", len(ords))
	}

	// A check prices the margin without sending anything.
	vol := sp.MinVolume
	side, kind := mt5trade.Buy, mt5trade.Market
	chk, err := c.Check(ctx, mt5trade.Request{Symbol: *symbol, Side: side, Kind: kind, Volume: vol})
	if err != nil {
		fmt.Printf("\ncheck %.2f lots ERR: %v\n", vol, err)
		os.Exit(0)
	}
	fmt.Printf("\ncheck %.2f lots %s at market: retcode %d margin %.2f free after %.2f level %.2f\n",
		vol, side, chk.Retcode, chk.Margin, chk.MarginFree, chk.MarginLevel)
	if !chk.OK() {
		fmt.Printf("  order check answered retcode %d (%s): its margins are what count, see below\n", chk.Retcode, chk.Comment)
	}
	if !*probe {
		fmt.Println("\nnothing was sent: -probe sends one demo order and closes it")
		return
	}
	probeTrade(ctx, c, *symbol, sp)
}
