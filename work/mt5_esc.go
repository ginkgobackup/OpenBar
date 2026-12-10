package main

import "github.com/egoist/mygo/ui"

// mt5Escapes lets go of whatever line the pointer has, and sends nothing.
//
// Escape is not a key onto the toolbar: it is the way out of a gesture that is
// already under way, and for a position's own stop — whose press sends — the
// only one. One line is in hand at a time — each takes the pointer only when
// the others are empty-handed — so one Escape is enough: the position's own
// stop, then the pair drawn for the next order, then the line that closes a
// position.
func (a *application) mt5Escapes(c *ui.Context) {
	s := a.mt5View()
	if a.modalOpen() || a.typing() || !a.mt5ChartVisible() {
		return
	}
	// A confirmation is already asking: Escape belongs to it, and must not
	// replace what it is asking about.
	if s.Pending != nil {
		return
	}
	switch {
	case s.StopCarry != nil:
		c.OnShortcut(0, ui.KeyEscape, func() { a.afterBuild(a.mt5StopDrop) })
	case s.Line != nil && s.Line.Placing:
		// A pair still following the pointer has not been stood anywhere:
		// there is nothing to put back, so Escape takes it away.
		c.OnShortcut(0, ui.KeyEscape, func() { a.afterBuild(a.mt5LineCancel) })
	case s.Line != nil && (s.Line.carried() || s.Line.Dropped):
		c.OnShortcut(0, ui.KeyEscape, func() { a.afterBuild(a.mt5LineDrop) })
	case s.Reduce.Carry != nil:
		c.OnShortcut(0, ui.KeyEscape, func() { a.afterBuild(a.mt5ReduceLineDropCarry) })
	}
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
