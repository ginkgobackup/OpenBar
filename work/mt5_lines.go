package main

import (
	"cmp"
	"slices"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The lines laid over the chart — where a position was opened, the stop and the
// target the server holds for it, a line that closes part or all of it at a
// price, the entry a pending order would be placed at — are four kinds of one
// thing: a price, a place on the pane, a tag that names it, and a pointer that
// finds it. What the frame does with them is the same for all four, and it is
// here, once:
//
//   - mt5LinePass lays the tags out: where each stands, and which ones step
//     aside so that no two print over each other.
//   - mt5TagRow builds one. The row is laid out where the paint last put it and
//     moved from there by a pose that reads where the paint puts it now: a row
//     laid out again under the hand that is on it is a row the hand loses. A
//     tag that takes the pointer itself rather than letting it through — an
//     order's, an entry still being drawn — takes only its place from the pass
//     and builds its own shell (mt5_orders.go, mt5_pend_line.go).
//   - mt5TagAt is where the pointer finds one. A tag takes no pointer of its
//     own — it lets the presses through to the line under it — so no hover ever
//     reaches it: the box it painted in is the only place it exists, and the
//     paint is what writes it down.
//
// What is particular to a kind stays with the kind: the words its tag says, and
// what its buttons do. This file is only what they had four copies of, and four
// ways of being wrong with. Every round of "the tag moves out from under the
// hand" came out of one of those copies drifting from the others.

// mt5LineKind is which of the lines over the chart one is.
type mt5LineKind uint8

const (
	mt5LineEntry  mt5LineKind = iota // where a position was opened
	mt5LineStop                      // the protective price the server holds
	mt5LineReduce                    // a close at a price, all of it or part of it
	mt5LinePend                      // where a pending order would be placed
)

// mt5Line is one line as the last paint left it: where it crosses the pane, and
// where its tag stands.
type mt5Line struct {
	Kind mt5LineKind
	// Key is what the paint, the build and the press all know the line by: the
	// element's own key, and what a box is recorded under.
	Key string

	// Y is where the line crosses the pane, in the window's points; Off is
	// where the price is when the pane does not show it at all — -1 above, 1
	// below, 0 across it.
	Y   float32
	Off int8

	// Line is a line that is drawn and Tag one whose tag is: a position opened
	// off the pane still says which way it lies, where a stop off the pane says
	// nothing, and a line in the pointer's hand is drawn with no tag to name it.
	Line bool
	Tag  bool

	// TagY is where the tag stands, as the pass worked it out: on its line, or
	// stepped aside from the tags laid out before it. -1 for a line with no tag.
	TagY float32

	// Hold is a line the pointer has in its hand: its tag stands on it rather
	// than stepping aside from the tags already placed. A tag that jumped a row
	// to clear a pill would name the price a row away from where the line is,
	// and the hand moving the line would see its own number skip down the
	// column in steps of a row instead of travelling with it.
	Hold bool

	// Span is how many rows the tag takes: one for a tag that says a price,
	// three for an order's, which is two rows of readings under a row of
	// figures. A tag that took less room than it fills would be printed over.
	Span int

	// Block is the key of the tag that stands with this one, and Side which
	// side of this tag it is on: -1 above, 1 below. The two are laid out as one
	// block of two rows, found together, so nothing on the chart can stand
	// between them — the row an order is sent from is the stop's own row, and a
	// column that stepped one away from the other would separate the stop from
	// the button that acts on it. The tag that carries the block is drawn
	// before the tag it carries, and the carried tag is not placed on its own.
	Block string
	Side  int8

	// Rank orders the column: the lowest is placed first and keeps its place,
	// and the ones after it step aside. The tags the trader is working on are
	// ranked before the ones that are only read, so that the stop of an order
	// being drawn stands on its own line and the pill of a position already
	// held is the one that gives way — a tag a foot from the line it names is
	// one the trader has to trace back, and the line being drawn is the one
	// being put where the hand means it.
	Rank int
}

// mt5TagStep is one row of the column: a tag is nineteen to twenty-two points
// tall, and two printing over each other are two nobody can read and nothing
// can press. A tag of several rows takes as many of them as it fills.
const mt5TagStep = 26

// The two ranks the column knows: what the pointer is drawing or dragging takes
// its place before what only names a price that is already there.
const (
	mt5TagWorking = -1
	mt5TagReading = 0
)

// mt5TagBand is one tag as the pass has already placed it: where it starts and
// how tall it is.
type mt5TagBand struct {
	top, height float32
}

// mt5TagFree is whether a tag standing at y clears every one already placed.
// A step of 26 between two tags of 19 to 22 points leaves a pixel of air, and
// that is what a column of them is; nearer than that and the two print over
// each other, and the one underneath cannot be read or pressed.
func mt5TagFree(taken []mt5TagBand, y, height float32) bool {
	for _, b := range taken {
		if y < b.top+b.height-1 && b.top < y+height-1 {
			return false
		}
	}
	return true
}

// mt5TagAside is the nearest row to y that clears what is taken: one row to the
// preferred side, one row the other, two the first, two the second, and so on
// while either side is still inside the pane. A row that would stand outside it
// is no candidate at all, so the search stops when both sides have run out of
// room — a tag of three rows has to travel three rows to clear the one it
// found, and a bound of the tags already placed would have stopped it short.
func mt5TagAside(taken []mt5TagBand, y, height, low float32, pref float32) (float32, bool) {
	for k := 1; ; k++ {
		inside := false
		for _, side := range [2]float32{pref, -pref} {
			at := y + side*float32(k*mt5TagStep)
			if at < 0 || at > low {
				continue
			}
			inside = true
			if mt5TagFree(taken, at, height) {
				return at, true
			}
		}
		if !inside {
			return 0, false
		}
	}
}

// mt5LinePass lays a frame's tags out. The lines are placed in rank order and
// then in the order they are drawn, and the ones before keep their place: the
// pair being drawn stands on its lines, a position's tag on its own, and a
// stop's steps aside from the pill it would print over.
//
// Rank is what keeps a tag near what it names in a crowded column. Six tags on
// one price cannot all stand on it, and the one that gives way is the one
// whose price is not being moved at the moment: the pill of a position already
// held, the tag of an order already waiting — where the stop of the pair being
// drawn is the price the hand is choosing, and a tag a foot from the line it
// names is one the trader has to trace back to.
//
// One pass for every kind, because the column is one column. Three passes, one
// per kind, each keeping its own list of what was already there, is how a
// stop's tag came to print over another position's price tag.
//
// A tag steps aside to the nearest free row and not always downwards, which is
// what left it on the far side of its own line: a stop above the entry had its
// tag printed under the pill, and six tags on one price hung a column of a
// hundred points under the price they named. It steps to the side its own line
// lies on, so that what is above the column reads upwards and keeps the order
// its prices have; a tag whose line is the column's own — the prices of nine
// lines a point apart — takes the roomier side, for the column to grow both
// ways rather than into a tower.
//
// A tag that carries a block (Block) takes two rows and places the tag it
// carries in the other one: the two are one thing on the chart, and the search
// that keeps tags apart is what would otherwise put a stop's tag at the top of
// the column and the row that acts on it at the bottom.
func mt5LinePass(lines []mt5Line, pane float32) {
	taken := make([]mt5TagBand, 0, len(lines))
	carried := make(map[string]bool, len(lines))
	// The column is placed in rank order, stably: the tags the trader is
	// working on take their places first, and the rest give way in the order
	// they were drawn.
	order := make([]int, 0, len(lines))
	for i := range lines {
		order = append(order, i)
	}
	slices.SortStableFunc(order, func(x, y int) int { return cmp.Compare(lines[x].Rank, lines[y].Rank) })
	anchor := float32(0)
	for _, i := range order {
		l := &lines[i]
		// A carried tag stands where the block that carries it put it, and is
		// no place of its own in the column.
		if carried[l.Key] {
			continue
		}
		l.TagY = -1
		if !l.Tag {
			continue
		}
		span := l.Span
		if span < 1 {
			span = 1
		}
		rows := float32(span)
		if l.Block != "" {
			rows++ // the tag it carries stands in the block's other row
		}
		height := float32(mt5TagStep) * rows
		if pane < height {
			pane = height
		}
		low := pane - height
		// A block is placed by where its tag wants to stand and not by where
		// its top row does: the row it carries is one row above the tag, so the
		// block starts a row over the tag's own place and the tag still stands
		// on its line when there is room for both.
		want := l.Y
		if l.Block != "" && l.Side < 0 {
			want -= float32(mt5TagStep)
		}
		y := min(max(want, 0), low)
		if len(taken) == 0 {
			anchor = y
		}
		// A line the pointer is moving (Hold) keeps its tag on itself and takes
		// no row of the column: the tag is the price the hand is choosing, and a
		// column that stepped aside from it would walk every other tag up and
		// down the chart as the hand went past — the same jitter, visited on
		// every tag but the one being moved.
		if l.Hold {
			l.TagY = y
		} else {
			if !mt5TagFree(taken, y, height) {
				// The side the line is on, and for a line that is the
				// column's own, the side that has gone unclaimed: an even
				// column takes the one above, an odd one the one below.
				pref := float32(1)
				switch {
				case l.Y < anchor-1:
					pref = -1
				case l.Y > anchor+1:
					pref = 1
				case len(taken)%2 == 0:
					pref = -1
				}
				if at, ok := mt5TagAside(taken, y, height, low, pref); ok {
					y = at
				}
				// No room left in the pane on either side: the tag stays on
				// its line and prints over what is there. A tag printed over
				// another is still one that can be found; a tag pushed out of
				// the pane is one nothing can read and nothing can press.
			}
			taken = append(taken, mt5TagBand{top: y, height: height})
			l.TagY = y
		}
		if l.Block == "" {
			continue
		}
		// The block: this tag and the tag it carries, one row above the other.
		// Which of the two is on top is the side the tag was given, and the
		// two were found as one row tall enough for both, so nothing can stand
		// between them.
		tagY, at := y, y+float32(mt5TagStep)
		if l.Side < 0 {
			tagY, at = at, y
		}
		l.TagY = tagY
		for j := range lines {
			if lines[j].Key != l.Block || !lines[j].Tag {
				continue
			}
			carried[lines[j].Key] = true
			lines[j].TagY = at
			break
		}
	}
}

// mt5LineMoved is the frame a line the pointer moved is drawn in.
//
// Every line of the module is painted from this state rather than built from
// it, and the chart keeps its canvas between frames: a move that writes the
// price and asks for nothing is a line that stands where the terminal's last
// read left it until the next read lands, a second later. That is a line that
// steps down the chart instead of following the hand.
//
// It asks for the picture and not the panel. What a drag writes is where one
// line is, and the bar and the account's window are not built from that; the
// tags laid over the chart follow the paint through where it puts them
// (mt5FollowsPaint).
func (a *application) mt5LineMoved() {
	if a.mt5Revision == nil {
		return
	}
	a.mt5View().Drawn++
	if cl := a.mt5BarCell(); cl != nil && cl.chartEl.Valid() {
		cl.chartEl.Repaint()
	}
}

// mt5LineTagY is where a line's tag stands now, by the key it was built under:
// the pose that follows the market reads it every paint, and a tag the paint no
// longer draws — one whose line has just left the pane — answers with where it
// was built (was), so that it is not moved to nowhere for the frame that takes
// it away.
func (a *application) mt5LineTagY(kind mt5LineKind, key string, was float32) float32 {
	s := a.mt5View()
	for i := range s.Lines {
		if s.Lines[i].Kind == kind && s.Lines[i].Key == key {
			if s.Lines[i].TagY < 0 {
				return was
			}
			return s.Lines[i].TagY
		}
	}
	return was
}

// mt5TagRow is one tag as it is built: where it is laid out, what it looks like,
// and what it holds. Everything in here is the same for every kind; Build, and
// what a kind's own buttons do, is not.
type mt5TagRow struct {
	// Line is the line the tag names: its key, its kind, and the box the
	// pointer will be read against.
	Line mt5Line
	// Box is that box, less its key and kind, which are the line's: the ticket
	// and which protective price a press on it means.
	Box mt5PointerBox

	// Y is where this build lays the row out — the paint's own place for it.
	Y float32

	Height float32
	PadY   float32
	PadX   float32
	Gap    float32
	Radius float32

	// Label is what the row says, for the presses read against it and for a
	// test that looks for it; Tip is what it says on hover.
	Label string
	Tip   string

	Bg     mygostyle.Color
	Border mygostyle.Color

	// Build is the contents. dy is how far the pose moves the row from where it
	// is laid out: a pad drawn inside the row is drawn inside a posed element,
	// so the box it painted in is the laid-out one moved by dy — and a pad
	// recorded without it is a lock the pointer never finds where it stands.
	Build func(dy func() float32)
}

// mt5FollowLine is the pose a row over a line is moved by: from where it was
// laid out to where the paint last put the tag it belongs to. offset is how far
// under that tag the row sits — a tag's second row is a step under the first —
// so that the two move together rather than the second one being laid out
// again, which is what takes a button out from under the hand on it.
func (a *application) mt5FollowLine(kind mt5LineKind, key string, laidOut, offset float32) func() float32 {
	return a.mt5FollowsPaintDelta(
		func() float32 { return a.mt5LineTagY(kind, key, laidOut-offset) + offset },
		laidOut,
	)
}

// mt5TagRow builds one kind's tag. The row is absolute at the pane's right
// edge, laid out at Y, and moved from there by the pose that follows its line;
// it lets the pointer through to the market under it, and what it painted in is
// written down as the box the pointer is read against.
func (a *application) mt5TagRow(r mt5TagRow) ui.Element {
	dy := a.mt5FollowLine(r.Line.Kind, r.Line.Key, r.Y, 0)
	radius := r.Radius
	if radius == 0 {
		radius = 4
	}
	sty := []mygostyle.Attr{
		mygostyle.Position(mygostyle.Absolute), mygostyle.Right(axisW + 8), mygostyle.Top(r.Y),
		ui.LivePose(func() mygostyle.Transform { return mygostyle.Transform{Y: dy()} }),
		mygostyle.Padding(r.PadY, r.PadX), mygostyle.Gap(r.Gap),
		mygostyle.Align(mygostyle.Center), mygostyle.Radius(radius),
		mygostyle.Background(r.Bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(r.Border),
	}
	if r.Height > 0 {
		// A tag of a fixed height is one whose readings must not make it
		// taller: a pill and a stop's tag are one row, whatever the figures
		// in them come to.
		sty = append(sty, mygostyle.Height(r.Height))
	}
	row := ui.Row().Key(r.Line.Key).Style(sty...).PassThrough(true).Label(r.Label)
	if r.Tip != "" {
		row.Tooltip(r.Tip)
	}
	box := r.Box
	box.Kind, box.Key = mt5BoxKindOf(r.Line.Kind), r.Line.Key
	row.DrawOver(a.mt5KeepPointerBox(box, dy))
	if r.Build != nil {
		row.Children(func() { r.Build(dy) })
	}
	return row
}

// mt5BoxKindOf is the kind of box a line's tag is recorded as.
func mt5BoxKindOf(kind mt5LineKind) int {
	switch kind {
	case mt5LineEntry:
		return mt5BoxPill
	case mt5LineStop:
		return mt5BoxStop
	case mt5LineReduce:
		return mt5BoxReduce
	}
	return mt5BoxLine
}

// mt5TagOfKindAt is the topmost tag of one kind the pointer is on, or false
// when it is on none. x and y are the window's, as the tags were laid out in
// them. A caller that takes only its own kind uses this rather than the whole
// column, since a press is owed to the topmost tag it lands on of the kind
// that reads it.
//
// The boxes are the paint's: a tag is a row that lets the pointer through, so
// the engine never hands it a hover, and a box read at the build would be none
// at all — the element has not been laid out yet when it is made.
func (a *application) mt5TagOfKindAt(kind mt5LineKind, x, y float32) (mt5Line, bool) {
	s := a.mt5View()
	held, key, seen := -1, "", 0
	for _, b := range a.mt5Boxes {
		if mt5LineKindOf(b.Kind) != kind {
			continue
		}
		if b.Seq < seen || !mt5BoxHolds(b.R, x, y) {
			continue
		}
		held, key, seen = b.Kind, b.Key, b.Seq
	}
	if held < 0 {
		return mt5Line{}, false
	}
	if line, ok := s.mt5LineOf(kind, key); ok {
		return line, true
	}
	// A tag whose line is not in this frame's list is a box the paint left
	// behind: the line it named is gone, and a press on it is a press on the
	// chart.
	return mt5Line{}, false
}

// mt5LineOf is the line of a kind by its key, as the last paint left it.
func (s *mt5TradeState) mt5LineOf(kind mt5LineKind, key string) (mt5Line, bool) {
	for i := range s.Lines {
		if s.Lines[i].Kind == kind && s.Lines[i].Key == key {
			return s.Lines[i], true
		}
	}
	return mt5Line{}, false
}

// mt5BoxHolds is whether a point is inside a box that was drawn.
func mt5BoxHolds(r ui.Rect, x, y float32) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

// mt5LineKindOf is the kind of line a box kind stands for.
func mt5LineKindOf(box int) mt5LineKind {
	switch box {
	case mt5BoxPill:
		return mt5LineEntry
	case mt5BoxStop:
		return mt5LineStop
	case mt5BoxReduce:
		return mt5LineReduce
	}
	return mt5LinePend
}
