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

// MT5TitleAccount is what a title says about the account in the window,
// without the chart it happens to be showing: "60150934 -
// TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited -
// [BTCUSD,H1]" is "60150934 trademaxglobal".
//
// The tail of a title is the symbol and interval clicked in the terminal, so
// two titles of one account differ from each other all day long. A binding
// saved as a whole title and compared as one stopped matching its own
// terminal the first time a chart in it was changed.
func MT5TitleAccount(title string) string {
	return strings.Join(mt5TitleWords(title), " ")
}

// mt5TitleWords are the words of a terminal's title worth matching: its
// account and its server, not the parts every terminal's title shares.
func mt5TitleWords(title string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(title, func(r rune) bool {
		return r < '0' || r > '9' && r < 'A' || r > 'Z' && r < 'a' || r > 'z'
	}) {
		switch strings.ToLower(w) {
		case "metatrader", "terminal", "hedge", "netting", "limited", "ltd", "simulation", "demo", "live":
			return out // from the account on, before the [symbol,interval]
		}
		out = append(out, strings.ToLower(w))
	}
	return out
}

// ErrMT5NoMarket is that the terminal's broker does not list a market.
var ErrMT5NoMarket = errors.New("这台 MT5 终端的券商没有这个品种")

// An MT5Symbol is a market the terminal's broker lists, as the terminal
// names it: its code ("XAUUSD", "0001.HKG"), what it is ("Gold vs US Dollar",
// "CK Hutchison Holdings LTD") and the broker's group for it, whose first
// part says what kind of market it is ("HK Stock", "Forex Major").
type MT5Symbol struct{ Code, Desc, Group string }

// mt5Group is the kind of a broker's market as its group's first part says,
// in Chinese for the watchlist's sections: a broker groups by its own
// lights, so whatever is not one of these is a market of its own.
func mt5Group(path string) string {
	group, _, _ := strings.Cut(path, "\\")
	switch group = strings.ToLower(strings.TrimSpace(group)); {
	case strings.Contains(group, "forex") && strings.Contains(group, "minor"):
		return "交叉外汇"
	case strings.Contains(group, "forex"):
		return "外汇"
	case strings.Contains(group, "hk stock"):
		return "港股"
	case strings.Contains(group, "us stock"):
		return "美股"
	case strings.Contains(group, "index"):
		return "指数"
	case strings.Contains(group, "metal"), strings.Contains(group, "gold"), strings.Contains(group, "silver"):
		return "贵金属"
	case strings.Contains(group, "oil"), strings.Contains(group, "energy"), strings.Contains(group, "gas"):
		return "能源"
	case strings.Contains(group, "bitcoin"), strings.Contains(group, "crypto"), strings.Contains(group, "altcoin"):
		return "加密货币"
	case strings.Contains(group, "etf"):
		return "ETF"
	case strings.Contains(group, "stock"):
		return "股票"
	case group == "":
		return "其他"
	}
	return path[:strings.Index(path+"\\", "\\")]
}
