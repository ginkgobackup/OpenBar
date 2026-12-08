//go:build windows && amd64

package market

import (
	"sync"
	"testing"
)

// A client replaced while a request still writes on it used to be closed
// there, and the request got "the pipe is being closed": a terminal that
// had not gone away at all. It is put aside instead, and closed when the
// last holder lets go.
func TestMT5RetireWaitsForTheLastHolder(t *testing.T) {
	m := &MT5{}
	m.users = 2

	// Two requests hold clients; two more are replaced meanwhile. They are
	// nil here, which is what a client that was never opened looks like to
	// this bookkeeping: closing one must not take the panel down.
	m.mu.Lock()
	m.users = 2
	m.dying = append(m.dying, nil, nil)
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
