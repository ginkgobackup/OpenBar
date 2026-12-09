//go:build windows && amd64

package mt5trade

import (
	"errors"
	"testing"

	gomt5 "github.com/mukbeast4/go-mt5"
)

func codeOf(t *testing.T, err error) Code {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("%v (%T) is not one of this package's errors", err, err)
	}
	return e.Code
}

// What the terminal is handed for an order is worked out here and nowhere
// else: the size is cut to the market's step, a market order asks the quote
// of its own side and a filling it can actually get, and a pending one keeps
// the price and the stop-limit it was given. Every one of those is a number
// the trader would not see until the money moved.
func TestBuildSendsWhatTheOrderSays(t *testing.T) {
	sp := testSpec()
	cases := []struct {
		why  string
		req  Request
		want func(gomt5.TradeRequest) bool
	}{
		{
			why: "a market buy takes the ask, offers slippage, and asks IOC",
			req: Request{Symbol: "XAUUSD", Side: Buy, Kind: Market, Volume: 0.2},
			want: func(r gomt5.TradeRequest) bool {
				return r.Action == gomt5.TradeActionDeal && r.Type == gomt5.OrderTypeBuy &&
					r.Price == sp.Ask && r.Deviation == DefaultDeviation &&
					r.TypeFilling == gomt5.OrderFillingIOC && r.Volume == 0.2
			},
		},
		{
			why: "a market sell takes the bid",
			req: Request{Symbol: "XAUUSD", Side: Sell, Kind: Market, Volume: 0.2},
			want: func(r gomt5.TradeRequest) bool {
				return r.Type == gomt5.OrderTypeSell && r.Price == sp.Bid
			},
		},
		{
			why: "a deviation the trader typed is kept as typed",
			req: Request{Symbol: "XAUUSD", Side: Buy, Kind: Market, Volume: 0.2, Deviation: 35},
			want: func(r gomt5.TradeRequest) bool {
				return r.Deviation == 35
			},
		},
		{
			why: "a size off the step goes down to it, never up",
			req: Request{Symbol: "XAUUSD", Side: Buy, Kind: Market, Volume: 0.019},
			want: func(r gomt5.TradeRequest) bool {
				return r.Volume == 0.01
			},
		},
		{
			why: "a limit buy is pending at its own price, and is returned to the book",
			req: Request{Symbol: "XAUUSD", Side: Buy, Kind: Limit, Volume: 0.2, Price: 3800.00},
			want: func(r gomt5.TradeRequest) bool {
				return r.Action == gomt5.TradeActionPending && r.Type == gomt5.OrderTypeBuyLimit &&
					r.Price == 3800.00 && r.TypeFilling == gomt5.OrderFillingReturn
			},
		},
		{
			why: "a sell stop is a stop at its price",
			req: Request{Symbol: "XAUUSD", Side: Sell, Kind: Stop, Volume: 0.2, Price: 3750.00},
			want: func(r gomt5.TradeRequest) bool {
				return r.Type == gomt5.OrderTypeSellStop && r.Price == 3750.00
			},
		},
		{
			why: "a stop-limit carries both of its prices",
			req: Request{Symbol: "XAUUSD", Side: Buy, Kind: StopLim, Volume: 0.2, Price: 3850.00, StopLim: 3848.00},
			want: func(r gomt5.TradeRequest) bool {
				return r.Type == gomt5.OrderTypeBuyStopLimit && r.Price == 3850.00 &&
					r.StopLimit == 3848.00
			},
		},
		{
			why: "the stops a trader set go with the order",
			req: Request{Symbol: "XAUUSD", Side: Buy, Kind: Market, Volume: 0.2, SL: 3750.00, TP: 3850.00},
			want: func(r gomt5.TradeRequest) bool {
				return r.SL == 3750.00 && r.TP == 3850.00
			},
		},
	}
	for _, c := range cases {
		got, err := build(sp, c.req)
		if err != nil {
			t.Errorf("%s: refused: %v", c.why, err)
			continue
		}
		if !c.want(got) {
			t.Errorf("%s: sent %+v", c.why, got)
		}
	}
}

// The refusals are the ones a trader can act on, and each names the field it
// is about: there is no point in a round trip to be told the terminal did not
// like something the panel could have said.
func TestBuildRefusesWhatTheMarketCannotTake(t *testing.T) {
	sp := testSpec()
	cases := []struct {
		why  string
		sp   Spec
		req  Request
		want Code
	}{
		{"no market", sp, Request{Side: Buy, Kind: Market, Volume: 0.2}, CodeNoSymbol},
		{"no side", sp, Request{Symbol: "XAUUSD", Kind: Market, Volume: 0.2}, CodeBadSide},
		{"a kind this package does not know", sp, Request{Symbol: "XAUUSD", Side: Buy, Kind: Kind("straddle"), Volume: 0.2}, CodeBadKind},
		{"under the market's minimum", sp, Request{Symbol: "XAUUSD", Side: Buy, Kind: Market, Volume: 0.001}, CodeBadVolume},
		{"more than the market allows", sp, Request{Symbol: "XAUUSD", Side: Buy, Kind: Market, Volume: 500}, CodeBadVolume},
	}
	for _, c := range cases {
		if _, err := build(c.sp, c.req); err == nil {
			t.Errorf("%s: taken", c.why)
		} else if got := codeOf(t, err); got != c.want {
			t.Errorf("%s: %v, want %v", c.why, got, c.want)
		}
	}
}

// A market that takes no order says so before one is built: the panel asks
// this to dim its buttons, and the client asks it again before a write, so
// both halves of one rule have to give the same answer.
func TestCheckTradeableNamesWhatTheMarketRefuses(t *testing.T) {
	sp := testSpec()
	ok := func(mode int64) Spec { s := sp; s.TradeMode = mode; return s }
	cases := []struct {
		why  string
		sp   Spec
		side Side
		want Code
	}{
		{"trading off", ok(0), Buy, CodeTradeDisabled},
		{"long only, a buy", ok(1), Buy, CodeUnknown},
		{"long only, a sell", ok(1), Sell, CodeBuyOnly},
		{"short only, a buy", ok(2), Buy, CodeSellOnly},
		{"short only, a sell", ok(2), Sell, CodeUnknown},
		{"close only", ok(3), Buy, CodeCloseOnly},
		{"everything allowed", ok(4), Sell, CodeUnknown},
	}
	for _, c := range cases {
		err := checkTradeable(c.sp, c.side)
		if c.want == CodeUnknown {
			if err != nil {
				t.Errorf("%s: refused with %v", c.why, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: allowed", c.why)
			continue
		}
		if got := codeOf(t, err); got != c.want {
			t.Errorf("%s: %v, want %v", c.why, got, c.want)
		}
	}

	s := ok(4)
	s.Bid, s.Ask = 0, 0
	if got := codeOf(t, checkTradeable(s, Buy)); got != CodeNoQuote {
		t.Fatalf("a market with no quote gave %v, want %v", got, CodeNoQuote)
	}
}
