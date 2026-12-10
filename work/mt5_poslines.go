package main

import (
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// A position is drawn on the chart as three lines and a pill: where it was
// opened, the stop and the target it holds at the server, and the row that
// names it. Two positions is six lines and two rows, and the candles behind
// them are the ones being read. So the bar's last switch puts the lot away at
// once, and the switch itself is what brings them back.
//
// None of it is a setting and none of it is the position: the lines are what
// the server holds, drawn where it holds it. Hiding them hides nothing from
// the account, changes no price, and a reload puts them back.

var (
	// The pair a position carries apart from its entry: a target over the
	// price, a stop under it — and the tag the bar writes beside it. A level
	// with its label is not the pair of lines that draws an order, which
	// stands two controls away on the same bar.
	posLinesIcon    = svg("<path d='M2 8h6.2'/><path d='M9.4 5.6h4.4v4.8H9.4z' stroke-linejoin='round'/>")
	posLinesOffIcon = svg("<path d='M2 8h6.2' stroke-opacity='.5'/><path d='M9.4 5.6h4.4v4.8H9.4z' stroke-opacity='.5' stroke-linejoin='round'/><path d='M3 3.1 13 13.1'/>")
)

// togglePosLines puts everything a position draws away or brings it back, and
// lets go of a line still in the pointer's hand: a line that vanishes with the
// chart it was going to join would be put down by the next press unseen.
func (a *application) togglePosLines() {
	s := a.mt5View()
	s.HideLines = !s.HideLines
	if s.HideLines {
		s.StopCarry = nil
		s.Place = mt5PosStop{}
		s.HoverPill, s.HoverStop = 0, 0
	}
}

// mt5PosLinesToggle sits where the toolbar's refresh stood, at the end of the
// bar beside the close. It lights in the accent only while the chart is put
// back to its candles — the state the trader changed — so the bar stays quiet
// at rest. It is the one handle left on such a chart, which is why it is here
// on the bar and not among what it hides.
func (a *application) mt5PosLinesToggle(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	hidden := s.HideLines
	tip, icon := lang.T("隐藏持仓线、止损止盈线和信息条"), posLinesIcon
	if hidden {
		tip, icon = lang.T("显示持仓线、止损止盈线和信息条"), posLinesOffIcon
	}
	b := ui.ButtonBase(c.Key("mt5-poslines")).Size(28, 28).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("持仓线")).Tooltip(mt5KeyTip(tip, "H"))
	ink := t.TextMuted
	switch {
	case hidden:
		b.Background(k.accent.Alpha(0.14)).Border(1, k.accent.Alpha(0.4))
		ink = k.accent
	case b.Hovered():
		b.Background(k.hover)
		ink = t.Text
	}
	if b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(ink)
	}).Clicked() {
		a.afterBuild(a.togglePosLines)
	}
}

// posLinesShortcut is the switch's key. It answers on MT5 charts only, where
// there is a position to have lines, and stays out of the way of a dialog, of
// text being typed, and of a drawing being made or moved.
func (a *application) posLinesShortcut(c *ui.Context) {
	if a.modalOpen() || a.typing() || a.sel != 0 || a.creating != nil || a.drag != dragNone || !a.mt5ChartVisible() {
		return
	}
	c.OnWindowShortcut(ui.Cmd, ui.KeyH, func() { a.afterBuild(a.togglePosLines) })
}
