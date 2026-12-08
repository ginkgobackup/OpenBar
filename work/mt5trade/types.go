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
	"fmt"
	"math"
	"strconv"
	"strings"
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

// Code says why a call failed. It is data, not a sentence: this package is
// asked the same thing by a panel that speaks two languages, so it answers in
// neither. Whatever a person reads is worded where the reading happens.
//
// Args carry the values a Code names, in the order Code's comment lists them.
type Code int

const (
	CodeUnknown        Code = iota
	CodeUnsupported         // trading is Windows only
	CodeNoTerminal          // no terminal answered: closed, logged out, or not here
	CodeNoSymbol            // the request names no market
	CodeNoTicket            // the position carries no ticket
	CodeNoStopsTicket       // the position to set stops on carries no ticket
	CodeNoOrderTicket       // the order to change or take off carries no ticket
	CodeCloseTooMuch        // Args: the lots asked for, the lots held
	CodeWatch               // Args: symbol. Cause: the terminal's answer
	CodeSpec                // Args: symbol. Cause: the terminal's answer
	CodeAccount             // Cause: the terminal's answer
	CodePositions           // Cause: the terminal's answer
	CodeOrders              // Cause: the terminal's answer
	CodeMargin              // Cause: the terminal's answer
	CodeProfit              // Cause: the terminal's answer
	CodeCheck               // Cause: the terminal's answer
	CodeSend                // Cause: the terminal's answer
	CodeBadSide             // Args: the side as typed
	CodeBadKind             // Args: the kind as typed
	CodeBadVolume           // Args: volume, symbol, min, step, max
	CodeBadCloseVolume      // Args: volume
	CodeLoginMismatch       // Args: the login found, its server, the login wanted
	CodeLiveAccount         // Args: the login found, its server
	CodeTradeDisabled       // Args: symbol
	CodeSellOnly            // Args: symbol
	CodeCloseOnly           // Args: symbol
	CodeNoQuote             // Args: symbol
	CodeStopTooClose        // Args: which stop, points now, points needed, the gap, symbol
	CodeStopWrongSide       // Args: which stop, symbol
)

// Which stop a CodeStopTooClose or CodeStopWrongSide is about.
const (
	StopLoss   = "sl"
	TakeProfit = "tp"
)

// Error is a failure as data: what went wrong, the values it went wrong with,
// and the answer underneath where there is one.
type Error struct {
	Code  Code
	Args  []string
	Cause error
}

func (e *Error) Error() string {
	out := e.Code.String()
	if len(e.Args) > 0 {
		out += " " + strings.Join(e.Args, " ")
	}
	if e.Cause != nil {
		out += ": " + e.Cause.Error()
	}
	return out
}

func (e *Error) Unwrap() error { return e.Cause }

// Errf makes an Error. The arguments are already formatted: they are values
// shown to a trader, and the wording around them belongs to whoever words it.
func Errf(code Code, cause error, args ...string) *Error {
	return &Error{Code: code, Args: args, Cause: cause}
}

// String is the code's name, for a log line: never for a panel.
func (c Code) String() string {
	if name, ok := codeNames[c]; ok {
		return name
	}
	return "mt5: unknown code"
}

var codeNames = map[Code]string{
	CodeUnknown:        "mt5: unknown",
	CodeUnsupported:    "mt5: unsupported",
	CodeNoTerminal:     "mt5: no terminal",
	CodeNoSymbol:       "mt5: no symbol",
	CodeNoTicket:       "mt5: no ticket",
	CodeNoStopsTicket:  "mt5: no ticket for stops",
	CodeNoOrderTicket:  "mt5: no ticket for order",
	CodeCloseTooMuch:   "mt5: close more than held",
	CodeWatch:          "mt5: watch failed",
	CodeSpec:           "mt5: spec failed",
	CodeAccount:        "mt5: account failed",
	CodePositions:      "mt5: positions failed",
	CodeOrders:         "mt5: orders failed",
	CodeMargin:         "mt5: margin failed",
	CodeProfit:         "mt5: profit failed",
	CodeCheck:          "mt5: check failed",
	CodeSend:           "mt5: send failed",
	CodeBadSide:        "mt5: bad side",
	CodeBadKind:        "mt5: bad kind",
	CodeBadVolume:      "mt5: bad volume",
	CodeBadCloseVolume: "mt5: bad close volume",
	CodeLoginMismatch:  "mt5: login mismatch",
	CodeLiveAccount:    "mt5: live account",
	CodeTradeDisabled:  "mt5: trading disabled",
	CodeSellOnly:       "mt5: sell only",
	CodeCloseOnly:      "mt5: close only",
	CodeNoQuote:        "mt5: no quote",
	CodeStopTooClose:   "mt5: stop too close",
	CodeStopWrongSide:  "mt5: stop on the wrong side",
}

// ErrRejected is a trade the server refused: the retcode says why, and the
// server's own comment says it in its own words. Neither is translated here.
type ErrRejected struct {
	Retcode uint32
	Comment string
	Result  Result
}

func (e *ErrRejected) Error() string {
	if e.Comment != "" {
		return fmt.Sprintf("mt5: rejected retcode %d (%s)", e.Retcode, e.Comment)
	}
	return fmt.Sprintf("mt5: rejected retcode %d", e.Retcode)
}

// RetcodeKnown is whether a trade server's code is one this package lists.
func RetcodeKnown(code uint32) bool {
	_, ok := retcodes[code]
	return ok
}

// retcodes are the trade server's codes this package knows by number. What
// each means is worded by whoever shows it.
var retcodes = map[uint32]bool{
	10004: true, 10006: true, 10007: true, 10008: true, 10009: true,
	10010: true, 10011: true, 10012: true, 10013: true, 10014: true,
	10015: true, 10016: true, 10017: true, 10018: true, 10019: true,
	10020: true, 10021: true, 10024: true, 10025: true, 10026: true,
	10027: true, 10030: true,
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
