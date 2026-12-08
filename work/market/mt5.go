package market

import (
	"errors"
	"strings"
)

// MT5Prefix names MT5's markets, which no other feed's do.
const MT5Prefix = "MT5:"

// IsMT5 is whether a market is MT5's.
func IsMT5(id string) bool {
	code, ok := strings.CutPrefix(id, MT5Prefix)
	return ok && code != ""
}

// mt5Code is the terminal's name for a market OpenBar names MT5:code.
func mt5Code(symbol string) (string, bool) {
	code, ok := strings.CutPrefix(symbol, MT5Prefix)
	return code, ok && code != ""
}

// MT5Unsupported is whether MT5's markets are here at all: they need a
// terminal's pipe, which only Windows has.
const MT5Unsupported = !mt5Supported

// A MT5Terminal is a running MetaTrader 5 terminal: its window's title,
// which carries the account and the broker's server ("60150934 -
// TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited -
// [BTCUSD,H1]"), and its executable's path, which is where its named pipe
// is named from.
type MT5Terminal struct{ Title, Path string }

// ErrMT5NoMarket is that the terminal's broker does not list a market.
var ErrMT5NoMarket = errors.New("这台 MT5 终端的券商没有这个品种")
