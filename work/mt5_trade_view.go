package main

import (
	"strconv"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5BarLayout is what the bar can keep at the width it is given. A bar that
// runs out of room gives words up before it gives controls up, and takes a
// second row before it lets a button run over the price axis; a chart of a
// layout of eight leaves it so narrow that even that row cannot hold the two
// buttons that send, and they take a third.
type mt5BarLayout struct {
	Stacked bool // the handles — 持仓管理, the lines' switch and the pin — take a row of their own below the order
	Split   bool // even that row is too narrow for the buttons that send: they take a row of their own under the fields
	Compact bool // the two 画线 switches are their icons alone
	Brief   bool // the account and the order give up their extra words
}

// The widths are the strip's own figures, measured on it: 900 points hold
// every word, 780 hold them with the 画线 labels gone, and under 780 one row
// no longer holds an account, an order and the two buttons that send it.
// Under 600 even that row is tight enough that the account's 模拟 and the
// volume field's unit have to go — the dot before the login is that colour
// already, and the buttons name the lots they send. Under 430 the fields and
// the two buttons no longer fit one row together however brief they are, and
// the buttons move below them: a chart of eight is 287 points across, which
// is a width no set of words makes room in. mt5_bar_test.go drives the bar
// across window sizes and layouts, and fails if a control lands outside it,
// so a control that grows has to come back here.
const (
	mt5BarWordsWidth = 900
	mt5BarIconsWidth = 780
	mt5BarBriefWidth = 600
	mt5BarSplitWidth = 430

	// mt5BarMinWidth is what the narrowest bar keeps: the fields of an order
	// on one row, the buttons that send it on the next. A plot narrower still
	// has the bar at its own width, which is the only width that keeps the
	// bar inside the chart it floats over.
	mt5BarMinWidth = 180
)

// mt5BarRowH is one row of controls: a button's 28 points and a hair of air
// above and below it.
const mt5BarRowH = 40

// mt5BarLayoutFor reads the shape the bar takes at the width it is given.
func mt5BarLayoutFor(width float32) mt5BarLayout {
	return mt5BarLayout{
		Stacked: width < mt5BarIconsWidth,
		Split:   width < mt5BarSplitWidth,
		Compact: width < mt5BarWordsWidth,
		Brief:   width < mt5BarBriefWidth,
	}
}

// mt5BarSize is the toolbar's width and its height: one row of controls, or
// two when the plot is too narrow for one, or three when it is too narrow for
// the buttons that send as well. It takes the room it has under the plot
// rather than a fixed one, so the order's fields and the buttons stay whole
// as the window changes, and it never takes more than the plot has: a bar
// wider than the chart it floats over is a bar with its edge under the price
// axis.
func (a *application) mt5BarSize() (float32, float32) {
	w := min(float32(900), max(a.plotW-20, float32(mt5BarMinWidth)))
	if a.plotW > 0 {
		w = min(w, a.plotW)
	}
	l := mt5BarLayoutFor(w)
	rows := 1
	switch {
	case l.Split:
		rows = 3
	case l.Stacked:
		rows = 2
	}
	return w, float32(rows*mt5BarRowH) + float32(4*(rows-1))
}

// mt5BarAt docks the bar bottom-centre, under the live toolbar: both may be
// showing, and a trader switching between an exchange and a broker wants them
// apart.
func (a *application) mt5BarAt() (float32, float32) {
	w, h := a.mt5BarSize()
	x := max((a.plotW-w)/2, 0)
	y := a.plotH - h - float32(timeH+12)
	if a.realTrade.On {
		y -= 46
	}
	if a.set.Paper.On {
		y -= 54
	}
	return x, max(y, 0)
}

// mt5TradingBar is the MetaTrader 5 toolbar: which account, the order to be
// sent, the two buttons that send it, and the handles on what is already open.
// Nothing here acts on a position — its stops are drawn on the chart beside it
// and its close is named by ticket there — so the bar stays the place where an
// order is made and cannot shut anything blind.
//
// The bar is a strip of controls, not a line of prose: what it has to say is
// drawn above it (mt5NoticeAt), and a bar put away leaves a handle in the
// chart's corner (mt5BarHandle) rather than a bar with nothing on it.
//
// The bar keeps no ✕ of its own: the one that turned MT5 ordering off stood
// beside the eye, one press from it, and a bar turned off between two orders is
// a bar the trader then has to find again. The eye stays — out of sight is not
// off — and ordering itself is turned off where it was turned on, in
// 工具 › MT5 下单.
//
// It shows on MT5 charts only. An exchange's chart has no MT5 lot size and no
// MT5 terminal, so offering the buttons there would only produce an error.
func (a *application) mt5TradingBar(t *ui.Theme, k palette) {
	s := a.mt5View()
	if !s.On || a.cell != a.mt5BarCell() {
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		return
	}
	// A bar with no terminal in it looks for one, once: what it shows until
	// then is the pill's own "选择终端", and the finding is done after the
	// frame rather than inside it.
	if s.Terminal == "" {
		a.mt5BindAuto()
	}
	// Put away, the bar is the handle and its message: the account and its
	// positions are still read behind it, so what it would have said is
	// still said.
	if s.BarHidden {
		box, _ := a.mt5BarBoxFor(mt5BarStrip)
		a.mt5BarHandle(t, k)
		a.mt5NoticeAt(t, k, box)
		return
	}
	// The shape the settings ask for: the strip in the plot, or the band the
	// page draws along its own edge, which no chart draws. The two bands are
	// the page's own rows — each spans every chart at once — so a chart has
	// nothing to draw when one is chosen.
	if a.mt5BarPageOn() {
		return
	}
	_, box := a.mt5BarShown()
	a.mt5BarStripDraw(t, k, box)
}

// mt5BarStripDraw is the strip: one row of controls, two when the plot is too
// narrow for one, three when it is too narrow for the buttons that send as
// well. It is the shape a layout of one chart keeps in the plot, and the one
// whose widths the bands' were measured against.
func (a *application) mt5BarStripDraw(t *ui.Theme, k palette, box mt5BarBox) {
	width := box.W
	l := mt5BarLayoutFor(width)
	panel := ui.Column().Key("mt5-trading-bar").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Width(width), mygostyle.Padding(0, 8), mygostyle.Radius(10), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Overflow(mygostyle.Clip), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.20)})).Label(lang.T("MT5 下单工具栏"))
	h := panel.Bounds().H
	if h <= 0 {
		h = box.H
	}
	left, top := a.mt5BarDrag(panel, box, h)
	panel.Style(mygostyle.Left(left), mygostyle.Top(top)).Children(func() {
		a.mt5BarStripRows(t, k, l)
	})
	a.mt5NoticeAt(t, k, mt5BarBox{X: left, Y: top, W: width, H: h})
}

// mt5TopBar is the bar drawn as the page's top row: once, across every chart,
// and above them rather than over them. Nothing else draws it — the toolbar of
// a chart returns early when the bar is one of the page's rows — so a layout of
// eight has one bar to read and not eight. It is drawn before the charts so
// that they begin under it, which is what tells the eye it is the page's and
// not a chart's.
//
// Each band is built as the bar's own chart's, since that is the market it
// reads and orders, and drawn across every chart rather than inside one.
func (a *application) mt5TopBar(t *ui.Theme, k palette) {
	if !a.mt5TopBandOn() {
		return
	}
	a.mt5BandDraw(t, k, a.mt5BarTopDraw)
}

// mt5BottomBar is the top band at the page's other edge, drawn the same way and
// in the same page row order: under the charts, since that is where its edge
// is, so that what it takes it takes from them rather than covering them.
func (a *application) mt5BottomBar(t *ui.Theme, k palette) {
	if !a.mt5BottomBandOn() {
		return
	}
	a.mt5BandDraw(t, k, a.mt5BarBottomDraw)
}

// mt5BandDraw is what both bands do before they paint: find a terminal if the
// bar has none, and build the row as the bar's chart's, though it spans the
// page. A bar with no terminal in it looks for one, as the per-chart one does:
// what it shows until then is "选择终端".
func (a *application) mt5BandDraw(t *ui.Theme, k palette,
	draw func(*ui.Theme, palette, float32)) {
	if s := a.mt5View(); s.Terminal == "" {
		a.mt5BindAuto()
	}
	cell := a.mt5BarCell()
	a.on(cell, func() {
		draw(t, k, a.area.W)
	})
}

// mt5PositionHandles is what is open, as the bar keeps it: the door to the
// panel that acts on it, and the switch that puts its lines away.
func (a *application) mt5PositionHandles(t *ui.Theme, k palette) {
	a.mt5ReduceOpenButton(t, k)
	// The refresh that stood here is the account's own: opening the pill reads
	// the account again, and the quote follows every tick. The room goes to
	// the switch that puts the position's own lines away — where it was
	// opened, and the two stops it carries — so that the candles behind them
	// can be read.
	a.mt5PosLinesToggle(t, k, 28)
}

// mt5BarSwitches is the bar's own marks: the pin holds it on this chart, and
// the eye puts it out of sight without taking MT5 ordering off. Two different
// things, two different marks — the ✕ that used to stand beside the eye is
// gone, since the bar is not a window to be shut: ordering is turned off from
// 工具 › MT5 下单. A bar on a single chart has nothing to pin, and the eye takes
// the pin's place rather than a gap.
//
// A band carries the pin too. It is the page's row, so there is no chart for it
// to stand on — but the market it reads and orders is still one chart's, a new
// click on another chart takes it there, and the pin is what holds it: the same
// promise, on a bar that spans the page, that the strip makes inside a plot.
func (a *application) mt5BarSwitches(t *ui.Theme, k palette, l mt5BarLayout) {
	replayDivider(k, l.Compact)
	// The pin is on every shape, the bands included: a band is the page's row,
	// so pinning it does not move it, but the market it reads and orders is one
	// chart's, and a press on another chart is what the pin holds it against.
	if a.shownCells() > 1 {
		a.mt5BarPin(t, k, 28)
	}
	a.mt5BarIcon(t, k, "mt5-bar-hide", lang.T("隐藏工具条"),
		lang.T("隐藏 MT5 下单工具栏：左下角的小图标会把它带回来"), eyeOffIcon, false, 28, a.mt5HideBar)
}

// mt5BarPin is the pin in the bar's corner: pressed, the bar stays on this
// chart while the others are read, so the order being typed is still the one
// this market's, whatever was clicked next. On a band, which stands on no chart
// at all, it holds the market the band reads and orders.
func (a *application) mt5BarPin(t *ui.Theme, k palette, w float32) {
	pinned := a.mt5Pin == a.cell
	tip := lang.T("钉住：工具条停在这张图表上，点到别的图表也不动")
	if pinned {
		tip = lang.T("已钉在这张图表上，点一下让它跟着当前图表走")
	}
	b := ui.ButtonBase().Key("mt5-pin").Style(mygostyle.Width(w), mygostyle.Height(28), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("钉住下单栏")).Tooltip(tip).Group()
	ink := t.TextMuted
	if pinned {
		b.Style(mygostyle.Background(k.accent.Alpha(0.14)), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.4)))
		ink = k.accent
	}
	b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
	b.Children(func() {
		mark := ui.Icon(pinIcon).Style(mygostyle.Width(15), mygostyle.Height(15), mygostyle.TextColor(ink))
		if !pinned {
			mark.Style(mygostyle.GroupHover(mygostyle.TextColor(t.Text)))
		}
	}).OnClick(func() {
		defer a.publishUI()
		a.mt5PinToggle()
	})
}

// mt5ReduceOpenButton is 持仓管理 on the bar: the door to the panel that acts
// on what is open, carrying the count so that a shut panel still says how much
// there is.
func (a *application) mt5ReduceOpenButton(t *ui.Theme, k palette) {
	s := a.mt5View()
	open := len(a.mt5Positions())
	m := ui.ButtonBase().Key("mt5-reduce-open").Style(mygostyle.Height(28), mygostyle.PaddingX(9), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("打开持仓管理")).
		Tooltip(lang.T("打开持仓管理：手减、反手，以及之后的减仓线"))
	switch {
	case s.Reduce.Open:
		m.Style(mygostyle.Background(k.chosen), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.5)))
	default:
		m.Style(mygostyle.Background(k.bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line),
			mygostyle.Hover(mygostyle.BorderColor(k.accent.Alpha(0.35))))
	}
	m.Children(func() {
		fixedText(ui.Span{Text: lang.T("持仓管理"), Style: mygostyle.Of(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))})
		if open > 0 {
			fixedText(ui.Span{Text: lang.F(" %d", open), Style: mygostyle.Of(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(k.accent), mygostyle.FontFeatures("tnum"))})
		}
	}).OnClick(func() {
		defer a.publishUI()
		a.mt5ReduceOpen(!s.Reduce.Open)
	})
	a.mt5AnchorOn(mt5PanelReduce, m)
}

// mt5BarIcon is one of the bar's square handles: quiet at rest, a soft wash
// under the pointer, and no frame of its own — the bar is a strip of words and
// pictures, and a row of little boxes is what it was redesigned out of. Its 28
// points are what a row with the room gives it; a row without it is a row of
// narrow handles rather than a handle over the edge.
func (a *application) mt5BarIcon(t *ui.Theme, k palette, key, label, tip string, icon *ui.SVG, off bool, w float32, on func()) {
	b := ui.ButtonBase().Key(key).Style(mygostyle.Width(w), mygostyle.Height(28), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6)).
		Label(label).Tooltip(tip).Group()
	ink := t.TextMuted
	if off {
		b.Disabled(true)
		ink = t.TextMuted.Alpha(0.5)
	} else {
		b.Style(mygostyle.Cursor(mygostyle.CursorPointer), mygostyle.Hover(mygostyle.Background(k.hover)))
	}
	b.Children(func() {
		ic := ui.Icon(icon).Style(mygostyle.Width(15), mygostyle.Height(15), mygostyle.TextColor(ink))
		if !off {
			ic.Style(mygostyle.GroupHover(mygostyle.TextColor(t.Text)))
		}
	})
	b.OnClick(func() { defer a.publishUI(); on() })
}

// mt5BarHandle is where a hidden bar leaves a handle: a small button in the
// chart's lower left corner, out of the candles' way and out of the time
// axis's, that brings the bar back. It keeps saying what the bar would have
// said — how many positions are open, and a lit ring for a message — so a bar
// put away still answers the question of why it did.
func (a *application) mt5BarHandle(t *ui.Theme, k palette) {
	s := a.mt5View()
	open := len(a.mt5Positions())
	tip := lang.T("显示 MT5 下单工具栏")
	switch {
	case s.Notice != "":
		tip = lang.F("%s · %s", tip, s.Notice)
	case s.Message != "":
		tip = lang.F("%s · %s", tip, s.Message)
	case s.followErr != "":
		tip = lang.F("%s · %s", tip, s.followErr)
	}
	waiting := s.Notice != "" || s.Message != "" || s.followErr != ""
	ink, ring := t.TextMuted, k.line
	if waiting {
		ink, ring = k.accent, k.accent.Alpha(0.55)
	}
	b := ui.ButtonBase().Key("mt5-bar-handle").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(12), mygostyle.Bottom(float32(timeH)+10), mygostyle.Height(38), mygostyle.PaddingX(8), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(9), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("显示 MT5 下单工具栏")).Tooltip(tip).Style(mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(ring), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.22)})).Group()
	a.mt5PanelPointerOn(b, "mt5-bar-handle")
	b.Style(mygostyle.Hover(mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.55)), mygostyle.Background(k.chip)))
	hoverInk := ink
	if !waiting {
		hoverInk = t.Text
	}
	b.Children(func() {
		mark := ui.Icon(mt5BarGlyph).Style(mygostyle.Width(28), mygostyle.Height(28), mygostyle.TextColor(ink))
		mark.Style(mygostyle.GroupHover(mygostyle.TextColor(hoverInk)))
		if open > 0 {
			count := fixedText(ui.Span{Text: lang.F(" %d", open), Style: mygostyle.Of(mygostyle.FontSize(11.5), mygostyle.FontWeight(600), mygostyle.FontFeatures("tnum"))})
			count.Style(mygostyle.TextColor(ink), mygostyle.GroupHover(mygostyle.TextColor(hoverInk)))
		}
	}).OnClick(func() {
		defer a.publishUI()
		a.mt5UnhideBar()
	})
}

var (
	// mt5BarGlyph is MetaTrader 5's own mark — the atom the terminal wears —
	// so the handle a hidden bar leaves in the chart's corner says which
	// toolbar it brings back rather than what a toolbar is.
	//
	// It is drawn on the logo's own 48-unit grid instead of svg()'s 16, and
	// its hairlines are thickened: at the mark's native weight a 18-point
	// render turns the atom into a smudge, and an underweight one at this
	// size reads as a rendering fault.
	mt5BarGlyph = ui.MustParseSVG([]byte("<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 48 48' fill='none' stroke='currentColor' stroke-width='2.2' stroke-linecap='round' stroke-linejoin='round'>" +
		"<circle cx='24' cy='26.158' r='8.28'/>" +
		"<circle cx='24' cy='9.597' r='4.658'/>" +
		"<path d='M20.108 18.85c.01-.082.01-.165.01-.248v-2.37h7.764v2.37c0 .083 0 .166.01.249m.766-9.254a5.177 5.177 0 0 1 5.175 5.176v3.83a2.971 2.971 0 0 1-2.94 2.98m-13.786 0a2.98 2.98 0 0 1-2.94-2.98v-3.83a5.177 5.177 0 0 1 5.175-5.176'/>" +
		"<circle cx='9.658' cy='34.439' r='4.658'/>" +
		"<path d='M19.617 33.183a1.84 1.84 0 0 0-.22.115l-2.053 1.185l-3.881-6.723l2.053-1.185c.071-.042.143-.083.21-.133m-8.397 3.963a5.177 5.177 0 0 1 1.894-7.07l3.317-1.915a2.972 2.972 0 0 1 4.051 1.056m6.894 11.94a2.98 2.98 0 0 1-1.112 4.036l-3.317 1.915a5.177 5.177 0 0 1-7.07-1.894'/>" +
		"<circle cx='38.342' cy='34.439' r='4.658'/>" +
		"<path d='M32.274 26.442c.067.05.139.091.21.133l2.053 1.185l-3.881 6.723l-2.053-1.185a2.005 2.005 0 0 0-.22-.116m7.63 5.291a5.177 5.177 0 0 1-7.07 1.894l-3.316-1.915a2.971 2.971 0 0 1-1.112-4.036m6.894-11.94a2.98 2.98 0 0 1 4.051-1.055l3.317 1.914a5.177 5.177 0 0 1 1.894 7.07M21.244 29.9c.621.52 1.224.758 2.73.758h.26a2.523 2.523 0 0 0 2.522-2.523h0a2.523 2.523 0 0 0-2.523-2.523h-2.99v-3.954h5.513'/>" +
		"</svg>"))

	// The two ways to place an order on the chart: two levels with the entry
	// between them — the stop and the target a market order carries — and a
	// step for an order that waits at a price. They stand before the words on
	// a wide bar and take their own row on a narrow one.
	//
	// The pair is drawn apart from 持仓线's level with its tag: a bar of icons
	// is a bar of lookalikes unless each mark is its own shape.
	mt5LineIcon = svg("<path d='M2 4.4h12M2 11.6h12'/><circle cx='8' cy='8' r='1.5' fill='currentColor' stroke='none'/>")
	mt5PendIcon = svg("<path d='M2 11.4h5.4V4.6H14'/>")

	// pinIcon is a pin stood on end: the bar held to one chart, the head
	// above and the point it drives into the chart below.
	pinIcon = svg("<path d='M5.6 2.2h4.8'/><path d='M6.8 2.2v4.1L4.6 9.1h6.8L9.2 6.3V2.2'/><path d='M8 9.1v4.4'/>")
)

// mt5NoticeFor is how long a plain answer stands above the bar. Long enough
// to read a filled price twice, short enough that the strip is not a sentence
// over the candles for the rest of the session, with a ✕ to press between
// trades. A refusal, an unknown outcome and a terminal that cannot be read are
// not given this time: those are the words the next press is made against.
const mt5NoticeFor = 8 * time.Second

// The notice itself is drawn by mt5NoticeAt, which knows the box the bar leaves
// for it: the strip's words stand over it, and a band's under or over its own
// row, so where they go is the shape's to decide and not the notice's.

// mt5AccountPill names the account an order goes to and opens the account
// panel. The money is not printed here: it moves while it is read, it is in
// the panel one click away, and a figure nobody acts on from the bar only
// makes the bar wider.
func (a *application) mt5AccountPill(t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	text := lang.T("选择终端")
	col := t.Text
	tip := lang.T("查看 MT5 账户与设置")
	if s.Account.Login != 0 {
		// The login is named, not only 模拟 or 实盘: two accounts on one
		// machine look alike in every other figure, and the one an order goes
		// to has to be plain before it is pressed. A real one says so in red,
		// because the bar is the last thing read before the press and "模拟"
		// over a live login spends money somebody thought was practice.
		//
		// A brief bar keeps the figure and gives the demo's word up: the dot
		// before it is already that colour, and the panel the pill opens
		// names the account in full. 实盘 keeps its word at every width — it
		// is the one word on the bar that stops a press.
		switch {
		case s.Account.Demo && l.Brief:
			text = strconv.FormatInt(s.Account.Login, 10)
		case s.Account.Demo:
			text, col = lang.F("模拟 %d", s.Account.Login), t.Text
		default:
			text, col = lang.F("实盘 %d", s.Account.Login), k.down
		}
		tip = lang.F("净值 %s · 可用 %s · 点这里看账户与设置",
			mt5Num2(s.Account.Equity), mt5Num2(s.Account.FreeMargin))
	} else if s.Terminal != "" {
		text = lang.T("未连接")
		col = t.TextMuted
	}
	b := ui.ButtonBase().Key("mt5-account").Style(mygostyle.Height(28), mygostyle.PaddingX(9), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("MT5 账户")).
		Tooltip(tip)
	switch {
	case s.Open:
		b.Style(mygostyle.Background(k.chosen), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.5)))
	default:
		b.Style(mygostyle.Background(k.bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line),
			mygostyle.Hover(mygostyle.BorderColor(k.accent.Alpha(0.35))))
	}
	b.Children(func() {
		// A dot before the name: which account this is has to be read before
		// the number is, and a green dot and a red one are read from further
		// away than 模拟 and 实盘 are.
		ui.Box().Style(mygostyle.Width(6), mygostyle.Height(6), mygostyle.Shrink(0), mygostyle.Radius(3), mygostyle.Background(mt5AccountDot(s, t, k)), mygostyle.MarginRight(7))
		fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(col), mygostyle.FontFeatures("tnum"))})
	}).OnClick(func() {
		defer a.publishUI()
		s.Open = !s.Open
		if s.Open {
			a.refreshMT5()
		}
	})
	a.mt5AnchorOn(mt5PanelAccount, b)
}

// mt5AccountDot is the account's own color: the demo's up, the live account's
// down — the one figure on the bar that says what a press would spend — and
// the theme's muting while there is no account to spend it from.
func mt5AccountDot(s *mt5TradeState, t *ui.Theme, k palette) mygostyle.Color {
	switch {
	case s.Account.Login == 0:
		return t.TextMuted.Alpha(0.6)
	case s.Account.Demo:
		return k.up
	}
	return k.down
}

// mt5OrderFields is the typed order's own fields: how its size is worked out,
// and the figure that size is read from. The kind is not one of them: the two
// buttons on the bar send at the quote, and an order that waits is drawn on the
// chart, where the entry's own place decides whether it is a limit or a stop.
// A box that asked for the kind said nothing the chart does not say better.
func (a *application) mt5OrderFields(t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	paperMenuButton(a, t, k, "mt5-size", mt5SizeModeText(s.Size), lang.T("手数怎么定"), &s.Sizes, nil, func() {
		ui.Column().Style(mygostyle.Width(150), mygostyle.Padding(4), mygostyle.Gap(2)).Children(func() {
			a.mt5SizeMenuRows(t, k)
		})
	})
	a.mt5SizeField(t, k, l)
}

// mt5OrderSends is what sends the order the fields make: the two buttons of a
// typed one, or the one a drawn order carries with the switch for its target.
// The stops of the next order are drawn on the chart, not typed here: a stop
// under the price says "long" and one over it says "short", which a pair of
// boxes never could. A stacked bar draws them on its second row, beside the
// handles.
func (a *application) mt5OrderSends(t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	lines := s.Line != nil
	if !l.Stacked {
		// Two marks that are their icons alone stand apart from the order's
		// fields: without the air they read as part of the field before them.
		if l.Compact {
			ui.Box().Style(mygostyle.Width(3), mygostyle.Shrink(0))
		}
		a.mt5LineButton(t, k, l.Compact)
		a.mt5PendLineButton(t, k, l.Compact)
	}
	padX := float32(11)
	if l.Compact {
		padX = 8
	}
	// On a stacked bar the two buttons that send go to the end of the row the
	// account is on: the fields that make an order on the left, the press that
	// sends it on the right, as on a wide bar. A row of their own has nothing
	// to stand apart from, and the two share it between them.
	if l.Stacked && !l.Split {
		ui.Box().Style(mygostyle.Grow(1))
	}
	if lines {
		// The target's switch sits with the lines' own button, so the pair
		// and what is sent for it are in one place.
		a.mt5LineTPSwitch(t, k, "mt5-line-tp-bar", 28, padX, 12.5)
		a.mt5LineSendButton(t, k, padX)
		return
	}
	if s.PendLine != nil {
		// A line being drawn is the order: a buy or a sell pressed at the quote
		// would send an order the trader is not drawing, and the press the hand
		// is looking for is the one that sends the line on the chart. So the
		// bar sends the draft in the place the two stood, and the two are not
		// drawn while it does.
		a.mt5PendLineSendButton(t, k, padX, l.Split)
		return
	}
	// A size worked out from a risk or a leverage is written on the button
	// that sends it: the trader reads the lots before pressing, not after.
	// The price is the quote's, which is where the press sends and where the
	// stops are measured from.
	for _, o := range []struct {
		key  string
		side mt5trade.Side
	}{
		{"mt5-buy", mt5trade.Buy},
		{"mt5-sell", mt5trade.Sell},
	} {
		side := o.side
		a.mt5SendButton(t, k, side, o.key, 28, 0, padX, false, l.Split, func() {
			a.reviewMT5Entry(side)
		})
	}
}

// mt5PanelPointerOn says that the pane built here is one the pointer's being on
// is what keeps from being built again, by name. The hover is the engine's and
// is the panel's own: it is moved to the element the pointer is on and to every
// element it is inside of, so the pane hears it from any of its buttons, and
// the element the pane is built as hears it leave when the pointer walks off.
//
// The name is dropped with the element, since an element taken off the screen
// never hears the pointer leave it: a pane dismissed under the pointer would
// otherwise be one the panel is held for for ever, and nothing it owes would
// ever be built.
func (a *application) mt5PanelPointerOn(panel ui.Element, key string) {
	if a.ptrPanel == nil {
		a.ptrPanel = make(map[string]bool, 4)
	}
	panel.OnHover(func(in bool) {
		a.ptrPanel[key] = in
		if !in {
			a.mt5PanelLetGo()
			return
		}
		// The hand came off what it had pressed and onto this: whatever the
		// press wrote has been built, and the reads are held from here as they
		// are with the hand anywhere else (ptrPanelTouched).
		a.ptrPanelTouched = false
	})
	ui.OnCleanup(func() { delete(a.ptrPanel, key) })
}

// mt5PointerOnPanel is whether the pointer is on the panel rather than on the
// chart under it: on the bar, or on one of the panes that act on what is open.
// What the panes are read against is the engine's own hover, which is what
// mt5PanelPointerOn registers, so the two are asked together.
//
// The tags laid over the candles are not these, though the pointer on one is on
// the panel as much as anywhere. A tag stands on a line, and where the line fell
// is the paint's — a tag held back is a tag left where its line no longer is,
// and the pointer that comes to it is a pointer on nothing: what it finds is a
// box at the old place, and the build that mends it is the build that takes the
// tag out from under the hand. So the tags are built as the paint asks
// (mt5Painted), and it is the press that is held instead — what a press takes
// hold of is what a build would go with (ptrDown).
func (a *application) mt5PointerOnPanel() bool {
	for _, on := range a.ptrPanel {
		if on {
			return true
		}
	}
	return false
}

// mt5PanelDrag is a panel of the chart's held by the pointer: at is where it
// has been dragged to from the place the layout gives it, and x and top are
// that place, under the name key. w and h are the panel's size as the frame
// before this one drew it — nothing for a panel being drawn for the first
// time, whose bounds are then held across only. A panel dragged past the edge
// is a panel whose title cannot be reached again, so the pointer holds it
// inside the plot rigidly: past the edge it moves nothing. It answers the place
// the layout gives the panel, which is where the caller stands it.
//
// The offset is a Draggable's, and it moves the panel by a pose as it paints
// rather than by a layout. That is not a detail. A panel moved by a write to
// the trade's state is a panel built again on the next frame, and the element
// the pointer took hold of goes with the frame it was built in: the moves
// after the first have nothing to go to, and the panel stays where it was
// while the pointer walks away from it. A pose moves the element without
// building it, so the hold is the engine's, and lives as long as the press
// does.
//
// A tip still follows the panel: an overlay attached to an element is placed
// by the box it shows in, pose and all (engine.anchorRect), not by the box it
// was laid out in.
//
// The offset is a signal kept for the panel's name, and the pose spring is
// taken out of it: a panel built again — which is every tick of the market —
// puts its Draggable together afresh, and a spring would carry the panel from
// the layout's place to where it stands on each one. The move is the frame's,
// not a glide. at follows as the pointer lets go, so what the app writes down,
// and what it opens the panel at next time, is where it was put.
func (a *application) mt5PanelDrag(key string, panel ui.Element, at *ui.Point, x, top, w, h, plotW, plotH float32) (float32, float32) {
	hand := a.mt5PanelHand(key, *at)
	a.mt5PanelPointerOn(panel, key)
	if m := a.mt5PanelHeight(key, panel, *at); m > 0 {
		// How tall the panel is, as it was drawn: a panel built this frame
		// has no box yet, and a bound guessed from no height is a bound the
		// panel is put outside of the moment it is drawn.
		h = m
	}
	hand.fit(x, top, w, h, plotW, plotH)
	// The height the bounds are held with is the one the paint gives the
	// panel, and it is written into the bounds the drag reads as it moves
	// (draggable's are read where the pointer is, not where the element was
	// built). Asked for as a build instead — a panel measured taller than
	// its bounds is a panel built again to hold them — the measure would
	// drive the build that follows the paint, and a build is a panel whose
	// hand is no longer on it: hovering a button in it would measure the
	// hover, build again, measure without it, and never come to rest.
	panel.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if r.H <= 0 {
			return
		}
		// How tall it is, written where the drag reads it: this frame's
		// height, for the bounds of the next one.
		hand.H = r.H
		hand.fit(x, top, w, r.H, plotW, plotH)
		// Once, for a panel whose height the first build could not know: the
		// place the caller stands it at is worked out from the height, and a
		// panel still placed by a guess is one put outside the plot it
		// belongs to. Once it is: a second measure asking for a second build
		// would be the loop above by another name.
		if hand.Built == 0 {
			hand.Built = r.H
			a.postBumpMT5(mt5BumpBar)
		}
	})
	panel.Draggable(hand.Off, ui.DraggableOptions{
		Bounds:    &hand.Bounds,
		Rigid:     true,
		Dragging:  hand.Dragging,
		Animation: ui.Animation{Duration: time.Nanosecond, Ease: ui.Linear},
		OnSettle:  func(p ui.Point) { *at = p },
		OnDragEnd: func(ui.Point) { a.mt5PanelLetGo() },
	})
	return x, top
}

// mt5PanelHand is what holds one of the panels the pointer moves: where it has
// been put from the place the layout gives it, and whether it is being moved
// now. The offset outlives the frames — it is the pose the panel is drawn at —
// and whether it is moving is what the panel's rebuild waits on.
type mt5PanelHand struct {
	Off      *ui.Signal[ui.Point]
	Dragging *ui.Signal[bool]
	H        float32 // how tall it was drawn, for the bounds of the next frame
	Bounds   ui.Rect // the offset it is held within, as it is drawn
	Built    float32 // the height a build was asked for on, 0 before any
}

// fit holds the bounds this panel is dragged within: the offset space its
// place in the plot leaves it, closed by the height it is drawn at. A panel
// whose height is not known yet is held across only — a bound guessed from no
// height is a bound the panel is put outside of the moment it is drawn.
func (hand *mt5PanelHand) fit(x, top, w, h, plotW, plotH float32) {
	minX := 8 - x
	maxX := max(plotW-8-w-x, minX)
	minY, maxY := 8-top, max(plotH-8-h-top, 8-top)
	if h <= 0 {
		minY, maxY = -(top + plotH), plotH
	}
	hand.Bounds = ui.Rect{X: minX, Y: minY, W: max(maxX-minX, 0), H: max(maxY-minY, 0)}
}

// mt5PanelHand is the hand of the panel that goes by key, made on first use.
func (a *application) mt5PanelHand(key string, at ui.Point) *mt5PanelHand {
	if a.panelAt == nil {
		a.panelAt = make(map[string]*mt5PanelHand, 4)
	}
	hand := a.panelAt[key]
	if hand == nil {
		hand = &mt5PanelHand{Off: ui.NewSignal(at), Dragging: ui.NewSignal(false)}
		a.panelAt[key] = hand
	}
	return hand
}

// mt5PanelHeight is how tall the panel was drawn the last time it was. A panel
// is built again between frames, and a panel built is a panel with no box until
// the frame lays it out, so the height a place is worked out from has to be
// kept.
//
// The measure is kept for the panel's name: the strip's row is nothing the
// account panel can be bounded by, and a height carried from one panel to
// another is a bound the other is put outside of.
func (a *application) mt5PanelHeight(key string, panel ui.Element, at ui.Point) float32 {
	hand := a.mt5PanelHand(key, at)
	if h := panel.Bounds().H; h > 0 {
		hand.H = h
	}
	return hand.H
}

// The panels the bar opens, by the name their place and their drag are kept
// under: the account's window, the one that acts on what is open, and the
// order's confirmation.
const (
	mt5PanelAccount = "mt5-account"
	mt5PanelReduce  = "mt5-reduce"
	mt5PanelConfirm = "mt5-confirm"
)

// mt5PanelOrder is the panels in the order they are put: the one being opened
// steps aside for the ones before it, so that two open at once are two panels
// and not one over the other.
var mt5PanelOrder = [...]string{mt5PanelAccount, mt5PanelReduce, mt5PanelConfirm}

// mt5PanelOpened says whether a panel is being drawn now and was not drawn on
// the frame before: the frame it is opened on, which is the one that puts it
// back at the handle that opened it rather than where the pointer left it the
// time before. A panel that remembered a drag is a panel that opens somewhere
// the trader never looked for it.
func (a *application) mt5PanelOpened(key string, shown bool) bool {
	if a.mt5PanelOn == nil {
		a.mt5PanelOn = make(map[string]bool, len(mt5PanelOrder))
	}
	was := a.mt5PanelOn[key]
	a.mt5PanelOn[key] = shown
	return shown && !was
}

// mt5PanelReopen drops the pointer's hold on a panel's place, so the panel
// opens at its handle again. All three are dropped — the place it was snapped
// to, the offset the place is worked out from, and the pose the panel is
// painted at — since a panel left with any of them remembers the drag.
func (a *application) mt5PanelReopen(key string, at *ui.Point) {
	*at = ui.Point{}
	delete(a.mt5Snap, key)
	if hand := a.panelAt[key]; hand != nil {
		hand.Off.Set(ui.Point{})
	}
}

// mt5AnchorOn keeps the box a handle of the bar was drawn in, for the panel it
// opens to stand at: the handle moves with the shape's own drag and with the
// page's band, and where it stands is the shape's to say rather than the
// layout's.
func (a *application) mt5AnchorOn(key string, el ui.Element) ui.Element {
	return el.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		if a.mt5Anchors == nil {
			a.mt5Anchors = make(map[string]ui.Rect, 4)
		}
		_, known := a.mt5Anchors[key]
		a.mt5Anchors[key] = r
		if !known {
			// The frame that first measures a handle is the frame before the
			// one that can put a panel beside it: the panel built before the
			// bar was ever painted has no handle to stand at, and it is asked
			// for again rather than waiting for the next press.
			a.postBumpMT5(mt5BumpBar)
		}
	})
}

// mt5AnchorOf is the handle a panel stands at: the account's pill, the door of
// the positions panel, and the button that sent the order being confirmed —
// 买 or 卖, whichever side the order is.
func (a *application) mt5AnchorOf(panel string) string {
	if panel != mt5PanelConfirm {
		return panel
	}
	if s := a.mt5View(); s.Pending != nil && s.Pending.Request.Side == mt5trade.Sell {
		return "mt5-sell"
	}
	return "mt5-buy"
}

// mt5PanelOff is how far the pointer has taken a panel from the place the
// layout gives it.
func (a *application) mt5PanelOff(key string) ui.Point {
	s := a.mt5View()
	switch key {
	case mt5PanelAccount:
		return s.AccountAt
	case mt5PanelReduce:
		return s.Reduce.PanelAt
	case mt5PanelConfirm:
		return s.ConfirmAt
	}
	return ui.Point{}
}

// mt5PanelIsOpen is whether a panel is on screen, asked of the state rather
// than of the frame: what is open is what the place of the next one keeps clear
// of.
func (a *application) mt5PanelIsOpen(key string) bool {
	s := a.mt5View()
	switch key {
	case mt5PanelAccount:
		return s.Open
	case mt5PanelReduce:
		return s.Reduce.Open
	case mt5PanelConfirm:
		return s.Pending != nil
	}
	return false
}

// mt5PanelTall is how tall a panel was drawn the last time it was: the height a
// place has to be worked out from before the panel that answers it is built.
func (a *application) mt5PanelTall(key string, at ui.Point) float32 {
	return a.mt5PanelHand(key, at).H
}

// mt5PanelSize is how big one of the panels comes to in a room roomW across:
// its own width where the room holds it and the room less a little air where it
// does not, and as tall as it was drawn the last time it was. It is the box a
// panel opening beside it steps aside for, near enough that the air is counted
// once.
func (a *application) mt5PanelSize(key string, roomW float32) (float32, float32) {
	own := float32(380)
	switch key {
	case mt5PanelReduce:
		own = mt5ReducePanelWidth
	case mt5PanelConfirm:
		own = 340
	}
	return min(own, roomW-16), a.mt5PanelTall(key, a.mt5PanelOff(key))
}

// mt5PanelSpace is the room the panels that hang over the charts are placed in:
// how wide and tall it is, and where its own zero stands in the window. The
// page for a panel over a layout, the plot for one that stands on a chart of
// its own — the two are also the difference of the points a panel's Left and
// its Top are read in, which is why a box the paint measured has to be brought
// back to them.
func (a *application) mt5PanelSpace(pageWide bool) (ox, oy, w, h float32) {
	if pageWide {
		// The page's own box begins a band above the charts when the bar is the
		// top one: the panels hang under that row rather than under the first
		// candle, and the row is where their room begins.
		var bandH float32
		if a.mt5TopBandOn() {
			bandH = mt5BandH(a.area.W)
		}
		return a.area.X, a.area.Y - bandH, a.area.W, a.area.H + bandH + a.mt5BottomBandRoom()
	}
	if cl := a.cell; cl != nil && cl.chartEl.Valid() {
		// The chart's own box, which is the box the panel is drawn in: its foot
		// is the chart's edge, and the time axis is a wall inside it. A panel
		// set from the plot's foot instead would have to be moved down by the
		// axis's own height, which is a number the paint does not give.
		r := cl.chartEl.Bounds()
		return r.X, r.Y, a.plotW, r.H
	}
	return 0, 0, a.plotW, a.plotH
}

// mt5PanelWalls is where the panels may not go: the page's own rows where the
// bar is one of them, the time axis of the plot where it is the plot's, and the
// room's edges either way.
func (a *application) mt5PanelWalls(pageWide bool, roomH float32) (top, bottom float32) {
	top, bottom = 8, roomH-8
	if !pageWide {
		return top, max(bottom-float32(timeH), top)
	}
	if a.mt5TopBandOn() {
		top = mt5BandH(a.area.W) + 8
	}
	if a.mt5BottomBandOn() {
		bottom = roomH - mt5BandH(a.area.W) - 8
	}
	return top, max(bottom, top)
}

// mt5BarRow is the toolbar's own row, in the points the panels are placed in:
// where its top edge is and where its bottom edge is. A band is the page's row
// and its edges are the page's; a shape that floats in a plot is where that
// shape was left, which is the only place that keeps a panel off the toolbar it
// hangs from.
func (a *application) mt5BarRow(pageWide bool, oy, roomH float32) (top, bottom float32) {
	bandH := mt5BandH(a.area.W)
	switch {
	case pageWide && a.mt5TopBandOn():
		return 0, bandH
	case pageWide && a.mt5BottomBandOn():
		return roomH - bandH, roomH
	}
	_, box := a.mt5BarShown()
	y := box.Y + a.mt5View().BarAt.Y
	if pageWide {
		// The shape's box is in the chart's own points and the panel is placed
		// in the page's: the chart the bar stands on is the difference.
		if cl := a.mt5BarCell(); cl != nil && cl.chartEl.Valid() {
			y += cl.chartEl.Bounds().Y - oy
		}
	}
	return y, y + box.H
}

// mt5MagnetAt is where a panel stands with nothing to step aside for: across,
// the middle of the handle that opened it — a panel opened beside the press
// that opened it is one whose next press is under the hand that made it; down,
// on the side of the toolbar's row that has the room for it, 6 points off that
// row — over the row for a shape at the pane's foot, under it for a page band.
func (a *application) mt5MagnetAt(key string, w, h, ox, roomW, roomH, wallTop, wallBot, barTop, barBot float32) mt5Stand {
	x := (roomW - w) / 2
	if box, ok := a.mt5Anchors[a.mt5AnchorOf(key)]; ok && box.W > 0 {
		x = box.X - ox + box.W/2 - w/2
	}
	x = min(max(x, 8), max(roomW-w-8, 8))
	// Over the row where the room over it holds a panel at all, under it where
	// it does not: a page's top band has nothing above it, and a shape at the
	// pane's foot has the whole plot above it.
	if barTop-6 >= wallTop {
		// The near edge is the row's, whatever the panel's height: a panel
		// taller than the room over the row reaches out of it and is clipped
		// there, rather than being pushed down over the toolbar by a height it
		// only knows after the frame that draws it.
		foot := roomH - (barTop - 6)
		return mt5Stand{X: x, Foot: max(foot, 8), Top: roomH - foot - h}
	}
	top := barBot + 6
	if h > 0 {
		top = min(top, wallBot-h)
	}
	return mt5Stand{X: x, Top: max(top, wallTop)}
}

// mt5Stand is where a panel stands: across, and either the room's foot or its
// top, whichever edge the toolbar's row leaves it hanging from.
type mt5Stand struct {
	X, Top, Foot float32
}

// place is the panel's place as a style. The edge nearest the row is the one
// the panel is set by, since that is the edge its own height cannot move: the
// frame that draws it is the frame that first finds out how tall it is, and a
// panel set from its far edge would be drawn in the wrong place until the
// height came back.
func (s mt5Stand) place() mygostyle.Attr {
	if s.Foot > 0 {
		return mygostyle.Bottom(s.Foot)
	}
	return mygostyle.Top(s.Top)
}

// mt5SnapPlace is where a panel was snapped to, and which room it was snapped
// in: a place worked out over a layout is not a place in one chart's plot, so a
// panel that changes rooms is snapped again.
type mt5SnapPlace struct {
	At   ui.Point
	Foot float32
	Page bool
}

// mt5Place is where one of the panels the bar opens stands while it is open:
// beside the handle that opened it, clear of the page's own rows and of a panel
// already open. It is worked out once, on the frame it is opened on, and kept
// until it is shut.
//
// Once and not every frame: a panel hangs off the toolbar's row, which moves
// when the row moves, but the panel's own height moves the far edge of it —
// and the frame that draws a panel is the frame that first finds out how tall
// it is. Snapped once, a panel does not slide under the pointer when it grows
// a row.
func (a *application) mt5Place(key string, w, h float32) mt5Stand {
	pageWide := a.mt5PanelsPageWide()
	ox, oy, roomW, roomH := a.mt5PanelSpace(pageWide)
	wallTop, wallBot := a.mt5PanelWalls(pageWide, roomH)
	keep := func(s mt5Stand) mt5Stand {
		s.X = min(max(s.X, 8), max(roomW-w-8, 8))
		if s.Foot > 0 {
			s.Top = roomH - s.Foot - h
		}
		s.Top = min(max(s.Top, wallTop), max(wallBot-h, wallTop))
		return s
	}
	if p, ok := a.mt5Snap[key]; ok && p.Page == pageWide {
		return keep(mt5Stand{X: p.At.X, Top: p.At.Y, Foot: p.Foot})
	}
	barTop, barBot := a.mt5BarRow(pageWide, oy, roomH)
	if _, ok := a.mt5Anchors[a.mt5AnchorOf(key)]; !ok {
		// No handle has been drawn yet, so there is nothing to stand beside:
		// the panel is put at the top of the room and snapped on the frame the
		// handle is measured on. Nothing is written down, so nothing sticks.
		return keep(mt5Stand{X: (roomW - w) / 2, Top: wallTop})
	}
	st := a.mt5MagnetAt(key, w, h, ox, roomW, roomH, wallTop, wallBot, barTop, barBot)
	// Clear of what is already open: the panel being opened steps aside, and
	// never the ones the trader is reading.
	for _, name := range mt5PanelOrder {
		if name == key || !a.mt5PanelIsOpen(name) {
			continue
		}
		pw, ph := a.mt5PanelSize(name, roomW)
		if pw <= 0 || ph <= 0 {
			continue
		}
		other := mt5Stand{}
		if p, ok := a.mt5Snap[name]; ok && p.Page == pageWide {
			other = mt5Stand{X: p.At.X, Top: p.At.Y, Foot: p.Foot}
		} else {
			other = a.mt5MagnetAt(name, pw, ph, ox, roomW, roomH, wallTop, wallBot, barTop, barBot)
		}
		at := a.mt5PanelOff(name)
		other.X, other.Top = other.X+at.X, other.Top+at.Y
		other.Foot = 0
		if !mt5RectsCross(st.X, st.Top, w, h, ui.Rect{X: other.X, Y: other.Top, W: pw, H: ph}) {
			continue
		}
		if other.Top+ph+8+h <= wallBot {
			st = mt5Stand{X: st.X, Top: other.Top + ph + 8}
		} else {
			st = mt5Stand{X: st.X, Top: max(other.Top-h-8, wallTop)}
		}
	}
	st = keep(st)
	if a.mt5Snap == nil {
		a.mt5Snap = make(map[string]mt5SnapPlace, len(mt5PanelOrder))
	}
	a.mt5Snap[key] = mt5SnapPlace{At: ui.Point{X: st.X, Y: st.Top}, Foot: st.Foot, Page: pageWide}
	return st
}

// mt5RectsCross is whether a panel at x, y of w by h and a box r share any of
// the room.
func mt5RectsCross(x, y, w, h float32, r ui.Rect) bool {
	return w > 0 && h > 0 && r.W > 0 && r.H > 0 &&
		x < r.X+r.W && r.X < x+w && y < r.Y+r.H && r.Y < y+h
}

// mt5PanelHeld is whether the pointer has hold of one of the panels. A panel
// being moved is not built again under the hand that moves it: the element the
// press took hold of would go with the frame, and the hold with it, and what a
// panel shows as it is put down is read again once it is.
func (a *application) mt5PanelHeld() bool {
	for _, hand := range a.panelAt {
		if hand.Dragging.Peek() {
			return true
		}
	}
	return false
}

// mt5PanelLetGo is the pointer letting a panel go: the read the panel missed
// while it was held is made now.
func (a *application) mt5PanelLetGo() {
	if a.mt5BumpHeld == 0 {
		return
	}
	held := a.mt5BumpHeld
	a.mt5BumpHeld = 0
	// Let through even though the pointer is still on the panel: this is the
	// hand letting go, and what the press did is what the trader is waiting
	// to see — a menu that closes, a line that is armed, an order asked
	// about. Held again for being on it, none of them would ever show.
	a.postBumpMT5Forced(held)
}

// mt5ConfirmDialog asks before an order is sent, with every field the server
// will be told. Confirm can be switched off in the panel; it is on by default.
// It is the bar's orders that are asked about: a position is closed from its
// pill, which asks with its own second press.
//
// It is drawn once: on the chart the order belongs to where the bar is that
// chart's, and over the page where the panels are the page's — a dialog on all
// eight charts of a layout is eight dialogs to press in, and one of them sends
// the order twice.
func (a *application) mt5ConfirmDialog(t *ui.Theme, k palette) {
	// The page's dialog is the page's, as the account panel is: one order asked
	// about once, and a dialog is no more the chart's than the order is.
	if a.mt5PanelsPageWide() {
		return
	}
	s := a.mt5View()
	if s.Pending == nil || a.cell != a.mt5BarCell() {
		a.mt5PanelOpened(mt5PanelConfirm, false)
		return
	}
	// Asked again, it is asked at the button that sent it rather than wherever
	// it was dragged to the time before.
	if a.mt5PanelOpened(mt5PanelConfirm, true) {
		a.mt5PanelReopen(mt5PanelConfirm, &s.ConfirmAt)
	}
	w := min(float32(340), a.plotW-16)
	a.mt5ConfirmCard(t, k, w, a.mt5Place(mt5PanelConfirm, w, a.mt5PanelTall(mt5PanelConfirm, s.ConfirmAt)), a.plotW, a.plotH)
}

// mt5TopConfirmPanel is the dialog when the panels are the page's: the same
// question, in the page's own room, standing beside the button that sent the
// order on the page's own row.
func (a *application) mt5TopConfirmPanel(t *ui.Theme, k palette) {
	if !a.mt5PanelsPageWide() {
		return
	}
	s := a.mt5View()
	if s.Pending == nil {
		a.mt5PanelOpened(mt5PanelConfirm, false)
		return
	}
	if a.mt5PanelOpened(mt5PanelConfirm, true) {
		a.mt5PanelReopen(mt5PanelConfirm, &s.ConfirmAt)
	}
	w := min(float32(340), a.area.W-24)
	_, _, roomW, roomH := a.mt5PanelSpace(true)
	a.mt5ConfirmCard(t, k, w, a.mt5Place(mt5PanelConfirm, w, a.mt5PanelTall(mt5PanelConfirm, s.ConfirmAt)), roomW, roomH)
}

// mt5ConfirmCard is the dialog itself, at w across and set at x and y: every
// field the server will be told, and the two buttons that answer it. Where it
// stands is the caller's, since a dialog over a chart and one over a layout are
// measured in different points.
func (a *application) mt5ConfirmCard(t *ui.Theme, k palette, w float32, st mt5Stand, roomW, roomH float32) {
	s := a.mt5View()
	p := s.Pending
	title, sendLabel := lang.T("确认 MT5 下单"), lang.T("确认下单")
	panel := ui.Column().Key(mt5PanelConfirm).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(st.X), mygostyle.Width(w), mygostyle.Padding(16), mygostyle.Gap(6), mygostyle.Radius(10), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.7)), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.32)})).Label(title)
	panel.Style(st.place())
	left, _ := a.mt5PanelDrag(mt5PanelConfirm, panel, &s.ConfirmAt, st.X, st.Top, w, panel.Bounds().H, roomW, roomH)
	panel.Style(mygostyle.Left(left)).Children(func() {
		ui.Text(title).Style(mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))
		// The dialog is where the press happens, so it is where the account
		// has to be named for what it is: "（MT5 模拟）" over a real login is
		// the one label that would make a trader spend money they thought
		// they were practising with.
		badge, badgeInk := mt5AccountBadge(p.Account), t.TextMuted
		if !p.Account.Demo {
			badgeInk = k.down
		}
		ui.Text(lang.F("账户 %d（%s）", p.Account.Login, badge)).Style(mygostyle.FontSize(12), mygostyle.TextColor(badgeInk)).Style(mygostyle.SingleLine(true))
		replayDivider(k, false)
		// What the dialog is about, row by row. The bar's orders are all market
		// ones, and a row that always reads 市价 is a row about nothing: only a
		// drawn order, which waits, has a kind worth reading here.
		type row struct{ name, value string }
		rows := []row{
			{"品种", mt5SymbolText(p.Request.Symbol)},
			{"方向", mt5SideText(p.Request.Side)},
		}
		if p.Request.Kind != mt5trade.Market {
			rows = append(rows, row{"类型", mt5KindText(p.Request.Kind)})
		}
		rows = append(rows,
			row{"MT5 手数", mt5Num(p.Request.Volume)},
			row{"价格", mt5OrderPriceText(p)},
			row{"止损", mt5StopText(p.Request.SL, p.Spec.Digits)},
			row{"止盈", mt5StopText(p.Request.TP, p.Spec.Digits)},
			row{"杠杆", mt5OrderLeverageText(p)},
		)
		for _, r := range rows {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill)).Children(func() {
				ui.Text(lang.T(r.name)).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.TextMuted), mygostyle.Width(60), mygostyle.Shrink(0)).Style(mygostyle.SingleLine(true))
				ui.Text(r.value).Style(mygostyle.FontSize(12.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(t.Text), mygostyle.Grow(1))
			})
		}
		if p.Note != "" {
			ui.Text(p.Note).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(t.TextMuted), mygostyle.MaxWidth(w-32))
		}
		replayDivider(k, false)
		a.mt5ConfirmButtons(t, k, "mt5-confirm", sendLabel,
			func() { s.Pending = nil }, a.confirmMT5Trade)
	})
}

// mt5ConfirmButtons is a dialog's cancel and send, the send labelled with what
// it will do. key tells the dialogs apart; cancel and send are what they do,
// since each dialog asks about a different write.
func (a *application) mt5ConfirmButtons(t *ui.Theme, k palette, key, sendLabel string, cancel, send func()) {
	ui.Row().Style(mygostyle.Gap(8)).Children(func() {
		no := ui.ButtonBase().Key(key+"-cancel").Style(mygostyle.Height(30), mygostyle.Grow(1), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("取消")).Style(mygostyle.Background(k.bg), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line))
		no.Children(func() {
			fixedText(ui.Span{Text: lang.T("取消"), Style: mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))})
		}).OnClick(func() {
			defer a.publishUI()
			cancel()
		})
		yes := ui.ButtonBase().Key(key+"-send").Style(mygostyle.Height(30), mygostyle.Grow(1), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(sendLabel).Style(mygostyle.Background(k.accent.Alpha(0.18)), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.6)))
		yes.Children(func() {
			fixedText(ui.Span{Text: sendLabel, Style: mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(k.accent))})
		}).OnClick(func() {
			defer a.publishUI()
			send()
		})
	})
}

// mt5AccountBadge is what an order's confirmation calls the account it goes
// to. A real login read as a demo one is the mistake that spends money.
func mt5AccountBadge(acct mt5trade.Account) string {
	if acct.Demo {
		return lang.T("MT5 模拟")
	}
	return lang.T("MT5 实盘")
}

// mt5AccountIsReal is whether an order goes to an account that spends money,
// and so always asks first. An account not yet read is not one: there is
// nothing to be careful about until the terminal has answered, and the write
// guards hold a send until it has.
func mt5AccountIsReal(acct mt5trade.Account) bool {
	return acct.Login != 0 && !acct.Demo
}

// mt5OrderPriceText is the price the confirmation shows: the quote's for a
// market order, the typed one otherwise.
func mt5OrderPriceText(p *mt5Pending) string {
	if p.Request.Kind == mt5trade.Market {
		if p.Request.Side == mt5trade.Buy {
			return lang.F("市价（约 %s）", mt5PriceText(p.Spec.Ask, p.Spec.Digits))
		}
		return lang.F("市价（约 %s）", mt5PriceText(p.Spec.Bid, p.Spec.Digits))
	}
	return mt5PriceText(p.Request.Price, p.Spec.Digits)
}

// mt5StopText is a stop as the dialog shows it, "不设" when there is none.
func mt5StopText(v float64, digits int) string {
	if v <= 0 {
		return lang.T("不设")
	}
	return mt5PriceText(v, digits)
}

// mt5AccountPanel is the account's own window: which account and terminal
// the orders go to, and the settings of that. Positions are not here: they
// are what the 持仓管理 panel is for, opened from the toolbar.
//
// Like the toolbar that opens it, it stands on the chart being traded: a panel
// repeated on every chart of a layout is a panel whose close button is one of
// eight, and seven of them leave it open.
func (a *application) mt5AccountPanel(t *ui.Theme, k palette) {
	s := a.mt5View()
	// The page's panel is drawn by the page: a panel squeezed into one chart of
	// a layout is the thing the band exists to stop, and it is no smaller for
	// the shapes that still stand in a plot.
	if a.mt5PanelsPageWide() {
		return
	}
	if !s.Open || a.cell != a.mt5BarCell() {
		a.mt5PanelOpened(mt5PanelAccount, false)
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		a.mt5PanelOpened(mt5PanelAccount, false)
		return
	}
	// Opened again, it opens at the pill that opened it rather than where the
	// pointer left it: the pill is what the press after it looks for.
	if a.mt5PanelOpened(mt5PanelAccount, true) {
		a.mt5PanelReopen(mt5PanelAccount, &s.AccountAt)
	}
	// The panel fits the chart it stands on rather than the window: a chart of
	// a layout of eight is 287 points across, and a 380-point panel over it
	// ends under the price axis.
	w := min(float32(380), a.plotW-16)
	panel := mt5AccountCard(k, w)
	// The panel stands over the candles it is set against, so the pointer
	// moves it, as it moves the 持仓管理 panel. It begins beside the pill that
	// opened it, clear of the toolbar's own row.
	st := a.mt5Place(mt5PanelAccount, w, a.mt5PanelTall(mt5PanelAccount, s.AccountAt))
	left, _ := a.mt5PanelDrag(mt5PanelAccount, panel, &s.AccountAt, st.X, st.Top, w, panel.Bounds().H, a.plotW, a.plotH)
	panel.Style(mygostyle.Left(left), st.place()).Children(func() {
		a.mt5AccountPanelBody(t, k, w)
	})
}

// mt5PanelsPageWide says where the panels that hang over the charts stand: in
// the page's own box whenever the bar is one of the page's bands, and whenever
// the layout has more than one chart at all. A chart of a layout of four is 452
// points by 368, and the account panel is 380 by some 470 while 持仓管理 is 708
// wide: what does not fit is clipped by the plot, and the shape row at the
// account panel's foot is what the trader then cannot press — the one control
// that would take the panel back out of the chart.
func (a *application) mt5PanelsPageWide() bool {
	return a.mt5BarPageOn() || a.shownCells() > 1
}

// mt5TopAccountPanel is the panel when it is the page's: it hangs under the
// band, or from the page's top when the bar itself stands in a plot, and it is
// as wide as the panel is rather than as wide as whichever chart of the layout
// the bar would have stood on — a chart of eight leaves 271 points for a
// 380-point panel, and its rows of words wrap in what is left.
func (a *application) mt5TopAccountPanel(t *ui.Theme, k palette) {
	s := a.mt5View()
	if !a.mt5PanelsPageWide() {
		return
	}
	if !s.Open {
		a.mt5PanelOpened(mt5PanelAccount, false)
		return
	}
	// As on a chart of its own: opened again, it opens at the pill.
	if a.mt5PanelOpened(mt5PanelAccount, true) {
		a.mt5PanelReopen(mt5PanelAccount, &s.AccountAt)
	}
	w := min(float32(380), a.area.W-24)
	panel := mt5AccountCard(k, w)
	// Its place is the page's, so the room the pointer drags it in is the
	// page's too: the page's own rows are where it may not go, and the charts
	// under them are where it stands.
	_, _, roomW, roomH := a.mt5PanelSpace(true)
	st := a.mt5Place(mt5PanelAccount, w, a.mt5PanelTall(mt5PanelAccount, s.AccountAt))
	left, _ := a.mt5PanelDrag(mt5PanelAccount, panel, &s.AccountAt, st.X, st.Top, w, panel.Bounds().H, roomW, roomH)
	panel.Style(mygostyle.Left(left), st.place()).Children(func() {
		a.mt5AccountPanelBody(t, k, w)
	})
}

// mt5AccountCard is the account panel's frame at width w: the window both
// placements stand its contents in.
func mt5AccountCard(k palette, w float32) ui.Element {
	return ui.Column().Key("mt5-account-panel").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Width(w), mygostyle.Padding(14), mygostyle.Gap(8), mygostyle.Radius(10), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.3)})).
		Label(lang.T("MT5 账户"))
}

// mt5AccountPanelBody is what the account's window holds, at width w: the
// account, the terminal, the question a real one asks, and the bar's shape.
func (a *application) mt5AccountPanelBody(t *ui.Theme, k palette, w float32) {
	s := a.mt5View()
	ui.Row().Style(mygostyle.Width(mygostyle.Fill)).Children(func() {
		ui.Text(lang.T("MT5 账户")).Style(mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text), mygostyle.Grow(1))
		a.replayIconButton(t, k, "mt5-acct-close", "关闭", "关闭 MT5 账户面板", clearIcon, false, true).OnClick(func() {
			defer a.publishUI()
			s.Open = false
		})
	})
	if s.Account.Login != 0 {
		ui.Text(lang.F("%d  %s", s.Account.Login, s.Account.Server)).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(t.Text)).Style(mygostyle.SingleLine(true))
		ui.Text(lang.F("余额 %s", mt5Money(s.Account.Balance, s.Account.Currency))).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		ui.Text(lang.F("净值 %s · 可用 %s", mt5Num2(s.Account.Equity), mt5Num2(s.Account.FreeMargin))).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
		ui.Text(lang.F("杠杆 1:%d · %s", s.Account.Leverage, mt5PositionModeText2(s.Account.Hedge))).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
	}
	a.mt5LiveRow(t, k)
	replayDivider(k, false)
	ui.Text(lang.T("终端")).Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))
	for _, term := range a.mt5Terminals() {
		title := term.Title
		demo := mt5IsDemoTitle(title)
		label := mt5ShortTitle(title)
		row := ui.Row().Key("mt5-term-"+title).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(30), mygostyle.Padding(0, 8), mygostyle.Align(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label)
		if title == s.Terminal {
			row.Style(mygostyle.Background(k.chosen))
		} else {
			row.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
		}
		row.Children(func() {
			ui.Text(label).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.Text), mygostyle.Grow(1)).Style(mygostyle.SingleLine(true))
			badge := lang.T("MT5 模拟")
			bg := k.up.Alpha(0.18)
			ink := k.upInk
			if !demo {
				badge, bg, ink = lang.T("MT5 实盘"), k.down.Alpha(0.18), k.downInk
			}
			ui.Box().Style(mygostyle.Padding(3, 6), mygostyle.Radius(4), mygostyle.Background(bg)).Children(func() {
				fixedText(ui.Span{Text: badge, Style: mygostyle.Of(mygostyle.FontSize(10), mygostyle.FontWeight(600), mygostyle.TextColor(ink))})
			})
		})
		row.OnClick(func() {
			defer a.publishUI()
			a.mt5PickTerminal(title, true)
		})
	}
	ui.Text(lang.T("下单和图表用同一个终端：选这里，图表的行情也跟着换。")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted), mygostyle.MaxWidth(w-28), mygostyle.Padding(0, 2, 0, 0))
	replayDivider(k, false)
	ui.Text(lang.T("下单前二次确认")).Style(mygostyle.FontSize(12), mygostyle.TextColor(t.Text))
	// What it covers, since it no longer covers the whole chart: the
	// bar's own orders and the ones drawn on it, but not a pending line,
	// which is its own confirmation, nor a close from the pill.
	ui.Text(lang.T("只管下单栏的买卖单和画线下单；图表上的挂单点一下就发出，平仓、反手、减半各自点两次")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted), mygostyle.MaxWidth(w-28))
	// A real account always asks. The switch may take the question off a
	// demo account, where a mistake costs the lesson and nothing else;
	// it may not take it off the one that spends money.
	real := mt5AccountIsReal(s.Account)
	confirmRow := paperChoice(t, k, "mt5-confirm-toggle", lang.T("开启二次确认"), real || s.Confirm, real)
	if !real {
		confirmRow.OnClick(func() {
			defer a.publishUI()
			s.Confirm = !s.Confirm
			a.mt5SetConfirm(s.Confirm)
		})
	}
	if real {
		ui.Text(lang.T("实盘账户始终二次确认，这个开关只对模拟账户生效。")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted), mygostyle.MaxWidth(w-28))
	}
	replayDivider(k, false)
	ui.Text(lang.T("下单栏形态")).Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))
	a.mt5BarShapeRow(t, k)
	ui.Text(lang.T("换了就是换了，不用确认。横条浮在图上，按住可以拖走；顶部通栏和底部通栏各占页面一行、横跨所有图表。")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted), mygostyle.MaxWidth(w-28))
}

// mt5LiveRow is the account panel's answer about a real account: locked,
// being asked about, or unlocked. A demo account shows none of it — there is
// nothing to unlock, and a question that is never asked is a question that
// teaches nobody what it is for.
//
// The question names the account's number on the button that answers it. A
// terminal sits one menu click from the other login, and "确认" over a figure
// nobody reads is how the wrong one gets traded.
func (a *application) mt5LiveRow(t *ui.Theme, k palette) {
	s := a.mt5View()
	acct := s.Account
	if acct.Login == 0 || acct.Demo {
		return
	}
	if a.mt5LiveUnlocked(acct) {
		ui.Row().Key("mt5-live-unlocked").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(26), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Text(lang.T("实盘交易已解锁")).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(t.TextMuted), mygostyle.Grow(1)).Style(mygostyle.SingleLine(true))
			a.mt5LiveButton(k, "mt5-live-lock", lang.T("锁定"), lang.T("停止用这个实盘账户下单"),
				k.line, t.Text, false, func() {
					a.mt5LockLive(acct)
					a.refreshMT5()
				})
		})
		return
	}
	if s.LiveAsk {
		ui.Column().Key("mt5-live-ask").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(10), mygostyle.Gap(6), mygostyle.Radius(6), mygostyle.Background(k.down.Alpha(0.10)), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.down.Alpha(0.45))).Children(func() {
			ui.Text(lang.F("用实盘账户 %d 交易？", acct.Login)).Style(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text)).Style(mygostyle.SingleLine(true))
			ui.Text(lang.F("%s · 余额 %s", acct.Server, mt5Money(acct.Balance, acct.Currency))).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted)).Style(mygostyle.SingleLine(true))
			ui.Text(lang.T("确认后会用真实资金下单，第一笔先用最小手数。")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted), mygostyle.MaxWidth(340))
			ui.Row().Key("mt5-live-ask-row").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6)).Children(func() {
				a.mt5LiveButton(k, "mt5-live-yes", lang.F("确认：用账户 %d", acct.Login),
					lang.T("用真实资金下单，止损失效时会造成真实亏损"), k.down, k.down, true, func() {
						a.mt5UnlockLive(acct)
						s.LiveAsk = false
						a.refreshMT5()
					})
				a.mt5LiveButton(k, "mt5-live-no", lang.T("取消"), lang.T("不改，继续只读"), k.line, t.Text, false, func() {
					s.LiveAsk = false
				})
			})
		})
		return
	}
	ui.Column().Key("mt5-live-locked").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(8), mygostyle.Gap(6), mygostyle.Radius(6), mygostyle.Background(k.down.Alpha(0.08)), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.down.Alpha(0.35))).Children(func() {
		ui.Text(lang.T("实盘账户：余额是真实资金，下单现在是锁定的。")).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(t.Text), mygostyle.MaxWidth(340))
		a.mt5LiveButton(k, "mt5-live-ask-open", lang.T("解锁实盘交易"),
			lang.T("用这个实盘账户下单：要确认账户号"), k.down, k.down, false, func() {
				s.LiveAsk = true
			})
	})
}

// mt5LiveButton is one button of the live block: named, so that the question
// it answers can be found by the name on it, and filled in its own colour
// where the press spends money.
func (a *application) mt5LiveButton(k palette, key, label, tip string,
	col, ink mygostyle.Color, solid bool, press func()) {
	b := ui.ButtonBase().Key(key).Style(mygostyle.Height(28), mygostyle.PaddingX(10), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Tooltip(tip).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(col.Alpha(0.5))).Group()
	bg := col.Alpha(0.12)
	hoverInk := mygostyle.Hex("#ffffff")
	if solid {
		bg, ink = col, hoverInk
	}
	b.Style(mygostyle.Background(bg))
	if !solid {
		b.Style(mygostyle.Hover(mygostyle.Background(col)))
	}
	b.Children(func() {
		word := fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(11.5), mygostyle.FontWeight(600))})
		word.Style(mygostyle.TextColor(ink))
		if !solid {
			word.Style(mygostyle.GroupHover(mygostyle.TextColor(hoverInk)))
		}
	}).OnClick(func() {
		defer a.publishUI()
		press()
	})
}

// mt5StopsLine says what a position's protective prices are, or that it has
// none: the one thing read before deciding to change them.
func mt5StopsLine(p mt5trade.Position, digits int) string {
	switch {
	case p.SL > 0 && p.TP > 0:
		return lang.F("止损 %s · 止盈 %s", mt5PriceText(p.SL, digits), mt5PriceText(p.TP, digits))
	case p.SL > 0:
		return lang.F("止损 %s · 无止盈", mt5PriceText(p.SL, digits))
	case p.TP > 0:
		return lang.F("无止损 · 止盈 %s", mt5PriceText(p.TP, digits))
	}
	return lang.T("没有止损止盈")
}

// mt5PositionModeText2 says whether opposite positions may stand at once.
func mt5PositionModeText2(hedge bool) string {
	if hedge {
		return lang.T("对冲账户")
	}
	return lang.T("净额账户")
}

// mt5ShortTitle is a terminal's title without the broker's boilerplate: the
// account, the server and the mode are what a trader picks by. The mode is
// the broker's own word ("模拟账户"), so it is read into one OpenBar has in
// both languages; anything else the broker wrote stays as it wrote it.
func mt5ShortTitle(title string) string {
	parts := make([]string, 0, 3)
	for i, f := range splitOn(title, " - ") {
		if i > 2 {
			break
		}
		parts = append(parts, mt5ModeText(f))
	}
	return joinOn(parts, " · ")
}

// mt5ModeText is a title's field with the account's mode named in the
// language shown, where the field says it.
func mt5ModeText(f string) string {
	if mt5IsDemoTitle(f) {
		return lang.T("模拟账户")
	}
	return f
}

// splitOn splits s on sep.
func splitOn(s, sep string) []string {
	var out []string
	for {
		i := indexOf(s, sep)
		if i < 0 {
			return append(out, s)
		}
		out = append(out, s[:i])
		s = s[i+len(sep):]
	}
}

// joinOn joins with sep.
func joinOn(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}

// indexOf is the first index of sub in s, -1 where there is none.
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// pickMT5Terminal is gone: it did the same as mt5PickTerminal and forgot the
// order waiting on a confirmation, and the terminal list called this one.

// mt5VolumeStepText is the market's lot step, for the size field's hint.
func mt5VolumeStepText(sp mt5trade.Spec) string {
	return strconv.FormatFloat(sp.VolumeStep, 'f', -1, 64)
}
