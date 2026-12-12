package main

import (
	"context"
	"fmt"
	"math"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// A position's protective prices, drawn where they act. A stop is the one
// thing about a position a trader moves while watching the price, and typing
// it into a box means looking away from the chart to do it. So each stop is a
// line on the chart, moved by a drag — a press takes it, the pointer travelling
// with the button down moves it, and the release puts it down — and putting it
// down is what sends it to the server. A press that does not travel is a click,
// and a click reads a line rather than moving it.
//
// A stop a position does not carry is drawn from the mark on its pill rather
// than from a handle printed for it: a handle at a price nobody set is a price
// to mistake for one, and several positions on one chart would carry two each.
// That line is a stop or a target by the side of the position's own price it
// lands on, so nothing has to be chosen before it is drawn.
//
// The chart is drawn in the bid, and the server does not act on the bid alone:
// a long is closed at the bid, a short at the ask. A stop is checked here
// against the quote the server would act on, so a line that looks far enough
// away on the chart is not refused by the server for being too close.

// Which protective price a line is.
const (
	mt5StopNone = iota
	mt5StopSL
	mt5StopTP
)

// mt5StopEntryRoom is how far, in pixels, a line drawn for a stop a position
// does not carry starts from the price: three pill heights, so that the line
// is not hidden among the rows that mark the position it belongs to the
// moment it appears.
const mt5StopEntryRoom = 66

// mt5PosStop is one protective price of one position, as the chart draws it.
type mt5PosStop struct {
	Key    string
	Ticket int64
	Which  int
	Price  float64
	Pos    mt5trade.Position

	// Y is where the line is across the pane, held inside it, and what the
	// tag is laid out from; Off is where the line is when its price is not
	// on the chart: -1 above the pane, 1 below it, 0 drawn across it.
	Y   float32
	Off int
}

// mt5StopCarry is the protective price the pointer has. A stop already on the
// chart is the pointer's only for the drag that takes it: the line follows
// while the button is down, and the release puts it down and sends it. A line
// being drawn follows without a button and is stood by a press. Escape lets
// either go and sends nothing. Nothing goes to the server while the line is
// still in hand, since a line under the pointer is not yet the price meant.
//
// Which of the two a drawn line is, is not decided by the press that began it:
// it is read from the price against the quote the server acts on every time the
// pointer moves, so crossing that quote changes what the line says before it is
// put down.
type mt5StopCarry struct {
	Ticket int64
	Which  int
	Price  float64 // where the pointer has it
	From   float64 // the price the server holds, 0 when it holds none
	Symbol string

	// Fresh is a line being drawn rather than a stop taken off the chart: the
	// position may carry a stop on the side the line is on, and may carry
	// none at all — the line is drawn either way, and the stop it becomes is
	// the one on the side it was put down.
	Fresh bool

	// PressY is where the pane was pressed to take the stop, and Moved is
	// that press become a drag. A stop on the chart is the pointer's only
	// once the button has been held and has travelled grabSlop: a click on
	// the line, or on the tag that names its price, leaves it where the
	// server holds it.
	PressY float32
	Moved  bool
}

// mt5StopLock is the padlock a stop's tag carries: which line it is open for,
// when it was last held, and whether the pointer was on that line's tag as the
// last frame laid it out.
//
// A stop at rest is not the pointer's. A press within reach of a line is how
// the chart is panned, and a stop moved by a hand that meant to pan is a stop
// sent that nobody chose — while watching the price that is the ordinary way
// for a good trade to end early. So the line refuses the press until its tag's
// lock is pressed, and the lock shuts itself: by the line being put down, by
// the padlock being pressed again, and by being left alone for
// mt5LineUnlockFor. What it never shuts on is the pointer leaving the tag: the
// lock is opened to drag the line, and the walk from the tag to the line is the
// first half of that drag — a lock that shuts on the way is a drag the trader
// starts over, tag folded back under the hand that just opened it. So a lock
// outlives the pointer leaving the tag, and the read of the tag is only what
// winds its clock.
type mt5StopLock struct {
	Ticket int64
	Which  int
	At     time.Time
	Hover  bool
}

// holds reports whether the lock is open for this line, and only this line:
// a position's stop and its target are a key apart on the chart and a hand
// apart in what they cost, so one being open says nothing about the other.
func (l mt5StopLock) holds(ticket int64, which int) bool {
	return l.Ticket != 0 && l.Ticket == ticket && l.Which == which
}

// shut closes the lock, whatever line it was open for.
func (l *mt5StopLock) shut() { *l = mt5StopLock{} }

// mt5StopLockShut closes a lock that has stopped being held. What holds one is
// the pointer reading its tag, which refreshes the clock as the frame lays the
// tag out, and the line itself being in hand: a drag is a pointer still on it,
// and the clock would otherwise run out from under the press.
func (s *mt5TradeState) mt5StopLockShut() {
	l := &s.StopLock
	if l.Ticket == 0 || l.Hover {
		return
	}
	if c := s.StopCarry; c != nil && l.holds(c.Ticket, c.Which) {
		return
	}
	if time.Since(l.At) > mt5LineUnlockFor {
		l.shut()
	}
}

// mt5StopName is what a line is called.
func mt5StopName(which int) string {
	if which == mt5StopSL {
		return lang.T("止损")
	}
	return lang.T("止盈")
}

// mt5StopStale says there is no carried line to act on, and drops one that
// stands for nothing: its position is gone, the chart is another market, or
// the panel is shut.
func (a *application) mt5StopStale() bool {
	s := a.mt5View()
	if s.StopCarry == nil {
		return true
	}
	code, ok := mt5SymbolOf(a.symbol)
	if !ok || code != s.StopCarry.Symbol || !s.On {
		s.StopCarry = nil
		return true
	}
	for _, p := range a.mt5Positions() {
		if p.Ticket == s.StopCarry.Ticket {
			return false
		}
	}
	s.StopCarry = nil
	return true
}

// mt5StopSideAt is which of the two protective prices a line at price would be
// for p: a target over the quote the server acts on and a stop under it, the
// mirror for a short, since that is the side the server refuses the other one
// on and the side that decides what the line is worth.
//
// It is read from that quote and not from the position's own opening price. A
// trade that has run into profit leaves a band between where it was opened and
// where the price is now, and the one thing a trader drags into that band is
// the stop that locks the trade in. Read against the opening price every price
// in the band is a target, and a target under the market is refused — so the
// band takes no line at all, and the safest stop a position ever gets is the
// one it cannot be given.
//
// A line exactly on the quote is read as the stop, which is what a trader
// reaches for first, and the line says which it is either way once it moves.
func (a *application) mt5StopSideAt(p mt5trade.Position, price float64) int {
	s := a.mt5View()
	ref := s.Spec.Bid
	if p.Side == mt5trade.Sell {
		ref = s.Spec.Ask
	}
	if ref <= 0 {
		ref = p.PriceNow
	}
	// The line is a chart price and the quote the server acts on is on its own
	// side of the spread: a short's line is carried up to the ask before it is
	// read, exactly as the refusal reads it, so the side a line is given and
	// the side the server would refuse it on are the same question.
	if (mt5ServerPrice(s.Spec, p, price)-ref)*direction(p.Side) > 0 {
		return mt5StopTP
	}
	return mt5StopSL
}

// mt5PositionByTicket is the open position with that ticket, if it is still
// open: a line drawn for a position the server has since closed has nothing
// to act on, and the ticket is all a carried line remembers of it.
func (a *application) mt5PositionByTicket(ticket int64) (mt5trade.Position, bool) {
	for _, p := range a.mt5Positions() {
		if p.Ticket == ticket {
			return p, true
		}
	}
	return mt5trade.Position{}, false
}

// mt5PosStops is every protective price of this chart's positions, oldest
// ticket first, each at the price it acts at — the carried one at the price
// the pointer has it.
func (a *application) mt5PosStops() []mt5PosStop {
	code, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return nil
	}
	s := a.mt5View()
	out := make([]mt5PosStop, 0, len(s.Positions)*2)
	for _, p := range a.mt5Positions() {
		if p.Symbol != code {
			continue
		}
		// The server holds a short's protective prices a spread above the
		// chart, so they are brought back to the bid before they are drawn:
		// the line is the price the position is taken out at here.
		for _, w := range []struct {
			which int
			price float64
		}{
			{mt5StopSL, mt5ChartPrice(s.Spec, p, p.SL)},
			{mt5StopTP, mt5ChartPrice(s.Spec, p, p.TP)},
		} {
			price := w.price
			// A stop taken off the chart is drawn where the pointer has
			// it. A line being drawn from nothing is not: it is not this
			// stop yet, and the stop it would replace keeps its place until
			// the line is put down.
			if c := s.StopCarry; c != nil && !c.Fresh && c.Ticket == p.Ticket && c.Which == w.which {
				price = c.Price
			}
			if price <= 0 {
				continue // a stop a position does not carry is not a line
			}
			out = append(out, mt5PosStop{
				Key: fmt.Sprintf("mt5-stop-%d-%d", p.Ticket, w.which), Ticket: p.Ticket,
				Which: w.which, Price: price, Pos: p,
			})
		}
	}
	return out
}

// mt5StopSendPrices is the pair the server is given for a line drawn at price:
// the price being moved is carried over to the server's side of the spread, and
// the other is what the server already holds for the position.
func mt5StopSendPrices(sp mt5trade.Spec, p mt5trade.Position, which int, price float64) (float64, float64) {
	sl, tp := p.SL, p.TP
	if which == mt5StopSL {
		sl = mt5ServerPrice(sp, p, price)
	} else {
		tp = mt5ServerPrice(sp, p, price)
	}
	return sl, tp
}

// mt5StopRefusal says why a protective price may not be sent for p, "" when
// it may: a stop must sit on the side its position needs and a stops level
// away from the quote the server would act on. price is where the line stands
// on the chart, and the chart is the bid: a short's is carried a spread higher
// on its way to the server, and it is that price the rules are read against,
// not the one the line was drawn at.
func (a *application) mt5StopRefusal(p mt5trade.Position, which int, price float64) string {
	s := a.mt5View()
	sl, tp := mt5StopSendPrices(s.Spec, p, which, price)
	ref := s.Spec.Bid
	if p.Side == mt5trade.Sell {
		ref = s.Spec.Ask
	}
	if ref <= 0 {
		ref = p.PriceNow
	}
	if err := mt5StopsSide(p.Side, ref, sl, tp); err != nil {
		return mt5ErrorText(err)
	}
	if err := mt5CheckPositionStops(s.Spec, p, sl, tp); err != nil {
		return mt5ErrorText(err)
	}
	return ""
}

// drawMT5PosStops paints each position's stops across the plot, in the frame
// and with the price->pixel map the candles are drawn with, so zooming or
// panning can never pull a line off its price. A stop whose price has left the
// pane is not drawn: the line is the price, and one pinned to the edge would
// stand for a price the chart is not showing.
func (a *application) drawMT5PosStops(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	if !a.mt5ChartVisible() {
		if a.cell == a.activeCell() {
			s.StopLevels, s.Place = nil, mt5PosStop{}
		}
		return
	}
	// The switch put them away. Nothing is drawn and nothing keeps its place:
	// a tag left in StopLevels would still be laid out and pressed on, which
	// is a handle on a line nobody can see.
	if s.HideLines {
		s.StopLevels, s.Place = nil, mt5PosStop{}
		return
	}
	levels := a.mt5PosStops()
	// The position the pointer names, as the frame before this one left it —
	// the painter runs before the frame is built, so it reads what the last
	// build wrote. Its own lines keep their colour; another position's step
	// back, since they are still on the chart but are not being read.
	named := mt5Named(s)
	for i := range levels {
		lv := &levels[i]
		yy := y(lv.Price)
		if math.IsNaN(float64(yy)) || math.IsInf(float64(yy), 0) {
			continue
		}
		col := k.down
		if lv.Which == mt5StopTP {
			col = k.up
		}
		carried := s.StopCarry != nil && !s.StopCarry.Fresh && s.StopCarry.Ticket == lv.Ticket && s.StopCarry.Which == lv.Which
		if named != 0 && named != lv.Ticket && !carried {
			col = col.Alpha(0.4)
		}
		pattern := "dashed"
		if carried {
			pattern = "solid" // the line in hand is not one of the lines at rest
		}
		// A price the pane does not show is not drawn at all, and it is not
		// taken either: a line pinned to the edge would be a price that is
		// nowhere on the chart, and a handle on it would grab nothing.
		switch {
		case yy < plot.Y:
			lv.Off = -1
		case yy > plot.Y+plot.H:
			lv.Off = 1
		default:
			lv.Off = 0
			dash(p, plot.X, yy, plot.X+plot.W, yy, 1, col, pattern)
		}
		// The tag is an overlay laid out against the window rather than the
		// plot: it sits on its line, and a line the pane does not show has no
		// tag at all.
		lv.Y = a.mt5TagTop(yy - a.baseY - 11)
		// The line joins the frame's one list, where every tag is laid out
		// together: a stop's tag steps aside from the pill of its own position
		// and from the tags of the lines drawn before it, rather than being
		// stepped aside here from a list of its own (mt5LinePass). The one in
		// hand is the exception: its tag stands on it, since a tag that stepped
		// a row clear of a pill would name a price the line is not at.
		s.Lines = append(s.Lines, mt5Line{
			Kind: mt5LineStop, Key: lv.Key,
			Y: lv.Y, Off: int8(lv.Off),
			Line: lv.Off == 0,
			Tag:  lv.Off == 0 && lv.Price > 0,
			Hold: carried,
		})
	}
	// The line being drawn for a stop the position does not have — or for one
	// it has, being put somewhere else: it is the pointer's, so it is drawn
	// solid at whatever price it is at, and it is drawn over the stops at
	// rest rather than among them, since it is not one of them yet.
	s.Place = mt5PosStop{}
	if c := s.StopCarry; c != nil && c.Fresh {
		if pos, ok := a.mt5PositionByTicket(c.Ticket); ok {
			yy := y(c.Price)
			if !math.IsNaN(float64(yy)) && !math.IsInf(float64(yy), 0) {
				col := k.down
				if c.Which == mt5StopTP {
					col = k.up
				}
				// Held inside the pane: a line drawn at a price the chart
				// does not show would be a line nobody could see to move.
				yy = max(plot.Y+1, min(yy, plot.Y+plot.H-1))
				dash(p, plot.X, yy, plot.X+plot.W, yy, 1, col, "solid")
				s.Place = mt5PosStop{
					Key: "mt5-stop-place", Ticket: c.Ticket, Which: c.Which,
					Price: c.Price, Pos: pos,
					Y: a.mt5TagTop(yy - a.baseY - 11),
				}
			}
		}
	}
	s.StopLevels = levels
}

// mt5StopTagH is how tall a stop's tag is, and how far the pointer may be
// from its middle and still be pressing it: the tag is the handle, and the
// handle is the row as it was drawn, wherever the layout put it.
const mt5StopTagH = 19

// mt5PosStopsOverlay is what each stop says: a grip, which stop it is, and the
// price it acts at. The tag names the line and stands on it, so a press on the
// number is a press on the line — the line is what is taken, and dragging it is
// what moves it. Its ✕ takes the stop off the server, which used to mean taking
// the line in hand and then pressing another button.
func (a *application) mt5PosStopsOverlay(t *ui.Theme, k palette) {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	if s.HideLines {
		// The tags went with the lines: a price tag standing on nothing is a
		// line the trader would try to take hold of and not find. The lock
		// goes with the tag that carries it, since a line nobody can see is
		// not one to leave open.
		s.HoverStop = 0
		s.StopLock.shut()
		s.StopPad = mt5Pad{}
		return
	}
	// Which position the pointer names: the pill it is on, or the tag it is
	// on. Both are written by the pointer itself (mt5UpdateHover), since a
	// tag lets the presses through to the chart under it and an element the
	// pointer passes through is one no hover reaches. Everything drawn here
	// is read against it, so that a stop says whether it belongs to the
	// position the pointer is on.
	named := mt5Named(s)
	// A lock is held by being read: the rows below say which one the pointer
	// is on, and a frame that says nothing on the way out is a lock that
	// nobody is holding any more. The clock is wound by the row that finds
	// the pointer, so a trader reading a price does not have the lock shut
	// under the hand.
	s.StopLock.Hover = false
	a.mt5DropPointerBoxes(mt5BoxStop)
	for i := range s.StopLevels {
		lv := s.StopLevels[i]
		// Where the tag stands is the pass's, not this build's: the column of
		// tags is one column for every kind of line (mt5LinePass), so a stop's
		// tag steps aside from the pill of its own position and from the
		// closes drawn before it. A line the pane does not show has no tag.
		line, laid := s.mt5LineOf(mt5LineStop, lv.Key)
		if !laid || line.TagY < 0 {
			continue
		}
		col := k.down
		if lv.Which == mt5StopTP {
			col = k.up
		}
		carried := s.StopCarry != nil && s.StopCarry.Ticket == lv.Ticket && s.StopCarry.Which == lv.Which
		hint, ink := "", col
		if carried {
			// A line in hand says what letting go does, and says so in red
			// where the server would refuse the price it is at: the refusal
			// is read while the line moves, not after it is down.
			hint = lang.T("松开落定，Esc 放弃")
			if why := a.mt5StopRefusal(lv.Pos, lv.Which, lv.Price); why != "" {
				hint, ink = lang.T("这里不能放"), k.down
			}
		}
		hover := s.HoverStop == lv.Ticket && s.HoverStopWhich == lv.Which
		if hover {
			// A pointer on it means this position is the one being read: its
			// pill and its other stop light with it.
			named = lv.Ticket
			// And a pointer on the tag of a line whose padlock is open is
			// what holds that lock open.
			if s.StopLock.holds(lv.Ticket, lv.Which) {
				s.StopLock.Hover = true
				s.StopLock.At = time.Now()
			}
		}
		// Lit: this stop belongs to the position the pointer names. Dimmed:
		// the pointer is on another one, and the chart still holds this. A
		// line in hand is never dimmed — it is the one thing moving.
		lit := named == lv.Ticket
		dim := named != 0 && !lit && !carried
		col = mt5Dim(dim, col)
		bg, border := k.field, col.Alpha(0.45)
		switch {
		case carried:
			border = col.Alpha(0.9)
		case lit:
			// The tag borrows the colour of its own line: two stops of one
			// position then read as a pair without the ticket being read.
			bg, border = col.Alpha(0.14), col.Alpha(0.95)
		case dim:
			bg, border = k.field.Alpha(0.55), col.Alpha(0.18)
		}
		if hover {
			bg = k.chip
		}
		// The tag is a read-out, not a button: the line under it is what the
		// pointer takes, and the tag says which line that is. Nothing here
		// takes a pointer of its own, not even a number with an estimate
		// behind its tip — only the ✕ does, and it takes the stop off the
		// server rather than taking the line.
		a.mt5TagRow(mt5TagRow{
			Line: line, Box: mt5PointerBox{Ticket: lv.Ticket, Which: lv.Which},
			Y: line.TagY, Height: mt5StopTagH, PadX: 6, Gap: 5, Radius: 4,
			// The name says whose stop it is, and which: the tag itself has
			// room for two letters and a price.
			Label:  lang.F("%s #%d %s", mt5StopName(lv.Which), lv.Ticket, mt5PriceText(lv.Price, s.Spec.Digits)),
			Bg:     bg,
			Border: border,
			Build: func(dy func() float32) {
				// The padlock leads the tag, and it is there only while the
				// pointer is on the tag or the line is already open: a lock on
				// every tag all the time would be a row of padlocks across the
				// market. It leads rather than ends the row because the tag is
				// taken hold of near the axis, where the price prints and where
				// a press is the press that drags the line — it must not land
				// on the lock instead.
				if open := s.StopLock.holds(lv.Ticket, lv.Which); !carried && (hover || open) {
					mark, said := mt5LineLockIcon, lang.T("解锁：按下这把锁，之后才能拖动这条线")
					if open {
						mark, said = mt5LineOpenIcon, lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")
					}
					// Where it was drawn is what the press opens it by: the
					// press is read by the module's own input, before anything
					// laid over the chart can take it, and before the pointer
					// is a button held down and no longer a pointer on a tag.
					// The box is taken as it paints: at the build the element
					// has not been laid out yet, and a box read there is none.
					// It is the row's box moved by the pose, since the pad is
					// drawn inside a row the pose has moved: a pad left where
					// the layout put it is a lock nobody can press once the
					// tag has followed the market.
					mt5PillButton(k, lv.Key+"-lock", said, mark, col, open, false).PassThrough(true).
						DrawOver(func(_ *ui.Painter, box ui.Rect) {
							if box.W > 0 && box.H > 0 {
								box.Y += dy()
								s.StopPad = mt5Pad{Ticket: lv.Ticket, Which: lv.Which, R: box}
							}
						})
				}
				ui.Icon(gripIcon).Style(mygostyle.Width(9), mygostyle.Height(9), mygostyle.TextColor(col.Alpha(0.5))).PassThrough(true)
				fixedText(span(mt5StopShort(lv.Which), 10.5, col, 650)).PassThrough(true)
				fixedText(span(mt5PriceText(lv.Price, s.Spec.Digits), 11, mt5Dim(dim, t.Text), 400)).PassThrough(true)
				// What the stop is worth if it is the price that closes the
				// position: the number the line is placed for, and the one that
				// changes while it is being dragged. It carries no tip of its
				// own: a number that took the pointer would be a dead spot in
				// the middle of the handle.
				if est, ok := mt5ProfitAtChart(s.Spec, lv.Pos, lv.Price); ok {
					fixedText(span(mt5SignedMoney(est, s.Account.Currency), 10.5, mt5Dim(dim, k.move(est)), 500)).PassThrough(true)
				}
				if hint != "" {
					fixedText(span(hint, 10.5, ink, 600)).PassThrough(true)
				}
				if hover && !carried {
					b := mt5PillButton(k, lv.Key+"-off",
						lang.F("把 #%d 的%s从服务器上删掉", lv.Ticket, mt5StopName(lv.Which)),
						clearIcon, k.down, false, !a.mt5CanWrite())
					b.OnClick(func() {
						defer a.publishUI()
						target, which := lv.Pos, lv.Which
						a.mt5StopRemoveAt(target, which)
					})
				}
			},
		})
	}
	// The tags have said where the pointer is, so this is the frame that can
	// tell a lock still being read from one nobody has touched.
	s.mt5StopLockShut()
	// The line being drawn for a stop: it says which of the two it would be at
	// the price it stands at, since that is read from the side of the
	// position's own price rather than chosen beforehand, and it says so in
	// red where the server would refuse that price — the refusal is read
	// while the line is still moving, not after it is down.
	if gv := s.Place; gv.Price > 0 {
		col := k.down
		if gv.Which == mt5StopTP {
			col = k.up
		}
		name := mt5StopName(gv.Which)
		// The line says what it would be worth rather than how to put it
		// down: the press that drew it is the press that ends it, and the one
		// thing still being decided is where — which is a price, and what
		// that price costs. A refusal says itself instead, since a price the
		// server would not take is worth no money at all.
		hint, ink := "", col
		if why := a.mt5StopRefusal(gv.Pos, gv.Which, gv.Price); why != "" {
			hint, ink = lang.T("这里不能放"), k.down
		}
		// The tag sits on its line and is not stepped aside from anything:
		// a tag that moved away from the pointer would name a price the
		// pointer is not on.
		//
		// It takes no pointer of its own, and for this tag that is not a
		// matter of taste: the tag follows the pointer, so the press that
		// puts the line down is a press on its own number, and a row that
		// took the press would leave the line in hand wherever the trader
		// pressed — the tag being over the pointer is the one patch of
		// market the line can never be stood down from. So it passes the
		// pointer to the chart and the chart's own press stands the line.
		// Escape is the way out, as it is for every line in hand.
		row := ui.Row().Key(gv.Key).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(axisW+8), mygostyle.Top(gv.Y), mygostyle.Height(mt5StopTagH), mygostyle.Padding(0, 6), mygostyle.Gap(5), mygostyle.Align(mygostyle.Center), mygostyle.Radius(4), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(col.Alpha(0.6))).PassThrough(true).
			Label(lang.F("%s %s", name, mt5PriceText(gv.Price, s.Spec.Digits)))
		row.Children(func() {
			fixedText(span(name, 10.5, col, 650)).PassThrough(true)
			fixedText(span(mt5PriceText(gv.Price, s.Spec.Digits), 11, t.Text, 400)).PassThrough(true)
			// The risk or the reward of the line as it stands: a stop is
			// placed at a price because of what it costs, and that is worth
			// reading before the press that commits it.
			if est, ok := mt5ProfitAtChart(s.Spec, gv.Pos, gv.Price); ok {
				fixedText(span(mt5SignedMoney(est, s.Account.Currency), 10.5, k.move(est), 500)).PassThrough(true)
			}
			if hint != "" {
				fixedText(span(hint, 10.5, ink, 600)).PassThrough(true)
			}
		})
	}
}

// mt5StopToggleLock opens the padlock on one stop line, or shuts the one that
// is open. Opening is what makes a line the pointer's; the lock is per line and
// never per position, since a stop and its target are a key apart on the chart
// and a hand apart in what moving them costs.
func (a *application) mt5StopToggleLock(ticket int64, which int) {
	s := a.mt5View()
	l := &s.StopLock
	if l.holds(ticket, which) {
		l.shut()
		return
	}
	*l = mt5StopLock{Ticket: ticket, Which: which, At: time.Now()}
}

// mt5StopLockTouch winds the clock of a lock the pointer is still within reach
// of. A hand on the line the lock opens is a hand still working on it, so a
// pointer resting there — aiming, reading the figure it would cost — keeps the
// lock it is about to use. It does not shut one: the lock outlives the pointer
// leaving both the tag and the line, and what shuts it is the clock
// (mt5StopLockShut), the padlock pressed again, and the line being put down.
func (a *application) mt5StopLockTouch(y float32) {
	s := a.mt5View()
	l := &s.StopLock
	if l.Ticket == 0 || l.Hover {
		return
	}
	if i := a.mt5StopAt(y); i >= 0 {
		if lv := s.StopLevels[i]; l.holds(lv.Ticket, lv.Which) {
			l.At = time.Now()
		}
	}
}

// mt5StopAt is the stop line the pointer at y is meant for, as an index into
// StopLevels, or -1. The line is the first handle and the nearest one wins,
// since a position's two stops are often a few points apart; the tag that
// names one is the second, taken as it was drawn, because one the layout
// stepped aside from a pill names a line that is not under it and a press on
// the number is still a press on the line it names.
func (a *application) mt5StopAt(y float32) int {
	s := a.mt5View()
	m := a.mapper()
	take, gap := -1, float32(hitTolerance)
	for i := range s.StopLevels {
		// A stop the pane does not show is not drawn, and it is not taken
		// either: a handle on the edge would grab a price that is not on
		// the chart.
		yy := m.y(s.StopLevels[i].Price)
		if yy < 0 || yy > a.plotH {
			continue
		}
		if d := float32(math.Abs(float64(yy - y))); d <= gap {
			take, gap = i, d
		}
	}
	if take >= 0 {
		return take
	}
	gap = mt5StopTagH
	for i := range s.StopLevels {
		// The tag as the pass laid it out, not as its line is: one stepped
		// aside from a pill sits where it is drawn, and a press on the number
		// is still a press on the line it names.
		line, laid := s.mt5LineOf(mt5LineStop, s.StopLevels[i].Key)
		if !laid || line.TagY < 0 || y < line.TagY || y > line.TagY+mt5StopTagH {
			continue
		}
		if d := float32(math.Abs(float64(line.TagY + mt5StopTagH/2 - y))); d < gap {
			take, gap = i, d
		}
	}
	return take
}

// mt5StopShort is a stop's name in the width a tag has for it: the two letters
// every terminal prints on a chart.
func mt5StopShort(which int) string {
	if which == mt5StopSL {
		return "SL"
	}
	return "TP"
}

// mt5PosStopInput takes the pointer for the stops, before the lines drawn for
// the next order and before the chart pans. A stop already on the chart is the
// pointer's only for the drag that takes it: the button goes down within reach,
// the pointer travels grabSlop, and the release puts it down and sends it. A
// press that never moves takes nothing and sends nothing, so a line under a
// click is a line nothing happened to. A line being drawn follows the pointer
// without a button and is stood by a press. It reports whether it took the
// event.
func (a *application) mt5PosStopInput(ev ui.PointerEvent, inPlot bool) bool {
	s := a.mt5View()
	if !a.mt5ChartVisible() || !a.mapReady() {
		return false
	}
	if a.mt5View().Reduce.Carry != nil {
		return false // one line in one hand
	}
	a.mt5StopStale() // a line whose position is gone is not there to be taken
	// The padlock is pressed by where it was drawn, before any line is taken:
	// it is drawn while the pointer is on its tag, and the press is the frame
	// in which the pointer is a button held down — see mt5Pad.
	if ev.Kind == ui.PointerPress && ev.Button == 0 {
		if pad := s.StopPad; pad.hits(ev.X+a.bounds.X, ev.Y+a.bounds.Y) {
			a.mt5StopToggleLock(pad.Ticket, pad.Which)
			a.repaint()
			return true
		}
	}
	// A lock is wound by a pointer within reach of the line it names, and it
	// outlives the pointer leaving the tag: what shuts it is the clock, so that
	// the walk from the tag to the line is not a lock shut under the hand.
	if s.StopCarry == nil && ev.Kind == ui.PointerMove {
		a.mt5StopLockTouch(ev.Y)
	}
	if s.StopCarry == nil && ev.Kind != ui.PointerPress {
		return false
	}
	// The lines drawn for the next order are the pointer's while they are
	// being placed or carried: two lines in one hand is no line in hand.
	if s.Line != nil && s.Line.inHand() {
		return false
	}
	m := a.mapper()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || !inPlot {
			return false
		}
		if s.StopCarry != nil {
			// A line still being drawn is stood by this press; a stop
			// already on the chart is armed again — the release of the drag
			// that should have ended it never arrived, or the send it ended
			// in was refused and the line is still the trader's. The price
			// it stands at is kept either way.
			if s.StopCarry.Fresh {
				a.mt5StopCommit()
			} else {
				s.StopCarry.Moved = false
				s.StopCarry.PressY = ev.Y
			}
			return true
		}
		// The line is the first handle and the tag that names it the second;
		// which one the press is on is read the same way the pointer leaving
		// the line is.
		//
		// A shut line is not the pointer's: the press that finds it is the
		// press that pans the chart, which is what keeps a stop from being
		// moved by a hand that meant to pan. The padlock on its tag is what
		// opens it, and only for that one line.
		s.mt5StopLockShut()
		take := a.mt5StopAt(ev.Y)
		if take < 0 {
			return false
		}
		if lv := s.StopLevels[take]; !s.StopLock.holds(lv.Ticket, lv.Which) {
			return false
		}
		lv := s.StopLevels[take]

		// Where the press fell is kept with the line: it does not follow
		// until the pointer has travelled grabSlop away from it, so a press
		// that never moves takes nothing.
		s.StopCarry = &mt5StopCarry{
			Ticket: lv.Ticket, Which: lv.Which, Price: lv.Price,
			From: lv.Price, Symbol: lv.Pos.Symbol, PressY: ev.Y,
		}
		return true
	case ui.PointerMove:
		if s.StopCarry == nil {
			return false
		}
		// A line being drawn follows the pointer with no button held; a
		// stop at rest waits for the button to be held and to travel.
		if !s.StopCarry.Fresh && !s.StopCarry.Moved {
			if math.Abs(float64(ev.Y-s.StopCarry.PressY)) <= grabSlop {
				return true
			}
			s.StopCarry.Moved = true
		}
		// A carried stop stays under the pointer whatever the buttons are
		// doing, and the pointer is held inside the pane so the line can
		// never be carried off the chart and lost.
		yy := max(float32(0), min(ev.Y, a.plotH))
		if price := mt5LinePrice(s.Spec, m.sc.at(yy, m.ax)); price > 0 {
			moved := price != s.StopCarry.Price
			s.StopCarry.Price = price
			if s.StopCarry.Fresh {
				// The side is read again as the line moves: a line drawn
				// over the quote the server acts on is a target and one
				// drawn under it a stop, so crossing that quote changes
				// what the line says before it is put down — and a line
				// drawn between the quote and the position's own opening
				// price stays a stop, which is the trade locked in.
				if p, ok := a.mt5PositionByTicket(s.StopCarry.Ticket); ok {
					s.StopCarry.Which = a.mt5StopSideAt(p, price)
				}
			}
			if moved {
				a.mt5LineMoved()
			}
		}
		return true
	case ui.PointerRelease:
		// The release is what puts a dragged stop down, and putting it down
		// is what sends it: one press and one drag are the whole gesture,
		// the way a terminal holds a line to the pointer. A line let go of
		// where it was taken from is let go of and nothing more — a round
		// trip that changes nothing can still fail. A line being drawn is
		// stood by a press, not by the button the drawing started with.
		if s.StopCarry == nil || s.StopCarry.Fresh {
			return s.StopCarry != nil
		}
		if s.StopCarry.Price != s.StopCarry.From {
			a.mt5StopCommit()
		} else {
			s.StopCarry = nil
			// A line let go of where it was taken from is a line put back,
			// and a line put back is not still open to the pointer.
			s.StopLock.shut()
		}
		return true
	}
	return false
}

// mt5StopCommit puts the carried stop down and sends it. A line put back where
// it was sends nothing: a round trip that changes nothing is one that can
// still fail. A price the server would refuse is refused here, before the
// round trip, and the position keeps the stops it has.
func (a *application) mt5StopCommit() {
	s := a.mt5View()
	c := s.StopCarry
	if c == nil {
		return
	}
	// A line put down is a line the pointer has finished with, and the lock
	// shuts with it: a stop lands locked, as the pair drawn for the next
	// order does.
	s.StopLock.shut()
	var p mt5trade.Position
	found := false
	for _, q := range a.mt5Positions() {
		if q.Ticket == c.Ticket {
			p, found = q, true
			break
		}
	}
	if !found {
		s.StopCarry = nil
		s.Message = lang.T("这个持仓已经不在了")
		return
	}
	if c.Fresh {
		// A line drawn from nothing is weighed against the stop the position
		// already has on the side it was put down: drawn exactly on top of
		// it, it asks the server for nothing, as a carried stop put back
		// where it was does.
		c.From = mt5ChartPrice(s.Spec, p, p.SL)
		if c.Which == mt5StopTP {
			c.From = mt5ChartPrice(s.Spec, p, p.TP)
		}
	}
	if math.Abs(c.Price-c.From) <= s.Spec.Point*0.5 {
		s.StopCarry = nil
		return // put back where it was
	}
	// A send already on its way is the one refusal that costs the line
	// nothing: it is not this line the server is busy with, and the press
	// that puts it down can be made again once it is back. Any other refusal
	// is a reason the line may not be sent at all, and the line goes.
	if s.Writing || s.Querying {
		s.Message = a.mt5WriteBlocked()
		return
	}
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.StopCarry = nil
		s.Message = blocked
		return
	}
	if why := a.mt5StopRefusal(p, c.Which, c.Price); why != "" {
		s.StopCarry = nil
		s.Message = why
		return
	}
	s.StopCarry = nil
	sl, tp := mt5StopSendPrices(s.Spec, p, c.Which, c.Price)
	// The figure the panel reports is where the line stands on the chart,
	// which is the price the position is taken out at; the server is given
	// that price carried a spread for a short, and naming that one would
	// name a place no line on this chart stands.
	msg := lang.F("已把 #%d 的%s改到 %s", p.Ticket, mt5StopName(c.Which),
		mt5PriceText(c.Price, s.Spec.Digits))
	if c.From <= 0 {
		msg = lang.F("已给 #%d 设上%s %s", p.Ticket, mt5StopName(c.Which),
			mt5PriceText(c.Price, s.Spec.Digits))
	}
	a.mt5SendStops(p, sl, tp, msg)
}

// mt5StopPlace draws a line for a position out of nothing. It is the pill's
// one way to a protective price, and the only way a position that has neither
// has: no handles are drawn for the stops a position does not carry, since a
// chart with several positions on it would carry two handles each, none of
// them a price anyone set. The line arrives on the side a stop habitually goes
// and clear of the price, so that it can be seen; which of the two it becomes
// is read from where it is put, not chosen beforehand.
func (a *application) mt5StopPlace(p mt5trade.Position) {
	// The line is painted from this state rather than built from it, so the
	// write has to ask for the frame: a line nobody is shown is a line
	// nobody can put down.
	defer a.publishUI()
	s := a.mt5View()
	if !a.mt5ChartVisible() || !a.mapReady() {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	// Drawing a line sends nothing either, so a send already on its way is no
	// reason to refuse it: the same gate the tag had.
	if blocked := a.mt5WriteBlocked(); blocked != "" && !s.Writing && !s.Querying {
		s.Message = blocked
		return
	}
	if s.Line != nil && s.Line.inHand() {
		// Two lines in one hand is no line in hand.
		s.Message = lang.T("先点一下图表，把画线下单的线放下")
		return
	}
	if s.StopCarry != nil {
		// Pressing the mark again takes the line back: a line nobody wants
		// is a line that sends nothing.
		s.StopCarry = nil
		return
	}
	price := a.mt5StopStartPrice(p, mt5StopSL)
	if price <= 0 {
		s.Message = lang.T("还没有行情报价，无法画线")
		return
	}
	s.StopCarry = &mt5StopCarry{
		Ticket: p.Ticket, Which: a.mt5StopSideAt(p, price), Price: price,
		Symbol: p.Symbol, Fresh: true,
	}
	// A line drawn on a chart whose lines are put away would be drawn out of
	// sight: drawing one is asking to see it.
	s.HideLines = false
	s.Message = ""
}

// mt5StopStartPrice is where a protective price a position does not carry is
// first put: a share of what the chart shows away from the quote the server
// would act on, on the side that stop belongs, and never nearer than the
// market's own minimum. The pointer takes it from there at once.
func (a *application) mt5StopStartPrice(p mt5trade.Position, which int) float64 {
	s := a.mt5View()
	ref := s.Spec.Bid
	if p.Side == mt5trade.Sell {
		ref = s.Spec.Ask
	}
	if ref <= 0 {
		return 0
	}
	span := a.mt5LineSpan(s.Spec.Bid)
	dist := span * mt5LineStartSpan
	// The entry is a tag on the chart, and one that opens within a couple of
	// pills of the price line cannot be told from the pill: keep three of them
	// between, whatever share of the view 12% comes to.
	if a.mapReady() {
		if m := a.mapper(); m.h > 0 {
			dist = max(dist, span*mt5StopEntryRoom/float64(m.h))
		}
	}
	if least := s.Spec.Points(s.Spec.StopsLevel) * 2; least > dist {
		dist = least
	}
	if dist <= 0 {
		return 0
	}
	dir := direction(p.Side)
	if which == mt5StopSL {
		dir = -dir // a stop stands on the losing side of its position
	}
	return mt5LinePrice(s.Spec, ref+dir*dist)
}

// mt5StopDrop lets the carried line go and sends nothing: the pointer has it
// at a price that is not meant, and the position keeps the stops it has. A
// stop the position never carried simply goes.
func (a *application) mt5StopDrop() {
	s := a.mt5View()
	s.StopCarry = nil
	// Escape puts the line back where it was, and a line put back is not one
	// the pointer is still on.
	s.StopLock.shut()
}

// mt5SendStops sends a position's stops and says in the panel what came of
// it; okMsg is what the panel says when the server took them. A panic must
// not be the end of the window, and Writing must come back or the panel is
// shut for good.
func (a *application) mt5SendStops(target mt5trade.Position, sl, tp float64, okMsg string) {
	s := a.mt5View()
	s.Writing = true
	s.Message = lang.T("正在设置止损止盈…")
	a.repaint()
	client := a.mt5Client()
	a.spawn(func() {
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 stop line", r)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("设置止损止盈时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer client.Disconnect()
		_, err := client.SetStops(ctx, target, sl, tp)
		msg := okMsg
		if err != nil {
			msg = mt5ErrorText(err)
		}
		a.post(func() {
			mt5.mu.Lock()
			s.Writing = false
			s.Message = msg
			mt5.mu.Unlock()
		})
		a.refreshMT5()
	})
}

// mt5StopRemoveAt takes one of a position's protective prices off the server
// and leaves the other as it was. The tag's ✕ is the only way to it now: a
// stop used to be removed by taking its line in hand and pressing another
// button, which is two presses and a guess about which line is held.
func (a *application) mt5StopRemoveAt(p mt5trade.Position, which int) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	// The line in hand is the line being deleted: left there, the drag that
	// follows the ✕ would carry a price the server no longer holds and put it
	// back with a modify nobody asked for.
	if c := s.StopCarry; c != nil && c.Ticket == p.Ticket && c.Which == which {
		s.StopCarry = nil
	}
	sl, tp := p.SL, p.TP
	if which == mt5StopSL {
		if sl <= 0 {
			return // nothing on the server to remove
		}
		sl = 0
	} else {
		if tp <= 0 {
			return
		}
		tp = 0
	}
	a.mt5SendStops(p, sl, tp, lang.F("已取消 #%d 的%s", p.Ticket, mt5StopName(which)))
}
