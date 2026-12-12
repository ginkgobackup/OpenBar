package main

import (
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The toolbar's shapes. The strip is what it has always been — one row of
// controls, three when the plot is narrow — and the other two are the rows a
// trader may pick instead from the bar's own account panel, where the press is
// the change: the page's top band and its mirror at the page's other edge.
//
// They are shapes of the same ten controls, not three tools: each one draws
// the account, the order's size, the two buttons that send it and the handles
// on what is open, and each keeps the labels the tests look them up by. What
// changes is where they stand and how much of the chart they stand on. None of
// them carries an off switch: the eye is there — out of sight is not off — and
// the switch that takes MT5 ordering away is 工具 › MT5 下单's, where it always
// was.
const (
	mt5BarStrip  = ""     // the strip, and the shape a pane with no room for another falls back to
	mt5BarTop    = "top"  // a row across the top of the page, over every chart at once
	mt5BarBottom = "dock" // the same row at the page's other edge, under every chart at once
	// mt5BarStripAsked is the strip chosen on purpose, the one key that is not
	// a shape of its own: "" is nothing chosen yet, which is a layout of one
	// chart's strip and a layout of several charts' band. Without it the trader
	// who wants the strip back in the chart of a layout could not say so, and
	// the trader who never chose anything would never see the band.
	mt5BarStripAsked = "strip"
)

// mt5BarStyles are the shapes in the order the account panel offers them: the
// strip first, since it is the one a plot keeps, then the two bands, since they
// are the ones that are not the chart's at all — the top band and, below it,
// its mirror at the page's other edge.
var mt5BarStyles = []string{mt5BarStrip, mt5BarTop, mt5BarBottom}

// mt5BarAsked is the key the panel writes for a shape: the strip's chip says
// "the strip" rather than "nothing", so that choosing it takes the bar out of
// the page's row on a layout where nothing chosen puts it there.
func mt5BarAsked(style string) string {
	if style == mt5BarStrip {
		return mt5BarStripAsked
	}
	return style
}

// mt5BarStyleName is a shape's name in the language shown — the one the
// panel's chips carry, and the one a key of a later build is never asked for:
// that one is drawn as the strip, and the strip has a name.
func mt5BarStyleName(style string) string {
	switch style {
	case mt5BarTop:
		return lang.T("顶部通栏")
	case mt5BarBottom:
		return lang.T("底部通栏")
	}
	return lang.T("横条")
}

// mt5BarStyle is the shape asked for, "" for the strip. A key this build does
// not know — a file written by a later one — is the strip.
//
// Nothing asked for is not nothing: a layout of several charts draws the bar at
// the page's top, where it spans them all, because a bar kept inside one of
// them is a bar the other three do not have and a panel squeezed into one
// chart's points. A layout of one chart keeps it in the plot, where it has
// always been.
func (a *application) mt5BarStyle() string {
	if a.set.MT5Bar == mt5BarStripAsked {
		return mt5BarStrip
	}
	for _, style := range mt5BarStyles {
		if style != mt5BarStrip && style == a.set.MT5Bar {
			return style
		}
	}
	if a.shownCells() > 1 {
		return mt5BarTop
	}
	return mt5BarStrip
}

// mt5BarShapeRow is the account panel's shape picker: one chip for each
// shape, and the press is the change. The bar stands on the chart behind the
// panel, so the shape changes while the pointer is still on the chip — which
// is the whole point of picking it here rather than in the settings dialog,
// where a shape chosen blind would be confirmed after the fact.
func (a *application) mt5BarShapeRow(t *ui.Theme, k palette) {
	chosen := a.mt5BarStyle()
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(5), mygostyle.Wrap(true)).Children(func() {
		for _, style := range mt5BarStyles {
			style := style
			on := style == chosen
			b := ui.ButtonBase().Key("mt5-bar-shape-"+style).Style(mygostyle.Height(26), mygostyle.PaddingX(9), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(mt5BarStyleName(style))
			ink := t.Text
			if on {
				b.Style(mygostyle.Background(k.accent.Alpha(0.16)), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.5)))
				ink = k.accent
			} else {
				b.Style(mygostyle.Background(k.bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line),
					mygostyle.Hover(mygostyle.Background(k.hover), mygostyle.BorderColor(k.line)))
			}
			b.Children(func() {
				fixedText(ui.Span{Text: mt5BarStyleName(style), Style: mygostyle.Of(mygostyle.FontSize(11.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink))})
			})
			b.OnClick(func() {
				defer a.publishUI()
				if !on {
					a.set.MT5Bar = mt5BarAsked(style)
					a.save()
				}
			})
		}
	})
}

// mt5BarBox is where a shape puts the toolbar, in the plot's own points.
type mt5BarBox struct {
	X, Y, W, H float32
}

// mt5BarBoxFor is where the strip goes, in the plot's own points. The two bands
// are the page's rows rather than the plot's: they have no place in a chart and
// no plot is too small for them, so they answer with no box at all.
func (a *application) mt5BarBoxFor(style string) (mt5BarBox, bool) {
	if style == mt5BarTop || style == mt5BarBottom {
		return mt5BarBox{}, false
	}
	w, h := a.mt5BarSize()
	x, y := a.mt5BarAt()
	return mt5BarBox{X: x, Y: y, W: w, H: h}, true
}

// mt5BarShown is the shape the bar is drawn as here: the strip, or the band the
// page draws along its own edge.
func (a *application) mt5BarShown() (string, mt5BarBox) {
	style := a.mt5BarStyle()
	if style == mt5BarTop || style == mt5BarBottom {
		// A band is drawn by the page rather than by a chart, so it is
		// drawn as itself wherever the page has any width at all. The box it
		// answers with is the strip's: it is where the bar would have stood,
		// which is the one thing that reads the box — where the dialog above
		// the bar begins.
		box, _ := a.mt5BarBoxFor(mt5BarStrip)
		return style, box
	}
	if box, ok := a.mt5BarBoxFor(style); ok {
		return style, box
	}
	box, _ := a.mt5BarBoxFor(mt5BarStrip)
	return mt5BarStrip, box
}

// mt5BandH is the row a band takes from the page at width w: the strip's own
// rows, since it is the same ten controls, so that a bar that would have
// stacked in a narrow plot stacks here too rather than running over the page.
func mt5BandH(w float32) float32 {
	l := mt5BarLayoutFor(w)
	rows := 1
	switch {
	case l.Split:
		rows = 3
	case l.Stacked:
		rows = 2
	}
	return float32(rows*mt5BarRowH) + float32(4*(rows-1))
}

// mt5BandOn is whether the bar is the page's row of this shape here: the shape
// asked for, the bar shown, and a chart of the terminal's own market for it to
// order on. It is asked from the page and from each chart alike, so it reads
// the bar's cell rather than the cell being built.
func (a *application) mt5BandOn(style string) bool {
	s := a.mt5View()
	if !s.On || s.BarHidden || a.mt5BarStyle() != style {
		return false
	}
	if len(a.cells) == 0 {
		return false
	}
	_, ok := mt5SymbolOf(a.mt5BarCell().symbol)
	return ok
}

func (a *application) mt5TopBandOn() bool    { return a.mt5BandOn(mt5BarTop) }
func (a *application) mt5BottomBandOn() bool { return a.mt5BandOn(mt5BarBottom) }

// mt5BarPageOn is whether the bar is one of the page's own rows rather than a
// chart's: either band, whichever edge it holds. The panels that hang over the
// charts are the page's when this is true, since a page row leaves no chart
// for them to be clipped by.
func (a *application) mt5BarPageOn() bool { return a.mt5TopBandOn() || a.mt5BottomBandOn() }

// mt5BottomBandRoom is the row the bottom band takes from the page here: its
// height where it is drawn, and nothing where it is not — the charts' own room
// below them, which the panels dragged over the page may use.
func (a *application) mt5BottomBandRoom() float32 {
	if !a.mt5BottomBandOn() {
		return 0
	}
	return mt5BandH(a.area.W)
}

// mt5BarDrag puts the strip where the pointer has left it, kept inside the
// plot: a strip covering the last three bars is a strip the trader moves, not
// one they read around. The offset is kept in the settings' own state, so the
// strip comes back where it was put when the chart is read again.
func (a *application) mt5BarDrag(panel ui.Element, box mt5BarBox, h float32) (float32, float32) {
	s := a.mt5View()
	return a.mt5PanelDrag("mt5-bar-strip", panel, &s.BarAt, box.X, box.Y, box.W, h, a.plotW, a.plotH)
}

// mt5BarStripRows are the strip's rows: one of controls, two when the bar is
// too narrow for one, three when it is too narrow for the buttons that send as
// well. The band draws them too — it is the same ten controls on a row that
// spans the page — so the two shapes cannot drift apart.
func (a *application) mt5BarStripRows(t *ui.Theme, k palette, l mt5BarLayout) {
	// A bar with no room to spare closes its gaps a little: two points
	// between controls is still a gap, and the last of it is what keeps the
	// send button inside the bar.
	gap := float32(3)
	if l.Brief {
		gap = 2
	}
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mt5BarRowH), mygostyle.Gap(gap), mygostyle.Align(mygostyle.Center)).Children(func() {
		a.mt5AccountPill(t, k, l)
		// The pill is a chip with a border of its own: a narrow bar
		// leaves the line out rather than the room it takes.
		if !l.Brief {
			replayDivider(k, l.Compact)
		}
		a.mt5OrderFields(t, k, l)
		// What sends it stands at the end of the fields when the row has
		// the room; a bar too narrow for both puts them a row apart, and
		// they fill that row between them, where a row of their own is
		// the room they have.
		if !l.Split {
			a.mt5OrderSends(t, k, l)
		}
		// What is open stands at the other end of the bar from what is
		// being sent: the two are one press apart, and the space between
		// them is what says so. A narrow bar puts them a row apart
		// instead, where that space is all that is left.
		if !l.Stacked {
			ui.Box().Style(mygostyle.Grow(1))
			a.mt5PositionHandles(t, k)
			a.mt5BarSwitches(t, k, l)
		}
	})
	if l.Split {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mt5BarRowH), mygostyle.Gap(gap), mygostyle.Align(mygostyle.Center)).Children(func() {
			a.mt5OrderSends(t, k, l)
		})
	}
	if l.Stacked {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mt5BarRowH), mygostyle.Gap(gap), mygostyle.Align(mygostyle.Center)).Children(func() {
			a.mt5PositionHandles(t, k)
			// The two ways to place an order take the second row with the
			// handles: a row that holds an account and an order has no
			// room left for the lines that would place it. They stand
			// apart from what is open, which they do not act on.
			replayDivider(k, true)
			a.mt5LineButton(t, k, true)
			a.mt5PendLineButton(t, k, true)
			ui.Box().Style(mygostyle.Grow(1))
			a.mt5BarSwitches(t, k, l)
		})
	}
}

// mt5BarTopDraw is the band: the strip's own rows, drawn across the top of the
// page rather than inside one chart of it. It is not a shape over the candles,
// so it has no drag, no shadow and no offset — where it stands is the page's,
// and every chart begins under it. That is what makes it the shape for a
// layout of several: a strip kept inside one plot is a strip the other charts
// do not have.
func (a *application) mt5BarTopDraw(t *ui.Theme, k palette, w float32) {
	h := mt5BandH(w)
	band := ui.Column().Key("mt5-trading-bar").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(h), mygostyle.Padding(0, 8), mygostyle.Background(k.field), mygostyle.BorderWidth(1, 0, 0, 0), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line)).
		Label(lang.T("MT5 下单工具栏"))
	// The band is the page's row rather than a chart's, so it is not one of the
	// shapes mt5BarDrag puts anywhere: it is registered on its own, or the
	// pointer on it would hold nothing and the page's bar would be built again
	// by every read the terminal makes (mt5PointerOnPanel).
	a.mt5PanelPointerOn(band, "mt5-bar-band-top")
	band.Children(func() {
		a.mt5BarStripRows(t, k, mt5BarLayoutFor(w))
	})
	a.mt5NoticeUnderBand(t, k, h)
}

// mt5BarBottomDraw is the same band at the page's other edge, and the same row
// of controls: the account, the size, the two buttons that send and the
// handles, drawn across the width of the page under every chart at once. What
// it takes it takes from the charts, which end above it, rather than from a
// plot it would cover — a band over the last bars of a chart is a band over
// the prices being read.
func (a *application) mt5BarBottomDraw(t *ui.Theme, k palette, w float32) {
	h := mt5BandH(w)
	band := ui.Column().Key("mt5-trading-bar").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(h), mygostyle.Padding(0, 8), mygostyle.Background(k.field), mygostyle.BorderWidth(1, 0, 0, 0), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line)).
		Label(lang.T("MT5 下单工具栏"))
	a.mt5PanelPointerOn(band, "mt5-bar-band-bottom")
	band.Children(func() {
		a.mt5BarStripRows(t, k, mt5BarLayoutFor(w))
	})
	a.mt5NoticeOverBand(t, k, h)
}

// mt5Notice is what the bar has to say, and whether it is a warning, with the
// note's own clock: a warning, a book that cannot be read, and a write still
// in flight are a state rather than news, and stand as long as they last. A
// plain answer is news — it is stamped when the words change, and taken down
// when they have been up long enough, which it schedules here. Nothing says ""
// but the bar having nothing to say.
func (a *application) mt5Notice() (body string, warn bool) {
	c := ui.Current()
	s := a.mt5View()
	// What the trader last did outranks what the panel's own reading last
	// found: a filled order is not to be overwritten by a terminal that has
	// since gone quiet. A plain answer is a note; a refusal or an unknown
	// outcome is a warning, and says so in its ring and its dot.
	body, warn = s.Notice, true
	if body == "" {
		switch {
		case s.Message != "":
			body, warn = s.Message, false
		case s.followErr != "":
			body = s.followErr
		}
	}
	if body == "" {
		s.noticeShown, s.noticeAt = "", time.Time{}
		return "", false
	}
	unread := s.readErr != "" && s.Message == s.readErr
	if warn || unread || s.Writing || s.Querying {
		s.noticeShown, s.noticeAt = "", time.Time{}
	} else {
		if body != s.noticeShown {
			s.noticeShown, s.noticeAt = body, c.Now()
		}
		left := mt5NoticeFor - c.Now().Sub(s.noticeAt)
		if left <= 0 {
			// Put away after the frame that drew it, so that the bar and
			// its handle are built again without it rather than a frame
			// behind it. The words are held here and not read from the
			// return: `body` is a named result, and the return below sets it
			// to "" before the frame ends — a closure comparing against it
			// would compare against nothing and never take the note down.
			words := body
			c.After(10*time.Millisecond, func() {
				if s.Message == words {
					s.Message = ""
				}
				s.noticeShown, s.noticeAt = "", time.Time{}
			})
			return "", false
		}
		c.After(left+10*time.Millisecond, a.repaint)
	}
	return body, warn
}

// mt5NoticeCard is the notice itself: the dot that says whether it is news or
// a warning, the words, and the way out. It is left unplaced — the caller puts
// it where its shape leaves room, above a bar that stands over the candles or
// under one that spans the page.
func (a *application) mt5NoticeCard(t *ui.Theme, k palette, body string, warn bool, width float32) ui.Element {
	ring, dot := k.line, k.accent
	if warn {
		ring, dot = k.down.Alpha(0.45), k.down
	}
	col := ui.Column().Key("mt5-notice").Style(mygostyle.Width(width), mygostyle.Padding(9, 8), mygostyle.Radius(8), mygostyle.Background(k.field)).
		Label(lang.T("下单消息")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(ring), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.28)}))
	col.Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(7), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Box().Style(mygostyle.Width(6), mygostyle.Height(6), mygostyle.Shrink(0), mygostyle.Radius(3), mygostyle.Background(dot))
			ui.Text(body).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(t.Text), mygostyle.Grow(1), mygostyle.MaxWidth(width-64))
			// One message, one way out: the note and the notice are the same
			// words in different rooms, so putting one away puts both away.
			a.mt5BarIcon(t, k, "mt5-notice-ok", lang.T("收起这条消息"),
				lang.T("收起这条消息"), clearIcon, false, 28, func() {
					s := a.mt5View()
					s.Notice, s.Message = "", ""
				})
		})
	})
	return col
}

// mt5NoticeWords is the notice's width: as wide as what it has to say, up to
// what the bar has to give it. A strip the width of the bar with four
// characters in it reads as a message that lost its words.
func mt5NoticeWords(body string, room float32) float32 {
	tw := ui.ShapeText(body, mygostyle.Of(mygostyle.FontSize(11.5)), 0).Width
	return min(room, max(tw+72, 200))
}

// mt5NoticeAt puts what the bar has to say where the shape leaves room for it:
// over the bar, whichever its shape, and clear of the time axis.
func (a *application) mt5NoticeAt(t *ui.Theme, k palette, box mt5BarBox) {
	body, warn := a.mt5Notice()
	if body == "" {
		return
	}
	width := mt5NoticeWords(body, box.W)
	col := a.mt5NoticeCard(t, k, body, warn, width)
	col.Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(box.X))
	// The bar is anchored from the top of the plot, the notice from the
	// bottom: the time axis is the difference between the two, and six
	// points is the air between the notice's lower edge and the bar's.
	col.Style(mygostyle.Bottom(a.plotH - box.Y + float32(timeH) + 6))
}

// mt5NoticeUnderBand is the notice where the band leaves it: hanging under the
// band's own row, at the page's left, over the top of the charts. There is no
// bar under it to clear — the band is above every plot — so it hangs from the
// band's lower edge instead of standing on a bar's top.
func (a *application) mt5NoticeUnderBand(t *ui.Theme, k palette, bandH float32) {
	body, warn := a.mt5Notice()
	if body == "" {
		return
	}
	width := mt5NoticeWords(body, a.area.W-24)
	col := a.mt5NoticeCard(t, k, body, warn, width)
	col.Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(12), mygostyle.Top(bandH+6))
}

// mt5NoticeOverBand is the notice where the bottom band leaves it: standing on
// the band's own upper edge, over the foot of the charts. It hangs from the
// page's bottom rather than from a bar's top for the same reason the top
// band's does — the band is the page's row, and nothing of the bar is under
// the notice to be cleared.
func (a *application) mt5NoticeOverBand(t *ui.Theme, k palette, bandH float32) {
	body, warn := a.mt5Notice()
	if body == "" {
		return
	}
	width := mt5NoticeWords(body, a.area.W-24)
	col := a.mt5NoticeCard(t, k, body, warn, width)
	col.Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(12), mygostyle.Bottom(bandH+6))
}

// mt5SideName is what a send button is called, in the language shown.
func mt5SideName(side mt5trade.Side) string {
	if side == mt5trade.Sell {
		return lang.T("MT5 卖出")
	}
	return lang.T("MT5 买入")
}

// mt5SendFor is what a send button would do: the lots it will send, empty
// while the size is the typed one, and the refusal that stops it. The lots are
// written on the button because a size worked out from a risk or a leverage is
// a figure the trader has not seen yet: the press is where it is read, not the
// fill.
func (a *application) mt5SendFor(side mt5trade.Side) (lots, tip string, ready bool) {
	s := a.mt5View()
	ready = true
	switch {
	case !a.mt5CanWrite():
		ready, tip = false, a.mt5WriteBlocked()
	case s.Size == mt5ByRisk || s.Size == mt5ByLev:
		vol, err := a.mt5SizeFor(side, 0, mt5TypedStop(s))
		if err != nil {
			ready, tip = false, mt5ErrorText(err)
		} else {
			lots, tip = mt5Num(vol), lang.F("这一单 %s 手", mt5Num(vol))
		}
	}
	return lots, tip, ready
}

// mt5SendButton is one of the two buttons that send the typed order. w is the
// button's own width — 0 for the width of its words — and solid fills it in its
// colour. grow lets a row share itself between the two.
func (a *application) mt5SendButton(t *ui.Theme, k palette, side mt5trade.Side,
	key string, h, w, padX float32, solid, grow bool, on func()) {
	name := mt5SideName(side)
	lots, tip, ready := a.mt5SendFor(side)
	label, ink := name, k.upInk
	tint := k.up
	if side == mt5trade.Sell {
		ink, tint = k.downInk, k.down
	}
	if lots != "" {
		label = lang.F("%s %s", name, lots)
	}
	b := ui.ButtonBase().Key(key).Style(mygostyle.Height(h), mygostyle.PaddingX(padX), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Tooltip(tip).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(tint.Alpha(0.5))).Disabled(!ready)
	if w > 0 {
		b.Style(mygostyle.Width(w), mygostyle.Shrink(0))
	} else if grow {
		b.Style(mygostyle.Grow(1))
	} else {
		b.Style(mygostyle.Shrink(0))
	}
	bg, hover := tint.Alpha(0.14), tint.Alpha(0.26)
	switch {
	case solid && !ready:
		bg, hover, ink = tint.Alpha(0.12), tint.Alpha(0.12), t.TextMuted
	case solid:
		bg, hover, ink = tint, tint, mygostyle.Hex("#ffffff")
	}
	b.Style(mygostyle.Background(bg), mygostyle.Hover(mygostyle.Background(hover)))
	b.Children(func() {
		fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))})
	})
	b.OnClick(func() { defer a.publishUI(); on() })
	a.mt5AnchorOn(key, b)
}

// mt5SizeMenuRows is the three ways a size is decided, as the field's own menu
// opens them. It is the rows alone: the field gives them a card.
func (a *application) mt5SizeMenuRows(t *ui.Theme, k palette) {
	s := a.mt5View()
	for _, o := range mt5SizeModes {
		paperChoice(t, k, "mt5-size-"+string(o.mode), lang.T(o.label), s.Size == o.mode, s.Writing).OnClick(func() {
			defer a.publishUI()
			s.Size, s.Sizes = o.mode, false
			// The menu beside the field is that mode's numbers: left open
			// across the change it would offer another mode's.
			s.Recall = false
		})
	}
}

// mt5SizeField is the figure the size is read from, and the unit it is read
// in: the lots typed, the share of the balance a stop may lose, or the
// multiple of the equity the position runs at. A brief bar keeps the figure
// and gives the unit up — the buttons that send name the lots.
func (a *application) mt5SizeField(t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	switch s.Size {
	case mt5ByRisk:
		risk := ui.NewSignal(s.RiskPct)
		field := ui.TextInput(risk).Placeholder(lang.T("风险")).Key("mt5-risk").Style(mygostyle.Height(28), mygostyle.FontSize(12.5), mygostyle.FontFeatures("tnum"), mygostyle.Background(k.bg)).Label(lang.T("风险占余额的百分比")).ReadOnly(s.Writing).
			Tooltip(lang.T("打到止损时亏掉余额的百分之几；止损由画线下单的两条线决定"))
		field.OnChange(func() { defer a.publishUI(); s.RiskPct = risk.Peek() })
		field.Style(mygostyle.Width(38))
		ui.Text(lang.T("%")).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		a.mt5Recall(t, k, mt5PresetOf(s.Size), 16, l)
	case mt5ByLev:
		lev := ui.NewSignal(s.Leverage)
		field := ui.TextInput(lev).Placeholder(lang.T("杠杆")).Key("mt5-leverage").Style(mygostyle.Height(28), mygostyle.FontSize(12.5), mygostyle.FontFeatures("tnum"), mygostyle.Background(k.bg)).Label(lang.T("杠杆倍数")).ReadOnly(s.Writing).
			Tooltip(lang.T("这一单的市值是净值的多少倍；手数向下取整，不会超过这个倍数"))
		field.OnChange(func() { defer a.publishUI(); s.Leverage = lev.Peek() })
		field.Style(mygostyle.Width(38))
		ui.Text(lang.T("倍")).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		a.mt5Recall(t, k, mt5PresetOf(s.Size), 16, l)
	default:
		vol := ui.NewSignal(s.Volume)
		field := ui.TextInput(vol).Placeholder(lang.T("MT5 手数")).Key("mt5-volume").Style(mygostyle.Height(28), mygostyle.FontSize(12.5), mygostyle.FontFeatures("tnum"), mygostyle.Background(k.bg)).Label(lang.T("MT5 下单手数")).ReadOnly(s.Writing)
		field.OnChange(func() { defer a.publishUI(); s.Volume = vol.Peek() })
		field.Style(mygostyle.Width(50))
		// "0.01 手" says the unit; a brief bar says it in the field's own
		// placeholder and on the buttons, which name the lots they send.
		if !l.Brief {
			ui.Text(lang.T("手")).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		}
		a.mt5Recall(t, k, mt5PresetOf(s.Size), 16, l)
	}
}
