package main

import (
	"context"
	"errors"
	"testing"

	"candle/lang"
	"candle/mt5trade"
)

// fakeMT5Reader answers what a terminal would, without one: every test of the
// panel's reading runs offline.
type fakeMT5Reader struct {
	acct mt5trade.Account
	spec mt5trade.Spec
	pos  []mt5trade.Position
	ord  []mt5trade.Order

	acctErr, specErr, posErr, ordErr error

	asked  int
	closed int
}

func (f *fakeMT5Reader) Account(context.Context) (mt5trade.Account, error) {
	f.asked++
	return f.acct, f.acctErr
}

func (f *fakeMT5Reader) Spec(context.Context, string) (mt5trade.Spec, error) {
	return f.spec, f.specErr
}

func (f *fakeMT5Reader) Positions(context.Context, string) ([]mt5trade.Position, error) {
	return f.pos, f.posErr
}

func (f *fakeMT5Reader) Orders(context.Context, string) ([]mt5trade.Order, error) {
	return f.ord, f.ordErr
}

func (f *fakeMT5Reader) Disconnect() { f.closed++ }

// mt5TestReader is a terminal answering with a demo account on gold, one open
// position, and no pending orders.
func mt5TestReader() *fakeMT5Reader {
	return &fakeMT5Reader{
		acct: mt5trade.Account{
			Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true, Currency: "USD",
			Balance: 15156.27, Equity: 15156.27, Trading: true, Expert: true, Hedge: true,
		},
		spec: mt5trade.Spec{
			Symbol: "XAUUSD", Digits: 2, Point: 0.01, MinVolume: 0.01, VolumeStep: 0.01,
			Bid: 3782.55, Ask: 3782.86, TradeMode: 4,
		},
		pos: []mt5trade.Position{{
			Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
			PriceOpen: 3780.00, PriceNow: 3782.55, Profit: 112.2,
		}},
	}
}

// mt5FollowRead is the read a follow makes, run through to the state: the
// tick, the read and the landing, as they happen once.
func mt5FollowRead(a *application, r mt5Reader, ctx context.Context) {
	s := a.mt5View()
	s.seq++
	a.mt5ApplyRead(s.Terminal, s.followGen, s.seq, true, readMT5(ctx, r, "XAUUSD"))
}

// The panel follows the terminal by itself: a gain moves because the market
// did, not because a button was pressed. It used to sit at whatever the last
// refresh said until the trader asked again.
func TestMT5FollowMovesTheGainWithoutAButton(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	mt5FollowRead(a, r, context.Background())
	if len(s.Positions) != 1 || s.Positions[0].Profit != 112.2 {
		t.Fatalf("the first read did not land: %+v", s.Positions)
	}
	// The market moves, and the next read of the same terminal shows it.
	r.pos[0].Profit, r.pos[0].PriceNow = 240.9, 3790.10
	mt5FollowRead(a, r, context.Background())
	if got := s.Positions[0].Profit; got != 240.9 {
		t.Fatalf("the gain is still %v after the market moved: nothing follows the terminal", got)
	}
	if got := s.Positions[0].PriceNow; got != 3790.10 {
		t.Fatalf("the price is still %v", got)
	}
	if s.Updated.IsZero() {
		t.Fatal("a read that landed did not stamp when it was read")
	}
}

// The follow's read is not one somebody asked for, so it must not write over
// what the trader last did: a filled order's message stays until the next
// thing they do.
func TestMT5FollowLeavesTheTradersMessageAlone(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Message = lang.T("正在提交订单…")
	mt5FollowRead(a, mt5TestReader(), context.Background())
	if s.Message != lang.T("正在提交订单…") {
		t.Fatalf("the follow overwrote what the trader was doing: %q", s.Message)
	}
	if s.followErr != "" {
		t.Fatalf("a read that worked left an error behind: %q", s.followErr)
	}
}

// The follow's own reading must never disable the buttons: a read nobody
// asked for is not a reason to refuse an order.
func TestMT5FollowDoesNotShutTheButtons(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	mt5FollowRead(a, mt5TestReader(), context.Background())
	s.polling = true // a read of the follow's is on its way
	if !a.mt5CanWrite() {
		t.Fatal("the panel refuses to trade while it reads on its own")
	}
	if s.Querying {
		t.Fatal("the follow set Querying, which is what disables the buttons")
	}
}

// An older read must never land after a newer one: two reads can be in flight
// at once, and the terminal answers them in whatever order it likes.
func TestMT5FollowDropsAReadOlderThanTheOneLanded(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	old, new := readMT5(context.Background(), r, "XAUUSD"), mt5Read{}
	r.pos[0].Profit = 240.9
	new = readMT5(context.Background(), r, "XAUUSD")

	s.seq = 2
	a.mt5ApplyRead(s.Terminal, s.followGen, 2, true, new)
	a.mt5ApplyRead(s.Terminal, s.followGen, 1, true, old) // the slower, older read
	if got := s.Positions[0].Profit; got != 240.9 {
		t.Fatalf("an older read landed last and put the gain back to %v", got)
	}
}

// A read that was on its way when the panel was shut or rebound belongs to
// nothing: it must not put figures on a panel that has moved on.
func TestMT5FollowDropsAReadFromBeforeItWasStopped(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	rd := readMT5(context.Background(), r, "XAUUSD")
	gen := s.followGen
	a.stopMT5Follow()
	s.Positions = nil
	a.mt5ApplyRead(s.Terminal, gen, s.seq+1, true, rd)
	if len(s.Positions) != 0 {
		t.Fatalf("a read from before the follow was stopped landed: %+v", s.Positions)
	}
}

// A write in flight is the newer truth: a follow's read that lands while one
// is out would show the position as it was before the trade.
func TestMT5FollowDropsAReadWhileAWriteIsOut(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	rd := readMT5(context.Background(), r, "XAUUSD")
	s.Writing = true
	s.seq++
	a.mt5ApplyRead(s.Terminal, s.followGen, s.seq, true, rd)
	if len(s.Positions) != 0 {
		t.Fatalf("a follow's read landed while an order was out: %+v", s.Positions)
	}
}

// A read that fails keeps what was last read: a panel that blanks its
// positions on one bad read is a panel that cannot be read at all. The status
// says why, so figures that stopped moving are never taken for live ones.
func TestMT5FollowKeepsTheLastReadWhenOneFails(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	mt5FollowRead(a, r, context.Background())
	before := s.Positions[0].Profit

	r.posErr = errors.New("pipe closed")
	mt5FollowRead(a, r, context.Background())
	if len(s.Positions) != 1 || s.Positions[0].Profit != before {
		t.Fatalf("a failed read threw away what was last read: %+v", s.Positions)
	}
	if s.followErr == "" {
		t.Fatal("a failed read said nothing about why the figures stopped moving")
	}
	if s.Message != "" {
		t.Fatalf("a failed follow read wrote over the trader's message: %q", s.Message)
	}
}

// A terminal that answers nothing at all is the same story: the panel keeps
// its figures and says the terminal is not answering.
func TestMT5FollowSaysWhenTheTerminalIsGone(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	mt5FollowRead(a, r, context.Background())
	r.acctErr = mt5trade.Errf(mt5trade.CodeNoTerminal, nil)
	mt5FollowRead(a, r, context.Background())
	if len(s.Positions) != 1 {
		t.Fatalf("a terminal that stopped answering emptied the panel: %+v", s.Positions)
	}
	if s.followErr != mt5ErrorText(mt5trade.Errf(mt5trade.CodeNoTerminal, nil)) {
		t.Fatalf("the status does not say the terminal is gone: %q", s.followErr)
	}
}

// A live account is refused by the follow too, and says so where the trader
// reads it, since a live login can be switched to in the terminal at any time.
func TestMT5FollowRefusesALiveAccount(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	r.acct.Demo, r.acct.Server = false, "TradeMaxGlobal-Live"
	mt5FollowRead(a, r, context.Background())
	if s.followErr == "" {
		t.Fatal("the follow read a live account and said nothing")
	}
	if a.mt5CanWrite() {
		t.Fatal("a live account read by the follow is still tradeable")
	}
}

// The follow reads through one connection for as long as it runs, and gives
// it back when it stops: dialing the terminal's pipe once a second would cost
// more than the reads do.
func TestMT5FollowKeepsOneConnectionAndGivesItBack(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Terminal, s.Login = "60150934 - TradeMaxGlobal-Demo", 60150934
	a.startMT5Follow()
	first := s.follow
	if first == nil {
		t.Fatal("the panel is following no terminal")
	}
	a.startMT5Follow() // the same binding again
	if s.follow != first {
		t.Fatal("starting the follow twice for one terminal made a second connection")
	}
	a.stopMT5Follow()
	if s.follow != nil || s.followStop != nil {
		t.Fatal("the follow was stopped and still holds a terminal")
	}
}

// The tick reads only when nothing else is doing it: a write in flight, or a
// read somebody asked for, is already the newer truth.
func TestMT5FollowTickWaitsForAWriteOrAnAskedRead(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	r := mt5TestReader()
	for _, tc := range []struct {
		name  string
		set   func()
		unset func()
	}{
		{"writing", func() { s.Writing = true }, func() { s.Writing = false }},
		{"querying", func() { s.Querying = true }, func() { s.Querying = false }},
		{"already polling", func() { s.polling = true }, func() { s.polling = false }},
	} {
		tc.set()
		before := s.seq
		a.mt5FollowTick(context.Background(), r)
		if s.seq != before {
			t.Errorf("%s: the follow started a read anyway", tc.name)
		}
		tc.unset()
	}
	// And it does read when nothing else is.
	before := s.seq
	a.mt5FollowTick(context.Background(), r)
	if s.seq == before || !s.polling {
		t.Fatal("the follow did not read with nothing else in flight")
	}
}

// An exchange's chart has no MT5 market to follow, so the tick reads nothing
// there rather than asking a terminal about a symbol it does not have.
func TestMT5FollowTickReadsNothingOffAnMT5Chart(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	before := s.seq
	a.mt5FollowTick(context.Background(), mt5TestReader())
	if s.seq != before {
		t.Fatal("the follow read a terminal for a crypto chart")
	}
}

// A read that answers about the market it was asked for is the one that lands:
// the panel reads for the chart's market, and a chart switched since then must
// not be left holding another's positions.
func TestMT5ReadStopsAtTheFirstFailure(t *testing.T) {
	r := mt5TestReader()
	r.acctErr = errors.New("pipe closed")
	rd := readMT5(context.Background(), r, "XAUUSD")
	if rd.AccountErr == nil {
		t.Fatal("the account's failure was not reported")
	}
	if rd.Positions != nil || rd.Orders != nil {
		t.Fatalf("the read went on past a failed account: %+v", rd)
	}
	// The positions and the orders are asked for side by side, so one failing
	// does not cost the other.
	r = mt5TestReader()
	r.ord = []mt5trade.Order{{Ticket: 776215999, Symbol: "XAUUSD", Side: mt5trade.Buy, Kind: mt5trade.Limit}}
	r.posErr = errors.New("pipe closed")
	rd = readMT5(context.Background(), r, "XAUUSD")
	if rd.OrdersErr != nil {
		t.Fatal("a failed positions read cost the orders too")
	}
	if len(rd.Orders) != 1 || rd.Orders[0].Ticket != 776215999 {
		t.Fatalf("the orders were not read: %+v", rd.Orders)
	}
}
