package mt5trade

import (
	"math"
	"testing"
)

// A step is a decimal someone chose, so a size is cut at that step's own last
// digit. Counting from the power of ten instead — which is what this package
// did until the sizes of a step like 0.25 were looked at — gave one decimal
// for two, and rounding 0.25 to one decimal turned it up to 0.3: a size
// neither asked for nor on the step.
func TestStepDecimalsCountsTheStepsOwnLastDigit(t *testing.T) {
	for _, c := range []struct {
		step float64
		want int
	}{
		{1, 0}, {0.1, 1}, {0.5, 1}, {0.2, 1},
		{0.01, 2}, {0.25, 2}, {0.05, 2},
		{0.025, 3}, {0.125, 3}, {0.001, 3},
		{0.0001, 4},
	} {
		if got := StepDecimals(c.step); got != c.want {
			t.Errorf("StepDecimals(%v) = %d, want %d", c.step, got, c.want)
		}
	}
}

// A size is never bigger than what was asked for, whatever the step is: that
// is the whole point of cutting it down, and it is the one property a panel
// relies on when it shows the number it is about to send.
func TestFloorVolumeNeverGoesUp(t *testing.T) {
	for _, step := range []float64{1, 0.1, 0.5, 0.25, 0.01, 0.025, 0.125, 0.001} {
		for _, v := range []float64{0.25, 0.3, 0.75, 0.9, 1, 7.2799999, 0.075, 1.5} {
			out := FloorVolume(v, step)
			if out <= 0 {
				continue
			}
			if out > v+1e-9 {
				t.Errorf("FloorVolume(%v, %v) = %v, which is more than was asked for", v, step, out)
			}
			// It is a whole number of steps, and its decimal places stop at
			// the step's own: 727 steps of 0.01 is 7.27, not 7.2700000000000005.
			if r := out / step; math.Abs(r-math.Round(r)) > 1e-9 {
				t.Errorf("FloorVolume(%v, %v) = %v, which is not on the step", v, step, out)
			}
			if d := StepDecimals(step); d > 0 {
				p := math.Pow(10, float64(d))
				if math.Abs(out*p-math.Round(out*p)) > 1e-6 {
					t.Errorf("FloorVolume(%v, %v) = %v, which has more decimals than the step", v, step, out)
				}
			}
		}
	}
}

// The three sizes a quarter-step market is actually traded at: one step, two,
// and three. Each is exactly itself.
func TestFloorVolumeKeepsAQuarterStepWhole(t *testing.T) {
	for _, c := range []struct{ v, want float64 }{
		{0.25, 0.25}, {0.5, 0.5}, {0.75, 0.75}, {0.9, 0.75}, {1.0, 1.0},
	} {
		if got := FloorVolume(c.v, 0.25); got != c.want {
			t.Errorf("FloorVolume(%v, 0.25) = %v, want %v", c.v, got, c.want)
		}
	}
}

// RoundVolume is the same cut with the market's limits laid over it: under
// the minimum is nothing to trade, over the maximum is refused rather than
// quietly cut, since a smaller size than asked would be a different trade.
func TestRoundVolumeHoldsTheMarketsLimits(t *testing.T) {
	for _, c := range []struct {
		v, step, min, max float64
		want              float64
		ok                bool
	}{
		{0.25, 0.25, 0.25, 10, 0.25, true},
		{0.75, 0.25, 0.25, 10, 0.75, true},
		{0.9, 0.25, 0.25, 10, 0.75, true},
		{0.2, 0.25, 0.25, 10, 0, false}, // under half a step is no step
		{0.075, 0.025, 0.01, 10, 0.075, true},
		{7.2799999, 0.01, 0.01, 100, 7.27, true},
		{0.009, 0.01, 0.01, 100, 0, false}, // under the minimum
		{11, 0.01, 0.01, 10, 0, false},     // over the maximum
		{0, 0.01, 0.01, 100, 0, false},
		{1, 0, 0.01, 100, 0, false},
	} {
		got, ok := RoundVolume(c.v, c.step, c.min, c.max)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("RoundVolume(%v, %v, %v, %v) = %v, %v; want %v, %v",
				c.v, c.step, c.min, c.max, got, ok, c.want, c.ok)
		}
	}
}

// A size cut for the panel and a size cut for the order are the same size:
// the panel shows the one the terminal is handed.
func TestThePanelAndTheOrderCutTheSizeTheSameWay(t *testing.T) {
	steps := []float64{0.01, 0.1, 0.25, 0.025}
	for _, step := range steps {
		for _, v := range []float64{0.013, 0.25, 0.3, 0.749, 1, 3.333} {
			sent, ok := RoundVolume(v, step, step, 100)
			if !ok {
				continue
			}
			shown := FloorVolume(v, step)
			if sent != shown {
				t.Errorf("step %v, size %v: sent %v, shown %v", step, v, sent, shown)
			}
		}
	}
}
