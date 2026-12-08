// Package mt5trade trades through this computer's MetaTrader 5 terminal: its
// own module, beside package trading, which trades on crypto exchanges over
// their HTTP APIs.
//
// The two share nothing. A terminal has no API key, secret or passphrase: it
// is found by its window's title and carries the account someone is logged
// into. Keeping the request and result types apart is what lets a terminal's
// lots, filling modes and retcodes be named as the terminal names them,
// instead of being forced into an exchange's spot/perpetual mould.
package mt5trade

import (
	"errors"
	"math"
	"strconv"
)

// Side is which way an order goes.
type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

// Kind is how an order is given to the terminal.
type Kind string

const (
	Market  Kind = "market"  // filled at the quote, within the deviation
	Limit   Kind = "limit"   // filled at Price or better
	Stop    Kind = "stop"    // filled at Price or worse, once it is reached
	StopLim Kind = "stoplim" // a stop that leaves a limit order behind
)

// A Request is one order as the trader typed it: the market's code as the
// terminal names it ("XAUUSD"), not OpenBar's ("MT5:XAUUSD").
type Request struct {
	Symbol    string
	Side      Side
	Kind      Kind
	Volume    float64 // lots: 0.01 is 1/100 of a lot, whatever the market's size is
	Price     float64 // the limit or stop price; ignored by a market order
	StopLim   float64 // the limit price behind a stop-limit
	SL, TP    float64 // protective prices, 0 for none
	Deviation int     // the most the fill may differ, in points; 0 for no limit
	Comment   string
	Magic     int64
}

// A Spec is what a market allows, from the terminal's own symbol record. A
// trader has to know these before sizing: an order outside them is rejected
// by the server rather than rounded by it.
type Spec struct {
	Symbol       string
	Description  string
	Path         string // the broker's group, as the terminal path names it ("Forex\\Majors")
	Digits       int
	Point        float64
	TickSize     float64
	TickValue    float64
	ContractSize float64
	MinVolume    float64
	MaxVolume    float64
	VolumeStep   float64
	StopsLevel   int // the closest a stop may sit to the quote, in points
	FreezeLevel  int
	SpreadPoints int
	Bid, Ask     float64
	TradeMode    int64 // 0 disabled, 1 long only, 2 short only, 3 close only, 4 full
	FillingMode  int64 // the bits of the filling modes the server accepts
	Currency     string
}

// Ticks is the distance of points in prices.
func (s Spec) Points(points int) float64 { return float64(points) * s.Point }

// A CheckResult is the server's answer to a check: the account as the order
// would leave it, and whether the server would take the order at all. It
// carries this package's types only, so the application never has to import
// the terminal's library, which does not exist off Windows.
type CheckResult struct {
	Retcode     uint32
	Balance     float64
	Equity      float64
	Profit      float64
	Margin      float64
	MarginFree  float64
	MarginLevel float64
	Comment     string
}

// OK is whether the server would take the order.
func (r *CheckResult) OK() bool { return r.Retcode == RetcodePlaced || r.Retcode == RetcodeDone }

// An Account is the login the terminal is serving.
type Account struct {
	Login         int64
	Name          string
	Server        string
	Company       string
	Currency      string
	CurrencyDigit int
	Leverage      int64
	Balance       float64
	Equity        float64
	Margin        float64
	FreeMargin    float64
	MarginLevel   float64
	Profit        float64
	// Trading is whether the server allows trading at all, and Expert whether
	// it allows it from this sort of client: both must hold to send.
	Trading bool
	Expert  bool
	// Hedge is whether positions of opposite sides may stand at once, which
	// decides how the toolbar fills PositionSide and how many are listed.
	Hedge bool
	// FIFO is whether the server closes the oldest position first, which
	// makes a partial close of a chosen ticket impossible.
	FIFO bool
	// Demo is whether this is a demo login: the title of a demo terminal
	// says so, as does the server's own name.
	Demo bool
}

// A Position is an open trade.
type Position struct {
	Ticket     int64
	Symbol     string
	Side       Side
	Volume     float64
	PriceOpen  float64
	PriceNow   float64
	SL, TP     float64
	Swap       float64
	Commission float64
	Profit     float64
	OpenTime   int64 // Unix ms, as the server stamps it
	Comment    string
	Magic      int64
}

// An Order is a pending order, not yet filled.
type Order struct {
	Ticket    int64
	Symbol    string
	Side      Side
	Kind      Kind
	Volume    float64
	Price     float64
	StopLim   float64
	SL, TP    float64
	Profit    float64
	SetupTime int64
	Comment   string
	Magic     int64
}

// A Result is what the terminal answered a write: the server's own retcode,
// the deal and order it made, and where it filled.
type Result struct {
	Retcode    uint32
	RetcodeExt int32
	Deal       int64
	Order      int64
	Volume     float64
	Price      float64
	Bid, Ask   float64
	Comment    string
}

// OK is whether the server took the order.
func (r Result) OK() bool { return r.Retcode == RetcodePlaced || r.Retcode == RetcodeDone }

// Placed and Done are the success codes: an order accepted, and a deal done.
const (
	RetcodePlaced uint32 = 10009
	RetcodeDone   uint32 = 10008
)

// ErrNoTerminal is that no MetaTrader 5 terminal answered: it is closed,
// logged out, or not on this computer.
var ErrNoTerminal = errors.New("MT5 终端没有应答：先在电脑上打开并登录 MetaTrader 5")

// ErrRejected is a trade the server refused: the retcode says why.
type ErrRejected struct {
	Retcode uint32
	Comment string
	Result  Result
}

func (e *ErrRejected) Error() string { return Rejection(e.Retcode, e.Comment) }

// Rejection is a refused trade in Chinese, the retcode's plain meaning first
// and the server's own comment after it.
func Rejection(code uint32, comment string) string {
	why := retcodeText(code)
	if comment != "" {
		why = comment + "（" + why + "）"
	}
	return why
}

// retcodeText is what the trade server's code means, in the words the
// terminal itself would use.
func retcodeText(code uint32) string {
	switch code {
	case 10004:
		return "价格已变动（requote），需按新价重报"
	case 10006:
		return "请求被服务器拒绝"
	case 10007:
		return "订单已取消"
	case 10008:
		return "订单已成交"
	case 10009:
		return "请求已完成"
	case 10010:
		return "仅部分成交"
	case 10011:
		return "订单处理出错"
	case 10012:
		return "请求超时"
	case 10013:
		return "请求无效"
	case 10014:
		return "请求中的价格无效"
	case 10015:
		return "手数无效：不在最小手数与步长之内"
	case 10016:
		return "止损或止盈价格无效"
	case 10017:
		return "不允许交易（账户或品种被禁止）"
	case 10018:
		return "市场已关闭"
	case 10019:
		return "资金不足"
	case 10020:
		return "价格已变动"
	case 10021:
		return "没有可用的报价"
	case 10024:
		return "下单过多，请稍后"
	case 10025:
		return "本品种不允许自动交易"
	case 10026:
		return "服务器已禁用自动交易"
	case 10027:
		return "终端已禁用自动交易：打开 MetaTrader 5 的「自动交易」按钮"
	case 10030:
		return "不支持的成交方式（filling）：终端与服务器不一致"
	}
	return "服务器返回未知错误"
}

// RoundVolume takes v down to the market's step without going under its
// minimum, and reports whether the step left anything to trade at all. It is
// exported so a panel can refuse a lot size before a round trip, with the
// same rule the terminal is handed.
func RoundVolume(v, step, minVol, maxVol float64) (float64, bool) {
	return roundVolume(v, step, minVol, maxVol)
}

// roundVolume takes v down to the market's step without going under its
// minimum, and reports whether the step left anything to trade at all.
func roundVolume(v, step, minVol, maxVol float64) (float64, bool) {
	if !(v > 0) || !(step > 0) {
		return 0, false
	}
	// The step is a price-like decimal, so the division is done on whole
	// steps to keep 0.01 from becoming 0.009999999999999998.
	n := math.Floor(v/step + 1e-9)
	out := n * step
	if scale := decimalScale(step); scale > 0 {
		p := math.Pow(10, float64(scale))
		out = math.Round(out*p) / p
	}
	if out < minVol || (maxVol > 0 && out > maxVol) || out <= 0 {
		return 0, false
	}
	return out, true
}

// decimalScale is how many decimals a step needs as the terminal writes it:
// below a tick a step is written out to its own last digit, so 0.01 is 2
// rather than the 17 a float's shortest rounded form would give.
func decimalScale(v float64) int {
	return -int(math.Floor(math.Log10(v) + 1e-9))
}

// trimFloat is v with the shortest decimals that read back as v.
func trimFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Num is a size or a price with the shortest decimals that read back as it:
// 0.01 rather than 0.010000000000000002, 80 rather than 80.000000.
func Num(v float64) string { return trimFloat(v) }
