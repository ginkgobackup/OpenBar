//go:build windows && amd64

package mt5trade

import (
	"context"
	"errors"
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

	// Live is the accounts a real login is let through for, keyed by
	// AccountKey. Empty refuses every one of them: a real account is opened
	// one at a time, by a person who answered a question naming that
	// account's own number, and the set is what that answer wrote down.
	Live map[string]bool

	// Audit, when set, is told about every write this client makes. The
	// application sets it once per client, so that no write path can be
	// added later and quietly left out of the record.
	Audit AuditFunc

	// acct is the login the last guard read. It is what the record of a
	// write names: the account the order actually went to, not the one the
	// caller believed it was talking to.
	acct Account

	mu   sync.Mutex
	conn *gomt5.Client
	sel  map[string]bool // symbols already put in the terminal's Market Watch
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

// AllowLive lets this client write to the real accounts named in live, the
// set a person unlocked one by one. Every other real account is still
// refused, and the empty set refuses all of them. It returns the client so a
// caller can say it in one line.
func (c *Client) AllowLive(live map[string]bool) *Client {
	c.Live = live
	return c
}

// WithAudit names the function that is told about every write this client
// makes. It returns the client so a caller can say it in one line.
func (c *Client) WithAudit(f AuditFunc) *Client {
	c.Audit = f
	return c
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
	c.conn = conn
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
	return acct, nil
}

// isDemoAccount is whether an account's own trade mode says it is a demo one:
// 0 demo, 1 contest, 2 real. A contest trades real money and is not demo, so
// the one question "may this panel write here" has the same answer for both
// of the modes that are not a demo.
//
// accountMode is ACCOUNT_TRADE_MODE, which is not the symbol's TradeMode: that
// one says which orders a market takes (0 disabled … 4 full), and its 0 is the
// opposite of a demo login.
func isDemoAccount(accountMode int64) bool { return accountMode == 0 }

// guard refuses a write when the terminal is serving another account than
// the one this client was made for. It reads the login first, so an account
// switched in the terminal since the last call is caught here rather than by
// the money leaving.
func (c *Client) guard(ctx context.Context) error {
	acct, err := c.Account(ctx)
	if err != nil {
		return err
	}
	// Kept for the record: a write is logged against the account the
	// terminal was serving, which is the only account it could have reached.
	c.acct = acct
	if c.Login != 0 && acct.Login != c.Login {
		return Errf(CodeLoginMismatch, nil,
			strconv.FormatInt(acct.Login, 10), acct.Server, strconv.FormatInt(c.Login, 10))
	}
	if c.DemoOnly && !acct.Demo && !c.Live[AccountKey(acct.Login, acct.Server)] {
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
		req.Deviation = defaultDeviation(r.Deviation, sp)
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
	if err := checkTradeable(sp, r.Side); err != nil {
		return Result{}, err
	}
	req, err := build(sp, r)
	if err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, req)
}

// Close shuts a position with an opposite market order. The price is left to
// the server: a closing order that named one would be a limit order, which
// is the opposite of what a trader asking to close wants. A deviation of 0 is
// the market's own default, three spreads, so that a close on an index is not
// the twenty points of a pip market.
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
		Type: gomt5.OrderTypeSell,
		// The same tolerance a market order carries, from the same market:
		// a close that named the twenty points of a pip market is a close
		// that gets rejected on anything measured in hundredths.
		Deviation:   defaultDeviation(deviation, sp),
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

// removeRequest is the terminal's request for taking o off the book: the
// action, and the order named by its ticket. It is the whole of a cancel, so
// a new kind of order needs no new request — only a ticket and a market.
func removeRequest(o Order) (gomt5.TradeRequest, error) {
	if o.Ticket == 0 {
		return gomt5.TradeRequest{}, Errf(CodeNoOrderTicket, nil)
	}
	if o.Symbol == "" {
		return gomt5.TradeRequest{}, ErrNoSymbol
	}
	return gomt5.TradeRequest{
		Action:  gomt5.TradeActionRemove,
		Order:   o.Ticket,
		Symbol:  o.Symbol,
		Comment: clipComment("ob-cancel"),
	}, nil
}

// DeleteOrder takes a pending order off the book before it fills. The server
// names it by ticket, so the market is sent with it: an order placed on one
// market is not to be looked for on another.
func (c *Client) DeleteOrder(ctx context.Context, o Order) (Result, error) {
	if err := c.guard(ctx); err != nil {
		return Result{}, err
	}
	req, err := removeRequest(o)
	if err != nil {
		return Result{}, err
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, req)
}

// modifyRequest is the terminal's request for moving o's price or stops. The
// server takes a modify as the whole order, so everything the caller does not
// change is sent back as the order already carries it; the two protective
// prices are sent exactly as given, nought included, since nought is how one
// is taken away.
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

// ModifyOrder moves a pending order that is waiting: its stops, and its price
// where one is given. The order is named by ticket. It is the only way to
// give a pending order protective prices before it fills, since it has no
// position to set them on.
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
	// A pending order that has come within the market's freeze distance of
	// the price is one the server will not let move: the price it is being
	// moved to is the price the order is about to fill at. Asked here, the
	// answer names the distance; asked there, it is a bare code.
	sp, err := c.Spec(ctx, o.Symbol)
	if err != nil {
		return Result{}, err
	}
	ref := sp.Ask
	if o.Side == Sell {
		ref = sp.Bid
	}
	if err := sp.Frozen(ref, req.Price); err != nil {
		return Result{}, err
	}
	return c.submit(ctx, conn, req)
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
	sp, err := c.Spec(ctx, p.Symbol)
	if err != nil {
		return Result{}, err
	}
	// The freeze distance covers an open position's stops as well as a
	// pending order's price: a stop this close to the quote is a stop the
	// server has already frozen, whatever the terminal draws. Measuring is
	// against the price that would close the position, which is the "other"
	// side of the quote for its direction.
	ref := sp.Bid
	if p.Side == Sell {
		ref = sp.Ask
	}
	for _, level := range []float64{sl, tp} {
		if err := sp.Frozen(ref, level); err != nil {
			return Result{}, err
		}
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

// submit is one round trip to the trade server.
func (c *Client) submit(ctx context.Context, conn *gomt5.Client, req gomt5.TradeRequest) (Result, error) {
	start := time.Now()
	// The wait is bounded here, not in the pipe: a read on a terminal that has
	// stopped answering never returns on its own, and closing the connection
	// is what ends it.
	res, err := answerOrTimeout(ctx, func() { _ = conn.Close() }, func() (*gomt5.TradeResult, error) {
		return conn.OrderSend(ctx, req)
	})
	if err != nil {
		err = sendFailure(err)
		c.record(req, Result{}, err, start)
		return Result{}, err
	}
	out := result(res)
	// A part-filled order is not a refused one: a deal went through and the
	// rest of the size is still on the book. Returning it as an error would
	// have every caller report a trade that did not happen, and the one that
	// matters — a close — would be retried against a position that is now
	// smaller than the size asked for.
	var outErr error
	if !out.OK() && !out.Partial() {
		outErr = &ErrRejected{Retcode: out.Retcode, Comment: out.Comment, Result: out}
	}
	c.record(req, out, outErr, start)
	return out, outErr
}

// sendFailure is how a write that did not succeed is reported. The distinction
// is the whole safety of the panel: a send that ran out of time is not a send
// that failed. The terminal hands the request to the trade server and waits
// for the answer; when the wait ends first, the order may be resting on the
// server already. Reported as a failure, the trader presses the button again
// and the second order is a real one beside the first. What is known is only
// that nobody knows: the positions and the orders are where the answer will
// show, and saying so is the whole of the honest answer.
//
// An answer from the terminal is the other case. It read the request and
// refused it — the server's own error, or a client with no connection, which
// wrote nothing — so nothing was taken and a retry is the same order asked
// again. A pipe that broke after the write, on either half of it, says
// nothing either way: the request may have been taken before the read failed,
// so it is unknown, which is the same answer the wait running out gets.
func sendFailure(err error) error {
	var answer *gomt5.MT5Error
	if errors.As(err, &answer) || errors.Is(err, gomt5.ErrNotConnected) {
		return Errf(CodeSend, err)
	}
	return Errf(CodeSendUnknown, err)
}

// record hands one answered write to the application's log. Every write this
// client makes goes through submit, which is the whole reason the record is
// taken here: a log written at the call sites is a log that grows a hole the
// first time somebody adds a sixth one.
func (c *Client) record(req gomt5.TradeRequest, out Result, err error, start time.Time) {
	if c.Audit == nil {
		return
	}
	w := Write{
		At: start, Terminal: c.Terminal,
		Login: c.acct.Login, Server: c.acct.Server, Demo: c.acct.Demo,
		Op:     writeOp(req),
		Symbol: req.Symbol, Volume: req.Volume, Price: req.Price,
		SL: req.SL, TP: req.TP, Deviation: req.Deviation,
		Position: req.Position, Order: req.Order, Comment: req.Comment,
		Retcode: out.Retcode, Deal: out.Deal, Ticket: out.Order,
		Filled: out.Volume, Fill: out.Price,
		Took: time.Since(start).Round(time.Millisecond),
	}
	if err != nil {
		w.Err = err.Error()
	}
	c.Audit(w)
}

// writeOp names a write the way the log reads it: what it did to the account,
// not which action code carried it.
func writeOp(req gomt5.TradeRequest) string {
	switch req.Action {
	case gomt5.TradeActionPending:
		return "pending"
	case gomt5.TradeActionSLTP:
		return "stops"
	case gomt5.TradeActionModify:
		return "modify"
	case gomt5.TradeActionRemove:
		return "cancel"
	}
	if req.Position != 0 {
		return "close"
	}
	return "open"
}

// defaultDeviation is the slippage a market order carries: what was asked
// for, or what the market's own spread says is sane where nothing was. A
// negative number is nothing asked for, not a negative slippage.
func defaultDeviation(want int, sp Spec) int {
	if want > 0 {
		return want
	}
	return DeviationFor(sp)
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

// checkTradeable says why a market takes no order of this side, if it does
// not. The mode decides: 0 closed, 1 buy only, 2 sell only, 3 close only.
// Buy-only was missing here, so a sell typed into the bar was let through and
// came back from the server as 10017 with nothing to say what was wrong.
func checkTradeable(sp Spec, side Side) error {
	switch sp.TradeMode {
	case 0:
		return Errf(CodeTradeDisabled, nil, sp.Symbol)
	case 1:
		if side == Sell {
			return Errf(CodeBuyOnly, nil, sp.Symbol)
		}
	case 2:
		if side == Buy {
			return Errf(CodeSellOnly, nil, sp.Symbol)
		}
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

// SymbolText is how a trader says a volume and price: the market's own digits.
func SymbolText(v float64, digits int) string {
	if digits < 0 {
		digits = 0
	}
	return strconv.FormatFloat(v, 'f', digits, 64)
}
