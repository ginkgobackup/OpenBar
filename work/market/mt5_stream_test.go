//go:build windows && amd64

package market

import (
	"os"
	"strings"
	"testing"
	"time"
)

// A four hour bar of the terminal opens on its server's day: 00:00, 04:00,
// 08:00 and so on of a clock two hours ahead of UTC, which in UTC is 22:00,
// 02:00, 06:00 — never a whole number of four hours from the epoch. The bar
// a tick is in can therefore not be found by rounding its time down.
func TestMT5BarHoldingTakesTheTerminalsOwnOpen(t *testing.T) {
	open := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC).UnixMilli() // 08:00 of a +2 clock
	size := int64(4 * 3_600_000)
	if open%size == 0 {
		t.Fatalf("the open %d is a whole number of four hours from the epoch", open)
	}
	bars := []Bar{
		{T: open - size, O: 1},
		{T: open, O: 2},
	}
	for _, at := range []int64{open, open + 1, open + size - 1} {
		held, ok := barHolding(bars, at)
		if !ok {
			t.Fatalf("no bar holds %d", at)
		}
		if held.T != open {
			t.Fatalf("tick at %d is in %d, want the terminal's own open %d", at, held.T, open)
		}
	}
	if held, ok := barHolding(bars, open-size); !ok || held.T != open-size {
		t.Fatalf("tick before the last open is in %v (ok %v)", held.T, ok)
	}
	if _, ok := barHolding(bars, open-2*size); ok {
		t.Fatal("a tick before every bar is in one")
	}
	if _, ok := barHolding(nil, open); ok {
		t.Fatal("no bars hold anything")
	}
}

// The stream used to work the bar open out for itself and write it over the
// terminal's: at 06:00 UTC of a +2 clock that is 04:00, a time of its own
// beside the terminal's 06:00, and the chart drew the last bar twice. It
// must never invent a time, and must never fall back to a bar of its own.
func TestMT5StreamNeverInventsABarOpen(t *testing.T) {
	src, err := os.ReadFile("mt5_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	body := text[strings.Index(text, "func (m *MT5) Stream"):]
	if end := strings.Index(body, "\n}\n"); end > 0 {
		body = body[:end]
	}
	for _, banned := range []string{"at / size * size", "cur.T = k", "Bar{T: k"} {
		if strings.Contains(body, banned) {
			t.Fatalf("Stream still guesses a bar's open: %q", banned)
		}
	}
	if !strings.Contains(body, "barHolding(") {
		t.Fatal("Stream does not ask the terminal which bar holds the tick")
	}
}
