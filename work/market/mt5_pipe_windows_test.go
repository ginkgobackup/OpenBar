//go:build windows && amd64

package market

import (
	"os"
	"testing"
)

// The window walk is a Windows callback, and Go's callbacks come from a table
// of trampolines a process never gets back: one made per call ran out after
// about a thousand and killed the process with a fatal error, which nothing
// can catch. Walking the windows far more times than that table holds has to
// leave the process alive.
func TestMT5WindowTitleWalksWindowsManyTimes(t *testing.T) {
	pid := uint32(os.Getpid())
	for i := 0; i < 5000; i++ {
		_ = mt5WindowTitle(pid)
	}
}

// The walk is asked for on every frame the panel is open, so what it found is
// kept for a moment and handed out as a copy: a caller that sorts or edits
// what it is given must not be editing the list the next frame reads.
func TestMT5TerminalsHandsOutACopy(t *testing.T) {
	first := MT5Terminals()
	if len(first) == 0 {
		t.Skip("no MetaTrader 5 terminal is running")
	}
	first[0].Title = "changed by a caller"
	second := MT5Terminals()
	if len(second) == 0 || second[0].Title == "changed by a caller" {
		t.Fatalf("MT5Terminals hands out the list it keeps: %+v", second)
	}
}

// A terminal found by one call is still found by the next: the walk behind
// the copy still works.
func TestMT5TerminalsFindTheSameTerminalsTwice(t *testing.T) {
	first, second := MT5Terminals(), MT5Terminals()
	if len(first) != len(second) {
		t.Fatalf("two calls disagree: %d terminals, then %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("terminal %d differs: %+v, then %+v", i, first[i], second[i])
		}
	}
}
