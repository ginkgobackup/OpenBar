package main

import (
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// A position carries up to three lines on the chart: where it was opened, and
// the stop and the target it holds at the server. Two positions is six lines,
// and the candles behind them are the ones being read. So the bar's last
// switch puts them all away at once — and leaves the pills, which are how they
// come back.
//
// The lines are not settings: they are what the server holds, drawn where it
// holds it. Hiding them hides nothing from the account, changes no price, and
// a reload puts them back.

var (
	// The pair a position carries apart from its entry: a target over the
	// price, a stop under it. Two lines say "the position's lines" where one
	// says "the chart's last price", which the settings page already has.
	posLinesIcon    = svg("<path d='M2 5.6h9'/><path d='M2 10.4h9' stroke-dasharray='2 1.7'/>")
	posLinesOffIcon = svg("<path d='M2 5.6h9' stroke-opacity='.5'/><path d='M2 10.4h9' stroke-dasharray='2 1.7' stroke-opacity='.5'/><path d='M3 3.1 13 13.1'/>")
)

// togglePosLines puts the position's lines away or brings them back, and lets
// go of a line still in the pointer's hand: a line that vanishes with the
// lines it was going to join would be put down by the next press unseen.
func (a *application) togglePosLines() {
	s := a.mt5View()
	s.HideLines = !s.HideLines
	if s.HideLines {
		s.StopCarry = nil
	}
}

// mt5PosLinesToggle sits where the toolbar's refresh stood, at the end of the
// bar beside the close. It lights in the accent only while the lines are put
// away — the state the trader changed — so the bar stays quiet at rest.
func (a *application) mt5PosLinesToggle(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	hidden := s.HideLines
	tip, icon := lang.T("隐藏持仓线和止损止盈线"), posLinesIcon
	if hidden {
		tip, icon = lang.T("显示持仓线和止损止盈线"), posLinesOffIcon
	}
	b := ui.ButtonBase(c.Key("mt5-poslines")).Size(26, 30).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("持仓线")).Tooltip(mt5KeyTip(tip, "H"))
	ink := t.Text
	switch {
	case hidden:
		b.Background(k.accent.Alpha(0.14)).Border(1, k.accent.Alpha(0.35))
		ink = k.accent
	case b.Hovered():
		b.Background(k.hover)
	}
	if b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(ink)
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
