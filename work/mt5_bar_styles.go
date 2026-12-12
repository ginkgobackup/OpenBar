package main

import (
	"strconv"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The toolbar's shapes. The strip is what it has always been — one row of
// controls, three when the plot is narrow — and the other four are the shapes
// a trader may pick instead from the bar's own account panel, where the
// press is the change: a rail down the chart's left edge, a ticket card, a
// row docked along the pane's lower edge, and a capsule in its corner.
//
// They are shapes of the same ten controls, not four tools: each one draws
// the account, the order's size, the two buttons that send it and the handles
// on what is open, and each keeps the labels the tests look them up by. What
// changes is where they stand and how much of the chart they stand on. None of
// them carries an off switch: the eye is there — out of sight is not off — and
// the switch that takes MT5 ordering away is 工具 › MT5 下单's, where it always
// was.
const (
	mt5BarStrip   = ""        // the strip, and the shape a pane with no room for another falls back to
	mt5BarTop     = "top"     // a row across the top of the page, over every chart at once
	mt5BarBottom  = "dock"    // the same row at the page's other edge, under every chart at once
	mt5BarRail    = "rail"    // a rail in the chart's lower left
	mt5BarCard    = "card"    // a ticket card in the lower left
	mt5BarCapsule = "capsule" // a 34-point capsule in the lower right
	// mt5BarStripAsked is the strip chosen on purpose, the one key that is not
	// a shape of its own: "" is nothing chosen yet, which is a layout of one
	// chart's strip and a layout of several charts' band. Without it the trader
	// who wants the strip back in the chart of a layout could not say so, and
	// the trader who never chose anything would never see the band.
	mt5BarStripAsked = "strip"
)

// mt5BarStyles are the shapes in the order the account panel offers them: the
// strip first, since it is the one every other falls back to, then the two
// bands, since they are the ones that are not the chart's at all — the top
// band and, below it, its mirror at the page's other edge.
var mt5BarStyles = []string{mt5BarStrip, mt5BarTop, mt5BarBottom, mt5BarRail, mt5BarCard, mt5BarCapsule}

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
	case mt5BarRail:
		return lang.T("竖排导轨")
	case mt5BarCard:
		return lang.T("订单卡片")
	case mt5BarCapsule:
		return lang.T("边缘胶囊")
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

// The shapes' sizes, measured on the bar as it is drawn: the rail's inner
// width is two 28-point handles and the gap between them, and the card's is
// the width its four rows were laid out at.
const (
	mt5RailW    = 76
	mt5RailH    = 320 // the account, the size, the two blocks, 持仓, and two rows of handles
	mt5CardW    = 272
	mt5CardH    = 167
	mt5CapsW    = 232
	mt5CapsWMin = 168 // without the login, for a plot the full capsule does not fit
	mt5CapsH    = 34
)

// mt5BarBoxFor is where a shape goes, and whether the plot has the room for
// it. A shape that does not fit is not drawn smaller: it is drawn as the
// strip, which is the one shape that keeps all ten controls inside a plot of
// any size. So a key in the settings is what was asked for, and the strip is
// what a chart too small for it shows.
//
// The shapes that float over the pane stand above the bars the pane's bottom
// already holds — the live bar and the paper bar, a row each — rather than
// through them: a rail's 买入 under a live bar is a 买入 that cannot be
// pressed.
func (a *application) mt5BarBoxFor(style string) (mt5BarBox, bool) {
	lift := a.mt5FloatLift()
	switch style {
	case mt5BarRail:
		if a.plotW < mt5RailW+24 || a.plotH < mt5RailH+24+lift {
			return mt5BarBox{}, false
		}
		return mt5BarBox{X: 10, Y: a.plotH - mt5RailH - 12 - lift, W: mt5RailW, H: mt5RailH}, true
	case mt5BarCard:
		// The card gives its own width up before it gives the plot up: a
		// chart of eight is 287 across, and a card of 263 still holds its
		// four rows.
		if a.plotW < 280 || a.plotH < mt5CardH+24+lift {
			return mt5BarBox{}, false
		}
		return mt5BarBox{X: 12, Y: a.plotH - mt5CardH - 12 - lift, W: min(float32(mt5CardW), a.plotW-24), H: mt5CardH}, true
	case mt5BarTop, mt5BarBottom:
		// The bands are the page's rows, not the plot's: they have no place
		// in a chart, and no plot is too small for them. mt5BarShown draws
		// them, and the box a dialog is placed from is the strip's, which is
		// where the bar would have stood.
		return mt5BarBox{}, false
	case mt5BarCapsule:
		w := float32(mt5CapsW)
		if a.plotW < mt5CapsW+40 {
			w = mt5CapsWMin
		}
		if a.plotW < w+20 {
			return mt5BarBox{}, false
		}
		return mt5BarBox{X: a.plotW - w - 10, Y: a.plotH - mt5CapsH - 12 - lift, W: w, H: mt5CapsH}, true
	}
	w, h := a.mt5BarSize()
	x, y := a.mt5BarAt()
	return mt5BarBox{X: x, Y: y, W: w, H: h}, true
}

// mt5BarShown is the shape the bar is drawn as here: the one asked for where
// the plot holds it, the strip where it does not.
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

// mt5FloatLift is the row the pane's bottom already holds, as the shapes that
// float over the pane count it: the live bar and the paper bar stand a row
// each above the time axis, and a shape whose own edge is lower than theirs —
// every shape's is, since they stand 12 points off the plot's own bottom —
// is lifted clear of them. Nothing on the pane's bottom means nothing to lift.
func (a *application) mt5FloatLift() float32 {
	var rows float32
	if a.realTrade.On {
		rows += mt5FloatRow
	}
	if a.set.Paper.On {
		rows += mt5FloatRow
	}
	if rows == 0 {
		return 0
	}
	// The bars stand from the time axis up; the shapes stand off the plot's
	// bottom edge, which is that axis' height lower.
	return rows + float32(timeH) + 6
}

// mt5FloatRow is one of those rows: a 40-point bar and the air above it.
const mt5FloatRow = 46

// mt5BarDrag puts a floating shape where the pointer has left it, kept inside
// the plot. Every shape that stands over the candles may be dragged off them —
// a card covering the last three bars is a card the trader moves, not one they
// read around — and the offset is one per shape, so the shape comes back where
// it was put when the chart is read again.
//
// A shape is held by its own name rather than by the bar's: the four are one
// key on the element, since only one of them is on screen at a time, but their
// heights are nothing to each other — the strip's row is 42 points and the
// card's is 167 — and a height carried from one to the other is a bound the
// other is put outside of (mt5PanelHeight).
func (a *application) mt5BarDrag(panel ui.Element, box mt5BarBox, h float32, shape string) (float32, float32) {
	s := a.mt5View()
	return a.mt5PanelDrag("mt5-bar-"+shape, panel, &s.BarAt, box.X, box.Y, box.W, h, a.plotW, a.plotH)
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
// layout of several: a rail is 76 points that must be inside one plot, and a
// plot of eight is 185.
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
// shape's own width — 0 for the width of its words — and solid fills it in its
// colour, which is what a rail's and a capsule's blocks are. grow lets a shape
// share a row between the two.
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
}

// mt5SizeMenuRows is the three ways a size is decided, as the field's menu and
// the rail's own open them. It is the rows alone: the shape gives them a card.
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
// and gives the unit up — the buttons that send name the lots. A shape that
// gives the field a row of its own (the rail) hands it that row's width: the
// figures are the strip's, and a 50-point box under 62-point blocks reads as
// one that lost its right edge.
func (a *application) mt5SizeField(t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	room := func(e *ui.Element, w float32) {
		if l.Fill {
			e.Style(mygostyle.Grow(1))
			return
		}
		e.Style(mygostyle.Width(w))
	}
	switch s.Size {
	case mt5ByRisk:
		risk := ui.NewSignal(s.RiskPct)
		field := ui.TextInput(risk).Placeholder(lang.T("风险")).Key("mt5-risk").Style(mygostyle.Height(28), mygostyle.FontSize(12.5), mygostyle.FontFeatures("tnum"), mygostyle.Background(k.bg)).Label(lang.T("风险占余额的百分比")).ReadOnly(s.Writing).
			Tooltip(lang.T("打到止损时亏掉余额的百分之几；止损由画线下单的两条线决定"))
		field.OnChange(func() { defer a.publishUI(); s.RiskPct = risk.Peek() })
		room(&field, 38)
		ui.Text(lang.T("%")).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		a.mt5Recall(t, k, mt5PresetOf(s.Size), 16, l)
	case mt5ByLev:
		lev := ui.NewSignal(s.Leverage)
		field := ui.TextInput(lev).Placeholder(lang.T("杠杆")).Key("mt5-leverage").Style(mygostyle.Height(28), mygostyle.FontSize(12.5), mygostyle.FontFeatures("tnum"), mygostyle.Background(k.bg)).Label(lang.T("杠杆倍数")).ReadOnly(s.Writing).
			Tooltip(lang.T("这一单的市值是净值的多少倍；手数向下取整，不会超过这个倍数"))
		field.OnChange(func() { defer a.publishUI(); s.Leverage = lev.Peek() })
		room(&field, 38)
		ui.Text(lang.T("倍")).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		a.mt5Recall(t, k, mt5PresetOf(s.Size), 16, l)
	default:
		vol := ui.NewSignal(s.Volume)
		field := ui.TextInput(vol).Placeholder(lang.T("MT5 手数")).Key("mt5-volume").Style(mygostyle.Height(28), mygostyle.FontSize(12.5), mygostyle.FontFeatures("tnum"), mygostyle.Background(k.bg)).Label(lang.T("MT5 下单手数")).ReadOnly(s.Writing)
		field.OnChange(func() { defer a.publishUI(); s.Volume = vol.Peek() })
		room(&field, 50)
		// "0.01 手" says the unit; a brief bar says it in the field's own
		// placeholder and on the buttons, which name the lots they send.
		if !l.Brief {
			ui.Text(lang.T("手")).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		}
		a.mt5Recall(t, k, mt5PresetOf(s.Size), 16, l)
	}
}

// mt5SizeText is the size as the shapes too narrow for a field read it out:
// the figure, and the unit only where the figure alone would not say which.
func mt5SizeText(s *mt5TradeState) (text, unit string) {
	switch s.Size {
	case mt5ByRisk:
		return s.RiskPct, "%"
	case mt5ByLev:
		return s.Leverage, lang.T("倍")
	}
	return s.Volume, lang.T("手")
}

// mt5RailAccount is the rail's account: the dot that says which account this
// is, and the login. It is the pill's door to the account panel at the width a
// rail has — 模拟 and 实盘 are the dot's colour here, and the panel names the
// account in full.
func (a *application) mt5RailAccount(t *ui.Theme, k palette) {
	s := a.mt5View()
	text, col := lang.T("选择终端"), t.Text
	tip := lang.T("查看 MT5 账户与设置")
	switch {
	case s.Account.Login != 0:
		text = strconv.FormatInt(s.Account.Login, 10)
		if !s.Account.Demo {
			col = k.down
		}
		tip = lang.F("净值 %s · 可用 %s · 点这里看账户与设置", mt5Num2(s.Account.Equity), mt5Num2(s.Account.FreeMargin))
	case s.Terminal != "":
		text, col = lang.T("未连接"), t.TextMuted
	}
	b := ui.ButtonBase().Key("mt5-account").Style(mygostyle.Height(26), mygostyle.PaddingX(2), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("MT5 账户")).Tooltip(tip).Style(mygostyle.Background(k.bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line))
	if s.Open {
		b.Style(mygostyle.Background(k.chosen), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.5)))
	}
	b.Children(func() {
		ui.Box().Style(mygostyle.Width(6), mygostyle.Height(6), mygostyle.Shrink(0), mygostyle.Radius(3), mygostyle.Background(mt5AccountDot(s, t, k)), mygostyle.MarginRight(4))
		fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(9.5), mygostyle.FontWeight(600), mygostyle.TextColor(col), mygostyle.FontFeatures("tnum"))})
	}).OnClick(func() {
		defer a.publishUI()
		s.Open = !s.Open
		if s.Open {
			a.refreshMT5()
		}
	})
}

// mt5RailSize is the rail's size: the way it is worked out over the figure it
// is worked out from. A rail has no room for the strip's field and its unit
// side by side, so the mode takes the width of the rail and the figure the row
// under it — the same two presses the strip makes, one above the other. The
// field is the rail's own width, not the strip's 50 points: under blocks of 62
// a 50-point box reads as one that lost its right edge.
func (a *application) mt5RailSize(t *ui.Theme, k palette) {
	s := a.mt5View()
	paperMenuButton(a, t, k, "mt5-size", mt5SizeModeText(s.Size), lang.T("手数怎么定"), &s.Sizes, nil, func() {
		ui.Column().Style(mygostyle.Width(180), mygostyle.Padding(4), mygostyle.Gap(2)).Children(func() {
			a.mt5SizeMenuRows(t, k)
		})
	})
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center)).Children(func() {
		a.mt5SizeField(t, k, mt5BarLayout{Brief: true, Fill: true})
	})
}

// mt5RailSide is one of the rail's two blocks: the side's name over the lots it
// sends, filled in its colour so that the press is found before it is read.
func (a *application) mt5RailSide(t *ui.Theme, k palette, side mt5trade.Side) {
	name := mt5SideName(side)
	lots, tip, ready := a.mt5SendFor(side)
	text, ink := lang.T("买入"), mygostyle.Hex("#ffffff")
	tint, key := k.up, "mt5-buy"
	if side == mt5trade.Sell {
		text, tint, key = lang.T("卖出"), k.down, "mt5-sell"
	}
	if lots == "" {
		// The size typed: the block names the figure it will send, as the
		// strip's buttons do when the size is worked out from a risk.
		lots, _ = mt5SizeText(a.mt5View())
	}
	b := ui.ButtonBase().Key(key).Style(mygostyle.Height(52), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(9), mygostyle.Cursor(mygostyle.CursorPointer)).Label(name).Tooltip(tip).Disabled(!ready)
	bg := tint
	if !ready {
		bg, ink = tint.Alpha(0.16), t.TextMuted
	}
	b.Style(mygostyle.Background(bg))
	b.Children(func() {
		ui.Column().Style(mygostyle.Gap(1), mygostyle.Align(mygostyle.Center)).Children(func() {
			fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(ink))})
			fixedText(ui.Span{Text: lots, Style: mygostyle.Of(mygostyle.FontSize(9.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))})
		})
	}).OnClick(func() {
		defer a.publishUI()
		if ready {
			a.reviewMT5Entry(side)
		}
	})
}

// mt5RailPositions is 持仓管理 at a rail's width: the word and the count, with
// the door to the panel it opens. It is as tall as the handles beside it — a
// 24-point pill among 28-point controls is the one row of the rail that looks
// like it was cut short.
func (a *application) mt5RailPositions(t *ui.Theme, k palette) {
	s := a.mt5View()
	open := len(a.mt5Positions())
	b := ui.ButtonBase().Key("mt5-reduce-open").Style(mygostyle.Height(28), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("打开持仓管理")).
		Tooltip(lang.T("打开持仓管理：手减、反手，以及之后的减仓线")).Style(mygostyle.Background(k.bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line))
	if s.Reduce.Open {
		b.Style(mygostyle.Background(k.chosen), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.5)))
	}
	b.Children(func() {
		fixedText(ui.Span{Text: lang.T("持仓"), Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))})
		if open > 0 {
			fixedText(ui.Span{Text: lang.F(" %d", open), Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(k.accent), mygostyle.FontFeatures("tnum"))})
		}
	}).OnClick(func() {
		defer a.publishUI()
		a.mt5ReduceOpen(!s.Reduce.Open)
	})
}

// mt5BarRailDraw is the rail: the account, the size, the two blocks that send,
// what is open, and the handles in two columns of three. It stands at the
// chart's lower left, where the price axis is not and the last bars usually
// are not either, and it is 76 points wide at every window size — the one shape
// whose footprint does not grow as the plot narrows.
func (a *application) mt5BarRailDraw(t *ui.Theme, k palette, box mt5BarBox) {
	panel := ui.Column().Key("mt5-trading-bar").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Width(box.W), mygostyle.Padding(6), mygostyle.Gap(4), mygostyle.Radius(12), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Overflow(mygostyle.Clip), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.20)})).Label(lang.T("MT5 下单工具栏"))
	h := panel.Bounds().H
	if h <= 0 {
		h = box.H
	}
	left, top := a.mt5BarDrag(panel, box, h, "rail")
	panel.Style(mygostyle.Left(left), mygostyle.Top(top)).Children(func() {
		a.mt5RailAccount(t, k)
		a.mt5BarRule(k)
		a.mt5RailSize(t, k)
		a.mt5RailSide(t, k, mt5trade.Buy)
		a.mt5RailSide(t, k, mt5trade.Sell)
		a.mt5RailPositions(t, k)
		a.mt5BarRule(k)
		a.mt5RailHandles(t, k)
	})
	a.mt5NoticeAt(t, k, box)
}

// mt5RailHandles are the rail's handles, packed two to a row — three where
// three are left, which is what the pin makes of them on a layout of several
// charts. The eye used to have a row of its own at the foot of the rail, and a
// row of one handle reads as a handle left over. The rail is 62 points inside
// its padding: two handles of 28 and the gap between them, or three of 19
// where three share the row, which is why a handle is told how wide its row
// has made it rather than being 28 at every size.
func (a *application) mt5RailHandles(t *ui.Theme, k palette) {
	// The two that say their words are as wide as the words, so the row's
	// width is not theirs to take; the three that are their icons alone are.
	type drawer func(w float32)
	handles := []drawer{
		func(float32) { a.mt5LineButton(t, k, true) },
		func(float32) { a.mt5PendLineButton(t, k, true) },
		func(w float32) { a.mt5PosLinesToggle(t, k, w) },
	}
	if a.shownCells() > 1 {
		handles = append(handles, func(w float32) { a.mt5BarPin(t, k, w) })
	}
	handles = append(handles, func(w float32) {
		a.mt5BarIcon(t, k, "mt5-bar-hide", lang.T("隐藏工具条"),
			lang.T("隐藏 MT5 下单工具栏：左下角的小图标会把它带回来"), eyeOffIcon, false, w, a.mt5HideBar)
	})
	ui.Column().Style(mygostyle.Gap(2)).Children(func() {
		for len(handles) > 0 {
			n := min(len(handles), 2)
			if len(handles) == 3 {
				n = 3 // a row of two and one alone is worse than a row of three
			}
			row := handles[:n]
			handles = handles[n:]
			w := float32(28)
			if n == 3 {
				w = 19
			}
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(2)).Children(func() {
				for _, handle := range row {
					handle(w)
				}
			})
		}
	})
}

// mt5BarRule is a hairline across a column: the rail is a column of rows, and
// the divider the strip draws between two of them is a vertical one.
func (a *application) mt5BarRule(k palette) {
	ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Shrink(0), mygostyle.Background(k.line))
}

// mt5BarCardDraw is the ticket: the account and its money, the size, the two
// buttons that send, and what is open, one under the other. It is the shape
// with room for all of it — the fields are the strip's widths, not a narrow
// chart's — and it is the shape that covers the most, which is why it is the
// one that is dragged most.
func (a *application) mt5BarCardDraw(t *ui.Theme, k palette, box mt5BarBox) {
	panel := ui.Column().Key("mt5-trading-bar").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Width(box.W), mygostyle.Padding(10), mygostyle.Gap(7), mygostyle.Radius(12), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Overflow(mygostyle.Clip), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.20)})).Label(lang.T("MT5 下单工具栏"))
	h := panel.Bounds().H
	if h <= 0 {
		h = box.H
	}
	left, top := a.mt5BarDrag(panel, box, h, "card")
	panel.Style(mygostyle.Left(left), mygostyle.Top(top)).Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
			a.mt5AccountPill(t, k, mt5BarLayout{})
			ui.Box().Style(mygostyle.Grow(1))
		})
		a.mt5BarRule(k)
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
			a.mt5OrderFields(t, k, mt5BarLayout{})
		})
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6)).Children(func() {
			a.mt5SendButton(t, k, mt5trade.Buy, "mt5-buy", 34, 0, 10, false, true, func() {
				a.reviewMT5Entry(mt5trade.Buy)
			})
			a.mt5SendButton(t, k, mt5trade.Sell, "mt5-sell", 34, 0, 10, false, true, func() {
				a.reviewMT5Entry(mt5trade.Sell)
			})
		})
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center)).Children(func() {
			a.mt5ReduceOpenButton(t, k)
			ui.Box().Style(mygostyle.Grow(1))
			a.mt5LineButton(t, k, true)
			a.mt5PendLineButton(t, k, true)
			a.mt5PosLinesToggle(t, k, 28)
			if a.shownCells() > 1 {
				a.mt5BarPin(t, k, 28)
			}
			a.mt5BarIcon(t, k, "mt5-bar-hide", lang.T("隐藏工具条"),
				lang.T("隐藏 MT5 下单工具栏：左下角的小图标会把它带回来"), eyeOffIcon, false, 28, a.mt5HideBar)
		})
	})
	a.mt5NoticeAt(t, k, box)
}

// mt5BarCapsuleDraw is the capsule: the account, the lots, the two presses and
// a way into everything else. It is the smallest shape — 34 points of height
// at every width — and the one that costs a press: the size, the two ways to
// draw an order and what is open are behind the ⌃.
func (a *application) mt5BarCapsuleDraw(t *ui.Theme, k palette, box mt5BarBox) {
	panel := ui.Row().Key("mt5-trading-bar").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Width(box.W), mygostyle.Height(box.H), mygostyle.Padding(3), mygostyle.Align(mygostyle.Center), mygostyle.Radius(10), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.20)})).
		Label(lang.T("MT5 下单工具栏"))
	left, top := a.mt5BarDrag(panel, box, box.H, "capsule")
	panel.Style(mygostyle.Left(left), mygostyle.Top(top)).Children(func() {
		a.mt5CapsAccount(t, k, box.W > mt5CapsWMin)
		a.mt5CapsLots(t, k)
		a.mt5CapsSide(t, k, mt5trade.Buy)
		a.mt5CapsSide(t, k, mt5trade.Sell)
		a.mt5CapsMore(t, k)
	})
	a.mt5NoticeAt(t, k, box)
}

// mt5CapsAccount is the capsule's account: the dot, and the login where the
// capsule has the width for it.
func (a *application) mt5CapsAccount(t *ui.Theme, k palette, login bool) {
	s := a.mt5View()
	text, col := lang.T("选择终端"), t.Text
	tip := lang.T("查看 MT5 账户与设置")
	switch {
	case s.Account.Login != 0:
		text = strconv.FormatInt(s.Account.Login, 10)
		if !s.Account.Demo {
			col = k.down
		}
		tip = lang.F("净值 %s · 可用 %s · 点这里看账户与设置", mt5Num2(s.Account.Equity), mt5Num2(s.Account.FreeMargin))
	case s.Terminal != "":
		text, col = lang.T("未连接"), t.TextMuted
	}
	if !login {
		text = ""
	}
	b := ui.ButtonBase().Key("mt5-account").Style(mygostyle.Height(28), mygostyle.PaddingX(5), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(7), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("MT5 账户")).Tooltip(tip)
	if s.Open {
		b.Style(mygostyle.Background(k.chosen))
	}
	b.Children(func() {
		ui.Box().Style(mygostyle.Width(6), mygostyle.Height(6), mygostyle.Shrink(0), mygostyle.Radius(3), mygostyle.Background(mt5AccountDot(s, t, k)))
		if text != "" {
			fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(col), mygostyle.FontFeatures("tnum"))}).Style(mygostyle.MarginLeft(4))
		}
	}).OnClick(func() {
		defer a.publishUI()
		s.Open = !s.Open
		if s.Open {
			a.refreshMT5()
		}
	})
}

// mt5CapsLots is the lots the capsule would send, and the door to the menu
// that changes them: it is a button, not a label, because the figure beside
// the press is the one thing on the capsule a trader changes between orders.
func (a *application) mt5CapsLots(t *ui.Theme, k palette) {
	s := a.mt5View()
	text, unit := mt5SizeText(s)
	if text == "" {
		text = "—"
	}
	b := ui.ButtonBase().Key("mt5-size").Style(mygostyle.Height(28), mygostyle.PaddingX(5), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(7), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("手数怎么定")).Tooltip(lang.T("手数怎么定"))
	if s.Sizes {
		b.Style(mygostyle.Background(k.chosen))
	}
	b.Children(func() {
		fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(11.5), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text), mygostyle.FontFeatures("tnum"))})
		fixedText(ui.Span{Text: unit, Style: mygostyle.Of(mygostyle.FontSize(9.5), mygostyle.FontWeight(500), mygostyle.TextColor(t.TextMuted))}).Style(mygostyle.MarginLeft(2))
	}).OnClick(func() {
		defer a.publishUI()
		s.Sizes = !s.Sizes
		if s.Sizes {
			s.Recall = false
		}
	})
	ui.PopoverBase(b, a.popup(&s.Sizes), func(panel ui.Element) {
		// A menu the pointer is in is a menu a hand is reading: the bar it
		// hangs from is not built again under it, or the row the pointer is
		// on goes with the frame and the press after it reaches nothing. It
		// is the menu that opened only the first time.
		a.mt5PanelPointerOn(panel, "mt5-size-menu")
		// The capsule stands at the plot's right edge, and a panel hung from
		// the left of the button would run out over the price axis: its own
		// right edge is the button's.
		panel.Style(mygostyle.Width(190), mygostyle.Padding(5), mygostyle.Gap(2), mygostyle.Radius(9), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.26)}))
		panel.Children(func() {
			a.mt5SizeMenuRows(t, k)
			replayDivider(k, true)
			ui.Row().Style(mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).Children(func() {
				a.mt5SizeField(t, k, mt5BarLayout{})
			})
		})
	})
}

// mt5CapsSide is one of the capsule's two presses: a block of its colour,
// named 买 or 卖, with the lots beside it already read. The name is the button's
// own, so what it does is found by the same words wherever the shape puts it.
func (a *application) mt5CapsSide(t *ui.Theme, k palette, side mt5trade.Side) {
	name := mt5SideName(side)
	_, tip, ready := a.mt5SendFor(side)
	text, tint, key := lang.T("买"), k.up, "mt5-buy"
	if side == mt5trade.Sell {
		text, tint, key = lang.T("卖"), k.down, "mt5-sell"
	}
	b := ui.ButtonBase().Key(key).Style(mygostyle.Width(42), mygostyle.Height(26), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(7), mygostyle.Cursor(mygostyle.CursorPointer)).Label(name).Tooltip(tip).Disabled(!ready)
	bg, ink := tint, mygostyle.Hex("#ffffff")
	if !ready {
		bg, ink = tint.Alpha(0.28), t.TextMuted
	}
	b.Style(mygostyle.Background(bg))
	b.Children(func() {
		fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(ink))})
	}).OnClick(func() {
		defer a.publishUI()
		if ready {
			a.reviewMT5Entry(side)
		}
	})
}

// mt5CapsMore is the ⌃: what the capsule has no room for, in a panel over it —
// the two ways to draw an order, the panel that acts on what is open, and the
// switch that puts the lines away. It carries no way out of the bar: the
// capsule is not a window, and a ⌃ panel that could close it would be a close
// button with a longer reach.
func (a *application) mt5CapsMore(t *ui.Theme, k palette) {
	s := a.mt5View()
	b := ui.ButtonBase().Key("mt5-caps-more").Style(mygostyle.Width(26), mygostyle.Height(26), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(7), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("更多下单设置")).
		Tooltip(lang.T("手数、画线、持仓管理"))
	if s.Caps {
		b.Style(mygostyle.Background(k.chosen))
	} else {
		b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
	}
	b.Children(func() {
		ink := t.TextMuted
		if s.Caps {
			ink = k.accent
		}
		ui.Icon(chevronUpIcon).Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.TextColor(ink))
	}).OnClick(func() {
		defer a.publishUI()
		s.Caps = !s.Caps
	})
	// What the capsule holds is above it and ends at its right edge: the
	// capsule stands at the plot's, and a panel hung from the button's left
	// would run out over the price axis.
	ui.PopoverBase(b, a.popup(&s.Caps), func(panel ui.Element) {
		a.mt5PanelPointerOn(panel, "mt5-caps-menu")
		panel.Style(mygostyle.Width(250), mygostyle.Padding(6), mygostyle.Gap(6), mygostyle.Radius(10), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.26)}))
		panel.Children(func() {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
				a.mt5OrderFields(t, k, mt5BarLayout{})
			})
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6)).Children(func() {
				a.mt5LineButton(t, k, false)
				a.mt5PendLineButton(t, k, false)
			})
			replayDivider(k, false)
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
				a.mt5ReduceOpenButton(t, k)
				ui.Box().Style(mygostyle.Grow(1))
				a.mt5PosLinesToggle(t, k, 28)
				if a.shownCells() > 1 {
					a.mt5BarPin(t, k, 28)
				}
				a.mt5BarIcon(t, k, "mt5-bar-hide", lang.T("隐藏工具条"),
					lang.T("隐藏 MT5 下单工具栏：左下角的小图标会把它带回来"), eyeOffIcon, false, 28, a.mt5HideBar)
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: mygostyle.End, Offset: 6})
}

// chevronUpIcon is the capsule's own mark: what it holds is above it.
var chevronUpIcon = svg("<path d='M4 10l4-4 4 4'/>")
