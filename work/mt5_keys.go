package main

import (
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The keys of the MT5 order toolbar's own entries, and nothing else: the
// typed order's two sides, the lines that stand for an order, and the send
// for a pair of lines already drawn.
//
// Which keys: a bare letter opens the symbol search and Alt+letter opens a
// panel, so neither can be an order. Ctrl is what is left — K, T, Z, Y, C, V
// and the zoom keys are taken, B, S, L and Enter are not. B and S read as buy
// and sell, L as the lines, Enter as the send for what the lines stand for.
//
// A key is easier to hit than a button, so every one of these asks first: the
// order goes to the confirmation and waits there, whatever the panel's own
// "ask before sending" switch says. Only the lines, which send nothing, act
// at once.
func (a *application) mt5Shortcuts(c *ui.Context) {
	s := a.mt5View()
	if a.modalOpen() || a.typing() || !a.mt5ChartVisible() {
		return
	}
	// A confirmation is already asking: a second key must not replace what
	// it is asking about.
	if s.Pending != nil {
		return
	}
	// A line in the pointer's hand is let go with Escape: a press is what puts
	// it down, and for a position's stop that press also sends it, so there
	// has to be a way out that sends nothing. One line is in hand at a time —
	// each takes the pointer only when the others are empty-handed — so one
	// Escape is enough: the position's own stop, then the pair drawn for the
	// next order, then the line that closes a position.
	switch {
	case s.StopCarry != nil:
		c.OnShortcut(0, ui.KeyEscape, func() { a.afterBuild(a.mt5StopDrop) })
	case s.Line != nil && s.Line.carried():
		c.OnShortcut(0, ui.KeyEscape, func() { a.afterBuild(a.mt5LineDrop) })
	case s.Reduce.Carry != nil:
		c.OnShortcut(0, ui.KeyEscape, func() { a.afterBuild(a.mt5ReduceLineDropCarry) })
	}
	if s.Line == nil {
		c.OnWindowShortcut(ui.Cmd, ui.KeyB, func() {
			a.afterBuild(func() { a.mt5KeyOrder(mt5trade.Buy) })
		})
		c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() {
			a.afterBuild(func() { a.mt5KeyOrder(mt5trade.Sell) })
		})
		if s.PendLine != nil {
			// The draft is the only thing on the chart that stands for an
			// order: one key sends what its line says.
			c.OnWindowShortcut(ui.Cmd, ui.KeyEnter, func() {
				a.afterBuild(a.reviewMT5PendLine)
			})
		}
	} else {
		// The side of a drawn order is the stop's, not a key's: one key
		// sends what the two lines stand for.
		c.OnWindowShortcut(ui.Cmd, ui.KeyEnter, func() {
			a.afterBuild(a.mt5KeyLineOrder)
		})
	}
	c.OnWindowShortcut(ui.Cmd, ui.KeyL, func() {
		a.afterBuild(a.toggleMT5LineOrder)
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyP, func() {
		a.afterBuild(a.toggleMT5PendLine)
	})
	// A draft line in the pointer's hand is let go with Escape: a press is
	// what puts it down, and putting nothing down is what cancels it. The
	// line itself stays until the tag's ✕ takes it off.
	if s.PendLine != nil && s.PendLine.holding() {
		c.OnShortcut(0, ui.KeyEscape, func() {
			a.afterBuild(func() {
				l := a.mt5View().PendLine
				l.Held, l.Carry = false, mt5StopNone
			})
		})
	}
}

// mt5KeyOrder is the typed order a key asked for. It is reviewMT5Entry
// without the last step: the confirmation is always shown, so that a key
// pressed by accident costs a dialog and not a position.
func (a *application) mt5KeyOrder(side mt5trade.Side) {
	s := a.mt5View()
	if !a.mt5CanWrite() {
		return
	}
	req, err := a.mt5Request(side)
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	// A key sends the same size a button does, so it is written down the same
	// way: the next order opens on the figure this one was sent at.
	a.mt5NameSentSize(req)
	a.mt5RememberSize()
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
}

// mt5KeyLineOrder is reviewMT5LineOrder for a key, and as ask-first as
// mt5KeyOrder: a pair of lines still following the pointer, or one still
// carried, is not yet the price the trader means.
func (a *application) mt5KeyLineOrder() {
	s := a.mt5View()
	if s.Line == nil {
		return
	}
	switch {
	case s.Line.Placing:
		s.Message = lang.T("先在图表上点击一下，把两条线落定")
		return
	case s.Line.carried():
		s.Message = lang.T("先点一下图表，把这条线放下")
		return
	}
	if !a.mt5CanWrite() {
		return
	}
	req, err := a.mt5LineOrderRequest()
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec, Note: mt5LineOrderNote(s.Spec, req.Side)}
}

// mt5KeyTip says which key does what a button does, for a tooltip that says
// it in words already. cmdKey is the platform's own spelling of the modifier.
func mt5KeyTip(tip, key string) string {
	if tip == "" {
		return cmdKey + key
	}
	return tip + " · " + cmdKey + key
}
