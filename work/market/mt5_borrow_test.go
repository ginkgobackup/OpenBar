//go:build windows && amd64

package market

import (
	"sync"
	"testing"
	"time"
)

// A client replaced while a request still writes on it used to be closed
// there, and the request got "the pipe is being closed": a terminal that
// had not gone away at all. It is put aside instead, and closed when the
// last holder lets go.
func TestMT5RetireWaitsForTheLastHolder(t *testing.T) {
	m := &MT5{}

	// Two requests hold clients; two more are replaced meanwhile. They are
	// nil here, which is what a client that was never opened looks like to
	// this bookkeeping: closing one must not take the panel down.
	m.mu.Lock()
	m.users = 2
	m.dying = append(m.dying, dyingMT5{}, dyingMT5{})
	m.mu.Unlock()

	m.giveBack()
	if len(m.dying) != 2 {
		t.Fatalf("a client was closed with one holder left: %d still waiting", len(m.dying))
	}
	m.giveBack()
	if len(m.dying) != 0 {
		t.Fatalf("the last holder let go and %d were left waiting", len(m.dying))
	}
}

// giveBack must not go negative when nobody borrowed: a count below zero
// would let the next retire close a client under a request.
func TestMT5GiveBackNeverGoesNegative(t *testing.T) {
	m := &MT5{}
	m.giveBack()
	m.giveBack()
	if m.users < 0 {
		t.Fatalf("users is %d, below zero", m.users)
	}
}

// Every request counts itself before it is handed a client, so a client
// retired from under it is never closed while it is still to use one.
func TestMT5BorrowCountsBeforeAnythingElse(t *testing.T) {
	m := &MT5{}
	const n = 8
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			m.mu.Lock()
			m.users++
			m.mu.Unlock()
			m.giveBack()
		}()
	}
	wg.Wait()
	if m.users != 0 {
		t.Fatalf("%d requests are still counted", m.users)
	}
}

// The stream holds its client for as long as the chart is open, so "the last
// holder lets go" never came while a chart was up: every client replaced
// meanwhile stayed alive, each with a pipe handle and a heartbeat goroutine,
// until the process ran out of both and died. One held past dyingAfter goes
// anyway.
func TestMT5ReapsAClientHeldTooLong(t *testing.T) {
	m := &MT5{}
	m.users = 1 // the stream, which is not going to let go
	m.dying = []dyingMT5{
		{c: nil, at: time.Now().Add(-dyingAfter - time.Second)},
		{c: nil, at: time.Now()},
	}
	m.reap()
	if len(m.dying) != 1 {
		t.Fatalf("%d clients are still kept, want only the fresh one", len(m.dying))
	}
	if !m.dying[0].at.After(time.Now().Add(-dyingAfter)) {
		t.Fatal("the fresh client was reaped too")
	}
}

// A client put aside carries the time it was put aside, which is what reap
// goes by.
func TestMT5RetireStampsTheTime(t *testing.T) {
	m := &MT5{}
	m.users = 1
	before := time.Now()
	m.retire(nil) // nothing to keep: closed at once
	if len(m.dying) != 0 {
		t.Fatalf("a nil client was kept: %d", len(m.dying))
	}
	m.dying = append(m.dying, dyingMT5{at: before})
	if m.dying[0].at.Before(before) {
		t.Fatal("a put-aside client carries no time")
	}
}
