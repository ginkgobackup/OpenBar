package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// closeMT5PositionBody is the source of closeMT5Position, up to the blank line
// that ends it.
func closeMT5PositionBody(t *testing.T) string {
	t.Helper()
	return mt5FuncBody(t, "mt5_trade.go", "func (a *application) closeMT5Position(")
}

// mt5FuncBody is the source of one function, up to the line that closes it.
func mt5FuncBody(t *testing.T, file, sig string) string {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	start := strings.Index(s, sig)
	if start < 0 {
		t.Fatalf("%s is gone from %s", sig, file)
	}
	rest := s[start:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatalf("%s in %s does not end", sig, file)
	}
	return rest[:end]
}

// A close is asked about by the caller, which has already set Writing; a
// second ask inside saw its own caller as busy, returned without sending,
// and left Writing set, so the panel sat on "closing…" for good.
func TestMT5CloseDoesNotAskWhetherItMayWrite(t *testing.T) {
	if body := closeMT5PositionBody(t); strings.Contains(body, "a.mt5CanWrite(") {
		t.Fatal("closeMT5Position asks mt5CanWrite again; the caller has just asked and set Writing")
	}
}

// The close still refuses a position with no ticket: the server would be
// asked to shut nothing.
func TestMT5CloseStillRefusesNoTicket(t *testing.T) {
	if body := closeMT5PositionBody(t); !strings.Contains(body, "p.Ticket == 0") {
		t.Fatal("closeMT5Position no longer refuses a position without a ticket")
	}
}

// A FIFO account shuts its oldest position whatever ticket it is handed, so
// the panel's last read is not the list that decides: a position opened
// elsewhere since that refresh would be the one the server closes. The write
// reads the server's own list before it names a ticket.
func TestMT5CloseJudgesFifoByAFreshRead(t *testing.T) {
	body := closeMT5PositionBody(t)
	for _, want := range []string{"if fifo {", "c.Positions(ctx, p.Symbol)", "mt5FifoHolds(pos, p)"} {
		if !strings.Contains(body, want) {
			t.Fatalf("closeMT5Position does not judge FIFO by the server's list: %q is missing", want)
		}
	}
}

// A reverse closes before it opens, so the same staleness would shut another
// trade — and an open that fails after a close that worked leaves the account
// flat, which the message has to say.
func TestMT5ReverseReadsFreshAndSaysWhenItIsFlat(t *testing.T) {
	body := mt5FuncBody(t, "mt5_reduce.go", "func (a *application) mt5ReversePosition(")
	for _, want := range []string{"c.Positions(ctx, p.Symbol)", "mt5FifoHolds(held, p)", "mt5ReverseFlat(ctx, c, target)"} {
		if !strings.Contains(body, want) {
			t.Fatalf("mt5ReversePosition lacks %q", want)
		}
	}
}

// A panic in a goroutine ends the process with nothing on screen: crash.log
// beside the settings is the only trace, so it must be where the settings are.
func TestCrashLogSitsBesideTheSettings(t *testing.T) {
	settings := settingsPath()
	if settings == "" {
		t.Skip("no config folder on this machine")
	}
	got := crashLogPath()
	if want := filepath.Join(filepath.Dir(settings), "crash.log"); got != want {
		t.Fatalf("crash log is %q, want %q", got, want)
	}
}

// Writing a crash must never be the thing that panics, and what it writes
// must name the place and carry a stack: that is all there is to go on.
func TestWriteCrashKeepsThePlaceAndTheStack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crash.log")
	writeCrash(path, "mt5 close", "a panic that is only written down")
	writeCrash("", "nowhere", "no folder to write in") // must not panic
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mt5 close", "a panic that is only written down", "goroutine"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("crash.log lacks %q:\n%s", want, got)
		}
	}
}
