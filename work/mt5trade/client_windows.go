//go:build windows && amd64

package mt5trade

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	gomt5 "github.com/mukbeast4/go-mt5"

	"candle/market"
)

// Client trades through one MetaTrader 5 terminal of this computer. It holds
// its own connection: the chart's feed has one too, and a trade stuck on a
// slow quote must not hold up a bar's loading.
type Client struct {
	Terminal string // the window title to trade with, "" for the first that answers

	// Login is the account this client trades with, 0 for whichever the
	// terminal is logged into. A terminal can be logged out of one account
	// and into another between two calls, and a trade sent to the wrong
	// account is a real one: every write checks it first.
	Login int64

	// DemoOnly refuses every account the server does not call a demo one.
	// It is on by default: a terminal has two logins one menu click apart,
	// and only one of them spends money.
	DemoOnly bool

	mu     sync.Mutex
	conn   *gomt5.Client
	sel    map[string]bool // symbols already put in the terminal's Market Watch
	acct   Account         // the login last read, for the check before a write
	known  bool
	probed bool
}

// New makes a client for the terminal titled title, "" for whichever one is
// logged in and listening.
func New(title string) *Client {
	return &Client{Terminal: title, DemoOnly: true, sel: map[string]bool{}}
}

// ForLogin makes a client that refuses to trade any account but login: the
// check that keeps a demo order from being a real one when a terminal has
// been logged into the other account.
func ForLogin(title string, login int64) *Client {
	return &Client{Terminal: title, Login: login, DemoOnly: true, sel: map[string]bool{}}
}

// SetTerminal points the client at another terminal. A change drops the
// connection, and the next call opens the other one.
func (c *Client) SetTerminal(title string) {
	c.mu.Lock()
	same := title == c.Terminal
	old := c.conn
	if !same {
		c.Terminal, c.conn, c.sel = title, nil, map[string]bool{}
	}
	c.mu.Unlock()
	if !same && old != nil {
		old.Close()
	}
}

// Disconnect drops the connection.
func (c *Client) Disconnect() {
	c.mu.Lock()
	conn := c.conn
	c.conn = nil
	c.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
}

// conn is the terminal's client, opening it when there is none. A connection
// whose terminal went away is dropped rather than waited on, so a terminal
// restarted or logged in again is picked up without restarting OpenBar.
func (c *Client) dial(ctx context.Context) (*gomt5.Client, error) {
	c.mu.Lock()
	if conn := c.conn; conn != nil && conn.Connected() {
		c.mu.Unlock()
		return conn, nil
	}
	stale, title := c.conn, c.Terminal
	c.conn = nil
	c.mu.Unlock()
	if stale != nil {
		stale.Close()
	}

	opts := []gomt5.Option{gomt5.WithTimeout(15 * time.Second)}
	if title != "" {
		if pipe := market.MT5Pipe(title); pipe != "" {
			opts = append(opts, gomt5.WithPipeName(pipe))
		}
	}
	conn, err := gomt5.NewClient(ctx, opts...)
	if err != nil {
		return nil, Errf(CodeNoTerminal, err)
	}
	c.mu.Lock()
	if c.conn != nil { // another call opened one meanwhile
		c.mu.Unlock()
		conn.Close()
		return c.dial(ctx)
	}
	c.conn, c.probed = conn, false
	c.mu.Unlock()
	return conn, nil
}

// select_ puts the symbol in the terminal's Market Watch: the server answers
// nothing about a market it does not watch.
func (c *Client) choose(ctx context.Context, conn *gomt5.Client, symbol string) error {
	c.mu.Lock()
	done := c.sel[symbol]
	c.mu.Unlock()
	if done {
		return nil
	}
	if err := conn.SymbolSelect(ctx, symbol, true); err != nil {
		return Errf(CodeWatch, err, symbol)
	}
	c.mu.Lock()
	c.sel[symbol] = true
	c.mu.Unlock()
	return nil
}

// Spec is a market's rules as the terminal holds them.
func (c *Client) Spec(ctx context.Context, symbol string) (Spec, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return Spec{}, err
	}
	if err := c.choose(ctx, conn, symbol); err != nil {
		return Spec{}, err
	}
	info, err := conn.SymbolInfo(ctx, symbol)
	if err != nil {
		return Spec{}, Errf(CodeSpec, err, symbol)
	}
	sp := Spec{
		Symbol:       info.SymbolName,
		Description:  info.Description,
		Path:         info.Path,
		Digits:       int(info.Digits),
		Point:        info.Point,
		TickSize:     info.TradeTickSize,
		TickValue:    info.TradeTickValue,
		ContractSize: info.TradeContractSize,
		MinVolume:    info.VolumeMin,
		MaxVolume:    info.VolumeMax,
		VolumeStep:   info.VolumeStep,
		StopsLevel:   int(info.TradeStopsLevel),
		FreezeLevel:  int(info.TradeFreezeLevel),
		SpreadPoints: int(info.Spread),
		Bid:          info.Bid,
		Ask:          info.Ask,
		TradeMode:    info.TradeMode,
		FillingMode:  info.FillingMode,
		Currency:     info.CurrencyProfit,
	}
	if sp.Symbol == "" {
		sp.Symbol = symbol
	}
	if sp.TickSize == 0 {
		sp.TickSize = info.Point
	}
	return sp, nil
}

// Account is the login the terminal serves.
func (c *Client) Account(ctx context.Context) (Account, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return Account{}, err
	}
	info, err := conn.AccountInfo(ctx)
	if err != nil {
		return Account{}, Errf(CodeAccount, err)
	}
	title := c.Terminal
	if title == "" {
		if terms := market.MT5Terminals(); len(terms) > 0 {
			title = terms[0].Title
		}
	}
	acct := Account{
		Login:         info.Login,
		Name:          info.Name,
		Server:        info.Server,
		Company:       info.Company,
		Currency:      info.Currency,
		CurrencyDigit: int(info.CurrencyDigits),
		Leverage:      info.Leverage,
		Balance:       info.Balance,
		Equity:        info.Equity,
		Margin:        info.Margin,
		FreeMargin:    info.FreeMargin,
		MarginLevel:   info.MarginLevel,
		Profit:        info.Profit,
		Trading:       info.TradeAllowed,
		Expert:        info.TradeExpert,
		Hedge:         info.MarginMode == 2 || strings.Contains(strings.ToLower(title), "hedge"),
		FIFO:          info.FIFOClose,
		// The account says what it is: 0 demo, 1 contest, 2 real. It used to
		// be read off the server's name and the window's title, which is the
		// one guess standing between this panel and real money — a broker
		// whose live server carries "demo" in its name was let through, and
		// a demo one that says nothing about itself was turned away.
		Demo: isDemoAccount(info.TradeMode),
	}
	c.mu.Lock()
	c.acct, c.known = acct, true
	c.mu.Unlock()
	return acct, nil
}

// isDemoAccount is whether an account's own TradeMode says it is a demo one:
// 0 demo, 1 contest, 2 real. A contest trades real money and is not demo, so
// the one question "may this panel write here" has the same answer for both
// of the modes that are not a demo.
func isDemoAccount(mode int64) bool { return mode == 0 }

// guard refuses a write when the terminal is serving another account than
// the one this client was made for. It reads the login first, so an account
// switched in the terminal since the last call is caught here rather than by
// the money leaving.
func (c *Client) guard(ctx context.Context) error {
	acct, err := c.Account(ctx)
	if err != nil {
		return err
	}
	if c.Login != 0 && acct.Login != c.Login {
		return Errf(CodeLoginMismatch, nil,
			strconv.FormatInt(acct.Login, 10), acct.Server, strconv.FormatInt(c.Login, 10))
	}
	if c.DemoOnly && !acct.Demo {
		return Errf(CodeLiveAccount, nil, strconv.FormatInt(acct.Login, 10), acct.Server)
	}
	return nil
}

// Positions lists every open position, or just symbol's when it is not "".
func (c *Client) Positions(ctx context.Context, symbol string) ([]Position, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	var filter *gomt5.PositionFilter
	if symbol != "" {
		if err := c.choose(ctx, conn, symbol); err != nil {
			return nil, err
		}
		filter = &gomt5.PositionFilter{Symbol: symbol}
	}
	rows, err := conn.PositionsGet(ctx, filter)
	if err != nil {
		return nil, Errf(CodePositions, err)
	}
	out := make([]Position, 0, len(rows))
	for _, p := range rows {
		side := Buy
		if p.Type == gomt5.PositionTypeSell {
			side = Sell
		}
		out = append(out, Position{
			Ticket: p.Ticket, Symbol: p.Symbol, Side: side, Volume: p.Volume,
			PriceOpen: p.PriceOpen, PriceNow: p.PriceCurrent,
			SL: p.PriceSL, TP: p.PriceTP,
			Swap: p.Swap, Commission: p.Commission, Profit: p.Profit,
			OpenTime: p.TimeMsc, Comment: p.Comment, Magic: p.Magic,
		})
	}
	return out, nil
}

// Orders lists pending orders.
func (c *Client) Orders(ctx context.Context, symbol string) ([]Order, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	var filter *gomt5.OrderFilter
	if symbol != "" {
		if err := c.choose(ctx, conn, symbol); err != nil {
			return nil, err
		}
		filter = &gomt5.OrderFilter{Symbol: symbol}
	}
	rows, err := conn.OrdersGet(ctx, filter)
	if err != nil {
		return nil, Errf(CodeOrders, err)
	}
	out := make([]Order, 0, len(rows))
	for _, o := range rows {
		side := Buy
		switch o.Type {
		case gomt5.OrderTypeSell, gomt5.OrderTypeSellLimit, gomt5.OrderTypeSellStop, gomt5.OrderTypeSellStopLimit:
			side = Sell
		}
		out = append(out, Order{
			Ticket: o.Ticket, Symbol: o.Symbol, Side: side, Kind: kindOf(o.Type),
			Volume: o.VolumeCurrent, Price: o.PriceOpen, StopLim: o.PriceStopLimit,
			SL: o.PriceSL, TP: o.PriceTP, SetupTime: o.TimeSetupMsc,
			Comment: o.Comment, Magic: o.Magic,
		})
	}
	return out, nil
}

// kindOf is an order type as this package names it.
func kindOf(t gomt5.OrderType) Kind {
	switch t {
	case gomt5.OrderTypeBuyLimit, gomt5.OrderTypeSellLimit:
		return Limit
	case gomt5.OrderTypeBuyStop, gomt5.OrderTypeSellStop:
		return Stop
	case gomt5.OrderTypeBuyStopLimit, gomt5.OrderTypeSellStopLimit:
		return StopLim
	}
	return Market
}

// fillingType is the filling mode the server accepts for symbol.
//
// mode is MQL5's SYMBOL_FILLING_MODE bitmap, which has three bits: FOK 1,
// IOC 2, BOC 4. RETURN is not one of them — it is a filling of its own that
// has no bit, and it is only legal on a pending order. This function read the
// bit for BOC as RETURN and asked for it first, so on a symbol that supports
// book-or-cancel every market order went out as RETURN and came back 10030
// "unsupported filling".
//
// A market order fills whole or in part and is never returned, so it asks for
// FOK where the symbol lists it and IOC otherwise. A pending order is returned
// by default: that is what "return" is for, and it needs no bit to be allowed.
func fillingType(mode int64, pending bool) gomt5.OrderFilling {
	if pending {
		return gomt5.OrderFillingReturn
	}
	if mode&1 != 0 {
		return gomt5.OrderFillingFOK
	}
	if mode&2 != 0 {
		return gomt5.OrderFillingIOC
	}
	// A symbol that lists neither cannot fill a market order at all. FOK is
	// asked for anyway: the server says so in its own words, which is more
	// use to a trader than this package guessing at a mode it cannot know.
	return gomt5.OrderFillingFOK
}

// pendingType is the terminal's order type for a pending order of kind on
// one side, and whether kind is a pending one at all.
func pendingType(buy bool, kind Kind) (gomt5.OrderType, bool) {
	switch kind {
	case Limit:
		if buy {
			return gomt5.OrderTypeBuyLimit, true
		}
		return gomt5.OrderTypeSellLimit, true
	case Stop:
		if buy {
			return gomt5.OrderTypeBuyStop, true
		}
		return gomt5.OrderTypeSellStop, true
	case StopLim:
		if buy {
			return gomt5.OrderTypeBuyStopLimit, true
		}
		return gomt5.OrderTypeSellStopLimit, true
	}
	return 0, false
}

// build turns a trader's request into the terminal's, fixing the volume to
// the market's step and choosing the order type and filling mode it accepts.
func build(sp Spec, r Request) (gomt5.TradeRequest, error) {
	symbol := r.Symbol
	if symbol == "" {
		return gomt5.TradeRequest{}, ErrNoSymbol
	}
	if r.Side != Buy && r.Side != Sell {
		return gomt5.TradeRequest{}, Errf(CodeBadSide, nil, string(r.Side))
	}
	vol, ok := roundVolume(r.Volume, sp.VolumeStep, sp.MinVolume, sp.MaxVolume)
	if !ok {
		return gomt5.TradeRequest{}, Errf(CodeBadVolume, nil,
			trimFloat(r.Volume), symbol, trimFloat(sp.MinVolume), trimFloat(sp.VolumeStep), trimFloat(sp.MaxVolume))
	}
	buy := r.Side == Buy
	req := gomt5.TradeRequest{
		Symbol:   symbol,
		Volume:   vol,
		SL:       r.SL,
		TP:       r.TP,
		Comment:  clipComment(r.Comment),
		Magic:    r.Magic,
		TypeTime: gomt5.OrderTimeGTC,
	}
	switch r.Kind {
	case Market, "":
		req.Action = gomt5.TradeActionDeal
		req.Deviation = max(r.Deviation, 0)
		req.Type = gomt5.OrderTypeSell
		if buy {
			req.Type = gomt5.OrderTypeBuy
		}
		req.TypeFilling = fillingType(sp.FillingMode, false)
		req.Price = sp.Ask
		if !buy {
			req.Price = sp.Bid
		}
	case Limit, Stop, StopLim:
		req.Action = gomt5.TradeActionPending
		req.TypeFilling = fillingType(sp.FillingMode, true)
		req.Price = r.Price
		req.StopLimit = r.StopLim
		t, ok := pendingType(buy, r.Kind)
		if !ok {
			return gomt5.TradeRequest{}, Errf(CodeBadKind, nil, string(r.Kind))
		}
		req.Type = t
	default:
		return gomt5.TradeRequest{}, Errf(CodeBadKind, nil, string(r.Kind))
	}
	return req, nil
}

// clipComment keeps a comment inside the terminal's 64-byte slot, by runes so
// a Chinese character is never split.
func clipComment(s string) string {
	const max = 26 // 26 three-byte runes, or 63 ASCII bytes
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// Send places r: a market order fills at once, the others wait.
func (c *Client) Send(ctx context.Context, r Request) (Result, error) {
	if err := c.guard(ctx); err != nil {
		return Result{}, err
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	sp, err := c.Spec(ctx, r.Symbol)
	if err != nil {
		return Result{}, err
	}
	if err := checkTradeable(sp); err != nil {
		return Result{}, err
	}
	req, err := build(sp, r)
	if err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, req)
}

// Margin is what the server would hold for r, at the quote.
func (c *Client) Margin(ctx context.Context, r Request) (float64, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return 0, err
	}
	sp, err := c.Spec(ctx, r.Symbol)
	if err != nil {
		return 0, err
	}
	req, err := build(sp, r)
	if err != nil {
		return 0, err
	}
	price := req.Price
	if price <= 0 {
		price = sp.Ask
	}
	action := gomt5.TradeActionDeal
	m, err := conn.OrderCalcMargin(ctx, action, req.Symbol, req.Volume, price)
	if err != nil {
		return 0, Errf(CodeMargin, err)
	}
	return m, nil
}

// Profit is what r would gain from openPrice to closePrice, per the
// server's own contract figures: the stop-loss or target a trader types is
// checked against it before the order goes.
func (c *Client) Profit(ctx context.Context, r Request, openPrice, closePrice float64) (float64, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return 0, err
	}
	sp, err := c.Spec(ctx, r.Symbol)
	if err != nil {
		return 0, err
	}
	req, err := build(sp, r)
	if err != nil {
		return 0, err
	}
	p, err := conn.OrderCalcProfit(ctx, gomt5.TradeActionDeal, req.Symbol, req.Volume, openPrice, closePrice)
	if err != nil {
		return 0, Errf(CodeProfit, err)
	}
	return p, nil
}

// Close shuts a position with an opposite market order. The price is left to
// the server: a closing order that named one would be a limit order, which
// is the opposite of what a trader asking to close wants.
func (c *Client) Close(ctx context.Context, p Position, deviation int) (Result, error) {
	if err := c.guard(ctx); err != nil {
		return Result{}, err
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	sp, err := c.Spec(ctx, p.Symbol)
	if err != nil {
		return Result{}, err
	}
	req, err := closeRequest(p, sp, deviation)
	if err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, req)
}

// closeRequest is the terminal's order for shutting p.
func closeRequest(p Position, sp Spec, deviation int) (gomt5.TradeRequest, error) {
	if !(p.Volume > 0) {
		return gomt5.TradeRequest{}, Errf(CodeBadCloseVolume, nil, trimFloat(p.Volume))
	}
	return closePartRequest(p, sp, deviation, p.Volume)
}

// partVolume is the lots of a position holding held that a close of asked may
// shut: on the market's own step, never less than its smallest lot, and never
// more than the position holds. It is the whole of what stands between a
// trader asking for part of a position and the server taking it.
func partVolume(sp Spec, held, asked float64) (float64, error) {
	vol, ok := roundVolume(asked, sp.VolumeStep, sp.MinVolume, sp.MaxVolume)
	if !ok {
		return 0, Errf(CodeBadCloseVolume, nil, trimFloat(asked))
	}
	if vol > held*(1+1e-9) {
		return 0, Errf(CodeCloseTooMuch, nil, trimFloat(asked), trimFloat(held))
	}
	return vol, nil
}

// closePartRequest is the terminal's order for shutting volume lots of p, the
// rest of it staying open.
func closePartRequest(p Position, sp Spec, deviation int, volume float64) (gomt5.TradeRequest, error) {
	if p.Ticket == 0 {
		return gomt5.TradeRequest{}, ErrNoTicket
	}
	if p.Symbol == "" {
		return gomt5.TradeRequest{}, ErrNoSymbol
	}
	req := gomt5.TradeRequest{
		Action:   gomt5.TradeActionDeal,
		Symbol:   p.Symbol,
		Volume:   volume,
		Position: p.Ticket,
		// The terminal asks for buy when selling and sell when buying, the
		// way a closing deal offsets the one it closes.
		Type:        gomt5.OrderTypeSell,
		Deviation:   max(deviation, 0),
		TypeFilling: fillingType(sp.FillingMode, false),
		Comment:     clipComment("ob-close"),
	}
	if p.Side == Sell {
		req.Type = gomt5.OrderTypeBuy
	}
	if p.Side == Buy {
		req.Price = sp.Bid
	} else {
		req.Price = sp.Ask
	}
	return req, nil
}

// ErrNoTicket is a position given to Close without its ticket.
var ErrNoTicket = Errf(CodeNoTicket, nil)

// ClosePart shuts volume lots of p and leaves the rest open: a position cut
// down on the way, which is what a line drawn to take profit off part of it
// asks for. It names the position by ticket, as Close does.
//
// A server that closes the oldest position first cannot do this: on such an
// account the server shuts whichever position it likes, and the caller has to
// say so before offering it. Account.FIFO is that account.
func (c *Client) ClosePart(ctx context.Context, p Position, volume float64, deviation int) (Result, error) {
	if err := c.guard(ctx); err != nil {
		return Result{}, err
	}
	if p.Ticket == 0 {
		return Result{}, ErrNoTicket
	}
	if p.Symbol == "" {
		return Result{}, ErrNoSymbol
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	sp, err := c.Spec(ctx, p.Symbol)
	if err != nil {
		return Result{}, err
	}
	vol, err := partVolume(sp, p.Volume, volume)
	if err != nil {
		return Result{}, err
	}
	req, err := closePartRequest(p, sp, deviation, vol)
	if err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, req)
}

// modifyRequest is the terminal's order for moving o: a new price and stops,
// each of which the caller may leave out by passing zero, in which case what
// the order already carries is sent back unchanged. The server takes a modify
// as the whole order, so nothing may be left for it to guess.
func modifyRequest(o Order, price, sl, tp float64) (gomt5.TradeRequest, error) {
	if o.Ticket == 0 {
		return gomt5.TradeRequest{}, Errf(CodeNoOrderTicket, nil)
	}
	if o.Symbol == "" {
		return gomt5.TradeRequest{}, ErrNoSymbol
	}
	t, ok := pendingType(o.Side == Buy, o.Kind)
	if !ok {
		return gomt5.TradeRequest{}, Errf(CodeBadKind, nil, string(o.Kind))
	}
	if price <= 0 {
		price = o.Price
	}
	if sl <= 0 {
		sl = o.SL
	}
	if tp <= 0 {
		tp = o.TP
	}
	return gomt5.TradeRequest{
		Action:    gomt5.TradeActionModify,
		Order:     o.Ticket,
		Symbol:    o.Symbol,
		Price:     price,
		StopLimit: o.StopLim,
		SL:        sl,
		TP:        tp,
		Type:      t,
		TypeTime:  gomt5.OrderTimeGTC,
		Comment:   clipComment("ob-modify"),
	}, nil
}

// ModifyOrder moves a pending order that is waiting: its price, and the stops
// it carries. A zero leaves one as it is, so setting the stops of an order
// that has none changes nothing else about it. The order is named by ticket.
//
// This is the only way to give a pending order protective prices: it has no
// position to set them on until it fills.
func (c *Client) ModifyOrder(ctx context.Context, o Order, price, sl, tp float64) (Result, error) {
	if err := c.guard(ctx); err != nil {
		return Result{}, err
	}
	req, err := modifyRequest(o, price, sl, tp)
	if err != nil {
		return Result{}, err
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, req)
}

// DeleteOrder takes a pending order off the book before it fills.
func (c *Client) DeleteOrder(ctx context.Context, o Order) (Result, error) {
	if err := c.guard(ctx); err != nil {
		return Result{}, err
	}
	if o.Ticket == 0 {
		return Result{}, Errf(CodeNoOrderTicket, nil)
	}
	if o.Symbol == "" {
		return Result{}, ErrNoSymbol
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, gomt5.TradeRequest{
		Action:  gomt5.TradeActionRemove,
		Order:   o.Ticket,
		Symbol:  o.Symbol,
		Comment: clipComment("ob-cancel"),
	})
}

// SetStops moves the protective prices of a position that is already open. A
// zero takes one away: the server reads 0 as none, so clearing a stop is the
// same request as setting one.
//
// It names the position by ticket, as Close does: a hedging account holds
// several in one market at once, and the stops a trader sets belong to the
// one they are looking at.
func (c *Client) SetStops(ctx context.Context, p Position, sl, tp float64) (Result, error) {
	if err := c.guard(ctx); err != nil {
		return Result{}, err
	}
	if p.Ticket == 0 {
		return Result{}, Errf(CodeNoStopsTicket, nil)
	}
	if p.Symbol == "" {
		return Result{}, ErrNoSymbol
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	req := gomt5.TradeRequest{
		Action:   gomt5.TradeActionSLTP,
		Symbol:   p.Symbol,
		Position: p.Ticket,
		SL:       sl,
		TP:       tp,
		Comment:  clipComment("ob-stops"),
		// The server matches on the ticket; the side is the position's own,
		// which is what the terminal itself sends.
		Type: gomt5.OrderTypeBuy,
	}
	if p.Side == Sell {
		req.Type = gomt5.OrderTypeSell
	}
	return c.submit(ctx, conn, req)
}

// Check is Send without sending: the server prices the margin, and says
// whether it would take the order. Nothing on the account changes.
func (c *Client) Check(ctx context.Context, r Request) (*CheckResult, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	sp, err := c.Spec(ctx, r.Symbol)
	if err != nil {
		return nil, err
	}
	req, err := build(sp, r)
	if err != nil {
		return nil, err
	}
	res, err := conn.OrderCheck(ctx, req)
	if err != nil {
		return nil, Errf(CodeCheck, err)
	}
	return &CheckResult{
		Retcode: res.Retcode, Balance: res.Balance, Equity: res.Equity,
		Profit: res.Profit, Margin: res.Margin, MarginFree: res.MarginFree,
		MarginLevel: res.MarginLevel, Comment: res.Comment,
	}, nil
}

// submit is one round trip to the trade server.
func (c *Client) submit(ctx context.Context, conn *gomt5.Client, req gomt5.TradeRequest) (Result, error) {
	res, err := conn.OrderSend(ctx, req)
	if err != nil {
		return Result{}, Errf(CodeSend, err)
	}
	out := result(res)
	// A part-filled order is not a refused one: a deal went through and the
	// rest of the size is still on the book. Returning it as an error would
	// have every caller report a trade that did not happen, and the one that
	// matters — a close — would be retried against a position that is now
	// smaller than the size asked for.
	if !out.OK() && !out.Partial() {
		return out, &ErrRejected{Retcode: out.Retcode, Comment: out.Comment, Result: out}
	}
	return out, nil
}

// result is the library's answer as this package's.
func result(res *gomt5.TradeResult) Result {
	return Result{
		Retcode: res.Retcode, RetcodeExt: res.RetcodeExt,
		Deal: res.Deal, Order: res.Order,
		Volume: res.Volume, Price: res.Price,
		Bid: res.Bid, Ask: res.Ask, Comment: res.Comment,
	}
}

// checkTradeable says why a market takes no order, if it does not.
func checkTradeable(sp Spec) error {
	switch sp.TradeMode {
	case 0:
		return Errf(CodeTradeDisabled, nil, sp.Symbol)
	case 2:
		return Errf(CodeSellOnly, nil, sp.Symbol)
	case 3:
		return Errf(CodeCloseOnly, nil, sp.Symbol)
	}
	if sp.Bid <= 0 && sp.Ask <= 0 {
		return Errf(CodeNoQuote, nil, sp.Symbol)
	}
	return nil
}

// ErrNoSymbol is a request that names no market.
var ErrNoSymbol = Errf(CodeNoSymbol, nil)

// CheckStops is whether a stop or target sits close enough to the quote, and
// on the right side of it, for the server to accept it.
func (c *Client) CheckStops(sp Spec, side Side, price, sl, tp float64) error {
	if sp.StopsLevel <= 0 {
		return nil
	}
	gap := sp.Points(sp.StopsLevel)
	ref := price
	if ref <= 0 {
		ref = sp.Bid
	}
	switch side {
	case Buy:
		if sl > 0 && ref-sl < gap {
			return stopTooClose(StopLoss, int((ref-sl)/sp.Point+0.5), sp.StopsLevel, gap, sp.Symbol)
		}
		if tp > 0 && tp-ref < gap {
			return stopTooClose(TakeProfit, int((tp-ref)/sp.Point+0.5), sp.StopsLevel, gap, sp.Symbol)
		}
	case Sell:
		if sl > 0 && sl-ref < gap {
			return stopTooClose(StopLoss, int((sl-ref)/sp.Point+0.5), sp.StopsLevel, gap, sp.Symbol)
		}
		if tp > 0 && ref-tp < gap {
			return stopTooClose(TakeProfit, int((ref-tp)/sp.Point+0.5), sp.StopsLevel, gap, sp.Symbol)
		}
	}
	return nil
}

// stopTooClose is a stop the server would refuse for sitting inside the
// market's own stops level.
func stopTooClose(which string, now, need int, gap float64, symbol string) error {
	return Errf(CodeStopTooClose, nil, which, strconv.Itoa(now), strconv.Itoa(need), trimFloat(gap), symbol)
}

// SymbolText is how a trader says a volume and price: the market's own digits.
func SymbolText(v float64, digits int) string {
	if digits < 0 {
		digits = 0
	}
	return strconv.FormatFloat(v, 'f', digits, 64)
}
