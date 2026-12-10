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
// The lot is everything the module draws on the chart, not only a position's
// own: the orders it is waiting for, the lines that close a position when the
// price reaches them, and the two drafts an order is drawn with. A chart
// cleared for the candles is cleared of all of it, and one switch does it.
//
// None of it is a setting and none of it is the position: the lines are what
// the server holds, drawn where it holds it. Hiding them hides nothing from
// the account, changes no price, and a reload puts them back. The lines that
// close a position are not even watched through the chart: the watch reads the
// terminal itself, once a second, and fires whether the line is drawn or not.
// Hiding a line has never stopped a close.

var (
	// The pair a position carries apart from its entry: a target over the
	// price, a stop under it — and the tag the bar writes beside it. A level
	// with its label is not the pair of lines that draws an order, which
	// stands two controls away on the same bar.
	posLinesIcon    = svg("<path d='M2 8h6.2'/><path d='M9.4 5.6h4.4v4.8H9.4z' stroke-linejoin='round'/>")
	posLinesOffIcon = svg("<path d='M2 8h6.2' stroke-opacity='.5'/><path d='M9.4 5.6h4.4v4.8H9.4z' stroke-opacity='.5' stroke-linejoin='round'/><path d='M3 3.1 13 13.1'/>")
)

// togglePosLines puts everything the module draws away or brings it back, and
// lets go of a line still in the pointer's hand: a line that vanishes with the
// chart it was going to join would be put down by the next press unseen — and
// for a position's stop that press is what sends it.
func (a *application) togglePosLines() {
	s := a.mt5View()
	s.HideLines = !s.HideLines
	if !s.HideLines {
		return
	}
	// One line is in hand at a time, so all of these are empty but one. The
	// pair drawn for the next order goes back where it was taken from, the
	// way Escape puts it: turning the chart off is not a price to send.
	s.StopCarry = nil
	s.Place = mt5PosStop{}
	s.HoverPill, s.HoverStop = 0, 0
	a.mt5LineDrop()
	a.mt5ReduceLineDropCarry()
	if l := s.PendLine; l != nil {
		l.Held, l.Carry = false, mt5StopNone
	}
	if l := s.Line; l != nil && l.Placing {
		// The pair was still following the pointer. It is stood where it is
		// rather than left to jump back under the pointer when the lines
		// come back.
		l.Placing = false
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
	tip, icon := lang.T("隐藏 MT5 的所有画线（持仓、止损止盈、挂单、减仓线和全平线），减仓线和全平线照旧在后台监控"),
		posLinesIcon
	if hidden {
		tip, icon = lang.T("显示 MT5 的所有画线（持仓、止损止盈、挂单、减仓线和全平线）"), posLinesOffIcon
	}
	b := ui.ButtonBase(c.Key("mt5-poslines")).Size(28, 28).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("MT5 画线")).Tooltip(mt5KeyTip(tip, "H"))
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
