package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// The switch beside the toolbar's close puts away the line the chart draws at
// the newest close. It is the settings page's own "最新价", and it changes
// only the line: the label on the axis is where the price is read, and it
// stays whatever the switch does.

// Every one of the four settings toggles its line and keeps its label, and
// every toggle can be undone: the two entry points cannot drift apart.
func TestLastPriceToggleChangesOnlyTheLine(t *testing.T) {
	for _, c := range []struct{ from, to string }{
		{"", "value"},    // label and line -> label only
		{"value", ""},    // label only -> both back
		{"line", "none"}, // line only -> neither
		{"none", "line"}, // neither -> line only
		{"garbage", "line"},
	} {
		if got := toggleLastPriceLine(c.from); got != c.to {
			t.Fatalf("%q toggled to %q: want %q", c.from, got, c.to)
		}
	}
	for _, v := range []string{"", "value", "line", "none"} {
		if back := toggleLastPriceLine(toggleLastPriceLine(v)); back != v {
			t.Fatalf("%q did not come back: got %q", v, back)
		}
	}
	for v, want := range map[string]bool{"": true, "line": true, "value": false, "none": false} {
		if got := lastPriceLineShown(v); got != want {
			t.Fatalf("line drawn for %q: got %v, want %v", v, got, want)
		}
	}
}

// refreshIcon stays drawn elsewhere, but the MT5 bar no longer refreshes by
// hand: the switch took its room.
func TestMT5BarHidesThePriceLine(t *testing.T) {
	a, tt := mt5TestOpen(t)
	a.set.Chart.LastPrice = ""
	tt.Frame()
	tt.Frame()

	b, ok := tt.Find(lang.T("价格线"))
	if !ok {
		t.Fatalf("no price-line switch on the bar: %v", tt.Texts())
	}
	if _, ok := tt.Find(lang.T("刷新")); ok {
		t.Fatal("the bar still offers a refresh")
	}
	click := func() {
		tt.Move(b.X+b.W/2, b.Y+b.H/2)
		tt.Frame()
		tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		tt.Frame()
		tt.Frame()
	}
	shot(t, tt, "mt5-priceline-on")

	click()
	if a.set.Chart.LastPrice != "value" {
		t.Fatalf("the switch left the setting at %q: want the label alone", a.set.Chart.LastPrice)
	}
	shot(t, tt, "mt5-priceline-off")

	// The same switch brings the line back: a chart set to the widest choice
	// returns to it, and one set narrower keeps its narrower choice.
	click()
	if a.set.Chart.LastPrice != "" {
		t.Fatalf("the switch did not bring the line back: %q", a.set.Chart.LastPrice)
	}
}

// The key does the same as the switch, on any chart: the line is the chart's,
// not the broker's.
func TestPriceLineKeyTogglesTheSameThing(t *testing.T) {
	a, tt := mt5TestOpen(t)
	a.set.Chart.LastPrice = "none"
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyH)
	tt.Frame()
	tt.Frame()
	if a.set.Chart.LastPrice != "line" {
		t.Fatalf("the key left the setting at %q: want the line alone", a.set.Chart.LastPrice)
	}
}
