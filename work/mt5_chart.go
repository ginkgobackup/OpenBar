package main

import (
	"fmt"
	"math"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5Level is one open position drawn on the chart: the price it was opened
// at, and where its tag sits. A hedging account holds several in one market
// at once, so each carries its ticket: which of them a close shuts is the
// whole of what a trader is choosing.
type mt5Level struct {
	Key    string
	Ticket int64
	Price  float64
	Y      float32
	Pos    mt5trade.Position

	// Off is where the line is when the price it sits at is not on the
	// chart: -1 above the pane, 1 below it, 0 drawn across it. A position
	// opened far from the price on screen has no line to show, and its tag
	// says which way it lies rather than leaving a tag with nothing under it.
	Off int

	// Revision is when the positions were read, so that a tag is never drawn
	// where a line no longer is.
	Revision int64
}

// mt5TagHolds is whether a tag may be drawn for a level. The tags are laid
// out from the lines as the last frame drew them, and the panel re-reads the
// terminal on its own every second: a read that lands between two frames must
// not cost the tags a frame. What the gate is for is a position that is gone
// — closed, or the panel bound to another terminal — so it asks that, and
// nothing else. A gate on the read's own timestamp blanked every tag once a
// second, which is a tag nobody can read or click.
func (a *application) mt5TagHolds(lv mt5Level) bool {
	if lv.Price <= 0 {
		return false
	}
	for _, p := range a.mt5Positions() {
		if p.Ticket == lv.Ticket {
			return p.Symbol == lv.Pos.Symbol && p.PriceOpen > 0
		}
	}
	return false
}

// mt5ChartVisible is whether this chart is one the MT5 panel trades: the
// panel is on, this is the cell the bar stands on, and the market is the
// terminal's. Nothing is drawn anywhere else: an exchange's chart has no MT5
// positions, and a replay's bars are not the terminal's.
func (a *application) mt5ChartVisible() bool {
	s := a.mt5View()
	if !s.On || a.cell != a.mt5BarCell() || a.replay.active || a.replay.picking {
		return false
	}
	_, ok := mt5SymbolOf(a.symbol)
	return ok
}

// mt5PaintStamp is what the chart compares to know whether the trade's lines
// on it are the trade's: the count of writes to the state, and nothing on a
// chart the panel does not draw on. A chart that draws none of it must not
// lose its canvas to a read of the terminal.
func (a *application) mt5PaintStamp() int64 {
	s := a.mt5View()
	if !s.On || a.cell != a.mt5BarCell() {
		return 0
	}
	return s.Drawn
}

// mt5FollowsPaint makes a place on the chart one an element moves to without
// being built for it: place is read against the paint's own revision, so the
// element is given a new place every time the paint writes a new one.
//
// A style given a plain function runs it once, when the element is made: a
// style that read only the state would be a place frozen at the build. Read
// through a signal it runs again on each write of it, which is what the paint
// does — so a tag whose build waits for the hand (mt5HoldsBump) still follows
// its line, and the hand that is on it keeps the buttons it reached for.
func (a *application) mt5FollowsPaint(place func() float32) func() float32 {
	return func() float32 {
		if a.mt5Places != nil {
			a.mt5Places.Get()
		}
		return place()
	}
}

// mt5FollowsPaintDelta is mt5FollowsPaint for a row that follows its line by a
// pose rather than by being laid out again: was is where the layout put it, and
// what comes back is how far the paint moves it from there.
//
// A row moved by a layout write is a row measured again, and everything in it
// with it: the buttons are laid out anew under the hand that reached for one,
// and the pointer is read against a box that has moved. A pose is the paint's
// (mt5PanelDrag says the same of the panel): it repaints the row where it
// stands and lays out nothing. The same delta is what the pointer box is
// recorded with, since a painted box is the laid-out one moved by the pose.
func (a *application) mt5FollowsPaintDelta(place func() float32, was float32) func() float32 {
	now := a.mt5FollowsPaint(place)
	return func() float32 { return now() - was }
}

func (a *application) mt5Levels() []mt5Level {
	code, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return nil
	}
	s := a.mt5View()
	out := make([]mt5Level, 0, len(s.Positions))
	for _, p := range a.mt5Positions() {
		// The panel reads positions for the market it was last refreshed
		// for: a chart switched since then must not draw another's.
		if p.Symbol != code || p.PriceOpen <= 0 {
			continue
		}
		out = append(out, mt5Level{
			Key: fmt.Sprintf("mt5-level-%d", p.Ticket), Ticket: p.Ticket,
			Price: p.PriceOpen, Pos: p, Revision: s.Updated.UnixNano(),
		})
	}
	return out
}

// drawMT5Positions draws a line at each open position's entry price, in the
// colour of its gain. It runs inside drawChart, in the very same frame and
// with the very same price->pixel map as the candles, so zooming or panning
// can never pull a line off its price.
func (a *application) drawMT5Positions(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	// This frame's lines, in the order they are drawn: the entries here, and
	// the orders, the pending entry, the protective prices and the closes of a
	// position added to it by the paints below, before the tags are laid out
	// once for all of them (mt5LinePass).
	//
	// The list is this market's, and it is the bar's cell that resets it: a
	// second chart laid beside the first draws none of the module's lines,
	// and one that cleared the list on its way through would leave the first
	// one's tags with nothing to stand on.
	if !a.mt5ChartVisible() {
		// The cell that resets the list is the bar's own: a chart laid beside
		// it draws none of the module's lines, and it must not take the ones
		// the bar's chart laid down away from it. Pinned, the active chart is
		// not the bar's, and a reset there left the pinned chart's pills
		// flickering between its paint and this one's clear.
		if a.cell == a.mt5BarCell() {
			s.Levels = nil
		}
		if a.mt5LinesHidden() {
			s.Lines = s.Lines[:0]
		}
		s.Painted = s.Drawn
		return
	}
	s.Lines = s.Lines[:0]
	levels := a.mt5Levels()
	// The lines the switch puts away. Where each of them sits is still worked
	// out, since the pill is laid out over it; only the paint is skipped.
	hide := s.HideLines
	for i := range levels {
		lv := &levels[i]
		yy := y(lv.Price)
		if math.IsNaN(float64(yy)) || math.IsInf(float64(yy), 0) {
			continue
		}
		// A price the pane does not show is not drawn at all: no line held
		// at the edge of the chart, no price written against the axis. Such
		// a line names a price that is nowhere on the chart, and a row of
		// them says the chart is showing something it is not.
		switch {
		case yy < plot.Y:
			lv.Off = -1
		case yy > plot.Y+plot.H:
			lv.Off = 1
		default:
			lv.Off = 0
			if !hide {
				dash(p, plot.X, yy, plot.X+plot.W, yy, 1, k.move(lv.Pos.Profit), "dotted")
			}
		}
		// The tag is an overlay, laid out against the window rather than the
		// plot, and it is drawn only for a line the pane shows: it sits on
		// its line.
		lv.Y = a.mt5TagTop(yy - a.baseY - 11)
		// A pill is drawn for a line the pane shows and a position the panel
		// still reads: one for a position that is gone would be a handle on
		// nothing, and one held at the edge of a pane that does not show its
		// price would name a price the chart is not showing.
		s.Lines = append(s.Lines, mt5Line{
			Kind: mt5LineEntry, Key: fmt.Sprintf("mt5-pill-%d", lv.Ticket),
			Y: lv.Y, Off: int8(lv.Off),
			Line: lv.Off == 0 && !hide,
			Tag:  !hide && lv.Off == 0 && a.mt5TagHolds(*lv),
		})
	}
	s.Levels = levels
	// The orders this market is waiting for, drawn in the same frame and with
	// the same map, before the stops and the closing lines of the positions.
	a.drawMT5Orders(p, plot, y, k)
	// The line a pending order would be placed at, drawn solid among them.
	a.drawMT5PendLine(p, plot, y, k)
	// The stops of the same positions, drawn in the same frame and with the
	// same map, so a stop is never off its price by a frame.
	a.drawMT5PosStops(p, plot, y, k)
	// And the lines that close a position when the price gets there, drawn
	// in the same frame and with the same map.
	a.drawMT5ReduceLines(p, plot, y, k)
}

// mt5LineColumn lays the frame's tags out and writes down where they stand. It
// is called once, after the last painter of the module's lines — the pair drawn
// for an order fills in its three tags in a painter of its own (draw.go), and a
// column taken before that one is a column with three tags missing from it.
func (a *application) mt5LineColumn() {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	// Where every tag of the frame stands, worked out once: the tags of the
	// lines drawn before step aside from them, and the whole column is one
	// column (mt5LinePass).
	mt5LinePass(s.Lines, a.plotH)
	a.mt5Painted()
}

// mt5Painted records that this frame painted the trade's picture as it stands,
// and asks for the frame the tags of it are built in where they were built
// from an older one. A frame builds before it paints: a position read for the
// first time draws its line now, and a pill built a moment ago against a chart
// with no positions in it is a position with no handle on it.
func (a *application) mt5Painted() {
	s := a.mt5View()
	at := a.mt5PaintedAt()
	shape := a.mt5PaintedShape()
	stale := s.Painted != s.Drawn || at != s.PaintedAt
	// Which tags there are is not a thing a row can follow: a tag that was not
	// laid out a moment ago has no row to be moved, so it is built now, hand on
	// the panel or not — what that hand is on is a tag of the last column, and
	// it is the bar's own hover that a build under it would take away, not one
	// of these.
	grown := shape != s.PaintedShape
	s.Painted, s.PaintedAt, s.PaintedShape = s.Drawn, at, shape
	if stale {
		// Where each tag stands is written down for the rows to follow.
		if a.mt5Places != nil {
			a.mt5Places.Update(func(v int) int { return v + 1 })
		}
	}
	if grown {
		a.postBumpMT5Forced(mt5BumpTags)
		return
	}
	if stale {
		// Asked for again at the start of the next frame, not written here:
		// this runs in the paint, after the frame has laid out what it
		// built, and an element made there has no box until the frame after
		// it — the panel of the trade would be a frame with nothing in it,
		// its tags and its bar gone and back.
		//
		// The tags alone: what moved is where a tag stands, and the bar with
		// its buttons and its field is not built from that. Asking for it
		// too would build the bar again on every quote.
		a.postBumpMT5Tags()
	}
}

// mt5PaintedAt folds what a frame painted into one figure: where each tag was
// laid out and which line it names. The tags are built from the last frame's
// paint — a tag stands on a line, and only the paint knows where the line
// fell — so a paint that moved one has to ask for the build that follows it.
// Folding rather than comparing the slices keeps the check free of what a
// frame would otherwise allocate for it, since this runs on every paint of a
// chart holding the trade.
func (a *application) mt5PaintedAt() uint64 {
	s := a.mt5View()
	h := uint64(14695981039346656037)
	fold := func(v float64) { h = (h ^ math.Float64bits(v)) * 1099511628211 }
	if l := s.PendLine; l != nil {
		for _, c := range l.Side {
			h = (h ^ uint64(c)) * 1099511628211
		}
		fold(l.Price)
		fold(float64(l.Y))
	}
	gv := s.Place
	fold(float64(gv.Ticket))
	fold(float64(gv.Which))
	fold(gv.Price)
	fold(float64(gv.Y))
	for _, lv := range s.Levels {
		fold(float64(lv.Y))
	}
	if c := s.Reduce.Carry; c != nil {
		for _, b := range []byte(c.Key) {
			h = (h ^ uint64(b)) * 1099511628211
		}
		fold(float64(c.Ticket))
		fold(c.Price)
		fold(c.Volume)
	}
	fold(float64(s.Reduce.CarryY))
	for i := range s.Reduce.Lines {
		fold(float64(s.Reduce.Lines[i].Y))
	}
	for _, lv := range s.StopLevels {
		fold(float64(lv.Y))
		fold(lv.Price)
		fold(float64(lv.Which))
	}
	return h
}

// mt5PaintedShape folds which tags a frame laid out, apart from where they
// stand: the keys of the column, and nothing else. Two paints that moved the
// same tags are one figure here, and a paint that laid out a tag the last one
// did not is another.
func (a *application) mt5PaintedShape() uint64 {
	s := a.mt5View()
	h := uint64(14695981039346656037)
	for _, l := range s.Lines {
		if l.TagY < 0 {
			continue
		}
		h = (h ^ uint64(l.Kind)) * 1099511628211
		for i := 0; i < len(l.Key); i++ {
			h = (h ^ uint64(l.Key[i])) * 1099511628211
		}
	}
	return h
}

// mt5TagTop is where a tag goes for a line drawn at pixel y: on the line, and
// inside the plot — a tag for a line at the very edge of the pane would print
// over the chart's header or its time axis, which is not a price either. The
// line is a tag's height from where its tag is drawn at worst, and a line the
// pane does not show has no tag at all. The height is mt5LineTagH, which is
// also the reach a press has on a line: the tag is what a trader aims at, so
// the two are one number.
func (a *application) mt5TagTop(y float32) float32 {
	return max(0, min(y, max(a.plotH-mt5LineTagH, 0)))
}

// mt5SteadyText is a figure that changes with every tick, in a box that does
// not: it is given the width of the widest figure the chart is showing, so
// that a gain moving between -9.99 and -1000.00 cannot drag the row it sits
// in sideways. The tag is anchored to the price axis, so a row that grows and
// shrinks slides its ticket and its buttons out from under a pointer that is
// on one of them. The width is the widest of what is on the chart rather than
// the widest a figure could ever be: a box kept for a hundred million would
// hold a gap wider than the figures in it.
func mt5SteadyText(text string, width float32, size float32, weight int, col mygostyle.Color) ui.Element {
	return ui.Spans([]ui.Span{{Text: text, Style: mygostyle.Of(mygostyle.FontSize(size), mygostyle.FontWeight(weight), mygostyle.TextColor(col), mygostyle.FontFeatures("tnum"))}}).
		Style(mygostyle.SingleLine(true), mygostyle.Shrink(0), mygostyle.Width(width))
}

// mt5Widest measures the widest of the strings a steady field will show, as
// the field draws them. Digits are of one width under tnum, so the longest
// string is the widest one.
func mt5Widest(texts []string, size float32, weight int) float32 {
	longest := ""
	for _, s := range texts {
		if len(s) > len(longest) {
			longest = s
		}
	}
	w := ui.ShapeText(longest, mygostyle.Of(mygostyle.FontSize(size), mygostyle.FontWeight(weight), mygostyle.FontFeatures("tnum")), 0).Width
	return float32(math.Ceil(float64(w))) + 1
}

// mt5DigitsOf is how many figures a value has before its point, so that room
// can be kept for one as large again.
func mt5DigitsOf(v float64) int {
	n := 1
	for v >= 10 {
		v /= 10
		n++
	}
	return n
}

// The marks a position's pill and its stop tags draw: the two ways of taking
// a position off, and the grip that says a tag is held and dragged.
var (
	reverseIcon = svg("<path d='M3 6.2h7.6M8.4 3.8l2.4 2.4-2.4 2.4'/><path d='M13 9.8H5.4M7.6 7.4 5.2 9.8l2.4 2.4'/>")
	halfIcon    = svg("<circle cx='8' cy='8' r='5.2'/><path d='M8 2.8a5.2 5.2 0 0 1 0 10.4z' fill='currentColor' stroke='none'/>")
)

// mt5PillButton is one of a pill's actions: 18px square, an icon in the
// colour of what it does, and a tip that says what it does — or, where the
// server would refuse it, why it may not be pressed. on marks the one waiting
// for its second press.
//
// The pointer fills it: at rest the colour is a tint of the pill's own field,
// which on a candle is a shade too near the candle to read as a target, so
// under the pointer the button is the colour itself and its mark is drawn in
// the ink that reads on it.
// mt5Pad is a padlock as the last frame drew it: whose it was and where, in
// the window's own coordinates. The press is matched against this rather than
// against the button the padlock is drawn as. A padlock is drawn while the
// pointer is on its tag, and the press that comes next is the frame in which
// the pointer is a button held down and no longer a pointer on a tag — the
// button is gone with the hover, and its press with it, which is a lock that
// fills under the pointer and answers nothing. By where it was drawn, the
// press belongs to the lock whatever the frame after it says.
type mt5Pad struct {
	Key    string // the line's own key, for the lines that are kept by one
	Ticket int64  // and a stop's position and which side, for the stops
	Which  int
	R      ui.Rect
}

// hits reports whether a press in the chart's coordinates was meant for that
// padlock: the box it was drawn in, with a pixel of grace on each side, since
// eighteen pixels are aimed at with a hand and not with a ruler.
func (p mt5Pad) hits(x, y float32) bool {
	if p.Key == "" && p.Ticket == 0 || p.R.W <= 0 || p.R.H <= 0 {
		return false
	}
	return x >= p.R.X-1 && x <= p.R.X+p.R.W+1 && y >= p.R.Y-1 && y <= p.R.Y+p.R.H+1
}

// mt5PillButton is a small round button carrying a mark, as the pills of the
// tags are.
func mt5PillButton(k palette, key, tip string, icon *ui.SVG, col mygostyle.Color, on, off bool) ui.Element {
	b := ui.ButtonBase().Key(key).Style(mygostyle.Width(18), mygostyle.Height(18), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(tip).Tooltip(tip).Disabled(off).Group()
	ink, hoverInk := col, mt5FillInk(k, col, col)
	switch {
	case off:
		ink, hoverInk = col.Alpha(0.4), col.Alpha(0.4)
	case on:
		// Armed fills it and rings it, as the panel's own buttons do: the
		// second press is not to be taken for the first one again. The
		// ring is two pixels on a button this small, or it reads as the
		// edge of the fill rather than a mark of its own.
		//
		// The ring is the pill's own field, the same colour on all three:
		// a ring that took the icon's ink read as white on two and as a
		// black frame on the amber, so the same state looked like two.
		b.Style(mygostyle.Background(col), mygostyle.BorderWidth(2), mygostyle.BorderColor(k.field))
		b.Style(mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: col.Alpha(0.4)}))
		ink, hoverInk = mt5FillInk(k, col, col), mt5FillInk(k, col, col)
	default:
		b.Style(mygostyle.Background(col.Alpha(0.14)), mygostyle.Hover(mygostyle.Background(col)))
	}
	// The icon lets the pointer through to the button it is drawn on: a mark
	// that takes the press is a button with a dead spot in the middle of it.
	//
	// The ink follows the button's hover rather than its own, since an
	// element the pointer passes through is never hovered itself: written as
	// a Hover, the mark kept the colour of the fill it was then drawn on and
	// vanished into it — a filled button with nothing on it.
	return b.Children(func() {
		ui.Icon(icon).Style(mygostyle.Width(12), mygostyle.Height(12), mygostyle.TextColor(ink), mygostyle.GroupHover(mygostyle.TextColor(hoverInk))).PassThrough(true)
	})
}

// mt5PillArmed is whether one of the pill's two-press actions is armed for p.
func mt5PillArmed(s *mt5TradeState, p mt5trade.Position) bool {
	for _, kind := range []string{"close", "reverse", "half"} {
		if s.Reduce.armed(kind, p.Ticket, armFromPill) {
			return true
		}
	}
	return false
}

// mt5PillPlacing is whether the line in the pointer's hand is being drawn for
// p: the mark says so while it is, as an armed action does.
func mt5PillPlacing(s *mt5TradeState, p mt5trade.Position) bool {
	return s.StopCarry != nil && s.StopCarry.Fresh && s.StopCarry.Ticket == p.Ticket
}

// mt5LineMark is what the rail's tip says: which of the two a line becomes is
// read from the side of the position's own price it is put down on, so the tip
// names the sides rather than a price. A short gains where a long loses, and
// the tip says the same thing for both.
func mt5LineMark(p mt5trade.Position) string {
	above, below := lang.T("止盈"), lang.T("止损")
	if p.Side == mt5trade.Sell {
		above, below = below, above
	}
	return lang.F("画一条线：落在开仓价上方是%s，下方是%s", above, below)
}

// mt5Protection names which of a position's two protective prices the server
// holds. It is the rail's accessible name rather than a sentence on the chart:
// the colour is read faster than words, and the words are what is left for a
// reader who cannot see the colour at all.
func mt5Protection(p mt5trade.Position) string {
	switch {
	case p.SL > 0 && p.TP > 0:
		return lang.T("止损和止盈都已设")
	case p.SL > 0:
		return lang.T("只设了止损")
	case p.TP > 0:
		return lang.T("只设了止盈")
	}
	return lang.T("未设止损和止盈")
}

// mt5Named is the position the pointer names, 0 for none: the pill it is on,
// or the tag whose stop it is on. A pill and its stops are two drawings of
// one position, and a chart with several of them says nothing about which
// stops are whose unless both are read off the same figure.
func mt5Named(s *mt5TradeState) int64 {
	if s.HoverPill != 0 {
		return s.HoverPill
	}
	return s.HoverStop
}

// mt5Dim is a colour as it is drawn while the pointer names another position:
// faded, not hidden. What is not being read still has to be seen, or the
// chart would have to be rebuilt to find it again.
func mt5Dim(dim bool, c mygostyle.Color) mygostyle.Color {
	if !dim {
		return c
	}
	return c.Alpha(0.35)
}

// mt5PillRail is the last block of a position's pill: one tick for each of its
// protective prices, in the colour that price's own line is drawn in when the
// server holds it, and greyed out when it does not. Two amber ticks are a
// position with neither, which is the one state that asks to be acted on — so
// the four states are told apart by colour before the tip is ever read.
//
// The tick is also the press that draws a line, since both the state and the
// remedy for it belong at the same end of the pill.
func mt5PillRail(t *ui.Theme, k palette, p mt5trade.Position, tip string, on, off, dim bool) ui.Element {
	b := ui.ButtonBase().Key(fmt.Sprintf("mt5-pill-line-%d", p.Ticket)).Style(mygostyle.Width(20), mygostyle.Height(18), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.Cursor(mygostyle.CursorPointer)).
		Label(mt5Protection(p)).Tooltip(tip).Disabled(off)
	switch {
	case on:
		b.Style(mygostyle.Background(t.TextMuted.Alpha(0.14)), mygostyle.Hover(mygostyle.Background(t.TextMuted.Alpha(0.18))))
	default:
		b.Style(mygostyle.Hover(mygostyle.Background(t.TextMuted.Alpha(0.18))))
	}
	// The stop is the left tick and the target the right one, whatever the side
	// of the position: a rail whose halves swapped with the trade would have to
	// be read twice.
	quiet := t.TextMuted.Alpha(0.32)
	sl, tp := k.amber, k.amber // neither: the state that asks for a line
	switch {
	case p.SL > 0 && p.TP > 0:
		sl, tp = k.down, k.up
	case p.SL > 0:
		sl, tp = k.down, quiet
	case p.TP > 0:
		sl, tp = quiet, k.up
	}
	if off {
		sl, tp = sl.Alpha(0.45), tp.Alpha(0.45)
	}
	sl, tp = mt5Dim(dim, sl), mt5Dim(dim, tp)
	return b.Children(func() {
		ui.Row().Style(mygostyle.Width(11), mygostyle.Height(14), mygostyle.Gap(3), mygostyle.Align(mygostyle.Center), mygostyle.Shrink(0)).Children(func() {
			ui.Box().Style(mygostyle.Width(4), mygostyle.Height(13), mygostyle.Radius(2), mygostyle.Shrink(0), mygostyle.Background(sl))
			ui.Box().Style(mygostyle.Width(4), mygostyle.Height(13), mygostyle.Radius(2), mygostyle.Shrink(0), mygostyle.Background(tp))
		})
	})
}

// mt5PillActions are the three things a position's pill offers while the
// pointer is on it: shut it, take the other side, take half of it off. All
// three ask twice, and it is the pill that asks rather than the bar's switch:
// the pill sits on the candles, where a press is also a press on the chart, so
// the first press is what says it was meant, and the tip says what the second
// one does. A position shut by a slip is not undone by another press the way
// an order is.
func (a *application) mt5PillActions(k palette, p mt5trade.Position) {
	s := a.mt5View()
	blocked := a.mt5WriteBlocked()
	off := blocked != ""
	armClose := s.Reduce.armed("close", p.Ticket, armFromPill)
	armRev := s.Reduce.armed("reverse", p.Ticket, armFromPill)
	armHalf := s.Reduce.armed("half", p.Ticket, armFromPill)

	closeTip := lang.F("平仓 #%d", p.Ticket)
	if armClose {
		closeTip = lang.F("再点一次：#%d 平仓", p.Ticket)
	}
	if off {
		closeTip = blocked
	}
	b := mt5PillButton(k, fmt.Sprintf("mt5-pill-close-%d", p.Ticket), closeTip,
		clearIcon, k.down, armClose, off)
	b.OnClick(func() {
		defer a.publishUI()
		picked := p
		a.mt5ReduceArm("close", picked, armFromPill)
	})

	revTip := lang.F("反手 #%d：平掉这一仓，反向开同样多", p.Ticket)
	if armRev {
		revTip = lang.F("再点一次：#%d 反手", p.Ticket)
	}
	if off {
		revTip = blocked
	}
	rev := mt5PillButton(k, fmt.Sprintf("mt5-pill-reverse-%d", p.Ticket), revTip,
		reverseIcon, k.accent, armRev, off)
	rev.OnClick(func() {
		defer a.publishUI()
		picked := p
		a.mt5ReduceArm("reverse", picked, armFromPill)
	})

	halfTip := lang.F("减半 #%d：平掉一半", p.Ticket)
	if armHalf {
		halfTip = lang.F("再点一次：#%d 减半", p.Ticket)
	}
	if off {
		halfTip = blocked
	}
	half := mt5PillButton(k, fmt.Sprintf("mt5-pill-half-%d", p.Ticket), halfTip,
		halfIcon, k.amber, armHalf, off)
	half.OnClick(func() {
		defer a.publishUI()
		picked := p
		a.mt5ReduceArm("half", picked, armFromPill)
	})
}

// mt5TagText is what a pill says, gathered before any is built: the fields
// that move with the market are given one width for all of them, so that a
// pill keeps its place while its figures do.
type mt5TagText struct {
	lv     mt5Level
	picked mt5trade.Position
	side   string
	gain   string
}

// mt5PosPill is one position's pill: at rest the side, the size, the gain and
// the mark that draws a stop, and — while the pointer is on it — the three
// actions before them and the ticket, which says nothing while there is only
// one position in the market.
//
// The pill takes no pointer of its own, only its buttons do: it is laid over
// the market, and the stopping lines the position has drawn run under it. A
// pill that took the pointer everywhere it is painted took the lines with it,
// wherever the two overlapped — a stop a few points from the entry sits under
// the figures a trader would press to look at it. So the row and its readings
// pass the pointer down to the chart, and the hover the actions appear on is
// read from where the pointer is rather than from what it is over.
func (a *application) mt5PosPill(t *ui.Theme, k palette, tg mt5TagText, y, gainW float32, many bool) {
	s := a.mt5View()
	p := tg.picked
	tint := k.up
	if p.Side == mt5trade.Sell {
		tint = k.down
	}
	// Which position is being read, and by which of the two drawings: read
	// before the row is made, since what it is built from is decided by it.
	hover := s.HoverPill == p.Ticket
	focus := mt5Named(s)
	lit := focus == p.Ticket
	dim := focus != 0 && !lit
	// Read once for the mark: a write the server would refuse disables it, and
	// the tip then says what would refuse it.
	blocked := a.mt5WriteBlocked()
	key := fmt.Sprintf("mt5-pill-%d", p.Ticket)
	row := a.mt5TagRow(mt5TagRow{
		Line: mt5Line{Kind: mt5LineEntry, Key: key},
		Box:  mt5PointerBox{Ticket: p.Ticket},
		Y:    y, Height: 22, PadX: 7, Gap: 6,
		Label:  lang.F("#%d %s %s", p.Ticket, tg.side, mt5Num(p.Volume)),
		Bg:     k.field,
		Border: tint.Alpha(0.55),
		Build: func(func() float32) {
			if hover {
				a.mt5PillActions(k, p)
			}
			// The readings are the chart's to be pressed through, as the row
			// is: a word and the line under it are both the line's.
			fixedText(span(tg.side, 11.5, mt5Dim(dim, tint), 650)).PassThrough(true)
			fixedText(span(mt5Num(p.Volume), 11, mt5Dim(dim, t.Text), 400)).PassThrough(true)
			mt5SteadyText(tg.gain, gainW, 11, 600, mt5Dim(dim, k.move(p.Profit))).PassThrough(true)
			if hover || many {
				fixedText(span(lang.F("#%d", p.Ticket), 10, mt5Dim(dim, t.TextMuted), 400)).PassThrough(true)
			}
			// The rail is the pill's last block, so it never moves when the
			// actions arrive on the left of it: the state of the protection
			// is what a trader glances at, and a mark that slid away from the
			// glance would have to be hunted for.
			lineTip := mt5LineMark(p)
			if blocked != "" {
				lineTip = blocked
			}
			b := mt5PillRail(t, k, p, lineTip, mt5PillPlacing(s, p), blocked != "", dim)
			b.OnClick(func() {
				defer a.publishUI()
				picked := p
				a.mt5StopPlace(picked)
			})
		},
	})
	switch {
	case lit:
		// A pill lit by its own stop's tag carries the side's colour at
		// full strength, and borrows its tint: that is what ties the two
		// drawings together when the pointer is nowhere near this pill.
		row.Style(mygostyle.Background(tint.Alpha(0.13)), mygostyle.BorderWidth(1), mygostyle.BorderColor(tint))
	case dim:
		row.Style(mygostyle.Background(k.field.Alpha(0.55)), mygostyle.BorderWidth(1), mygostyle.BorderColor(tint.Alpha(0.2)))
	}
	if !hover && mt5PillArmed(s, p) && s.Reduce.ArmedFrom == armFromPill {
		// The pill is on screen while the pointer is on it: an arm that
		// outlived the pointer would fire on a pill nobody is looking at.
		// An arm given in the list is the list's to drop.
		a.mt5ReduceDisarm()
	}
}

// mt5PositionOverlay is the pill of each position on the chart: the line
// itself is painted by drawMT5Positions, this only sits on it.
//
// The tag used to carry everything it could do at once — ticket, both prices,
// a stop, a target and a close. Seven blocks, wider than the market it named,
// with the gain in the middle of them moving every tick: a button under the
// pointer slid out from under it as the pointer reached for it.
func (a *application) mt5PositionOverlay(t *ui.Theme, k palette) {
	s := a.mt5View()
	if !a.mt5ChartVisible() {
		// A cell that draws none of the module takes nothing of it away: the
		// hover is the pointer on a pill of the chart the bar stands on, and
		// every other cell of a layout builds this overlay too. Cleared there,
		// it was cleared on every build — the pill was shut and opened again
		// for as long as the hand rested on it, once per read of the terminal
		// (mt5UpdateHover). Only the chart the bar would stand on, the one that
		// draws the pills when it can, may let them go.
		if a.cell == a.mt5BarCell() {
			s.HoverPill, s.HoverStop = 0, 0
		}
		return
	}
	// Everything a position draws is put away, the pill with it: a chart the
	// trader cleared is cleared, and what brings it back is the switch on the
	// bar. Nothing here keeps a handle — a pill still laid out would be
	// pressed on a chart that has nothing on it. And the chart lays none of
	// them out either: a tag with no place is a tag nothing can be pressed on.
	if s.HideLines {
		s.HoverPill, s.HoverStop = 0, 0
		return
	}
	var tags []mt5TagText
	for _, lv := range s.Levels {
		// A pill is its line's handle and its reading: a line the pane does
		// not show carries none, rather than a row held at the edge of the
		// chart naming a price that is nowhere on it.
		if !a.mt5TagHolds(lv) || lv.Off != 0 {
			continue
		}
		picked := lv.Pos
		side := lang.T("多")
		if picked.Side == mt5trade.Sell {
			side = lang.T("空")
		}
		tags = append(tags, mt5TagText{
			lv: lv, picked: picked, side: side,
			gain: mt5SignedMoney(picked.Profit, s.Account.Currency),
		})
	}
	gains := make([]string, len(tags))
	for i := range tags {
		gains[i] = tags[i].gain
	}
	// The box is kept for a gain as large as the account's equity, not merely
	// for the widest gain on the chart: a position's own gain crosses a power
	// of ten every so often, and the pill would step each time it did. Equity
	// crosses one far more rarely, and a gain that outgrows the account is not
	// a figure to be sliding a pill for.
	gains = append(gains, mt5SignedMoney(-(math.Pow(10, float64(mt5DigitsOf(s.Account.Equity)))-0.01),
		s.Account.Currency))
	gainW := mt5Widest(gains, 11, 600)

	// Which position is being read is the pointer's, written when it moved
	// (mt5UpdateHover) rather than read as this frame is built: the panel is
	// built again as its state changes, not on every frame.
	a.mt5DropPointerBoxes(mt5BoxPill)
	// Where each pill stands is the paint's to say, not this build's: one list
	// of lines laid out once per frame (mt5LinePass) means the row is laid out
	// where it is drawn, and the pose that follows the market only has the
	// distance a tick has moved it to cover. Two step-aside passes, one here
	// and one in the paint, were two answers to the same question.
	for _, tg := range tags {
		line, ok := s.mt5LineOf(mt5LineEntry, fmt.Sprintf("mt5-pill-%d", tg.lv.Ticket))
		if !ok || line.TagY < 0 {
			continue
		}
		a.mt5PosPill(t, k, tg, line.TagY, gainW, len(tags) > 1)
	}
	// The stops of the same positions, which are carried on the chart rather
	// than typed into the dialog, and the entries for the ones they lack.
	a.mt5PosStopsOverlay(t, k)
}
