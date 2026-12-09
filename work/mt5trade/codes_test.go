package mt5trade

import (
	"regexp"
	"strings"
	"testing"
)

// A string a trader may read must not be written here: this package is asked
// the same thing by a panel that speaks two languages, so it answers in
// neither. Its failures are Codes, and the wording is where the reading is.
// Nothing in this package says a word in any language any more, Chinese or
// otherwise: even the question of whether an account is a demo one is answered
// by the account's own TradeMode.
var readable = regexp.MustCompile("[\u4e00-\u9fff]")

// TestNoReadableStringsInErrors is the guard that keeps a bare Chinese error
// from coming back: lang's own test only sees lang.T literals, so a sentence
// handed out through err.Error() slips past it and reaches an English panel
// as Chinese.
func TestNoReadableStringsInErrors(t *testing.T) {
	for _, err := range allErrors() {
		if s := err.Error(); readable.MatchString(s) {
			t.Errorf("an error reads in Chinese: %q", s)
		}
	}
}

// TestEveryCodeHasAName keeps Code.String from falling back to "unknown" for
// a code that is really used: a log line naming nothing is worse than none.
func TestEveryCodeHasAName(t *testing.T) {
	for _, c := range allCodes() {
		if c.String() == "mt5: unknown code" {
			t.Errorf("code %d has no name", int(c))
		}
	}
}

// TestEveryCodeIsCarriedByAnError is the other half: a code nobody produces is
// a branch nothing reaches, and the panel's wording for it is dead weight.
func TestEveryCodeIsCarriedByAnError(t *testing.T) {
	carried := map[Code]bool{}
	for _, err := range allErrors() {
		if e, ok := err.(*Error); ok {
			carried[e.Code] = true
		}
	}
	for _, c := range allCodes() {
		if c == CodeUnknown {
			continue
		}
		if !carried[c] {
			t.Errorf("code %s is carried by no error", c)
		}
	}
}

// allCodes is every code this package declares.
func allCodes() []Code {
	return []Code{
		CodeUnknown, CodeUnsupported, CodeNoTerminal, CodeNoSymbol, CodeNoTicket,
		CodeNoStopsTicket, CodeNoOrderTicket, CodeCloseTooMuch,
		CodeWatch, CodeSpec, CodeAccount, CodePositions, CodeOrders, CodeMargin,
		CodeProfit, CodeCheck, CodeSend, CodeBadSide, CodeBadKind, CodeBadVolume,
		CodeBadCloseVolume, CodeLoginMismatch, CodeLiveAccount, CodeTradeDisabled,
		CodeSellOnly, CodeCloseOnly, CodeNoQuote, CodeStopTooClose, CodeStopWrongSide,
	}
}

// allErrors is one error of every kind the package hands out, with the
// arguments a real one would carry.
func allErrors() []error {
	cause := errForTest{}
	// The package's own sentinels are built here rather than named: which of
	// them exist depends on the platform this is compiled for, and the codes
	// are the same on both.
	return []error{
		Errf(CodeUnsupported, nil),
		Errf(CodeNoSymbol, nil),
		Errf(CodeNoTicket, nil),
		Errf(CodeNoStopsTicket, nil),
		Errf(CodeNoOrderTicket, nil),
		Errf(CodeCloseTooMuch, nil, "0.5", "0.44"),
		Errf(CodeNoTerminal, cause),
		Errf(CodeWatch, cause, "XAUUSD"),
		Errf(CodeSpec, cause, "XAUUSD"),
		Errf(CodeAccount, cause),
		Errf(CodePositions, cause),
		Errf(CodeOrders, cause),
		Errf(CodeMargin, cause),
		Errf(CodeProfit, cause),
		Errf(CodeCheck, cause),
		Errf(CodeSend, cause),
		Errf(CodeBadSide, nil, "hold"),
		Errf(CodeBadKind, nil, "straddle"),
		Errf(CodeBadVolume, nil, "0.001", "XAUUSD", "0.01", "0.01", "80"),
		Errf(CodeBadCloseVolume, nil, "0"),
		Errf(CodeLoginMismatch, nil, "60150934", "TradeMaxGlobal-Demo", "50152895"),
		Errf(CodeLiveAccount, nil, "50152895", "TradeMaxGlobal-Live"),
		Errf(CodeTradeDisabled, nil, "XAUUSD"),
		Errf(CodeSellOnly, nil, "XAUUSD"),
		Errf(CodeCloseOnly, nil, "XAUUSD"),
		Errf(CodeNoQuote, nil, "XAUUSD"),
		Errf(CodeStopTooClose, nil, StopLoss, "3", "10", "0.1", "XAUUSD"),
		Errf(CodeStopWrongSide, nil, TakeProfit, "XAUUSD"),
		&ErrRejected{Retcode: 10019, Comment: "No money"},
		&ErrRejected{Retcode: 10004},
	}
}

// errForTest stands in for the terminal's own answer, which is in English.
type errForTest struct{}

func (errForTest) Error() string { return "pipe closed" }

// TestArgumentsAreValuesNotSentences is what the panel words around: a
// formatting verb in an argument would end up in the middle of a sentence in
// a language this package never saw.
func TestArgumentsAreValuesNotSentences(t *testing.T) {
	for _, err := range allErrors() {
		e, ok := err.(*Error)
		if !ok {
			continue
		}
		for _, a := range e.Args {
			if strings.Contains(a, "%") {
				t.Errorf("%s carries a formatting verb in an argument: %q", e.Code, a)
			}
			// a server name may hold spaces; a sentence holds several
			if strings.Count(a, " ") > 2 {
				t.Errorf("%s carries a sentence in an argument: %q", e.Code, a)
			}
		}
	}
}
