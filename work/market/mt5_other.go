//go:build !windows || !amd64

package market

import (
	"context"
	"errors"
	"time"
)

// MT5 reads a MetaTrader 5 terminal, whose pipe only Windows has: on macOS
// and on other machines this is the shape the rest compiles against, and
// every request says why it cannot be served.
type MT5 struct {
	Terminal string
}

var _ Feed = (*MT5)(nil)

// mt5Supported is whether MT5's markets are here: they need a terminal's
// pipe, which only Windows has.
const mt5Supported = false

// ErrMT5 is why MT5's markets are not here.
var ErrMT5 = errors.New("MT5 行情只在 Windows 上可用")

// SetSkew is nothing here.
func (m *MT5) SetSkew(*time.Duration) {}

// SetTerminal is nothing here.
func (m *MT5) SetTerminal(string) {}

// Close is nothing here.
func (m *MT5) Close() {}

func (m *MT5) Klines(context.Context, string, string, int64, int) ([]Bar, error) {
	return nil, ErrMT5
}

func (m *MT5) Stream(context.Context, string, string, func(Bar, bool, int64)) error {
	return ErrMT5
}

func (m *MT5) Symbols(context.Context, ...string) ([]Symbol, error) { return nil, ErrMT5 }

func (m *MT5) All(context.Context) ([]MT5Symbol, error) { return nil, ErrMT5 }

func (m *MT5) Watch(context.Context, []string, func(Ticker)) error { return ErrMT5 }
