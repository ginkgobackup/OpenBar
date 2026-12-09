package main

import (
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// The chart draws one line across the plot at the newest close, and its
// price on the axis beside it. On a chart with a position that line runs
// through the trader's own stops and reads as one of them, so the toolbar
// offers a switch to put it away -- the label on the axis stays, which is
// where the price is read.
//
// It is the same setting the settings page calls "最新价", and it changes
// only the line: "" (label and line) and "value" (label only) are one pair,
// "line" and "none" the other. A chart already set to one of the narrower
// choices stays narrow when the switch brings the line back.
var (
	// A line and the block its price sits in, so the icon says which line it
	// puts away rather than "show something". The block is solid and the line
	// is not dashed: at sixteen pixels a dash blurs into a hyphen, and the
	// block then reads as a full stop after it.
	priceLineIcon    = svg("<path d='M1.8 8h7.7'/><rect x='10' y='5.5' width='3.6' height='5' rx='1' fill='currentColor' stroke='none'/>")
	priceLineOffIcon = svg("<path d='M1.8 8h7.7' stroke-opacity='.5'/><rect x='10' y='5.5' width='3.6' height='5' rx='1' fill='currentColor' stroke='none' fill-opacity='.5'/><path d='M2.9 2.9 13.1 13.1'/>")
)

// lastPriceLineShown is whether the chart draws the line for a "最新价"
// setting: "" and "line" do, "value" and "none" do not.
func lastPriceLineShown(v string) bool {
	return v == "" || v == "line"
}

// toggleLastPriceLine flips only the line of the setting and keeps whether
// the label is shown. Anything but the four known values is taken as "none",
// the one with neither, so a setting hand-edited into something else cannot
// make the switch do nothing.
func toggleLastPriceLine(v string) string {
	switch v {
	case "":
		return "value"
	case "value":
		return ""
	case "line":
		return "none"
	}
	return "line"
}

// togglePriceLine is the switch's action, and the key's.
func (a *application) togglePriceLine() {
	st := &a.set.Chart
	st.LastPrice = toggleLastPriceLine(st.LastPrice)
}

// mt5PriceLineToggle sits where the toolbar's refresh stood. It lights in the
// accent only when the line is hidden -- the state the trader changed -- so
// the default toolbar stays as quiet as its neighbours.
func (a *application) mt5PriceLineToggle(c *ui.Context, t *ui.Theme, k palette) {
	st := &a.set.Chart
	on := lastPriceLineShown(st.LastPrice)
	tip, icon := lang.T("隐藏价格线"), priceLineIcon
	if !on {
		tip, icon = lang.T("显示价格线"), priceLineOffIcon
	}
	b := ui.ButtonBase(c.Key("mt5-priceline")).Size(26, 30).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("价格线")).Tooltip(mt5KeyTip(tip, "H"))
	// The icon reads at the weight of the ✕ beside it at rest: a switch that
	// looks disabled until it is pressed is a switch nobody presses.
	ink := t.Text
	switch {
	case !on:
		b.Background(k.accent.Alpha(0.14)).Border(1, k.accent.Alpha(0.35))
		ink = k.accent
	case b.Hovered():
		b.Background(k.hover)
	}
	if b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(ink)
	}).Clicked() {
		a.afterBuild(a.togglePriceLine)
	}
}

// priceLineShortcut is the switch's key, on every chart: the line is the
// chart's, not the broker's, so it answers where an MT5 bar is not drawn.
// It stays out of the way of a dialog, of text being typed, and of a drawing
// being made or moved.
func (a *application) priceLineShortcut(c *ui.Context) {
	if a.modalOpen() || a.typing() || a.sel != 0 || a.creating != nil || a.drag != dragNone {
		return
	}
	c.OnWindowShortcut(ui.Cmd, ui.KeyH, func() { a.afterBuild(a.togglePriceLine) })
}
