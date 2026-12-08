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
	src, err := os.ReadFile("mt5_trade.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	start := strings.Index(s, "func (a *application) closeMT5Position(")
	if start < 0 {
		t.Fatal("closeMT5Position is gone")
	}
	rest := s[start:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatal("closeMT5Position does not end")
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
