package main

import (
	"math"
	"strconv"
	"strings"

	"candle/lang"
	"candle/mt5trade"
)

// Sizing an order. A market's terminal record says what one tick is worth to
// one lot, in the account's own currency, so every figure here is the
// account's money: no cross rate is needed, and none is guessed.
//
// The two ways to size besides typing lots are the two a trader thinks in:
// what the stop-loss may lose, and what leverage the position runs at. Both
// cut the size down to the market's step and never up, so a size can be under
// what was asked for but never over it.

// mt5SizeMode is how the next order's size is decided.
type mt5SizeMode string

const (
	mt5FixedLots mt5SizeMode = "fixed"    // the lots typed
	mt5ByRisk    mt5SizeMode = "risk"     // what the stop-loss may lose
	mt5ByLev     mt5SizeMode = "leverage" // the leverage the position runs at
)

// mt5SizeModes are the modes in the order the menu offers them.
var mt5SizeModes = []struct {
	mode  mt5SizeMode
	label string
}{
	{mt5FixedLots, "固定手数"},
	{mt5ByRisk, "风控"},
	{mt5ByLev, "杠杆"},
}

// mt5SizeModeText is a mode as the menu names it.
func mt5SizeModeText(m mt5SizeMode) string {
	for _, o := range mt5SizeModes {
		if o.mode == m {
			return lang.T(o.label)
		}
	}
	return lang.T("固定手数")
}

// mt5StepDecimals is how many decimals the market's lot step carries: a step
// of 0.01 sizes to hundredths and one of 0.25 to hundredths too, so a floored
// size can be cut at the step's own last digit instead of the 17 a float
// leaves behind.
func mt5StepDecimals(step float64) int {
	for d := 0; d < 8; d++ {
		scaled := step * math.Pow(10, float64(d))
		if math.Abs(scaled-math.Round(scaled)) <= 1e-9 {
			return d
		}
	}
	return 8
}

// mt5LotsFloor is v cut down to the market's step, and false where that
// leaves less than the market's minimum. A size under the minimum is
// refused rather than raised to it: the minimum would spend more than the
// risk or the leverage that was asked for.
func mt5LotsFloor(v float64, sp mt5trade.Spec) (float64, bool) {
	if v <= 0 || sp.VolumeStep <= 0 {
		return 0, false
	}
	// The epsilon keeps a size a hair under a whole step — 0.29999 for a
	// step of 0.01 — from being cut to the step below it.
	lots := math.Floor(v/sp.VolumeStep+1e-9) * sp.VolumeStep
	// Multiplying whole steps back out leaves a tail the terminal would
	// refuse and the trader could not read: 727 * 0.01 is 7.2700000000000005.
	// Cut it at the step's own decimals.
	if d := mt5StepDecimals(sp.VolumeStep); d > 0 {
		p := math.Pow(10, float64(d))
		lots = math.Round(lots*p) / p
	}
	if lots+1e-9 < sp.MinVolume {
		return 0, false
	}
	if sp.MaxVolume > 0 && lots > sp.MaxVolume {
		lots = sp.MaxVolume
	}
	return lots, true
}

// mt5TickWorth is what a move of one price unit is worth to one lot, in the
// account's currency: TickValue is what one tick is worth, TickSize how big
// a tick is. 0 where the terminal has not said.
func mt5TickWorth(sp mt5trade.Spec) float64 {
	if sp.TickSize <= 0 || sp.TickValue <= 0 {
		return 0
	}
	return sp.TickValue / sp.TickSize
}

// mt5ProfitAt is what a position would make or lose were it closed at price,
// in the account's currency: how far that price is from its own opening price,
// in the direction it holds, at what a price unit is worth to its size. False
// where the terminal has not said what a tick is worth, since a figure worked
// out from a number nobody gave is worse than no figure at all.
//
// It is the price move alone. Swap and commission are the account's, not the
// chart's, and a projection that quietly left them out while claiming to be
// the whole of it would be read as a promise.
func mt5ProfitAt(sp mt5trade.Spec, p mt5trade.Position, price float64) (float64, bool) {
	worth := mt5TickWorth(sp)
	if worth <= 0 || price <= 0 || p.PriceOpen <= 0 || p.Volume <= 0 {
		return 0, false
	}
	return (price - p.PriceOpen) * direction(p.Side) * p.Volume * worth, true
}

// mt5RiskLots is the lots whose stop, stopPrice away from entry, loses
// riskPct percent of balance. False where the market cannot be sized that
// way: no stop, no tick worth, or a size under the market's minimum.
func mt5RiskLots(sp mt5trade.Spec, balance, riskPct, entry, stop float64) (float64, bool) {
	if balance <= 0 || riskPct <= 0 || riskPct > 100 {
		return 0, false
	}
	dist := math.Abs(entry - stop)
	if dist <= 0 {
		return 0, false
	}
	worth := mt5TickWorth(sp)
	if worth <= 0 {
		return 0, false
	}
	return mt5LotsFloor(balance*riskPct/100/(dist*worth), sp)
}

// mt5LeverageLots is the lots that run at lev times equity at price: the
// position's worth in the account's currency over the equity behind it.
func mt5LeverageLots(sp mt5trade.Spec, equity, lev, price float64) (float64, bool) {
	if equity <= 0 || lev <= 0 || price <= 0 {
		return 0, false
	}
	worth := mt5TickWorth(sp)
	if worth <= 0 {
		return 0, false
	}
	return mt5LotsFloor(lev*equity/(price*worth), sp)
}

// mt5Leverage is the leverage a position of lots at price runs at. 0 where
// it cannot be told.
func mt5Leverage(sp mt5trade.Spec, lots, price, equity float64) float64 {
	worth := mt5TickWorth(sp)
	if worth <= 0 || equity <= 0 || lots <= 0 || price <= 0 {
		return 0
	}
	return lots * price * worth / equity
}

// mt5LeverageText is a leverage as it is read: the account's own as 1:500,
// the one a position runs at as a multiple of the equity.
func mt5LeverageText(v float64) string {
	if v <= 0 {
		return "—"
	}
	return lang.F("%.1f 倍", v)
}

// mt5SizeNumber reads a typed number for a sizing field: empty or unreadable
// is 0, which every rule below refuses.
func mt5SizeNumber(text string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// mt5TypedPrice is the price a pending order is typed at: 0 for a market one,
// and for one whose price is not a number yet.
func mt5TypedPrice(s *mt5TradeState) float64 {
	if s.Kind == mt5trade.Market {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s.Price), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// mt5TypedStop is the stop the next order carries, 0 for none.
func mt5TypedStop(s *mt5TradeState) float64 {
	v, _ := mt5PriceField(s.SL)
	return v
}

// mt5OrderLeverageText is the leverage an order would run at, beside the
// account's own: what the position's worth is against the equity behind it.
// The account's is what the broker lends; this is what the order uses of it.
func mt5OrderLeverageText(p *mt5Pending) string {
	if p.Account.Leverage <= 0 {
		return "—"
	}
	at := p.Request.Price
	if at <= 0 {
		at = p.Spec.Ask
		if p.Spec.Bid > at {
			at = p.Spec.Bid
		}
	}
	lev := mt5Leverage(p.Spec, p.Request.Volume, at, p.Account.Equity)
	if lev <= 0 {
		return lang.F("账户 1:%d", p.Account.Leverage)
	}
	return lang.F("账户 1:%d · 这一单 %s", p.Account.Leverage, mt5LeverageText(lev))
}
