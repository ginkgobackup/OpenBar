//go:build windows && amd64

package mt5trade

import (
	"testing"

	gomt5 "github.com/mukbeast4/go-mt5"
)

func testSpec() Spec {
	return Spec{
		Symbol: "XAUUSD", Digits: 2, Point: 0.01,
		MinVolume: 0.01, MaxVolume: 80, VolumeStep: 0.01,
		Bid: 3782.55, Ask: 3782.86, FillingMode: 2, TradeMode: 4,
	}
}

// A part of a position is shut by ticket, at the market's own step, and never
// more than the position holds: the three things a trader asking to cut a
// position down is actually asking for.
func TestPartVolumeIsTheStepAndNeverMoreThanHeld(t *testing.T) {
	sp := testSpec()
	for _, c := range []struct {
		asked, want float64
	}{
		{0.44, 0.44}, {0.1, 0.1}, {0.444, 0.44}, {0.01, 0.01},
	} {
		got, err := partVolume(sp, 0.44, c.asked)
		if err != nil {
			t.Fatalf("closing %v of 0.44: %v", c.asked, err)
		}
		if got != c.want {
			t.Fatalf("closing %v of 0.44 shut %v, want %v", c.asked, got, c.want)
		}
	}
	if _, err := partVolume(sp, 0.44, 0.5); err == nil {
		t.Fatal("closing more than the position holds was allowed")
	} else if e, ok := err.(*Error); !ok || e.Code != CodeCloseTooMuch {
		t.Fatalf("closing more than held: %v", err)
	}
	if _, err := partVolume(sp, 0.44, 0.001); err == nil {
		t.Fatal("closing less than the market's smallest lot was allowed")
	} else if e, ok := err.(*Error); !ok || e.Code != CodeBadCloseVolume {
		t.Fatalf("closing below the smallest lot: %v", err)
	}
	if _, err := partVolume(sp, 0.44, 0); err == nil {
		t.Fatal("closing nothing was allowed")
	}
}

// The closing deal is the opposite side of the position it shuts, names it by
// ticket, and asks for the lots it was given: a full close is the same request
// with all of them.
func TestClosePartRequestOffsetsThePositionItNames(t *testing.T) {
	sp := testSpec()
	long := Position{Ticket: 776215821, Symbol: "XAUUSD", Side: Buy, Volume: 0.44}
	req, err := closePartRequest(long, sp, 20, 0.1)
	if err != nil {
		t.Fatal(err)
	}
	if req.Action != gomt5.TradeActionDeal || req.Position != long.Ticket {
		t.Fatalf("action %v, position %d", req.Action, req.Position)
	}
	if req.Type != gomt5.OrderTypeSell || req.Price != sp.Bid {
		t.Fatalf("a long is shut by a sell at the bid: type %v, price %v", req.Type, req.Price)
	}
	if req.Volume != 0.1 {
		t.Fatalf("volume %v, want the part asked for", req.Volume)
	}
	short := Position{Ticket: 765468805, Symbol: "XAUUSD", Side: Sell, Volume: 0.49}
	req, err = closePartRequest(short, sp, 20, 0.2)
	if err != nil {
		t.Fatal(err)
	}
	if req.Type != gomt5.OrderTypeBuy || req.Price != sp.Ask {
		t.Fatalf("a short is shut by a buy at the ask: type %v, price %v", req.Type, req.Price)
	}
	if _, err := closePartRequest(Position{Symbol: "XAUUSD", Side: Buy, Volume: 1}, sp, 0, 0.1); err == nil {
		t.Fatal("a position without a ticket was shut")
	}
	if _, err := closePartRequest(Position{Ticket: 1, Side: Buy, Volume: 1}, sp, 0, 0.1); err == nil {
		t.Fatal("a position without a market was shut")
	}
	// Close is the same request with every lot of the position.
	full, err := closeRequest(long, sp, 20)
	if err != nil {
		t.Fatal(err)
	}
	if full.Volume != long.Volume || full.Position != long.Ticket {
		t.Fatalf("a full close asks for %v of #%d", full.Volume, full.Position)
	}
}

// Every pending kind on both sides has a type of its own, and nothing else
// has one: the server reads the type, and a wrong one is a different order.
func TestPendingTypeCoversEveryKindAndSide(t *testing.T) {
	for _, c := range []struct {
		kind Kind
		buy  bool
		want gomt5.OrderType
	}{
		{Limit, true, gomt5.OrderTypeBuyLimit},
		{Limit, false, gomt5.OrderTypeSellLimit},
		{Stop, true, gomt5.OrderTypeBuyStop},
		{Stop, false, gomt5.OrderTypeSellStop},
		{StopLim, true, gomt5.OrderTypeBuyStopLimit},
		{StopLim, false, gomt5.OrderTypeSellStopLimit},
	} {
		got, ok := pendingType(c.buy, c.kind)
		if !ok || got != c.want {
			t.Fatalf("%s buy=%v is type %v (ok %v), want %v", c.kind, c.buy, got, ok, c.want)
		}
	}
	for _, kind := range []Kind{Market, "", "straddle"} {
		if _, ok := pendingType(true, kind); ok {
			t.Fatalf("%q is taken for a pending order", kind)
		}
	}
}

// A cancel is one action, one ticket and the market the order stands in: the
// server reads the ticket, and a request without one names no order at all.
func TestRemoveRequestNamesTheOrderAndItsMarket(t *testing.T) {
	o := Order{Ticket: 900112233, Symbol: "XAUUSD", Side: Buy, Kind: Limit, Price: 3790}
	req, err := removeRequest(o)
	if err != nil {
		t.Fatal(err)
	}
	if req.Action != gomt5.TradeActionRemove || req.Order != o.Ticket || req.Symbol != o.Symbol {
		t.Fatalf("action %v, order %d, symbol %q", req.Action, req.Order, req.Symbol)
	}
	if req.Volume != 0 || req.Price != 0 {
		t.Fatalf("a cancel carried a size or a price: %+v", req)
	}
	for _, bad := range []Order{
		{Symbol: "XAUUSD", Kind: Limit},
		{Ticket: 1, Kind: Limit},
	} {
		if _, err := removeRequest(bad); err == nil {
			t.Fatalf("an order without what a cancel needs was taken off: %+v", bad)
		} else if e, ok := err.(*Error); !ok || (e.Code != CodeNoOrderTicket && e.Code != CodeNoSymbol) {
			t.Fatalf("an order without what a cancel needs: %v", err)
		}
	}
}

// A modify is the whole order as it will stand: the price it already has
// unless another is given, the stop-limit it carries, and the two protective
// prices exactly as the caller gives them — nought included, since nought is
// how one is taken away.
func TestModifyRequestSendsTheWholeOrder(t *testing.T) {
	o := Order{Ticket: 900112233, Symbol: "XAUUSD", Side: Sell, Kind: Limit,
		Volume: 0.2, Price: 3800.00, StopLim: 0, SL: 3820.00, TP: 3760.00}
	req, err := modifyRequest(o, 0, 3825.00, 0)
	if err != nil {
		t.Fatal(err)
	}
	if req.Action != gomt5.TradeActionModify || req.Order != o.Ticket || req.Symbol != o.Symbol {
		t.Fatalf("action %v, order %d, symbol %q", req.Action, req.Order, req.Symbol)
	}
	if req.Price != o.Price || req.StopLimit != o.StopLim {
		t.Fatalf("what was not changing did: price %v, stoplimit %v", req.Price, req.StopLimit)
	}
	if req.SL != 3825.00 {
		t.Fatalf("the new stop is %v, want 3825", req.SL)
	}
	if req.TP != 0 {
		t.Fatalf("the target was not cleared: %v", req.TP)
	}
	if req.Type != gomt5.OrderTypeSellLimit {
		t.Fatalf("type %v, want the order's own", req.Type)
	}
	// A stop-limit's limit price is the order's own: it is not the price.
	sl := Order{Ticket: 2, Symbol: "XAUUSD", Side: Buy, Kind: StopLim, Price: 3900, StopLim: 3895}
	req, err = modifyRequest(sl, 3910, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if req.Price != 3910 || req.StopLimit != 3895 || req.Type != gomt5.OrderTypeBuyStopLimit {
		t.Fatalf("price %v, stoplimit %v, type %v", req.Price, req.StopLimit, req.Type)
	}
	for _, bad := range []Order{
		{Symbol: "XAUUSD", Side: Buy, Kind: Limit, Price: 1},
		{Ticket: 1, Side: Buy, Kind: Limit, Price: 1},
		{Ticket: 1, Symbol: "XAUUSD", Side: Buy, Kind: Market, Price: 1},
	} {
		if _, err := modifyRequest(bad, 0, 0, 0); err == nil {
			t.Fatalf("an order without what a modify needs was modified: %+v", bad)
		}
	}
}
