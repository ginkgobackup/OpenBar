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
	"time"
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

// DefaultDeviation is the floor under DeviationFor: twenty points, one or two
// spreads on the markets where a point is a pip.
//
// Zero is not "no limit". It is no tolerance at all: on an instant-execution
// account the order comes back a requote (10004) the moment the price moves
// between the request and the fill, which on a moving market is most of the
// time. A slippage nobody typed should be a sane number, not the strictest
// one there is.
const DefaultDeviation = 20

// DeviationFor is the slippage a market order carries when the trader named
// none: three spreads, and never less than DefaultDeviation.
//
// A point is not the same distance on every market. Twenty points is two pips
// on EURUSD, and on an index quoted to 0.01 it is a fifth of one index point:
// a tolerance that in practice is none, so the order comes back a requote or
// a rejection the trader reads as "the panel does not work". The spread is
// the one number that is already in the market's own points and is the size
// of the move that produces those requotes, which is why the tolerance is
// measured in spreads rather than in a constant.
func DeviationFor(sp Spec) int {
	d := sp.SpreadPoints * 3
	if d < DefaultDeviation {
		return DefaultDeviation
	}
	return d
}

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
	Deviation int     // the most the fill may differ, in points; 0 for DefaultDeviation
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

// Frozen is why a price may not be set or moved to right now.
//
// FreezeLevel is the band around the quote inside which the market takes no
// trade operation at all: a stop or a pending price that close is not merely
// "too tight", it is a change the server refuses with 10029 while the terminal
// draws nothing to say so. ref is the price the operation is measured from —
// the side of the quote that would close the position, or the side a pending
// order of that direction is priced against. A market that publishes no
// freeze distance, or a price of nought (one being taken away), is never
// frozen.
func (s Spec) Frozen(ref, price float64) error {
	if s.FreezeLevel <= 0 || s.Point <= 0 || ref <= 0 || price <= 0 {
		return nil
	}
	dist := math.Abs(price-ref) / s.Point
	if dist >= float64(s.FreezeLevel) {
		return nil
	}
	return Errf(CodeFrozen, nil, strconv.Itoa(s.FreezeLevel), trimFloat(math.Floor(dist)))
}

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
//
// A check answers with 0 for a request it would take, not with the 10009 a
// send answers with: the trade server numbers a dry run in its own dialect,
// where nought is "no complaint". Reading a good check as a refusal would
// hold back every order the panel ever sent.
func (r *CheckResult) OK() bool {
	return r.Retcode == 0 || r.Retcode == RetcodePlaced || r.Retcode == RetcodeDone
}

// A Write is one attempt to change an account, as it happened: what was sent,
// to which login, and what came back. The package does not write it anywhere —
// a library that opens files behind a caller's back is a library that fills a
// disk — it hands it to Audit, and the application says where it goes.
type Write struct {
	At       time.Time
	Terminal string // the window title the order went to
	Login    int64  // the account the terminal was serving
	Server   string
	Demo     bool
	Op       string // "open", "close", "stops", "pending", "modify", "cancel"

	Symbol    string
	Volume    float64
	Price     float64
	SL, TP    float64
	Deviation int // points, as sent
	Position  int64
	Order     int64 // the pending order a modify or a cancel names
	Comment   string

	// The answer. Retcode is 0 when the call never reached the trade server,
	// which is not the same as a server that said nothing: Err says which.
	Retcode uint32
	Deal    int64
	Ticket  int64
	Filled  float64
	Fill    float64
	Err     string
	Took    time.Duration
}

// AuditFunc is told about every write a Client makes, after it is answered.
type AuditFunc func(Write)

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
	// Demo is whether the server calls this a demo login. Its own TradeMode
	// is the answer, which is the one a broker cannot get wrong by naming a
	// live server after a demo one.
	Demo bool
}

// AccountKey names an account across brokers. A login number alone is not
// one: two brokers hand out the same number, and a set of numbers would let
// the second broker's real account be traded on the first one's answer.
func AccountKey(login int64, server string) string {
	return strconv.FormatInt(login, 10) + "@" + strings.ToLower(strings.TrimSpace(server))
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

// OK is whether the server took the whole of the order.
func (r Result) OK() bool { return r.Retcode == RetcodePlaced || r.Retcode == RetcodeDone }

// Partial is whether the server took part of it: a deal went through, the
// money moved, and what is left is still open. Treated as a failure this is
// the worst of both answers — the panel says nothing happened while the
// position it was asked to close is still there, smaller, and the request is
// repeated a few seconds later against a size that no longer exists.
func (r Result) Partial() bool { return r.Retcode == RetcodePartial }

// Filled is how much of a write actually went through, and whether that was
// part of what was asked.
//
// The retcode says whether the order was taken whole, and the volume says how
// much of it there was. A DONE is the whole of it even where the volume it
// echoes back is nought — the volume of a result is not always the volume that
// moved, and the two fields are not the same one — so the volume is read only
// where the server says it took part. Read the other way round, a close that
// went through looks like one that never happened: the panel tells the trader
// the position is still open and the line sends it again.
func (r Result) Filled(asked float64) (float64, bool) {
	if !r.Partial() {
		return asked, false
	}
	got := math.Min(math.Max(r.Volume, 0), asked)
	return got, got+1e-9 < asked
}

// Placed, Done and Partial are the answers that mean something happened: an
// order accepted, a deal done, and a deal done for part of the size.
const (
	RetcodePlaced  uint32 = 10009
	RetcodeDone    uint32 = 10008
	RetcodePartial uint32 = 10010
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
	CodeNoOrderTicket       // the pending order to take off carries no ticket
	CodeCloseTooMuch        // Args: the lots asked for, the lots held
	CodeWatch               // Args: symbol. Cause: the terminal's answer
	CodeSpec                // Args: symbol. Cause: the terminal's answer
	CodeAccount             // Cause: the terminal's answer
	CodePositions           // Cause: the terminal's answer
	CodeOrders              // Cause: the terminal's answer
	CodeCheck               // Cause: the terminal's answer
	CodeSend                // Cause: the terminal's answer
	CodeBadSide             // Args: the side as typed
	CodeBadKind             // Args: the kind as typed
	CodeBadVolume           // Args: volume, symbol, min, step, max
	CodeBadCloseVolume      // Args: volume
	CodeLoginMismatch       // Args: the login found, its server, the login wanted
	CodeLiveAccount         // Args: the login found, its server
	CodeSendUnknown         // Cause: the timeout. The order may be resting on the server
	CodeTradeDisabled       // Args: symbol
	CodeBuyOnly             // Args: symbol
	CodeSellOnly            // Args: symbol
	CodeCloseOnly           // Args: symbol
	CodeNoQuote             // Args: symbol
	CodeFrozen              // Args: the freeze distance, the distance found, both in points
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
	CodeCheck:          "mt5: check failed",
	CodeSend:           "mt5: send failed",
	CodeBadSide:        "mt5: bad side",
	CodeBadKind:        "mt5: bad kind",
	CodeBadVolume:      "mt5: bad volume",
	CodeBadCloseVolume: "mt5: bad close volume",
	CodeLoginMismatch:  "mt5: login mismatch",
	CodeLiveAccount:    "mt5: live account",
	CodeSendUnknown:    "mt5: send unknown",
	CodeTradeDisabled:  "mt5: trading disabled",
	CodeBuyOnly:        "mt5: buy only",
	CodeSellOnly:       "mt5: sell only",
	CodeCloseOnly:      "mt5: close only",
	CodeNoQuote:        "mt5: no quote",
	CodeFrozen:         "mt5: price frozen",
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
	10027: true, 10030: true, 10031: true, 10032: true, 10035: true,
	// The codes a real account answers with and a demo one rarely does: a
	// position that was closed under the request, a close of a size the
	// server will not take, an account that only closes, one that closes the
	// oldest first, and one where an opposite position may not stand. Each
	// used to read as "unknown error", which says nothing about what to do.
	10036: true, 10038: true, 10044: true, 10045: true, 10046: true,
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
	out := FloorVolume(v, step)
	if out <= 0 || out < minVol || (maxVol > 0 && out > maxVol) {
		return 0, false
	}
	return out, true
}

// FloorVolume takes v down to the market's step and does nothing else: no
// minimum, no maximum. This is the one place the step is applied, so a size
// the panel works out and a size it sends are cut the same way — the rule was
// written four times in this tree and drifted: one copy counted a step of
// 0.25 as a single decimal, and rounding 0.25 to one decimal turned a size up
// to 0.3, which is neither the size asked for nor on the step.
func FloorVolume(v, step float64) float64 {
	if !(v > 0) || !(step > 0) {
		return 0
	}
	// The step is a price-like decimal, so the division is done on whole
	// steps to keep 0.01 from becoming 0.009999999999999998.
	n := math.Floor(v/step + 1e-9)
	out := n * step
	// Multiplying whole steps back out leaves a tail the terminal would
	// refuse and the trader could not read: 727 * 0.01 is 7.2700000000000005.
	// Cut it at the step's own decimals — the length of the step as written,
	// not its power of ten.
	if d := StepDecimals(step); d > 0 {
		p := math.Pow(10, float64(d))
		out = math.Round(out*p) / p
	}
	return out
}

// StepDecimals is how many decimals the market's lot step carries: 2 for 0.01
// and also for 0.25, 3 for 0.025. A step is a decimal someone chose, so its
// own last digit is where the size stops — not the power of ten below it,
// which is one short as soon as the step is not 1, 2 or 5 times one.
func StepDecimals(step float64) int {
	for d := 0; d < 8; d++ {
		scaled := step * math.Pow(10, float64(d))
		if math.Abs(scaled-math.Round(scaled)) <= 1e-9 {
			return d
		}
	}
	return 8
}

// trimFloat is v with the shortest decimals that read back as v.
func trimFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Num is a size or a price with the shortest decimals that read back as it:
// 0.01 rather than 0.010000000000000002, 80 rather than 80.000000.
func Num(v float64) string { return trimFloat(v) }
