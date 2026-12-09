package main

import (
	"context"
	"time"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// The lines' own watch, kept apart from the MT5 panel and from the chart.
//
// A line that closes a position when the price gets there is not a thing
// drawn on a chart: it is a promise, and it has to be kept whether or not
// anybody is looking at the market it belongs to. The panel's own following
// only reads the market the chart shows and only while the panel is open, so
// a trader who switched to another window — or to another chart — had lines
// that sat unwatched with a stop nobody was minding.
//
// So the lines read the terminal themselves: every market a line stands in,
// on the terminal that line was drawn on, once a second, for as long as there
// is any line at all. Nothing is read when there are no lines, so a machine
// with no lines on it never touches the terminal's pipe from here.

// mt5ReduceWatchEvery is how often the lines read the terminal. A second, as
// the panel's own following is: a line is a stop, and a stop that notices the
// price a minute late is not a stop.
const mt5ReduceWatchEvery = time.Second

// mt5ReduceBars is how many bars a line that waits for a close is read
// against: the one being formed, the last closed one and the one before it.
const mt5ReduceBars = 3

// mt5ReduceDefaultInterval is the bar size a line that waits for a close is
// read on when it does not carry its own — a line drawn before the size was
// kept, or one loaded from a file written then.
const mt5ReduceDefaultInterval = "1m"

// mt5ReduceAsk is one market the watch must read: on which terminal, and
// whether the bars are wanted as well as the quote and the positions.
type mt5ReduceAsk struct {
	Term     string
	Login    int64
	Symbol   string
	Interval string
	Bars     bool
}

// mt5LineRead is what one market's read came back with. A read that failed
// carries its error and nothing else: a line of a market that could not be
// read is left exactly as it was, since "the terminal did not answer" is not
// "the position is gone".
type mt5LineRead struct {
	Term      string
	Login     int64
	Symbol    string
	Spec      mt5trade.Spec
	Account   mt5trade.Account
	Positions []mt5trade.Position
	Bars      []market.Bar
	// Interval is the bar size Bars were read at, "" when none came back:
	// a line that waits for a close is judged on its own bars, never on
	// whatever size the read happened to ask for.
	Interval string
	Err      error
}

// mt5MarketKey names one terminal's answer about one market: which terminal,
// which account, which market, and the bar size if it brought bars. Two demo
// terminals on one machine are two accounts, and a symbol is not a market
// until it says whose.
type mt5MarketKey struct {
	Term   string
	Login  int64
	Symbol string
	Bar    string
}

// mt5HeldOf is the position a read brought, by ticket. The read is that
// terminal's, so a ticket another terminal happens to use means nothing here.
func mt5HeldOf(rd mt5LineRead, ticket int64) (mt5trade.Position, bool) {
	for _, p := range rd.Positions {
		if p.Ticket == ticket {
			return p, true
		}
	}
	return mt5trade.Position{}, false
}

// startMT5ReduceWatch makes the lines read the terminal by themselves. It is
// started with the window and runs whether or not the MT5 panel is ever
// opened; a second window finds it already running and leaves it alone.
func (a *application) startMT5ReduceWatch() {
	r := &a.mt5View().Reduce
	if r.watchStop != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.watchStop, r.watchGen = cancel, r.watchGen+1
	a.spawn(func() { a.watchMT5ReduceLines(ctx) })
}

// stopMT5ReduceWatch ends the lines' own reading. watchGen is bumped so that a
// read still on its way is dropped rather than landing on a state that has
// moved on.
func (a *application) stopMT5ReduceWatch() {
	r := &a.mt5View().Reduce
	if r.watchStop != nil {
		r.watchStop()
		r.watchStop = nil
	}
	r.watchGen++
	r.watching = false
	for term, feed := range r.watchFeeds {
		feed.Close()
		delete(r.watchFeeds, term)
	}
}

// watchMT5ReduceLines ticks the lines' watch for as long as ctx lives.
func (a *application) watchMT5ReduceLines(ctx context.Context) {
	t := time.NewTicker(mt5ReduceWatchEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.post(func() { a.mt5ReduceWatchTick(ctx) })
	}
}

// mt5ReduceWatchTick is one tick, on the main thread: it decides what must be
// read — nothing at all where there are no lines — and starts the read.
func (a *application) mt5ReduceWatchTick(ctx context.Context) {
	s := a.mt5View()
	r := &s.Reduce
	a.mt5ReduceLinesLoad()
	// No lines, no reads: this is the whole cost of the watch on a machine
	// that has never drawn one. A write in flight does not stop the reading:
	// only one write may be out at a time, and a watch that went blind for the
	// twenty seconds a slow one can take would be watching prices with its
	// eyes shut. What a write does hold back is the firing, which
	// mt5ReduceApplyReads decides.
	if len(r.Lines) == 0 || r.watching {
		return
	}
	asks := a.mt5ReduceAsks(r.Lines)
	if len(asks) == 0 {
		return // no terminal to read them on
	}
	feeds := map[string]*market.MT5{}
	for _, ask := range asks {
		if !ask.Bars {
			continue
		}
		feed := r.watchFeeds[ask.Term]
		if feed == nil {
			feed = &market.MT5{Terminal: ask.Term}
			if r.watchFeeds == nil {
				r.watchFeeds = map[string]*market.MT5{}
			}
			r.watchFeeds[ask.Term] = feed
		}
		feeds[ask.Term] = feed
	}
	r.watching = true
	gen := r.watchGen
	a.spawn(func() { a.mt5ReduceWatchRead(ctx, gen, asks, feeds) })
}

// mt5ReduceAsks is what the watch must read for these lines: one market per
// terminal, and the bars as well where a line of that market waits for a bar
// to close. It is empty where no terminal can be named, and says so in the
// watch's own error, since a line nobody can read is a line nobody is minding.
func (a *application) mt5ReduceAsks(lines []mt5ReduceLine) []mt5ReduceAsk {
	r := &a.mt5View().Reduce
	// What each market is asked for: one read, plus the bars in every size a
	// line that waits for a close was drawn on. Two lines of one market on the
	// same size share that read; two on different sizes do not, since a bar
	// read answers for one size only.
	type market struct {
		term, symbol string
		login        int64
		intervals    []string
	}
	order := make([]mt5MarketKey, 0, len(lines))
	byMarket := map[mt5MarketKey]*market{}
	for _, l := range lines {
		term, login := a.mt5ReduceTermOf(l)
		if term == "" {
			r.watchErr = lang.T("未选择终端")
			return nil
		}
		key := mt5MarketKey{Term: term, Login: login, Symbol: l.Symbol}
		m := byMarket[key]
		if m == nil {
			m = &market{term: term, symbol: l.Symbol, login: login}
			byMarket[key] = m
			order = append(order, key)
		}
		if !l.OnClose {
			continue
		}
		iv := mt5ReduceIntervalOf(l)
		known := false
		for _, have := range m.intervals {
			if have == iv {
				known = true
				break
			}
		}
		if !known {
			m.intervals = append(m.intervals, iv)
		}
	}
	asks := make([]mt5ReduceAsk, 0, len(order))
	for _, key := range order {
		m := byMarket[key]
		if len(m.intervals) == 0 {
			asks = append(asks, mt5ReduceAsk{Term: m.term, Login: m.login, Symbol: m.symbol})
			continue
		}
		for _, iv := range m.intervals {
			asks = append(asks, mt5ReduceAsk{Term: m.term, Login: m.login, Symbol: m.symbol, Bars: true, Interval: iv})
		}
	}
	return asks
}

// mt5ReduceIntervalOf is the bar size a line that waits for a close is read
// on: its own, where it carries one.
func mt5ReduceIntervalOf(l mt5ReduceLine) string {
	if l.Interval != "" {
		return l.Interval
	}
	return mt5ReduceDefaultInterval
}

// mt5ReduceTermOf is the terminal a line belongs to: the one it was drawn on,
// the panel's where it carries none, and the first demo terminal otherwise.
func (a *application) mt5ReduceTermOf(l mt5ReduceLine) (string, int64) {
	if l.Terminal != "" {
		return l.Terminal, l.Login
	}
	s := a.mt5View()
	if s.Terminal != "" {
		return s.Terminal, s.Login
	}
	term := autoMT5Terminal(a)
	return term, mt5LoginOf(term)
}

// mt5ReduceWatchRead reads every market asked for, on one connection per
// terminal. A panic here would take the window down and leave no trace.
func (a *application) mt5ReduceWatchRead(ctx context.Context, gen int, asks []mt5ReduceAsk, feeds map[string]*market.MT5) {
	defer func() {
		if rec := recover(); rec != nil {
			logCrash("mt5 reduce watch", rec)
			a.post(func() {
				r := &a.mt5View().Reduce
				if gen == r.watchGen {
					r.watching = false
				}
				r.watchErr = lang.T("读取 MT5 时出错，详见 crash.log")
			})
		}
	}()
	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	clients := map[string]*mt5trade.Client{}
	accts := map[string]mt5trade.Account{}
	defer func() {
		for _, c := range clients {
			c.Disconnect()
		}
	}()
	reads := make([]mt5LineRead, 0, len(asks))
	for _, ask := range asks {
		rd := mt5LineRead{Term: ask.Term, Login: ask.Login, Symbol: ask.Symbol, Interval: ask.Interval}
		c := clients[ask.Term]
		if c == nil {
			c = mt5trade.ForLogin(ask.Term, ask.Login)
			clients[ask.Term] = c
		}
		acct, known := accts[ask.Term]
		if !known {
			var err error
			if acct, err = c.Account(rctx); err != nil {
				rd.Err = err
				reads = append(reads, rd)
				continue
			}
			accts[ask.Term] = acct
		}
		rd.Account = acct
		sp, err := c.Spec(rctx, ask.Symbol)
		if err != nil {
			rd.Err = err
			reads = append(reads, rd)
			continue
		}
		rd.Spec = sp
		pos, err := c.Positions(rctx, ask.Symbol)
		if err != nil {
			rd.Err = err
			reads = append(reads, rd)
			continue
		}
		rd.Positions = pos
		if ask.Bars {
			if feed := feeds[ask.Term]; feed != nil {
				// The bars are the chart's own source, asked for the market
				// the line stands in rather than the one on screen.
				if bars, err := feed.Klines(rctx, market.MT5Prefix+ask.Symbol, ask.Interval, 0, mt5ReduceBars); err == nil {
					rd.Bars = bars
				}
			}
		}
		reads = append(reads, rd)
	}
	a.post(func() { a.mt5ReduceWatchApply(gen, reads) })
}

// mt5ReduceWatchApply lands a read of every market the lines stand in: it
// drops the lines whose position is gone, notices a stop changed on the
// server, and fires the lines the price has reached — whatever the chart is
// showing and whether or not the panel is open. What the lines do with a read
// is mt5ReduceApplyReads', the same decision the panel's own read goes
// through; what is kept here is what the panel's figures cannot be for a
// market the chart is not showing.
func (a *application) mt5ReduceWatchApply(gen int, reads []mt5LineRead) {
	s := a.mt5View()
	r := &s.Reduce
	if gen != r.watchGen {
		return // the watch was stopped and started again while this was in flight
	}
	r.watching = false
	if len(reads) == 0 {
		return
	}
	specs := map[string]mt5trade.Spec{}
	held := map[int64]mt5trade.Position{}
	r.watchErr = ""
	for _, rd := range reads {
		if rd.Err != nil {
			r.watchErr = mt5ErrorText(rd.Err)
			continue
		}
		specs[rd.Symbol] = rd.Spec
		for _, p := range rd.Positions {
			held[p.Ticket] = p
		}
	}
	r.watchSpec, r.watchPos = specs, held
	a.mt5ReduceApplyReads(reads)
}

// mt5ReduceRetryOver says whether a line that failed to fire may be tried
// again: a close that was refused is usually refused for a reason that does
// not change within a second, and asking again every second would bury the
// panel in the same message.
func mt5ReduceRetryOver(l mt5ReduceLine) bool {
	if l.FailedAt <= 0 {
		return true
	}
	return time.Since(time.UnixMilli(l.FailedAt)) >= mt5ReduceRetryWait
}

// mt5ReduceWatchBlocked says why a line may not send its close right now, ""
// when it may. It asks the account the watch read, not the panel's: the panel
// may be shut, or showing another market entirely. unlocked is whether a real
// account has been answered for, which only the application knows.
func mt5ReduceWatchBlocked(acct mt5trade.Account, term string, unlocked bool) string {
	switch {
	case term == "":
		return lang.T("未选择终端")
	case !acct.Trading || !acct.Expert:
		return lang.T("终端不允许交易")
	case !unlocked:
		return lang.T("实盘账户还没解锁：在「MT5 账户」面板里确认用这个账户交易")
	}
	return ""
}
