package main

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// mt5TradeState holds the MetaTrader 5 trading panel: which terminal it trades
// with, the account and position it last read, and the order being typed.
//
// It is kept apart from realTrade on purpose: that one trades crypto over an
// exchange's API with keys, this one trades a broker's markets through this
// computer's terminal. They share no account, no symbol and no error strings,
// so they share no state.
type mt5TradeState struct {
	On       bool // the toolbar is showing
	Open     bool // the account panel is open
	Terminal string
	Login    int64 // the account the toolbar is bound to

	Account   mt5trade.Account
	Spec      mt5trade.Spec
	Positions []mt5trade.Position
	Orders    []mt5trade.Order

	// What the trader is typing.
	Side      mt5trade.Side
	Kind      mt5trade.Kind
	Volume    string
	Price     string
	SL, TP    string
	Deviation string // points, "" for the terminal's own spread

	Writing  bool
	Querying bool
	Message  string
	Updated  time.Time

	// The menus the bar's buttons open.
	Kinds bool
	Stops bool

	// Pending is the order waiting for its confirmation, if any: a trade
	// that spends money is not sent on a single click by default.
	Pending    *mt5Pending
	Confirm    bool // ask before sending, on by default
	ReportOpen bool
}

// mt5Pending is an order as the confirmation dialog shows it: everything the
// server will be told, and nothing it will not.
type mt5Pending struct {
	Request mt5trade.Request
	Account mt5trade.Account
	Spec    mt5trade.Spec

	// Closing is the position a close is waiting on, nil for an order. A
	// close spends what the position holds as surely as an order spends
	// margin, so it is asked about the same way.
	Closing *mt5trade.Position
}

var mt5 = struct {
	mu   sync.Mutex
	view mt5TradeState
}{}

// mt5Positions is every open position of the chart's market, oldest ticket
// first. The terminal's own order is not a contract, so the one asked of it
// is sorted here: a list that reorders itself between two refreshes is not
// one a trader can pick from.
func (a *application) mt5Positions() []mt5trade.Position {
	s := a.mt5View()
	out := make([]mt5trade.Position, len(s.Positions))
	copy(out, s.Positions)
	sort.Slice(out, func(i, j int) bool { return out[i].Ticket < out[j].Ticket })
	return out
}

// mt5View is the panel's state, under its lock.
func (a *application) mt5View() *mt5TradeState {
	mt5.mu.Lock()
	defer mt5.mu.Unlock()
	return &mt5.view
}

// mt5Client is the client for the terminal the panel is bound to. A client is
// made per call: it holds a connection, and the calls are few, so a shared one
// would only need closing on every terminal change.
func (a *application) mt5Client() *mt5trade.Client {
	s := a.mt5View()
	return mt5trade.ForLogin(s.Terminal, s.Login)
}

// mt5Terminals lists this computer's terminals, the demo ones first: only a
// demo login is ever traded, so that is what the panel offers.
func (a *application) mt5Terminals() []market.MT5Terminal {
	terms := market.MT5Terminals()
	demo := make([]market.MT5Terminal, 0, len(terms))
	live := make([]market.MT5Terminal, 0, len(terms))
	for _, t := range terms {
		if mt5IsDemoTitle(t.Title) {
			demo = append(demo, t)
		} else {
			live = append(live, t)
		}
	}
	return append(demo, live...)
}

// mt5LoginOf is the account a terminal's title starts with, 0 where it names
// none.
func mt5LoginOf(title string) int64 {
	end := strings.IndexByte(title, ' ')
	if end <= 0 {
		return 0
	}
	n, err := strconv.ParseInt(title[:end], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// mt5IsDemoTitle is whether a terminal's title says it is a demo one.
func mt5IsDemoTitle(title string) bool {
	l := strings.ToLower(title)
	return strings.Contains(l, "demo") || strings.Contains(title, "模拟")
}

// mt5SymbolOf is the terminal's name for the chart's market: "MT5:XAUUSD" is
// "XAUUSD". A chart that is not an MT5 one has no MT5 order to place.
func mt5SymbolOf(chart string) (string, bool) {
	if !market.IsMT5(chart) {
		return "", false
	}
	code := strings.TrimPrefix(chart, market.MT5Prefix)
	if code == "" {
		return "", false
	}
	return code, true
}

// toggleMT5Trade shows or hides the panel. Showing it binds the first demo
// terminal that answers and reads its account and market.
func (a *application) toggleMT5Trade() {
	s := a.mt5View()
	if s.On {
		s.On = false
		s.Pending = nil
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		a.notify(s.Message, "")
		return
	}
	s.On = true
	if s.Terminal == "" {
		a.mt5PickTerminal(autoMT5Terminal(a))
	}
	s.Kind, s.Side = mt5trade.Market, mt5trade.Buy
	if s.Volume == "" {
		s.Volume = "0.01"
	}
	s.Confirm = true
	a.refreshMT5(true)
}

// autoMT5Terminal is the terminal to bind by itself: the first demo login,
// which is the only kind this panel trades.
func autoMT5Terminal(a *application) string {
	for _, t := range a.mt5Terminals() {
		if mt5IsDemoTitle(t.Title) {
			return t.Title
		}
	}
	return ""
}

// mt5PickTerminal binds the panel to another terminal. Its login comes from
// the title, and the client refuses any other account: a terminal logged into
// a live account is turned away by the client, not only by this panel.
func (a *application) mt5PickTerminal(title string) {
	s := a.mt5View()
	s.Terminal, s.Login = title, mt5LoginOf(title)
	s.Account, s.Positions, s.Orders, s.Spec = mt5trade.Account{}, nil, nil, mt5trade.Spec{}
	s.Message = ""
	if title != "" {
		a.refreshMT5(true)
	}
}

// refreshMT5 reads the account, the market's rules and what is open. It runs
// off the main thread: a terminal that has gone away takes seconds to notice.
func (a *application) refreshMT5(sync bool) {
	s := a.mt5View()
	if s.Querying || s.Terminal == "" {
		return
	}
	symbol, ok := mt5SymbolOf(a.symbol)
	if !ok {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	c := a.mt5Client()
	symbolCopy, term := symbol, s.Terminal
	s.Querying = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		defer c.Disconnect()

		a.post(func() { s.Querying = true })
		acct, err := c.Account(ctx)
		if err != nil {
			a.post(func() {
				s.Querying = false
				s.Message = err.Error()
			})
			return
		}
		sp, err := c.Spec(ctx, symbolCopy)
		if err != nil {
			a.post(func() {
				s.Querying = false
				s.Account = acct
				s.Message = err.Error()
			})
			return
		}
		pos, perr := c.Positions(ctx, symbolCopy)
		ord, oerr := c.Orders(ctx, symbolCopy)
		a.post(func() {
			s.Querying = false
			s.Account, s.Spec = acct, sp
			s.Positions, s.Orders = pos, ord
			s.Updated = time.Now()
			if s.Terminal != term {
				return // the panel was rebound while this was in flight
			}
			switch {
			case perr != nil:
				s.Message = perr.Error()
			case oerr != nil:
				s.Message = oerr.Error()
			case !acct.Demo:
				s.Message = lang.T("终端登录的是实盘账户：本面板只做模拟账户，已拒绝交易")
			default:
				s.Message = ""
			}
		})
		_ = sync
	}()
}

// mt5CanWrite is whether an order may be sent right now.
func (a *application) mt5CanWrite() bool {
	s := a.mt5View()
	if s.Writing || s.Querying {
		return false
	}
	if s.Terminal == "" || !s.Account.Trading || !s.Account.Expert {
		return false
	}
	if !s.Account.Demo {
		return false // the client refuses it too; not showing a live button
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		return false
	}
	return s.Spec.VolumeStep > 0
}

// mt5Request is the order the panel has typed, as the terminal will be told
// it. The price is the quote's for a market order and the typed one
// otherwise; the stops are 0 where they are left empty.
func (a *application) mt5Request(side mt5trade.Side) (mt5trade.Request, error) {
	s := a.mt5View()
	symbol, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("MT5 下单只能在 MetaTrader 5 的品种图上"))
	}
	vol, err := strconv.ParseFloat(strings.TrimSpace(s.Volume), 64)
	if err != nil || vol <= 0 {
		return mt5trade.Request{}, errors.New(lang.T("请填写有效的手数"))
	}
	// The market's step is checked here rather than after the round trip:
	// 0.001 lots on gold is under the minimum the terminal would refuse.
	if s.Spec.VolumeStep > 0 {
		if _, ok := mt5trade.RoundVolume(vol, s.Spec.VolumeStep, s.Spec.MinVolume, s.Spec.MaxVolume); !ok {
			return mt5trade.Request{}, errors.New(lang.F("手数 %s 不在 %s 的 %s~%s 之内（步长 %s）",
				strings.TrimSpace(s.Volume), symbol,
				mt5trade.Num(s.Spec.MinVolume), mt5trade.Num(s.Spec.MaxVolume), mt5trade.Num(s.Spec.VolumeStep)))
		}
	}
	req := mt5trade.Request{
		Symbol: symbol, Side: side, Kind: s.Kind, Volume: vol,
		Comment: "openbar", Magic: mt5Magic,
	}
	if s.Kind != mt5trade.Market {
		px, err := strconv.ParseFloat(strings.TrimSpace(s.Price), 64)
		if err != nil || px <= 0 {
			return mt5trade.Request{}, errors.New(lang.T("限价单需要填写有效价格"))
		}
		req.Price = px
	}
	if s.Deviation != "" {
		if d, err := strconv.Atoi(strings.TrimSpace(s.Deviation)); err == nil && d >= 0 {
			req.Deviation = d
		}
	}
	sl, err := mt5PriceField(s.SL)
	if err != nil {
		return mt5trade.Request{}, errors.New(lang.T("止损价格无效"))
	}
	tp, err := mt5PriceField(s.TP)
	if err != nil {
		return mt5trade.Request{}, errors.New(lang.T("止盈价格无效"))
	}
	req.SL, req.TP = sl, tp
	if err := mt5CheckStops(s.Spec, side, req.Price, sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	return req, nil
}

// mt5Magic tags this app's orders in the terminal, so the panel can find the
// ones it placed among a broker's others.
const mt5Magic int64 = 20261208

// mt5PriceField reads an optional price: empty is 0, a number is itself.
func mt5PriceField(text string) (float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || v < 0 {
		return 0, errors.New("invalid price")
	}
	return v, nil
}

// mt5CheckStops is the server's minimum distance from the quote to a stop,
// checked here so a trader is told before the server tells them.
func mt5CheckStops(sp mt5trade.Spec, side mt5trade.Side, price, sl, tp float64) error {
	if sp.StopsLevel <= 0 {
		return nil
	}
	ref := price
	if ref <= 0 {
		if side == mt5trade.Buy {
			ref = sp.Ask
		} else {
			ref = sp.Bid
		}
	}
	if ref <= 0 {
		return nil
	}
	gap := sp.Points(sp.StopsLevel) * 0.9 // a little slack for a moving quote
	near := func(p float64, name string) error {
		if p <= 0 || sp.Point <= 0 {
			return nil
		}
		d := (p - ref) * direction(side)
		if !(d >= gap) {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", name, sp.StopsLevel))
		}
		return nil
	}
	switch side {
	case mt5trade.Buy:
		if err := near(tp, lang.T("止盈")); err != nil {
			return err
		}
		if sl > 0 && (ref-sl) < gap {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", lang.T("止损"), sp.StopsLevel))
		}
	case mt5trade.Sell:
		if sl > 0 && (sl-ref) < gap {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", lang.T("止损"), sp.StopsLevel))
		}
		if tp > 0 && (ref-tp) < gap {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", lang.T("止盈"), sp.StopsLevel))
		}
	}
	return nil
}

// direction is which way a stop lies from the quote for a side.
func direction(side mt5trade.Side) float64 {
	if side == mt5trade.Buy {
		return 1
	}
	return -1
}

// reviewMT5Entry opens the confirmation for a buy or a sell. With Confirm off
// it goes straight to send, through the same checks.
func (a *application) reviewMT5Entry(side mt5trade.Side) {
	s := a.mt5View()
	if !a.mt5CanWrite() {
		return
	}
	req, err := a.mt5Request(side)
	if err != nil {
		s.Message = err.Error()
		return
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	if !s.Confirm {
		a.confirmMT5Trade()
	}
}

// reviewMT5Close opens the confirmation for shutting p, the one position the
// trader picked. With Confirm off it goes straight to close, through the same
// checks. A close is a write like any other: it used to go on a single click,
// while the panel's own switch said every trade was asked about first.
func (a *application) reviewMT5Close(p mt5trade.Position) {
	s := a.mt5View()
	if !a.mt5CanWrite() {
		return
	}
	if p.Ticket == 0 {
		s.Message = lang.T("没有持仓的 ticket，无法平仓")
		return
	}
	closing := p
	s.Pending = &mt5Pending{Account: s.Account, Spec: s.Spec, Closing: &closing}
	if !s.Confirm {
		a.confirmMT5Trade()
	}
}

// confirmMT5Trade sends the pending order, or shuts the pending position.
func (a *application) confirmMT5Trade() {
	s := a.mt5View()
	if s.Pending == nil || !a.mt5CanWrite() {
		return
	}
	pend := *s.Pending
	s.Pending = nil
	s.Writing = true
	if pend.Closing != nil {
		s.Message = lang.T("正在平仓…")
		a.closeMT5Position(*pend.Closing)
		return
	}
	s.Message = lang.T("正在提交订单…")
	a.sendMT5(pend.Request)
}

// sendMT5 places req and, once it is answered, reads the positions back: a
// trade's real proof is the position, not the retcode that says it was taken.
func (a *application) sendMT5(req mt5trade.Request) {
	c := a.mt5Client()
	s := a.mt5View()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer c.Disconnect()
		res, err := c.Send(ctx, req)
		var msg string
		if err != nil {
			msg = err.Error()
		} else {
			msg = lang.F("已成交：%s %s %s 手，成交价 %s",
				mt5SideText(req.Side), req.Symbol, mt5Num(req.Volume), mt5PriceText(res.Price, s.Spec.Digits))
		}
		a.post(func() {
			mt5.mu.Lock()
			s.Writing = false
			s.Message = msg
			mt5.mu.Unlock()
		})
		a.refreshMT5(true)
	}()
}

// closeMT5Position shuts one position at market, the one named by its ticket:
// the server closes the position the request names and no other, so which
// position it is must be settled before the request is made, not by whichever
// the terminal happened to list first.
func (a *application) closeMT5Position(p mt5trade.Position) {
	if !a.mt5CanWrite() {
		return
	}
	c := a.mt5Client()
	s := a.mt5View()
	s.Writing = true
	s.Message = lang.T("正在平仓…")
	a.post(func() {})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer c.Disconnect()
		res, err := c.Close(ctx, p, 50)
		var msg string
		if err != nil {
			msg = err.Error()
		} else {
			msg = lang.F("已平仓 #%d，成交价 %s", p.Ticket, mt5PriceText(res.Price, s.Spec.Digits))
		}
		a.post(func() {
			mt5.mu.Lock()
			s.Writing = false
			s.Message = msg
			mt5.mu.Unlock()
		})
		a.refreshMT5(true)
	}()
}

// mt5SideText is a side in Chinese.
func mt5SideText(side mt5trade.Side) string {
	if side == mt5trade.Sell {
		return lang.T("MT5 卖出")
	}
	return lang.T("MT5 买入")
}

// mt5KindText is an order kind in Chinese.
func mt5KindText(kind mt5trade.Kind) string {
	switch kind {
	case mt5trade.Limit:
		return lang.T("限价")
	case mt5trade.Stop:
		return lang.T("止损单")
	case mt5trade.StopLim:
		return lang.T("止损限价")
	}
	return lang.T("市价")
}

// mt5Num is a volume with its own decimals and no trailing noughts.
func mt5Num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// mt5SymbolText is a market as the panel names it: its code, then what it
// is. English takes the name the market's own code is listed under, since a
// broker's descriptions are in one language only.
func mt5SymbolText(code string) string {
	if lang.English() {
		if name := market.MT5Name(code); name != "" && !strings.EqualFold(name, code) {
			return code + " " + name
		}
		return code
	}
	if in, ok := market.InstrumentOf("MT5:" + code); ok && in.Name != "" {
		return code + " " + lang.T(in.Name)
	}
	return code
}

// mt5PriceText is a price at the market's own digits.
func mt5PriceText(v float64, digits int) string {
	if digits < 0 {
		digits = 0
	}
	return strconv.FormatFloat(v, 'f', digits, 64)
}

// mt5Money is an amount in the account's currency.
func mt5Money(v float64, currency string) string {
	return mt5Num2(v) + " " + currency
}

// mt5Num2 is a money amount with two decimals.
func mt5Num2(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
