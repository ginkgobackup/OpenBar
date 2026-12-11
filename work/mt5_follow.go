package main

import (
	"context"
	"time"

	"candle/lang"
	"candle/mt5trade"
)

// mt5Reader is what the panel reads of a terminal: the account, the market's
// rules and what is open. *mt5trade.Client is the real one; the tests stand in
// their own, since no test may reach a terminal.
type mt5Reader interface {
	Account(context.Context) (mt5trade.Account, error)
	Spec(context.Context, string) (mt5trade.Spec, error)
	Positions(context.Context, string) ([]mt5trade.Position, error)
	Orders(context.Context, string) ([]mt5trade.Order, error)
	Disconnect()
}

var _ mt5Reader = (*mt5trade.Client)(nil)

// mt5FollowEvery is how often an open panel re-reads the terminal by itself.
// A gain is the terminal's own figure and it moves with every tick, so one
// that changes only when a button is pressed is not a gain a trader can act
// on. It is a second rather than a tick because the terminal is asked four
// questions a read, and the chart's own feed is asking it more.
const mt5FollowEvery = time.Second

// mt5Read is one read of the terminal, and what failed of it.
type mt5Read struct {
	Account      mt5trade.Account
	Spec         mt5trade.Spec
	Positions    []mt5trade.Position
	Orders       []mt5trade.Order
	AccountErr   error
	SpecErr      error
	PositionsErr error
	OrdersErr    error
}

// readMT5 is the panel's own read: the account, the market's rules, what is
// open, and what is waiting. The book is read every time, as the positions
// are: the chart draws the orders it holds, so an order is not a figure that
// only exists while a panel is open — one placed in the terminal itself is
// drawn here too.
func readMT5(ctx context.Context, r mt5Reader, symbol string) mt5Read {
	var rd mt5Read
	rd.Account, rd.AccountErr = r.Account(ctx)
	if rd.AccountErr != nil {
		return rd
	}
	rd.Spec, rd.SpecErr = r.Spec(ctx, symbol)
	if rd.SpecErr != nil {
		return rd
	}
	rd.Positions, rd.PositionsErr = r.Positions(ctx, symbol)
	rd.Orders, rd.OrdersErr = r.Orders(ctx, symbol)
	return rd
}

// mt5ApplyRead lands a read of the terminal. quiet is the follow's own read:
// it reports through followErr and leaves Message alone, since Message is
// what the trader last did and a read nobody asked for must not wipe it.
//
// It answers whether the binding moved: the account read is the truth, and a
// title saved from an earlier run is only what the window said then. The
// caller is what acts on it, since stopping and starting the follow takes the
// lock this holds.
func (a *application) mt5ApplyRead(term string, gen int, seq int64, quiet bool, rd mt5Read) (relinked bool) {
	mt5.mu.Lock()
	defer mt5.mu.Unlock()
	s := &mt5.view
	if quiet {
		s.polling = false
	} else {
		s.Querying = false
	}
	if s.Terminal != term {
		return // the panel was rebound while this was in flight
	}
	if quiet && (gen != s.followGen || !s.On) {
		return // the follow was stopped, or the panel shut, while this was in flight
	}
	if quiet && (s.Writing || s.Querying) {
		return // a write is out or a read was asked for: its answer is the newer one
	}
	if seq <= s.applied {
		return // a read that started earlier must never land after a later one
	}
	s.applied = seq
	if rd.AccountErr != nil {
		mt5ReadFailed(s, quiet, rd.AccountErr)
		return
	}
	s.Account = rd.Account
	// The terminal is what the account is, whatever the binding said when it
	// was written: a login is switched in the terminal's own menu, and the
	// window — the login in its title, the login the panel was bound to —
	// carries the old one until something reads the account.
	relinked = a.mt5Relink(s, rd.Account)
	if rd.SpecErr != nil {
		mt5ReadFailed(s, quiet, rd.SpecErr)
		return
	}
	s.Spec = rd.Spec
	// What failed keeps what was last read: a panel that blanks its positions
	// on one bad read is a panel that cannot be read at all.
	if rd.PositionsErr == nil {
		s.Positions = rd.Positions
	}
	// The same for what is waiting: one failed read of the book is not the
	// book becoming empty, which would take every line off the chart.
	if rd.OrdersErr == nil {
		s.Orders = rd.Orders
	}
	s.Updated = time.Now()
	why := ""
	switch {
	case rd.PositionsErr != nil:
		why = mt5ErrorText(rd.PositionsErr)
	case rd.OrdersErr != nil:
		why = mt5ErrorText(rd.OrdersErr)
	case !a.mt5LiveUnlocked(rd.Account):
		why = lang.T("实盘账户还没解锁：在「MT5 账户」面板里确认用这个账户交易")
	}
	if quiet {
		s.followErr = why
		return
	}
	if why == "" {
		// Nothing went wrong, so the read has nothing to say — and it must not
		// say it over the answer to a write that has just come back. Only the
		// read's own earlier complaint is taken back.
		if s.Message == s.readErr {
			s.Message = ""
		}
		s.readErr = ""
		return
	}
	s.Message, s.readErr = why, why
	return
}

// mt5ReadFailed says why a read got nothing at all, where the reader will
// see it: the status beside the buttons for the follow, the message for a
// read somebody asked for.
func mt5ReadFailed(s *mt5TradeState, quiet bool, err error) {
	if quiet {
		s.followErr = mt5ErrorText(err)
		return
	}
	s.Message, s.readErr = mt5ErrorText(err), mt5ErrorText(err)
}

// mt5Relink makes the binding say what the terminal actually serves. A
// terminal is logged out of one account and into another between two reads,
// and this panel's idea of which account it is bound to came from a window
// title — a caption written when the window first showed itself. Left alone,
// every order is refused by the client ("not the account this was made for"),
// which is right and useless: the panel would keep naming an account no
// terminal is logged into.
//
// So the account read is the truth. The login in the title is replaced by the
// login the terminal serves, and where a running window says it serves that
// login, the binding is moved onto it.
func (a *application) mt5Relink(s *mt5TradeState, acct mt5trade.Account) bool {
	if acct.Login == 0 || acct.Login == s.Login {
		return false
	}
	s.Login = acct.Login
	if title := mt5TerminalServing(a.mt5Terminals(), acct); title != "" && !mt5SameTerminal(title, s.Terminal) {
		s.Terminal = title
	}
	return true
}

// mt5Relinked is what a binding that moved has to do besides move: the charts
// read what the panel trades with, and the follow reads the terminal it is
// bound to now.
func (a *application) mt5Relinked() {
	s := a.mt5View()
	title := s.Terminal
	a.mt5UseTerminal(title)
	a.startMT5Follow()
	a.repaint()
}

// startMT5Follow makes the panel read the terminal by itself, for as long as
// it is open on a terminal. It is called wherever the panel's binding can
// change, and starts again only when it did.
func (a *application) startMT5Follow() {
	s := a.mt5View()
	if !s.On || s.Terminal == "" {
		a.stopMT5Follow()
		return
	}
	if s.followStop != nil && s.followTerm == s.Terminal && s.followLogin == s.Login {
		return
	}
	a.stopMT5Follow()
	ctx, cancel := context.WithCancel(context.Background())
	r := a.mt5Client()
	s.followStop, s.follow, s.followTerm, s.followLogin = cancel, r, s.Terminal, s.Login
	a.spawn(func() { a.followMT5(ctx, r) })
}

// stopMT5Follow ends the panel's own reading. followGen is bumped so that a
// read still on its way is dropped rather than landing on a panel that has
// moved on.
func (a *application) stopMT5Follow() {
	s := a.mt5View()
	if s.followStop != nil {
		s.followStop()
		s.followStop = nil
	}
	if s.follow != nil {
		s.follow.Disconnect()
		s.follow = nil
	}
	s.followTerm, s.followLogin = "", 0
	s.polling = false
	s.followErr = ""
	s.followGen++
}

// followMT5 re-reads the terminal every mt5FollowEvery for as long as ctx
// lives, on one connection kept for all of them: dialing the terminal's pipe
// once a second would cost more than the reads do.
func (a *application) followMT5(ctx context.Context, r mt5Reader) {
	t := time.NewTicker(mt5FollowEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.post(func() { a.mt5FollowTick(ctx, r) })
	}
}

// mt5FollowTick is one tick of the follow, on the main thread: it decides
// whether to read at all — a write or a read somebody asked for is already
// doing it — and starts the read when it should.
func (a *application) mt5FollowTick(ctx context.Context, r mt5Reader) {
	s := a.mt5View()
	if !s.On || s.Terminal == "" || s.polling || s.Writing || s.Querying {
		return
	}
	symbol, ok := mt5SymbolOf(a.mt5BarSymbol())
	if !ok {
		return
	}
	s.polling = true
	s.seq++
	seq, gen, term := s.seq, s.followGen, s.Terminal
	a.spawn(func() { a.mt5FollowRead(ctx, r, symbol, term, gen, seq) })
}

// mt5FollowRead reads the terminal for the market the bar stands on and lands
// it. A panic here would take the window down and leave no trace.
func (a *application) mt5FollowRead(ctx context.Context, r mt5Reader, symbol, term string, gen int, seq int64) {
	defer func() {
		if rec := recover(); rec != nil {
			logCrash("mt5 follow", rec)
			a.post(func() {
				mt5.mu.Lock()
				mt5.view.polling = false
				mt5.view.followErr = lang.T("读取 MT5 时出错，详见 crash.log")
				mt5.mu.Unlock()
			})
		}
	}()
	rctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	rd := readMT5(rctx, r, symbol)
	a.post(func() {
		if a.mt5ApplyRead(term, gen, seq, true, rd) {
			a.mt5Relinked()
		}
		a.mt5ReduceTick()
	})
}
