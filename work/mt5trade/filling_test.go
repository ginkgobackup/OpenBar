//go:build windows && amd64

package mt5trade

import (
	"testing"

	gomt5 "github.com/mukbeast4/go-mt5"
)

// The symbol's filling mode is a bitmap with three bits — FOK 1, IOC 2, BOC 4
// — and RETURN has no bit at all. Reading the bit for BOC as RETURN asked for
// a filling no market order may use, so a symbol that supports book-or-cancel
// took every market order and answered 10030.
func TestFillingTypeReadsTheSymbolsBitmap(t *testing.T) {
	for _, c := range []struct {
		mode    int64
		pending bool
		want    gomt5.OrderFilling
		why     string
	}{
		{1, false, gomt5.OrderFillingFOK, "FOK only"},
		{2, false, gomt5.OrderFillingIOC, "IOC only"},
		{3, false, gomt5.OrderFillingFOK, "both: FOK is asked for first"},
		{4, false, gomt5.OrderFillingFOK, "BOC only: no bit of it fills a market order"},
		{6, false, gomt5.OrderFillingIOC, "IOC and BOC"},
		{0, false, gomt5.OrderFillingFOK, "nothing listed: ask FOK, let the server say"},
		{1, true, gomt5.OrderFillingReturn, "a pending order is returned"},
		{0, true, gomt5.OrderFillingReturn, "a pending order is returned"},
		{4, true, gomt5.OrderFillingReturn, "a pending order is returned"},
	} {
		if got := fillingType(c.mode, c.pending); got != c.want {
			t.Errorf("mode %d, pending %v (%s): got %v, want %v",
				c.mode, c.pending, c.why, got, c.want)
		}
	}
}

// No market order is ever returned, whatever the symbol lists: RETURN fills a
// pending order only, and a market order sent with it is refused outright.
func TestNoMarketOrderIsEverReturned(t *testing.T) {
	for mode := int64(0); mode < 16; mode++ {
		if got := fillingType(mode, false); got == gomt5.OrderFillingReturn {
			t.Errorf("mode %d: a market order was sent as RETURN", mode)
		}
	}
}

// A contest account trades real money, so the one question this panel asks —
// may it write here — is answered the same for every mode that is not a demo.
func TestContestIsNotDemo(t *testing.T) {
	for _, c := range []struct {
		mode int64
		want bool
		why  string
	}{
		{0, true, "demo"},
		{1, false, "contest, real money"},
		{2, false, "real"},
		{7, false, "a mode no terminal sends"},
	} {
		if got := isDemoAccount(c.mode); got != c.want {
			t.Errorf("%s (mode %d): Demo = %v, want %v", c.why, c.mode, got, c.want)
		}
	}
}

// A slippage nobody typed is the default, not zero. Zero is no tolerance at
// all, and an instant-execution account answers such an order with a requote
// the moment the price moves.
func TestNoSlippageTypedIsNotZeroTolerance(t *testing.T) {
	pips := Spec{Point: 0.0001, SpreadPoints: 2}
	for _, c := range []struct{ asked, want int }{
		{0, DefaultDeviation},
		{-3, DefaultDeviation},
		{5, 5},
		{50, 50},
	} {
		if got := defaultDeviation(c.asked, pips); got != c.want {
			t.Errorf("deviation %d: got %d, want %d", c.asked, got, c.want)
		}
	}
	if DefaultDeviation <= 0 {
		t.Fatal("the default slippage is no slippage")
	}
}
