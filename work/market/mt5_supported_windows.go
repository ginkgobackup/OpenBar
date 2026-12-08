//go:build windows && amd64

package market

// mt5Supported is whether MT5's markets are here: they need a terminal's
// pipe, which only Windows has.
const mt5Supported = true
