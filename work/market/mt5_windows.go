//go:build windows && amd64

package market

import (
	"context"
	"fmt"
	"sync"
	"time"

	gomt5 "github.com/mukbeast4/go-mt5"
)

// MT5 reads the markets of a MetaTrader 5 terminal on this machine, named
// MT5:XAUUSD as the terminal's broker lists them. It speaks the terminal's
// named pipe directly, the protocol the official MetaTrader5 Python package
// speaks, so there is no Python, no expert adviser and no DLL between
// OpenBar and the terminal. The terminal has to run and be logged in, and
// only Windows has this route.
//
// Two of the terminal's numbers are not what OpenBar wants, and both are
// corrected here. A bar's or a quote's time is the broker's server clock,
// typically two hours ahead of UTC. And CopyRatesFromPos answers from the
// terminal's own cache, which is full of holes: a month of 5-minute bars
// came back as two fragments ten days apart. Bars are asked by time with
// CopyRatesRange instead, which makes the terminal fetch them from its
// server: the same month came back whole, and in 22 ms.
type MT5 struct {
	Terminal string // its window title, "" for the first terminal that answers

	mu       sync.Mutex
	dialMu   sync.Mutex // one connection is opened at a time
	client   *gomt5.Client
	users    int           // the requests holding a client right now
	dying    []dyingMT5    // replaced while in use, closed when the last lets go
	skew     time.Duration // the server's clock ahead of UTC, as measured
	measured time.Time     // when it was
	fixed    *time.Duration
	tf       sync.Map // interval key -> gomt5.Timeframe
	sel      sync.Map // the terminal's symbols already in its Market Watch

	listMu sync.Mutex // the broker's list of its markets
	list   []MT5Symbol
	listed time.Time

	fansMu  sync.Mutex // the tick pollers, one per market
	fans    map[string]*mt5Fan
	startMu sync.Mutex // one poller is started at a time
}

// mt5Fan is one market's ticks as the terminal reports them, handed to every
// stream reading that market.
//
// The library keys its tick subscriptions by symbol alone and cancels the one
// it finds: a second Stream of one market on the same connection takes the
// first one's ticks away. Two charts of gold — 4h beside 2h, as a layout has
// them — were exactly that, and each took the other's ticks a second after it
// got some, so both spent the session between "live" and "reconnecting". One
// poller per market, and a channel of its own per reader.
type mt5Fan struct {
	key   string
	skew  time.Duration // the server's clock, measured when it was started
	stop  context.CancelFunc
	ticks <-chan gomt5.Tick // the poller's own, handed to pump
	once  sync.Once

	mu    sync.Mutex
	subs  map[chan gomt5.Tick]struct{}
	ended bool
}

// deliver hands one tick to every reader. A reader behind keeps the newest
// and loses the oldest, as the library's own subscription does: a chart cares
// about the price now, not the one before it.
func (f *mt5Fan) deliver(t gomt5.Tick) {
	f.mu.Lock()
	for ch := range f.subs {
		select {
		case ch <- t:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- t:
			default:
			}
		}
	}
	f.mu.Unlock()
}

// dyingMT5 is a client put aside, and when it was: one held longer than
// dyingAfter is closed anyway.
//
// The stream holds its client for as long as the chart is open, so waiting
// for "the last holder" alone never came: every client replaced while a
// chart is up stayed alive, each with its own pipe handle and heartbeat
// goroutine, until the process ran out of both and died.
type dyingMT5 struct {
	c  *gomt5.Client
	at time.Time
}

// dyingAfter is how long a replaced client is kept for a holder that may
// still be writing on it. A request is seconds, so this is far past any
// real one.
const dyingAfter = 30 * time.Second

var _ Feed = (*MT5)(nil)

// ErrMT5 is that no terminal answered: it is closed, logged out, or not
// there.
var ErrMT5 = fmt.Errorf("MT5 终端没有应答：先在电脑上打开并登录 MetaTrader 5")

// SetSkew is how far the server's clock is known to be ahead of UTC, for
// when it cannot be measured because every market is closed and the ticks
// on hand are hours old. nil goes back to measuring it.
func (m *MT5) SetSkew(d *time.Duration) {
	m.mu.Lock()
	m.fixed = d
	m.mu.Unlock()
}

// SetTerminal is which terminal to read, by its window title ("TradeMax
// Global-Demo"), "" for the first one to answer. A change drops the
// connection: the next request opens the other terminal.
func (m *MT5) SetTerminal(title string) {
	m.mu.Lock()
	same := title == m.Terminal
	c := m.client
	if !same {
		m.Terminal, m.client, m.skew = title, nil, 0
	}
	m.mu.Unlock()
	if same {
		return
	}
	m.retire(c)
	// The tick pollers read the terminal being left, and one of them left
	// running would go on feeding its prices to charts of the other: a demo
	// gold quoted under a live account is two markets in one picture.
	m.dropFans()
	// What was learned about the terminal left behind is not true of this
	// one either: a Market Watch is each terminal's own, and so is the list
	// of markets its broker sells (a demo and a live account of one broker
	// do not always carry the same symbols).
	m.forget()
}

// forget drops what was read from the terminal being left.
func (m *MT5) forget() {
	m.sel.Range(func(k, _ any) bool {
		m.sel.Delete(k)
		return true
	})
	m.listMu.Lock()
	m.list, m.listed = nil, time.Time{}
	m.listMu.Unlock()
}

// Close drops the connection, and the terminal's pipe with it.
func (m *MT5) Close() {
	m.mu.Lock()
	c := m.client
	m.client = nil
	m.mu.Unlock()
	m.retire(c)
}

// retire puts a client aside. Closed at once when nobody holds one, else
// when the last holder lets go: a request is still writing on it, and
// closing it there said "the pipe is being closed".
func (m *MT5) retire(c *gomt5.Client) {
	if c == nil {
		return
	}
	m.mu.Lock()
	if m.users > 0 {
		m.dying = append(m.dying, dyingMT5{c: c, at: time.Now()})
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	c.Close()
}

// borrow is the terminal's client for one request, opening it when there is
// none, and must be given back with giveBack. A client whose terminal went
// away is dropped instead of waited on, so a terminal reopened, logged in
// again or started after OpenBar is picked up on the next request without
// restarting anything.
//
// Every request shares one client, so a client that is replaced is not
// closed under the request still writing on it. Seven of them run at once
// here: the first page, the stream, the polling page, the older pages, the
// watchlist, the broker's list and the symbols. Closing a replaced client
// at once gave whoever held it "the pipe is being closed", which read as a
// terminal that had gone away.
func (m *MT5) borrow(ctx context.Context) (*gomt5.Client, error) {
	// Counted before anything else: a client retired from here on must
	// never be closed while this request is still to be handed one.
	m.mu.Lock()
	m.users++
	if c := m.client; c != nil && c.Connected() {
		m.mu.Unlock()
		m.reap()
		return c, nil
	}
	stale, title := m.client, m.Terminal
	m.client = nil
	if stale != nil {
		m.dying = append(m.dying, dyingMT5{c: stale, at: time.Now()})
	}
	m.mu.Unlock()
	m.reap()

	// One connection at a time. The terminal answers one pipe, and seven
	// requests asking it to open seven at once found none of them
	// responding, though the very same pipe answered a request made
	// alone. Whoever gets here second finds the first one's client and
	// shares it rather than opening another.
	m.dialMu.Lock()
	defer m.dialMu.Unlock()
	m.mu.Lock()
	if c := m.client; c != nil && c.Connected() {
		m.mu.Unlock()
		return c, nil
	}
	title = m.Terminal
	m.mu.Unlock()

	opts := []gomt5.Option{gomt5.WithTimeout(15 * time.Second)}
	if title != "" {
		if pipe := mt5Pipe(title); pipe != "" {
			opts = append(opts, gomt5.WithPipeName(pipe))
		}
	}
	c, err := gomt5.NewClient(ctx, opts...)
	if err != nil {
		m.giveBack()
		return nil, fmt.Errorf("%w（%v）", ErrMT5, err)
	}
	m.mu.Lock()
	if m.client != nil { // opened while this one was being opened
		open := m.client
		m.mu.Unlock()
		c.Close()
		return open, nil
	}
	m.client = c
	m.mu.Unlock()
	return c, nil
}

// giveBack lets go of a borrowed client, closing the replaced ones once
// nobody holds a client at all.
func (m *MT5) giveBack() {
	m.mu.Lock()
	// Never below zero: a count that went negative would make the next
	// retire believe nobody holds a client, and close one that is in use.
	if m.users > 0 {
		m.users--
	}
	if m.users > 0 || len(m.dying) == 0 {
		m.mu.Unlock()
		return
	}
	dying := m.dying
	m.dying = nil
	m.mu.Unlock()
	for _, d := range dying {
		if d.c != nil {
			d.c.Close()
		}
	}
}

// reap closes the replaced clients nobody has let go of in time. It is
// called from borrow, which every request passes through, so a client put
// aside while a chart's stream holds one is not kept for the life of the
// process.
func (m *MT5) reap() {
	now := time.Now()
	m.mu.Lock()
	var gone []dyingMT5
	kept := m.dying[:0]
	for _, d := range m.dying {
		if now.Sub(d.at) > dyingAfter {
			gone = append(gone, d)
			continue
		}
		kept = append(kept, d)
	}
	m.dying = kept
	m.mu.Unlock()
	for _, d := range gone {
		if d.c != nil {
			d.c.Close()
		}
	}
}

// skewOf is how far the server's clock is ahead of UTC, to take off a
// bar's or a quote's stamp. The pipe has no server-time command, so it is
// measured off the open time of the market's current minute bar, which lags
// the server's clock by less than a minute while the market trades: the
// library's ClockSkew rounds it to the half hour brokers keep their clocks
// on, and rejects a bar too stale for that, or an offset no server has.
//
// A measure lasts half an hour, a market trading around the clock keeping it
// fresh. A terminal with everything closed cannot measure one, and the last
// measure, or SetSkew's, is used instead: brokers shift it twice a year with
// daylight saving, so a measure from before a shift can be an hour wrong
// until the market trades again.
func (m *MT5) skewOf(c *gomt5.Client, symbol string) time.Duration {
	m.mu.Lock()
	skew, measured, fixed := m.skew, m.measured, m.fixed
	m.mu.Unlock()
	if fixed != nil {
		return *fixed
	}
	if skew != 0 && time.Since(measured) < 30*time.Minute {
		return skew
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if d, err := c.ClockSkew(ctx, symbol); err == nil {
		m.mu.Lock()
		m.skew, m.measured = d, time.Now()
		m.mu.Unlock()
		return d
	}
	return skew
}

// timeframe is the terminal's own bars for an interval: 0 where it has
// none, and the interval is grouped of shorter ones. The terminal goes to 1
// month, hourly to 12 hours, daily to 1 day; its weeks would not begin on
// Mondays, a week's or a month's bars are grouped here, and so are days: its
// own open at midnight of its server's clock, which is no trading day
// anywhere.
func (m *MT5) timeframe(key string) (gomt5.Timeframe, error) {
	if v, ok := m.tf.Load(key); ok {
		return v.(gomt5.Timeframe), nil
	}
	iv, ok := ParseInterval(key)
	if !ok {
		return 0, fmt.Errorf("mt5: no bars of %q", key)
	}
	var tf gomt5.Timeframe
	switch {
	case iv.Unit == 'm' && (iv.N == 1 || iv.N == 2 || iv.N == 3 || iv.N == 4 || iv.N == 5 || iv.N == 6 || iv.N == 10 || iv.N == 12 || iv.N == 15 || iv.N == 20 || iv.N == 30):
		tf = gomt5.Timeframe(iv.N)
	case iv.Unit == 'h' && (iv.N == 1 || iv.N == 2 || iv.N == 3 || iv.N == 4 || iv.N == 6 || iv.N == 8 || iv.N == 12):
		tf = gomt5.Timeframe(16384 + iv.N)
	}
	m.tf.Store(key, tf)
	return tf, nil
}

// watch puts a symbol in the terminal's Market Watch, whose absence makes
// every bar and tick request for it fail.
func (m *MT5) watch(ctx context.Context, c *gomt5.Client, symbol string) error {
	if _, ok := m.sel.Load(symbol); ok {
		return nil
	}
	if err := c.SymbolSelect(ctx, symbol, true); err != nil {
		return fmt.Errorf("mt5 %s: %w", symbol, err)
	}
	m.sel.Store(symbol, true)
	return nil
}

// mt5Bars turns the terminal's bars into OpenBar's, oldest first, the skew
// off their times.
func mt5Bars(rates []gomt5.Rate, skew time.Duration) []Bar {
	out := make([]Bar, 0, len(rates))
	for _, r := range rates {
		if r.Open == 0 && r.Close == 0 {
			continue
		}
		v := float64(r.RealVolume)
		if v == 0 {
			v = float64(r.TickVolume) // forex has no real volume, only ticks
		}
		out = append(out, Bar{
			T: time.Unix(r.Time, 0).Add(-skew).UnixMilli(),
			O: r.Open, H: r.High, L: r.Low, C: r.Close, V: v,
		})
	}
	return out
}

// mt5Most is the most bars one Klines asks for. A plot zoomed out to the
// smallest spacing shows some five thousand bars, more than the terminal
// answers in one request, so a page meant to fill it is longer than that and
// paged asks back as many requests as it takes: a month of a day's 1440
// minutes is some 30 thousand, which is what a month of the chart costs.
const mt5Most = 40_000

// clampMT5Limit is limit within what Klines asks for, one bar at least.
func clampMT5Limit(limit int) int { return min(max(limit, 1), mt5Most) }

// Klines returns up to limit bars opening at or before end (Unix ms, 0 for
// now), oldest first, in UTC.
func (m *MT5) Klines(ctx context.Context, symbol, interval string, end int64, limit int) ([]Bar, error) {
	code, ok := mt5Code(symbol)
	if !ok {
		return nil, fmt.Errorf("mt5: no market %q", symbol)
	}
	iv, ok := ParseInterval(interval)
	if !ok {
		return nil, fmt.Errorf("mt5: no bars of %q", interval)
	}
	if limit <= 0 || end <= 0 {
		end = time.Now().UnixMilli()
	}
	limit = clampMT5Limit(limit)
	tf, err := m.timeframe(interval)
	if err != nil {
		return nil, err
	}
	if tf != 0 {
		return m.paged(ctx, code, tf, iv.Ms(), end, limit)
	}
	// Days and longer are made of hours, since the terminal's own days
	// open at midnight of its server's clock, two hours off UTC, which is
	// not a trading day anywhere: the hours' day each is in is the
	// calendar's. The run of days behind limit bars depends on the market:
	// gold trades five days a week, and shares fewer hours than that.
	days := limit + 2
	switch {
	case iv.Unit == 'w':
		days = (limit + 2) * 7
	case iv.Unit == 'M':
		days = (limit + 2) * 31
	case iv.Unit == 'd':
		days = (limit + 2) * iv.N
	}
	h, err := m.hourly(ctx, code, end, int64(days)*24*3/2)
	if err != nil {
		return nil, err
	}
	bars := (grouping{iv: Interval{1, 'd'}, base: "1h", n: 24, loc: time.UTC}).group(h)
	if iv.Unit == 'd' && iv.N == 1 {
		return last(bars, limit), nil
	}
	grouped := (grouping{iv: iv, base: "1d", n: max(iv.N, 1), loc: time.UTC, shift: 12 * 3_600_000, weekdays: true}).group(bars)
	return last(grouped, limit), nil
}

func last(bars []Bar, limit int) []Bar {
	if len(bars) > limit {
		return bars[len(bars)-limit:]
	}
	return bars
}

// span is at most limit of the terminal's bars of tf opening at or before
// end, all of them in one request written in UTC: the terminal stamps bars
// in its server's clock, which runs ahead of UTC, so a span written in UTC
// asks for bars of its own clock. A range the market never traded in answers
// nothing, so a caller wanting history asks back in spans instead of one
// long one.
//
// The terminal leaves out the bar the span starts inside unless limit fills
// the span exactly. Asking one bar wider than needed ends the span exactly
// on the oldest bar kept, so the bar before it is the one left out, and that
// is the one the next span back starts from: pages meet without a gap.
func (m *MT5) span(ctx context.Context, code string, tf gomt5.Timeframe, size int64, end int64, limit int) ([]Bar, error) {
	c, err := m.borrow(ctx)
	if err != nil {
		return nil, err
	}
	defer m.giveBack()
	if err := m.watch(ctx, c, code); err != nil {
		return nil, err
	}
	skew := m.skewOf(c, code)
	from := time.UnixMilli(end - (int64(limit)+1)*size).Add(skew).Unix()
	rates, err := c.CopyRatesRange(ctx, code, tf, from, time.UnixMilli(end).Add(skew).Unix())
	if err != nil {
		return nil, fmt.Errorf("mt5 %s: %w", code, err)
	}
	bars := mt5Bars(rates, skew)
	out := bars[:0]
	for _, b := range bars {
		if b.T <= end {
			out = append(out, b)
		}
	}
	return last(out, limit), nil
}

// emptySpanBefore is where to ask from next when the span of span bars
// ending at at holds none: a market shut through all of it is a weekend or
// a holiday, so the bars before the break are one span back and no further.
// A month back, as it used to step, left a month of bars out of every page
// that met a break, and a chart of five of them had five months missing.
func emptySpanBefore(at int64, span int, size int64) int64 {
	return at - (int64(span)+1)*size
}

// paged is limit bars of tf ending at or before end, asked back in pages: a
// page spans more bars than asked for, since a market closed through part of
// it gives fewer, and the rest is asked a page further back until limit of
// them are in or the broker's history ends.
func (m *MT5) paged(ctx context.Context, code string, tf gomt5.Timeframe, size int64, end int64, limit int) ([]Bar, error) {
	var out []Bar
	for at, tries := end, 0; len(out) < limit && at > 0 && tries < 64; tries++ {
		want := min(limit-len(out), 8000)
		span := want + want/8
		page, err := m.span(ctx, code, tf, size, at, span)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			at = emptySpanBefore(at, span, size)
			continue
		}
		out = append(page, out...)
		at = page[0].T - 1
	}
	return last(out, limit), nil
}

// hourly is the last want bars of an hour's size ending at or before end,
// asked in long spans: the terminal answers some eight thousand hours in one
// request, so a run of years costs a request each, and years of hours are
// what days, weeks and months are made of.
func (m *MT5) hourly(ctx context.Context, code string, end int64, want int64) ([]Bar, error) {
	const span = 12000
	var out []Bar
	for at, tries := end, 0; int64(len(out)) < want && at > 0 && tries < 32; tries++ {
		page, err := m.span(ctx, code, gomt5.TimeframeH1, 3_600_000, at, span)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			at = emptySpanBefore(at, span, 3_600_000)
			continue
		}
		out = append(page, out...)
		at = page[0].T - 1
	}
	return out, nil
}

// title is the terminal being read, as SetTerminal last named it.
func (m *MT5) title() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Terminal
}

// dropFans ends every poller, the readers of each told their feed has stopped.
// The fans are collected under the lock and released without it: ending one
// takes the same lock to unregister it.
func (m *MT5) dropFans() {
	m.fansMu.Lock()
	fans := make([]*mt5Fan, 0, len(m.fans))
	for _, f := range m.fans {
		fans = append(fans, f)
	}
	m.fansMu.Unlock()
	for _, f := range fans {
		m.releaseFan(f)
	}
}

// ticks is a reader's channel of code's ticks, the poller started for it the
// first time, and the function that gives the channel back. Every reader of a
// market shares one poller: the terminal is asked about a market once a
// second however many charts show it.
func (m *MT5) ticks(ctx context.Context, code string) (<-chan gomt5.Tick, time.Duration, func(), error) {
	// The terminal is part of the key: a poller reads the terminal it was
	// started on. One made for the terminal the charts have just left is
	// thrown away and the round retried, rather than handed to a chart of
	// the account that is now on screen.
	if ch, skew, leave, ok := m.joinFan(m.title() + "|" + code); ok {
		return ch, skew, leave, nil
	}
	// Starting one is serialised, and this is the whole reason: the terminal
	// answers one pipe, and subscribing a market twice on it cancels the
	// first subscription. Two charts opening at the same moment — a layout
	// restored, or every MT5 chart reopened on an account switch — would
	// otherwise both find no poller, both subscribe, and the second would
	// knock the first's poller over. That is a chart flashing "reconnecting"
	// for as long as the other is open, which is how this was found.
	m.startMu.Lock()
	defer m.startMu.Unlock()
	for tries := 0; tries < 3; tries++ {
		who := m.title()
		key := who + "|" + code
		if ch, skew, leave, ok := m.joinFan(key); ok {
			// Whoever held the lock has started it, and this joins.
			return ch, skew, leave, nil
		}
		// Nobody reads this market: one connection, subscribed once. Dialing
		// it is not done under the lock — a terminal that has gone away
		// takes seconds to fail, and a click on another account must not
		// wait for it.
		f, err := m.startFan(ctx, who, code)
		if err != nil {
			return nil, 0, nil, err
		}
		m.fansMu.Lock()
		if m.title() != who { // the charts moved to another account meanwhile
			m.fansMu.Unlock()
			m.releaseFan(f)
			continue
		}
		if other := m.fans[key]; other != nil { // a reader got there first
			m.fansMu.Unlock()
			m.releaseFan(f)
			continue // the next round joins it
		}
		if m.fans == nil {
			m.fans = map[string]*mt5Fan{}
		}
		m.fans[key] = f
		m.fansMu.Unlock()
		go m.pump(f, f.ticks)
		if ch, skew, leave, ok := m.joinFan(key); ok {
			return ch, skew, leave, nil
		}
		m.releaseFan(f)
	}
	return nil, 0, nil, fmt.Errorf("%w（%s）", ErrMT5, code)
}

// joinFan gives a reader its own channel of a market's ticks, and false where
// no poller reads it.
func (m *MT5) joinFan(key string) (chan gomt5.Tick, time.Duration, func(), bool) {
	m.fansMu.Lock()
	defer m.fansMu.Unlock()
	f := m.fans[key]
	if f == nil {
		return nil, 0, nil, false
	}
	f.mu.Lock()
	if f.ended { // on its way out: the caller starts a new one
		f.mu.Unlock()
		delete(m.fans, key)
		return nil, 0, nil, false
	}
	ch := make(chan gomt5.Tick, 256)
	f.subs[ch] = struct{}{}
	f.mu.Unlock()
	return ch, f.skew, func() { m.leave(f, ch) }, true
}

// startFan borrows a connection to the terminal and subscribes code's ticks
// on it. It is not registered here: the caller registers it, or lets it go.
func (m *MT5) startFan(ctx context.Context, who, code string) (*mt5Fan, error) {
	c, err := m.borrow(ctx)
	if err != nil {
		return nil, err
	}
	if err := m.watch(ctx, c, code); err != nil {
		m.giveBack()
		return nil, err
	}
	// Not the chart's own context: one chart closed must not stop the poller
	// under the others.
	fctx, stop := context.WithCancel(context.Background())
	sub, err := c.SubscribeTicks(fctx, code)
	if err != nil {
		stop()
		m.giveBack()
		return nil, fmt.Errorf("mt5 %s: %w", code, err)
	}
	return &mt5Fan{
		key: who + "|" + code, skew: m.skewOf(c, code), stop: stop, ticks: sub,
		subs: map[chan gomt5.Tick]struct{}{},
	}, nil
}

// pump carries the poller's ticks to the readers, and ends them all when the
// terminal stops answering: the chart shows "reconnecting" and asks again,
// which starts a new poller.
func (m *MT5) pump(f *mt5Fan, ticks <-chan gomt5.Tick) {
	for t := range ticks {
		f.deliver(t)
	}
	m.releaseFan(f)
}

// leave drops one reader. The last one out stops the poller and lets go of
// the connection it held, so a market no chart shows is not asked about.
func (m *MT5) leave(f *mt5Fan, ch chan gomt5.Tick) {
	m.fansMu.Lock()
	f.mu.Lock()
	_, held := f.subs[ch]
	delete(f.subs, ch)
	last := held && len(f.subs) == 0 && !f.ended && m.fans[f.key] == f
	f.mu.Unlock()
	m.fansMu.Unlock()
	if held {
		close(ch)
	}
	if last {
		m.releaseFan(f)
	}
}

// releaseFan ends a poller, once, whether it ended by itself or its last
// reader left: every reader's channel is closed, it is taken out of the map,
// and the connection it borrowed goes back.
func (m *MT5) releaseFan(f *mt5Fan) {
	f.once.Do(func() {
		f.stop()
		f.mu.Lock()
		f.ended = true
		subs := f.subs
		f.subs = nil
		f.mu.Unlock()
		for ch := range subs {
			close(ch)
		}
		m.fansMu.Lock()
		if m.fans[f.key] == f {
			delete(m.fans, f.key)
		}
		m.fansMu.Unlock()
		m.giveBack()
	})
}

// Stream follows the newest bar of symbol and interval, made here of the
// terminal's ticks: each tick in the bar's span moves its close and extends
// its high and low, and the bar before is sent closed when a tick opens the
// next. The terminal's own bars would cost a request per change; its ticks
// come as they trade, about one a second on forex.
func (m *MT5) Stream(ctx context.Context, symbol, interval string, fn func(bar Bar, closed bool, at int64)) error {
	iv, ok := ParseInterval(interval)
	if !ok {
		return fmt.Errorf("mt5: no bars of %q", interval)
	}
	code, ok := mt5Code(symbol)
	if !ok {
		return fmt.Errorf("mt5: no market %q", symbol)
	}
	ticks, skew, leave, err := m.ticks(ctx, code)
	if err != nil {
		return err
	}
	defer leave()
	size := iv.Ms()
	var cur Bar
	var seeded bool
	var asked time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case t, ok := <-ticks:
			if !ok {
				return fmt.Errorf("%w（%s）", ErrMT5, code)
			}
			p := t.Bid
			if p <= 0 {
				p = t.Last
			}
			if p <= 0 {
				continue
			}
			at := time.Unix(t.Time, 0).Add(-skew).UnixMilli()
			// Which bar a tick is in is the terminal's to say: its hours
			// open on its server's day, 00:00, 04:00 and so on, which in
			// UTC is no whole number of four hours from the epoch. A bar
			// open guessed by rounding down to the epoch would sit beside
			// the terminal's own at a time of its own, and the chart would
			// draw the last bar twice. So the terminal's bar is asked for
			// and its time kept.
			switch {
			case !seeded:
				bars, err := m.Klines(ctx, symbol, interval, at+1, 1)
				if err != nil {
					continue
				}
				held, ok := barHolding(bars, at)
				if !ok {
					continue
				}
				cur, seeded = held, true
			case at >= cur.T+size:
				// The tick is past this bar. The bar before it, closed when
				// the next opens, is sent first.
				if time.Since(asked) < time.Second {
					continue
				}
				asked = time.Now()
				bars, err := m.Klines(ctx, symbol, interval, at+1, 1)
				if err != nil {
					continue
				}
				next, ok := barHolding(bars, at)
				if !ok || next.T <= cur.T {
					continue
				}
				fn(cur, true, at)
				cur = next
			case at < cur.T: // a tick late in the post, before the bar it is in
				continue
			}
			cur.C = p
			if cur.H < p {
				cur.H = p
			}
			if cur.L == 0 || cur.L > p {
				cur.L = p
			}
			fn(cur, false, at)
		}
	}
}

// barHolding is the bar at is in: the newest of bars opening at or before
// it, and false where none does. Bars are oldest first.
func barHolding(bars []Bar, at int64) (Bar, bool) {
	for i := len(bars) - 1; i >= 0; i-- {
		if bars[i].T <= at {
			return bars[i], true
		}
	}
	return Bar{}, false
}

// Symbols are the markets of names as the terminal's broker lists them,
// with what it calls them and the smallest price step it trades them at.
func (m *MT5) Symbols(ctx context.Context, names ...string) ([]Symbol, error) {
	c, err := m.borrow(ctx)
	if err != nil {
		return nil, err
	}
	defer m.giveBack()
	out := make([]Symbol, 0, len(names))
	for _, n := range names {
		code, ok := mt5Code(n)
		if !ok {
			return nil, fmt.Errorf("mt5: no market %q", n)
		}
		si, err := c.SymbolInfo(ctx, code)
		if err != nil || si == nil {
			return nil, fmt.Errorf("%s：%w", n, ErrMT5NoMarket)
		}
		tick := si.Point
		if si.TradeTickSize > 0 {
			tick = si.TradeTickSize
		}
		out = append(out, Symbol{Name: n, Base: code, Tick: tick, Desc: si.Description})
	}
	return out, nil
}

// All is every market the terminal's broker lists, a few hundred of them in
// one request, kept for a minute: a terminal's list changes when its broker
// adds a market, which is no reason to ask between one keystroke and the
// next.
func (m *MT5) All(ctx context.Context) ([]MT5Symbol, error) {
	m.listMu.Lock()
	defer m.listMu.Unlock()
	if m.list != nil && time.Since(m.listed) < time.Minute {
		return m.list, nil
	}
	c, err := m.borrow(ctx)
	if err != nil {
		return nil, err
	}
	defer m.giveBack()
	infos, err := c.SymbolsGet(ctx, "*")
	if err != nil {
		return nil, fmt.Errorf("mt5: %w", err)
	}
	out := make([]MT5Symbol, 0, len(infos))
	for _, si := range infos {
		if si.SymbolName == "" {
			continue
		}
		out = append(out, MT5Symbol{Code: si.SymbolName, Desc: si.Description, Group: si.Path})
	}
	m.list, m.listed = out, time.Now()
	return out, nil
}

// Watch passes on the last price of each of symbols as it changes, the bid,
// and the close the move counts from: the last day's, the one before the
// day now trading. The terminal reports a change too, but not the same one
// in every market: gold's was the price less its move, the euro's was that
// hundreds of times over, so the day's close is what is asked for. A market
// the broker has closed nothing in yet has no close, 0, and the watchlist
// leaves its move out rather than making one up.
func (m *MT5) Watch(ctx context.Context, symbols []string, fn func(Ticker)) error {
	codes := make([]string, 0, len(symbols))
	byCode := map[string]string{}
	for _, s := range symbols {
		code, ok := mt5Code(s)
		if !ok {
			return fmt.Errorf("mt5: no market %q", s)
		}
		codes = append(codes, code)
		byCode[code] = s
	}
	c, err := m.borrow(ctx)
	if err != nil {
		return err
	}
	defer m.giveBack()
	for _, code := range codes {
		if err := m.watch(ctx, c, code); err != nil {
			return err
		}
	}
	closes := map[string]float64{}
	day := int64(0)
	sent := map[string]float64{}
	for {
		now := time.Now().UnixMilli()
		if today := now / 86_400_000; day != today { // the closes move once a day
			day = today
			for _, code := range codes {
				closes[code] = m.prevClose(ctx, code, now)
			}
		}
		for _, code := range codes {
			si, err := c.SymbolInfo(ctx, code)
			if err != nil || si == nil {
				continue
			}
			p := si.Bid
			if p <= 0 {
				p = si.Last
			}
			if p <= 0 || sent[code] == p {
				continue
			}
			sent[code] = p
			fn(Ticker{Symbol: byCode[code], Last: p, Open: closes[code]})
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// prevClose is the close of the day before the one now trading, in UTC,
// 0 where the broker has no two days of the market.
func (m *MT5) prevClose(ctx context.Context, code string, now int64) float64 {
	bars, err := m.Klines(ctx, MT5Prefix+code, "1d", now, 2)
	if err != nil || len(bars) < 2 {
		return 0
	}
	return bars[len(bars)-1].O // the trading day's open is the close before it
}
