package main

import (
	"fmt"
	"math"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The 持仓管理 panel, drawn over the chart: what can be done to each position
// of this market, and the one size every manual close goes out with.
//
// The rows are laid out in columns of one width, so a figure changing cannot
// move a button out from under the pointer that is on it — the same rule the
// tags on the chart follow.

// mt5ReduceCell is a column of the list: a figure at a width that does not
// change with what it says.
func mt5ReduceCell(text string, w float32, size float32, weight int, col mygostyle.Color) {
	ui.Spans([]ui.Span{{Text: text, Style: mygostyle.Of(mygostyle.FontSize(size), mygostyle.FontWeight(weight), mygostyle.TextColor(col), mygostyle.FontFeatures("tnum"))}}).
		Style(mygostyle.SingleLine(true), mygostyle.Shrink(0), mygostyle.Width(w))
}

// mt5ReduceButton is one of a row's buttons: dead where the position is not
// one the panel may act on, and saying why in its tooltip rather than only
// looking dead. Under the pointer it turns solid in its own colour, since a
// tint of that colour over the panel's is a shade too near the rest state to
// read as "this one, here".
func (a *application) mt5ReduceButton(t *ui.Theme, k palette, key, label, tip string,
	col, ink mygostyle.Color, height float32, on bool, armed bool, press func()) ui.Element {
	b := ui.ButtonBase().Key(key).Style(mygostyle.Height(height), mygostyle.PaddingX(6), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Tooltip(tip).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(col.Alpha(0.45))).Disabled(!on).Group()
	bg := col.Alpha(0.12)
	switch {
	case armed:
		// Armed fills the button and rings it, so the second press is not
		// taken for the first one again. The ink is the fill's own — white
		// on the red — since the side's ink is the red itself, which on a
		// red fill says nothing.
		bg, ink = k.down, mygostyle.Hex("#ffffff")
		b.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(ink.Alpha(0.9)), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: k.down.Alpha(0.45)}))
	case !on:
		bg, ink = k.bg.Alpha(0.4), t.TextMuted.Alpha(0.6)
	}
	b.Style(mygostyle.Background(bg))
	hoverInk := mt5FillInk(k, col, ink)
	if on && !armed {
		b.Style(mygostyle.Hover(mygostyle.Background(col), mygostyle.BorderWidth(1), mygostyle.BorderColor(col)))
	}
	b.Children(func() {
		// The colour is the element's, not the span's: a span that carries its
		// own has it whatever the element is drawn in, so no hover reaches the
		// word — and this button fills solid under the pointer.
		word := fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600))})
		word.Style(mygostyle.TextColor(ink))
		if on && !armed {
			// The ink follows the button, not itself: the button is filled
			// from its own edge in, and a word that turned white only under
			// the pointer itself was the fill's own colour on the padding
			// around it.
			word.Style(mygostyle.GroupHover(mygostyle.TextColor(hoverInk)))
		}
	}).OnClick(func() {
		defer a.publishUI()
		press()
	})
	return b
}

// mt5FillInk is the ink that reads on a button filled with col: near black
// under the amber, whose fill is light in either theme, and white under the
// blue and the red; a grey fill keeps the ink it had.
func mt5FillInk(k palette, col, ink mygostyle.Color) mygostyle.Color {
	switch col {
	case k.amber:
		return mygostyle.Hex("#131722")
	case k.line:
		return ink
	}
	return mygostyle.Hex("#ffffff")
}

// mt5ReducePanel is the panel where it stands on a chart of its own: over the
// plot being traded, in the chart's own points. On a layout it is the page's,
// and mt5TopReducePanel draws it there: the panel is 708 points wide, and a
// chart of four in a 1500-point window leaves 452 — two thirds of it, the
// columns that say what is open and the buttons that act on it, are clipped
// away by the plot it stands in.
func (a *application) mt5ReducePanel(t *ui.Theme, k palette) {
	if a.mt5PanelsPageWide() {
		return
	}
	r := &a.mt5View().Reduce
	if !r.Open || a.cell != a.mt5BarCell() {
		a.mt5PanelOpened(mt5PanelReduce, false)
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		a.mt5PanelOpened(mt5PanelReduce, false)
		return
	}
	pos, ok := a.mt5ReduceShown()
	if !ok {
		a.mt5PanelOpened(mt5PanelReduce, false)
		return
	}
	// Opened again, it opens beside the 持仓管理 button that opened it rather
	// than where the pointer left it.
	if opened := a.mt5PanelOpened(mt5PanelReduce, true); opened {
		a.mt5PanelReopen(mt5PanelReduce, &r.PanelAt)
	}
	w := min(float32(mt5ReducePanelWidth), a.plotW-16)
	h := mt5ReducePanelHeight(len(pos), len(r.Lines), r.legacyStops > 0)
	st := a.mt5Place(mt5PanelReduce, w, h)
	a.mt5ReduceCard(t, k, pos, w, st, a.plotW, a.plotH)
}

// mt5TopReducePanel is the panel when it is the page's: as wide as the panel
// is rather than as wide as whichever chart of the layout the bar stands on,
// and set beside the handle that opened it in the page's own room, so that
// every column of it is on screen at once.
func (a *application) mt5TopReducePanel(t *ui.Theme, k palette) {
	if !a.mt5PanelsPageWide() {
		return
	}
	r := &a.mt5View().Reduce
	if !r.Open {
		a.mt5PanelOpened(mt5PanelReduce, false)
		return
	}
	if _, ok := mt5SymbolOf(a.mt5BarCell().symbol); !ok {
		a.mt5PanelOpened(mt5PanelReduce, false)
		return
	}
	pos, ok := a.mt5ReduceShown()
	if !ok {
		a.mt5PanelOpened(mt5PanelReduce, false)
		return
	}
	if opened := a.mt5PanelOpened(mt5PanelReduce, true); opened {
		a.mt5PanelReopen(mt5PanelReduce, &r.PanelAt)
	}
	w := min(float32(mt5ReducePanelWidth), a.area.W-24)
	h := mt5ReducePanelHeight(len(pos), len(r.Lines), r.legacyStops > 0)
	st := a.mt5Place(mt5PanelReduce, w, h)
	_, _, roomW, roomH := a.mt5PanelSpace(true)
	a.mt5ReduceCard(t, k, pos, w, st, roomW, roomH)
}

// mt5ReduceShown is what the panel draws, and whether it draws at all: the
// lines it lists are read there, so a file left by an older version is seen the
// first time the panel is opened rather than at the first tick of the watch,
// and the two ways it puts itself away are taken here rather than in either
// placement — a panel that goes by itself must not go twice.
func (a *application) mt5ReduceShown() ([]mt5trade.Position, bool) {
	r := &a.mt5View().Reduce
	a.mt5ReduceLinesLoad()
	pos := a.mt5ReducePositions()
	if len(pos) > 0 {
		r.Had = true
	}
	// The panel sits over the chart: it goes when nobody has used it for a
	// while, and when the positions it was opened for are gone. Not while a
	// size is being typed, which is the one thing in it that takes time.
	if r.Input == "" {
		if len(pos) == 0 && r.Had {
			a.mt5ReduceOpen(false)
			return nil, false
		}
		if !r.Activity.IsZero() && time.Since(r.Activity) > mt5ReduceIdle {
			a.mt5ReduceOpen(false)
			return nil, false
		}
	}
	return pos, true
}

// mt5ReduceCard is the panel's frame and what it holds, wherever it stands: w
// wide, set at x and top and dragged from there, kept within roomW by roomH —
// the plot for a panel on a chart, the page for one over a layout.
func (a *application) mt5ReduceCard(t *ui.Theme, k palette, pos []mt5trade.Position,
	w float32, st mt5Stand, roomW, roomH float32) {
	r := &a.mt5View().Reduce
	h := mt5ReducePanelHeight(len(pos), len(r.Lines), r.legacyStops > 0)
	panel := ui.Column().Key("mt5-reduce").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(st.X), mygostyle.Width(w), mygostyle.Padding(12), mygostyle.Gap(6), mygostyle.Radius(10), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.3)})).
		Label(lang.T("持仓管理"))
	panel.Style(st.place())
	// The panel is moved by these numbers rather than by the transform the
	// runtime puts on a Draggable as it paints: a tip is anchored to the
	// box a button was laid out in, and a transform moves the button
	// without moving that box, which left the tips of a moved panel
	// standing where the panel had opened.
	left, _ := a.mt5PanelDrag("mt5-reduce", panel, &r.PanelAt, st.X, st.Top, w, h, roomW, roomH)
	panel.Style(mygostyle.Left(left)).Children(func() {
		a.mt5ReduceHeader(t, k, pos)
		if r.legacyStops > 0 {
			a.mt5ReduceLegacyStops(t, k)
		}
		a.mt5ReduceControls(t, k)
		a.mt5ReduceSpread(t, k)
		replayDivider(k, false)
		a.mt5ReduceGridHeader(t, k)
		a.mt5ReduceRows(t, k, pos)
		replayDivider(k, false)
		a.mt5ReduceFooter(t, k, pos)
	})
}

// mt5ReducePanelWidth is the room the panel takes: the figures, the two
// protective prices and the two groups of buttons of a row, side by side.
const mt5ReducePanelWidth float32 = 708

// mt5ReducePanelHeight is what the panel comes to, near enough for the
// bounds that keep it inside the plot: its fixed parts, a row for each
// position shown, a band for the lines under each, and the note an older
// lines file earns.
func mt5ReducePanelHeight(positions, lines int, notice bool) float32 {
	rows := min(positions, mt5ReduceRowsPerPage)
	h := 210 + float32(rows)*36 + float32(lines)*24
	if notice {
		h += 26
	}
	return h
}

// mt5ReduceLegacyStops is the one thing this version cannot undo: before it,
// a full-close line also left a stop with the server at its own price, and
// those stops are still held there. A line is watched here now and sends
// nothing, so the panel says how many there are and where to look rather than
// letting one fire at a price the trader has since moved the line away from.
//
// It is said once. The count lives in the panel's state and dismissing the
// note writes the lines file again without the flags it was read from, so a
// trader who has read it is not told again at the next launch.
func (a *application) mt5ReduceLegacyStops(t *ui.Theme, k palette) {
	s := a.mt5View()
	r := &s.Reduce
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Text(lang.F("旧版有 %d 条全平线给服务器留过止损，本版不再管理：请到终端里核对这些持仓的止损", r.legacyStops)).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(k.down), mygostyle.Grow(1)).Style(mygostyle.SingleLine(true)).
			Tooltip(lang.T("旧版放线时会把线价发给服务器当止损；现在全平线只在软件里监控，那些止损不会被撤销"))
		a.mt5ReduceButton(t, k, "mt5-reduce-legacy", lang.T("知道了"), lang.T("收起这条提示"),
			k.line, t.Text, 22, true, false, func() {
				a.mt5ReduceTouch()
				r.legacyStops = 0
				a.mt5ReduceLinesSave()
			})
	})
}

// mt5ReduceHeader is the title, what the market's positions come to, and the
// way out.
func (a *application) mt5ReduceHeader(t *ui.Theme, k palette, pos []mt5trade.Position) {
	s := a.mt5View()
	vol, gain := 0.0, 0.0
	for _, p := range pos {
		vol += p.Volume
		gain += p.Profit + p.Swap
	}
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Text(lang.T("持仓管理")).Style(mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text), mygostyle.Shrink(0)).Style(mygostyle.SingleLine(true)).
			Tooltip(lang.T("按住面板的空白处拖动，可以把它移到别处"))
		ui.Text(lang.F("%d 笔 · %s 手", len(pos), mt5Num2(vol))).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(t.TextMuted), mygostyle.Grow(1)).Style(mygostyle.SingleLine(true))
		ui.Text(mt5SignedMoney(gain, s.Account.Currency)).Style(mygostyle.FontSize(12), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(k.move(gain)), mygostyle.Shrink(0)).Style(mygostyle.SingleLine(true))
		b := ui.ButtonBase().Key("mt5-reduce-close").Style(mygostyle.Height(22), mygostyle.PaddingX(7), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("关闭持仓管理")).Tooltip(lang.T("关闭持仓管理")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line)).Group()
		b.Style(mygostyle.Hover(mygostyle.Background(k.down), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.down)))
		b.Children(func() {
			ink := t.TextMuted
			mark := fixedText(ui.Span{Text: "✕", Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600))})
			mark.Style(mygostyle.TextColor(ink), mygostyle.GroupHover(mygostyle.TextColor(mt5FillInk(k, k.down, ink))))
		}).OnClick(func() {
			defer a.publishUI()
			a.mt5ReduceOpen(false)
		})
	})
}

// mt5ReduceControls is the size every manual close goes out with, and which
// positions the panel may act on.
func (a *application) mt5ReduceControls(t *ui.Theme, k palette) {
	s := a.mt5View()
	r := &s.Reduce
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
		val, isPercent, ok := r.mt5ReduceValue()
		step := func(up bool) func() {
			return func() {
				a.mt5ReduceTouch()
				// What is typed is taken first, so a step moves from the
				// number the trader sees rather than from the last one set.
				if !ok {
					val = 0
				}
				v := mt5ReduceStep(val, isPercent, up, s.Spec)
				if isPercent {
					r.Pct = v
				} else {
					r.Lots = v
				}
				r.Input = ""
			}
		}
		a.mt5ReduceButton(t, k, "mt5-reduce-minus", "−", lang.T("减少：百分比每次 5，手数每次一个步长"),
			k.line, t.Text, 26, true, false, step(false))
		placeholder := mt5Num2(r.Pct) + "%"
		if !r.IsPercent {
			placeholder = mt5Num2(r.Lots)
		}
		typed := ui.NewSignal(r.Input)
		field := ui.TextInput(typed).Placeholder(placeholder).Key("mt5-reduce-input")
		field.Style(mygostyle.Grow(1), mygostyle.Height(26), mygostyle.FontSize(12), mygostyle.FontFeatures("tnum"), mygostyle.Background(k.bg)).
			Label(lang.T("减仓手数或百分比")).
			Tooltip(lang.T("直接输入数字；带 % 按百分比算，带「手」按手数算；不带就按当前模式算")).
			ReadOnly(s.Writing)
		field.OnChange(func() {
			defer a.publishUI()
			r.Input = typed.Peek()
			a.mt5ReduceTouch()
		})
		a.mt5ReduceButton(t, k, "mt5-reduce-plus", "+", lang.T("增加：百分比每次 5，手数每次一个步长"),
			k.line, t.Text, 26, true, false, step(true))
		mode := lang.T("手数")
		modeTip := lang.T("现在按手数减仓；点一下改成按百分比")
		if r.IsPercent {
			mode, modeTip = lang.T("百分比"), lang.T("现在按百分比减仓；点一下改成按手数")
		}
		a.mt5ReduceButton(t, k, "mt5-reduce-mode", mode, modeTip, k.accent, k.accent, 26, true, false,
			func() {
				a.mt5ReduceTouch()
				r.IsPercent = !r.IsPercent
				r.Input = ""
			})
	})
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
		for _, pct := range []float64{25, 50, 75} {
			p := pct
			chosen := r.IsPercent && r.Input == "" && r.Pct == p
			col, ink := k.line, t.Text
			if chosen {
				col, ink = k.accent, k.accent
			}
			a.mt5ReduceButton(t, k, fmt.Sprintf("mt5-reduce-pct-%d", int(p)),
				fmt.Sprintf("%.0f%%", p), lang.F("按仓位的 %.0f%% 减仓", p), col, ink, 24, true, false,
				func() {
					a.mt5ReduceTouch()
					r.IsPercent, r.Pct, r.Input = true, p, ""
				})
		}
		ui.Box().Style(mygostyle.Grow(1))
	})
}

// mt5ReduceSpread is what the spread is now and what it costs a lot, so a
// close at market is not a surprise.
func (a *application) mt5ReduceSpread(t *ui.Theme, k palette) {
	s := a.mt5View()
	pts := mt5SpreadPoints(s.Spec)
	cost := mt5SpreadCostPerLot(s.Spec)
	text := lang.F("点差 %s 点", mt5Num2(pts))
	if cost > 0 {
		text += lang.F(" · 每手点差成本 %s", mt5Money(cost, s.Account.Currency))
	}
	ui.Text(text).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
}

// mt5ReduceGridHeader names the columns of a row's figures: what the position
// is, what it is worth, and the two protective prices the server holds for it.
func (a *application) mt5ReduceGridHeader(t *ui.Theme, k palette) {
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, 4)).Children(func() {
		for _, h := range []struct {
			text string
			w    float32
		}{
			{lang.T("#"), 14}, {lang.T("方向"), 26}, {lang.T("单号"), 70}, {lang.T("手数"), 40},
			{lang.T("盈亏"), 60}, {lang.T("来源"), 44},
		} {
			mt5ReduceCell(h.text, h.w, 10.5, 400, t.TextMuted)
		}
		ui.Box().Style(mygostyle.Width(8), mygostyle.Shrink(0))
		mt5ReduceCell(lang.T("止损"), mt5ReduceStopWidth, 10.5, 400, t.TextMuted)
		mt5ReduceCell(lang.T("止盈"), mt5ReduceStopWidth, 10.5, 400, t.TextMuted)
		ui.Box().Style(mygostyle.Width(8), mygostyle.Shrink(0))
		// The two groups of buttons are named once, here, over the buttons
		// they name: the heading is given the width those buttons come to,
		// so it sits on its group in any language.
		mt5ReduceCell(lang.T("画线"), mt5ReduceGroupWidth(lang.T("减仓"), lang.T("全平")), 10.5, 400, t.TextMuted)
		ui.Box().Style(mygostyle.Width(4), mygostyle.Shrink(0))
		mt5ReduceCell(lang.T("手动"),
			mt5ReduceGroupWidth(lang.T("手减"), lang.T("反手"), lang.T("平仓")), 10.5, 400, t.TextMuted)
		ui.Box().Style(mygostyle.Grow(1))
	})
}

// mt5ReducePressWidth is what one of a row's buttons comes to: its label at
// the size it is drawn, the padding on both sides and the border. The border
// is two, one each side, on top of the 12 the padding takes.
func mt5ReducePressWidth(label string) float32 {
	w := ui.ShapeText(label, mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600)), 0).Width
	return float32(math.Ceil(float64(w))) + 15
}

// mt5ReduceGroupWidth is what a group of them comes to, its gaps and all.
func mt5ReduceGroupWidth(labels ...string) float32 {
	w := float32(0)
	for i, label := range labels {
		if i > 0 {
			w += 4
		}
		w += mt5ReducePressWidth(label)
	}
	return w
}

// mt5ReduceStopWidth is the room one protective price keeps: the widest price
// that prints, and the ✕ beside it that takes it off the server.
const mt5ReduceStopWidth float32 = 72

// mt5ReduceStopCell is one of a position's protective prices as the server
// holds it, with the ✕ that takes it away. A price the position does not
// carry says so with a dash and has nothing to press — while a stop that is
// there can be dropped in one press, since nothing is sent but the removal
// itself and the tag on the chart can put it back.
func (a *application) mt5ReduceStopCell(t *ui.Theme, k palette, p mt5trade.Position, which int) {
	s := a.mt5View()
	// The panel lists the chart's own positions, and the price it names is
	// the one the line on the chart stands at.
	price := mt5ChartPrice(s.Spec, p, p.SL)
	col := k.down
	if which == mt5StopTP {
		price, col = mt5ChartPrice(s.Spec, p, p.TP), k.up
	}
	ui.Row().Key(fmt.Sprintf("mt5-reduce-price-%d-%d", p.Ticket, which)).Style(mygostyle.Width(mt5ReduceStopWidth), mygostyle.Shrink(0), mygostyle.Gap(3), mygostyle.Align(mygostyle.Center)).Children(func() {
		if price <= 0 {
			fixedText(ui.Span{Text: "—", Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted))})
			return
		}
		fixedText(span(mt5PriceText(price, s.Spec.Digits), 11, t.Text, 400))
		b := ui.ButtonBase().Key(fmt.Sprintf("mt5-reduce-price-off-%d-%d", p.Ticket, which)).Style(mygostyle.Width(15), mygostyle.Height(15), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.Cursor(mygostyle.CursorPointer)).
			Label(lang.F("关闭 #%d 的%s", p.Ticket, mt5StopName(which))).
			Tooltip(lang.F("把 #%d 的%s从服务器上删掉", p.Ticket, mt5StopName(which))).
			Disabled(!a.mt5CanWrite()).
			Group()
		if a.mt5CanWrite() {
			b.Style(mygostyle.Hover(mygostyle.Background(col)))
		}
		b.Children(func() {
			mark := ui.Icon(closeIcon).Style(mygostyle.Width(9), mygostyle.Height(9), mygostyle.TextColor(col))
			if a.mt5CanWrite() {
				mark.Style(mygostyle.GroupHover(mygostyle.TextColor(mt5FillInk(k, col, col))))
			}
		}).OnClick(func() {
			defer a.publishUI()
			target, w := p, which
			a.mt5StopRemoveAt(target, w)
		})
	})
}

// mt5ReduceRows is one page of positions, each with what can be done to it.
func (a *application) mt5ReduceRows(t *ui.Theme, k palette, pos []mt5trade.Position) {
	s := a.mt5View()
	r := &s.Reduce
	if len(pos) == 0 {
		ui.Text(lang.T("这个品种没有持仓")).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		return
	}
	pages := (len(pos) + mt5ReduceRowsPerPage - 1) / mt5ReduceRowsPerPage
	r.Page = min(max(r.Page, 0), pages-1)
	start := r.Page * mt5ReduceRowsPerPage
	end := min(start+mt5ReduceRowsPerPage, len(pos))
	for i := start; i < end; i++ {
		p := pos[i]
		idx := i + 1
		side, sideCol := lang.T("多"), k.up
		if p.Side == mt5trade.Sell {
			side, sideCol = lang.T("空"), k.down
		}
		gain := p.Profit + p.Swap
		// One line: the figures, the two protective prices the server
		// holds, then what can be done about them. The panel is wide
		// enough for all of it, so nothing a trader reaches for moves
		// when a figure changes.
		row := ui.Row().Key(fmt.Sprintf("mt5-reduce-row-%d", p.Ticket)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(4), mygostyle.Height(26), mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, 4), mygostyle.Radius(4)).
			Label(lang.F("#%d %s %s", p.Ticket, side, mt5Num(p.Volume))).
			Style(mygostyle.Hover(mygostyle.Background(k.hover)))
		row.Children(func() {
			mt5ReduceCell(fmt.Sprintf("%d", idx), 14, 11, 400, t.TextMuted)
			mt5ReduceCell(side, 26, 11, 600, sideCol)
			mt5ReduceCell(fmt.Sprintf("%d", p.Ticket), 70, 11, 400, t.Text)
			mt5ReduceCell(mt5Num(p.Volume), 40, 11, 400, t.Text)
			mt5ReduceCell(mt5SignedMoney(gain, s.Account.Currency), 60, 11, 400, k.move(gain))

			// The source says who opened it, and nothing more: every
			// position of the market can be acted on whatever opened it.
			srcCol := t.Text
			if mt5OwnerOf(p.Magic) == mt5OwnerOwn {
				srcCol = k.upInk
			}
			mt5ReduceCell(mt5SourceText(p.Magic), 44, 11, 400, srcCol)
			ui.Box().Style(mygostyle.Width(8), mygostyle.Shrink(0))
			// The stops the server holds, each with the ✕ that takes it
			// away: a price that is not there is drawn as a dash.
			a.mt5ReduceStopCell(t, k, p, mt5StopSL)
			a.mt5ReduceStopCell(t, k, p, mt5StopTP)
			ui.Box().Style(mygostyle.Width(8), mygostyle.Shrink(0))
			a.mt5ReduceLineButtons(t, k, p)
			ui.Box().Style(mygostyle.Width(4), mygostyle.Shrink(0))
			a.mt5ReduceManualButtons(t, k, p)
			ui.Box().Style(mygostyle.Grow(1))
		})
		// The lines this position carries, under its row: what each would
		// close and at what price, with the two things that can be done to
		// it — make it wait for a bar to close, and take it away.
		a.mt5ReduceChips(t, k, p.Ticket)
	}
}

// mt5ReduceLineButtons are the lines a position can be given: 减仓, which takes
// part of it off when the price gets there, and 全平, which shuts it and hands
// the server a stop at that price. One press puts a line in the pointer's hand
// on the chart; the next press on the chart stands it where it is, and from
// then on it is watched.
func (a *application) mt5ReduceLineButtons(t *ui.Theme, k palette, p mt5trade.Position) {
	r := &a.mt5View().Reduce
	drawing := r.Carry != nil && r.Carry.Ticket == p.Ticket
	a.mt5ReduceButton(t, k, fmt.Sprintf("mt5-reduce-line-%d", p.Ticket), lang.T("减仓"),
		lang.T("在图上画一条减仓线：价格到线时按上面的手数或百分比减仓；点一下画线，再点一下图表落定"),
		k.amber, k.amber, 22, !drawing, drawing, func() {
			ticket := p.Ticket
			a.mt5ReduceLineStart(ticket, false)
		})
	a.mt5ReduceButton(t, k, fmt.Sprintf("mt5-reduce-stop-%d", p.Ticket), lang.T("全平"),
		lang.T("在图上画一条全平线：价格到线时平掉整笔；只在软件内监控，不发送止损止盈；点一下画线，再点一下图表落定"),
		k.accent, k.accent, 22, !drawing, drawing, func() {
			ticket := p.Ticket
			a.mt5ReduceLineStart(ticket, true)
		})
}

// mt5ReduceManualButtons are the three presses that send something at once,
// each asking twice: 手减 by the size above, 反手 as a close and an open the
// other way, 平仓 as the whole of it whatever the size says.
func (a *application) mt5ReduceManualButtons(t *ui.Theme, k palette, p mt5trade.Position) {
	r := &a.mt5View().Reduce
	reduceArmed := r.armed("reduce", p.Ticket, armFromPanel)
	reduceLabel := lang.T("手减")
	if reduceArmed {
		reduceLabel = lang.T("确认?")
	}
	rb := a.mt5ReduceButton(t, k, fmt.Sprintf("mt5-reduce-manual-%d", p.Ticket),
		reduceLabel, lang.T("立刻按上面的手数或百分比减仓；点一下确认，再点一下执行"),
		k.accent, k.accent, 22, true, reduceArmed, func() {
			a.mt5ReduceArm("reduce", p, armFromPanel)
		})
	// The armed button is armed only while the pointer is on it: walking
	// away is how a trader says "not that one".
	rb.OnHover(func(in bool) {
		if !in && r.armed("reduce", p.Ticket, armFromPanel) {
			a.mt5ReduceDisarm()
		}
	})
	revArmed := r.armed("reverse", p.Ticket, armFromPanel)
	revLabel := lang.T("反手")
	if revArmed {
		revLabel = lang.T("确认?")
	}
	vb := a.mt5ReduceButton(t, k, fmt.Sprintf("mt5-reduce-rev-%d", p.Ticket),
		revLabel, lang.T("平掉这一笔，再反向开同样手数；点一下确认，再点一下执行"),
		k.down, k.downInk, 22, true, revArmed, func() {
			a.mt5ReduceArm("reverse", p, armFromPanel)
		})
	vb.OnHover(func(in bool) {
		if !in && r.armed("reverse", p.Ticket, armFromPanel) {
			a.mt5ReduceDisarm()
		}
	})
	// 平仓 asks in the same way as 反手: two presses on the row that names
	// the ticket, and the size above is not consulted — a whole close is
	// the whole of it.
	closeArmed := r.armed("close", p.Ticket, armFromPanel)
	closeLabel := lang.T("平仓")
	if closeArmed {
		closeLabel = lang.T("确认?")
	}
	cb := a.mt5ReduceButton(t, k, fmt.Sprintf("mt5-reduce-flat-%d", p.Ticket),
		closeLabel, lang.T("立刻按市价平掉整笔（只这一笔，不按上面的手数）；点一下确认，再点一下执行"),
		k.down, k.downInk, 22, true, closeArmed, func() {
			a.mt5ReduceArm("close", p, armFromPanel)
		})
	cb.OnHover(func(in bool) {
		if !in && r.armed("close", p.Ticket, armFromPanel) {
			a.mt5ReduceDisarm()
		}
	})
}

// mt5ReduceChips is the band of lines under a position's row. A line that
// has been taken off the chart by its tag leaves here too; a line that is
// dead says why it will not fire rather than sitting there looking armed.
func (a *application) mt5ReduceChips(t *ui.Theme, k palette, ticket int64) {
	s := a.mt5View()
	r := &s.Reduce
	lines := []mt5ReduceLine{}
	for _, l := range r.Lines {
		if l.Ticket == ticket {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return
	}
	// The band is as wide as the panel, and the panel is as wide as the chart
	// it stands on — a chart of four in a window is a third of one. So the
	// bands wrap: each line's chip, its wait and its cancel are one block, and
	// a block that does not fit starts the next row rather than running out of
	// the panel onto the chart behind it.
	ui.Row().Key(fmt.Sprintf("mt5-reduce-chips-%d", ticket)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(4), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, 4)).Children(func() {
		mt5ReduceCell("", 16, 11, 400, t.TextMuted)
		for _, l := range lines {
			line := l
			// One block per line: the numbers, then what can be done to it.
			// A block is never cut in two by the row ending.
			ui.Row().Key(fmt.Sprintf("%s-block", line.Key)).Style(mygostyle.Gap(4), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center)).Children(func() {
				col := k.amber
				if line.IsStop {
					col = k.accent
				}
				size := mt5ReduceLineSize(line)
				text := lang.F("%s @ %s", mt5ReduceLineName(line), mt5PriceText(line.Price, s.Spec.Digits))
				if size != "" {
					text = lang.F("%s %s @ %s", mt5ReduceLineName(line), size,
						mt5PriceText(line.Price, s.Spec.Digits))
				}
				// A line drawn on another bar size is not on this chart, and the
				// size is why: the list names it, so a line the chart cannot show
				// is still read here as a line on another size rather than lost.
				if line.Interval != "" && line.Interval != a.interval {
					text += " · " + line.Interval
				}
				if line.Dead != "" {
					text += lang.T("（不会触发）")
				} else if line.Armed {
					text += lang.F("（已确认，等 %s）", mt5PriceText(line.Extreme, s.Spec.Digits))
				}
				a.mt5ReduceButton(t, k, line.Key+"-chip", text,
					lang.T("在图上点这条线可以移动它；下面两个按钮是让它等收盘，和取消"),
					col, t.Text, 20, true, false, func() {})
				on := line.OnClose
				waitCol, icon := t.TextMuted, closeIcon
				if on {
					waitCol, icon = col, checkIcon
				}
				w := ui.ButtonBase().Key(line.Key+"-wait").Style(mygostyle.Height(20), mygostyle.PaddingX(5), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("收盘后平")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(waitCol.Alpha(0.45))).
					Tooltip(lang.T("收盘后平仓：K 线收盘越过这条线才确认，之后触及该 K 线的极值即平；关掉则触线即平")).
					Style(mygostyle.Hover(mygostyle.Background(k.hover)))
				w.Children(func() {
					fixedText(ui.Span{Text: lang.T("收盘"), Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(waitCol))})
					ui.Icon(icon).Style(mygostyle.Width(10.5), mygostyle.Height(10.5), mygostyle.TextColor(waitCol))
				}).OnClick(func() {
					defer a.publishUI()
					key := line.Key
					a.mt5ReduceLineToggleClose(key)
				})
				no := ui.ButtonBase().Key(line.Key+"-cancel").Style(mygostyle.Height(20), mygostyle.PaddingX(5), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("取消这条线")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line)).
					Tooltip(lang.T("取消这条线：不再监控")).
					Style(mygostyle.Hover(mygostyle.Background(k.hover)))
				no.Children(func() {
					fixedText(ui.Span{Text: lang.T("取消"), Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))})
				}).OnClick(func() {
					defer a.publishUI()
					key := line.Key
					a.mt5ReduceLineCancel(key)
				})
			})
		}
	})
}

// mt5ReduceFooter is the account's own limit, the pages, and the way to take
// every line off the chart at once.
func (a *application) mt5ReduceFooter(t *ui.Theme, k palette, pos []mt5trade.Position) {
	s := a.mt5View()
	r := &s.Reduce
	pages := max(1, (len(pos)+mt5ReduceRowsPerPage-1)/mt5ReduceRowsPerPage)
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
		// The lines are watched whether or not this panel is open, so the
		// panel says so — and says why when the watch could not read a market.
		if len(r.Lines) > 0 {
			text, ink := lang.F("后台监控中：%d 条线", len(r.Lines)), t.TextMuted
			if r.watchErr != "" {
				text, ink = lang.F("后台监控中断：%s", r.watchErr), k.down
			}
			ui.Text(text).Style(mygostyle.FontSize(10.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(ink), mygostyle.Shrink(0)).Style(mygostyle.SingleLine(true)).
				Tooltip(lang.T("线在后台监控：面板关着、图表切到别的品种时也照常触发"))
		}
		ui.Box().Style(mygostyle.Grow(1))
		if s.Account.FIFO {
			ui.Text(lang.T("按最老持仓先平的账户：只能全平")).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(k.down), mygostyle.Shrink(0)).Style(mygostyle.SingleLine(true)).Tooltip(lang.T("服务器自己挑最老的那笔平掉，所以不能指定某一笔部分平仓"))
		}
		a.mt5ReduceButton(t, k, "mt5-reduce-prev", "<", lang.T("上一页"), k.line, t.Text, 22,
			r.Page > 0, false, func() {
				a.mt5ReduceTouch()
				r.Page--
			})
		ui.Text(lang.F("%d / %d", r.Page+1, pages)).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(t.TextMuted), mygostyle.Shrink(0)).Style(mygostyle.SingleLine(true))
		a.mt5ReduceButton(t, k, "mt5-reduce-next", ">", lang.T("下一页"), k.line, t.Text, 22,
			r.Page < pages-1, false, func() {
				a.mt5ReduceTouch()
				r.Page++
			})
		a.mt5ReduceButton(t, k, "mt5-reduce-clear", lang.T("清空线"),
			lang.T("取消全部减仓线和全平线"),
			k.line, t.Text, 22, len(r.Lines) > 0, false, func() {
				a.mt5ReduceLinesClear()
			})
	})
}
