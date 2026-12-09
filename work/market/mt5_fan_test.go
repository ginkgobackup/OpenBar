//go:build windows && amd64

package market

import (
	"testing"
	"time"

	gomt5 "github.com/mukbeast4/go-mt5"
)

// fanFor is the poller of one market, as ticks() registers it, with a stop
// that only counts: these tests reach no terminal.
func fanFor(m *MT5, key string) *mt5Fan {
	if m.fans == nil {
		m.fans = map[string]*mt5Fan{}
	}
	f := &mt5Fan{key: key, stop: func() {}, subs: map[chan gomt5.Tick]struct{}{}}
	m.fans[key] = f
	return f
}

// Two charts of one market are two readers of one poller, and both are fed.
// Each subscribing for itself is what the library does, and its second
// subscription cancelled the first: 4h and 2h of one symbol, and neither
// chart kept its ticks for more than a second.
func TestMT5FanFeedsEveryReader(t *testing.T) {
	m := &MT5{}
	f := fanFor(m, "|XAUUSD")
	a, b := make(chan gomt5.Tick, 8), make(chan gomt5.Tick, 8)
	f.subs[a], f.subs[b] = struct{}{}, struct{}{}

	f.deliver(gomt5.Tick{Bid: 2400})
	f.deliver(gomt5.Tick{Bid: 2401})

	for i, ch := range []chan gomt5.Tick{a, b} {
		for _, want := range []float64{2400, 2401} {
			select {
			case got := <-ch:
				if got.Bid != want {
					t.Fatalf("reader %d got %v, want %v", i, got.Bid, want)
				}
			default:
				t.Fatalf("reader %d was not fed %v", i, want)
			}
		}
	}
}

// A reader that stopped reading keeps the newest tick and loses the oldest: a
// chart cares about the price now, not the one it last drew.
func TestMT5FanBehindKeepsTheNewest(t *testing.T) {
	m := &MT5{}
	f := fanFor(m, "|XAUUSD")
	ch := make(chan gomt5.Tick, 2)
	f.subs[ch] = struct{}{}

	for _, p := range []float64{1, 2, 3} {
		f.deliver(gomt5.Tick{Bid: p})
	}
	// Two of the three fit, so what is read is the two newest: 1 was dropped
	// to make room for 3.
	for _, want := range []float64{2, 3} {
		if got := <-ch; got.Bid != want {
			t.Fatalf("read %v, want %v", got.Bid, want)
		}
	}
	select {
	case got := <-ch:
		t.Fatalf("a third tick %v was kept: the oldest should have gone", got.Bid)
	default:
	}
}

// A reader leaving takes its channel with it, and the last one out stops the
// poller: a market no chart shows is not asked about every 100 ms.
func TestMT5TheLastReaderStopsThePoller(t *testing.T) {
	m := &MT5{}
	f := fanFor(m, "|XAUUSD")
	m.fans["|XAUUSD"] = f
	ch := make(chan gomt5.Tick, 4)
	f.subs[ch] = struct{}{}

	m.leave(f, ch)

	if _, ok := <-ch; ok {
		t.Fatal("the reader's channel is still open")
	}
	if _, ok := m.fans["|XAUUSD"]; ok {
		t.Fatal("the poller is still registered")
	}
	if !f.ended {
		t.Fatal("the poller was not ended")
	}
}

// One chart closing leaves the others reading: the poller goes only when the
// last of them does.
func TestMT5AFanOutlivesAllButItsLastReader(t *testing.T) {
	m := &MT5{}
	f := fanFor(m, "|XAUUSD")
	a, b := make(chan gomt5.Tick, 4), make(chan gomt5.Tick, 4)
	f.subs[a], f.subs[b] = struct{}{}, struct{}{}

	m.leave(f, a)
	if _, ok := m.fans["|XAUUSD"]; !ok {
		t.Fatal("the poller went with the first reader")
	}
	f.deliver(gomt5.Tick{Bid: 2402})
	if got := <-b; got.Bid != 2402 {
		t.Fatalf("the reader left got %v, want 2402", got.Bid)
	}
}

// A terminal switched ends the pollers still reading the one left behind, and
// forgets its Market Watch and its broker's list. A live chart fed a demo
// terminal's ticks is two accounts in one picture.
func TestMT5SwitchingTerminalEndsThePollers(t *testing.T) {
	const demo = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - [BTCUSD,H1]"
	const live = "50152895 - TradeMaxGlobal-Live - Hedge - [BTCUSD,H1]"
	m := &MT5{Terminal: demo}
	f := fanFor(m, demo+"|BTCUSD")
	ch := make(chan gomt5.Tick, 4)
	f.subs[ch] = struct{}{}
	m.sel.Store("BTCUSD", true)
	m.list, m.listed = []MT5Symbol{{Code: "BTCUSD"}}, time.Now()

	m.SetTerminal(live)

	if _, ok := <-ch; ok {
		t.Fatal("a reader of the terminal left behind is still fed")
	}
	if len(m.fans) != 0 {
		t.Fatalf("%d pollers survived the switch", len(m.fans))
	}
	if _, ok := m.sel.Load("BTCUSD"); ok {
		t.Fatal("the other terminal's Market Watch is still believed to hold BTCUSD")
	}
	if m.list != nil {
		t.Fatal("the other terminal's broker list was kept")
	}
}

// Setting the terminal it already reads changes nothing: the pollers go on,
// and so does what was read of it.
func TestMT5SettingTheSameTerminalChangesNothing(t *testing.T) {
	const demo = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - [BTCUSD,H1]"
	m := &MT5{Terminal: demo}
	f := fanFor(m, demo+"|BTCUSD")
	ch := make(chan gomt5.Tick, 1)
	f.subs[ch] = struct{}{}
	m.sel.Store("BTCUSD", true)

	m.SetTerminal(demo)

	if m.fans[demo+"|BTCUSD"] != f {
		t.Fatal("the poller was dropped by a setting that changed nothing")
	}
	if _, ok := m.sel.Load("BTCUSD"); !ok {
		t.Fatal("what was read of the same terminal was forgotten")
	}
	f.deliver(gomt5.Tick{Bid: 1})
	if got := <-ch; got.Bid != 1 {
		t.Fatalf("read %v, want the tick delivered", got.Bid)
	}
}

// A terminal that stops answering ends every reader's channel, which is what
// a chart reads as "reconnecting": it asks again, and a new poller starts.
func TestMT5AFanThatEndsEndsEveryReader(t *testing.T) {
	m := &MT5{}
	f := fanFor(m, "|XAUUSD")
	a, b := make(chan gomt5.Tick, 4), make(chan gomt5.Tick, 4)
	f.subs[a], f.subs[b] = struct{}{}, struct{}{}

	ticks := make(chan gomt5.Tick, 4)
	done := make(chan struct{})
	go func() {
		m.pump(f, ticks)
		close(done)
	}()
	ticks <- gomt5.Tick{Bid: 2403}
	close(ticks)
	<-done

	for i, ch := range []chan gomt5.Tick{a, b} {
		if got, ok := <-ch; !ok || got.Bid != 2403 {
			t.Fatalf("reader %d read %v, %v: want 2403 then the end", i, got.Bid, ok)
		}
		if _, ok := <-ch; ok {
			t.Fatalf("reader %d is still fed by a poller that ended", i)
		}
	}
	if _, ok := m.fans["|XAUUSD"]; ok {
		t.Fatal("the ended poller is still registered")
	}
}
