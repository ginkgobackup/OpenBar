package main

import (
	"strconv"
	"time"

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
	Fill    bool // the order's field takes the whole row, for the shape that gives it one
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
func (a *application) mt5TradingBar(c *ui.Context, t *ui.Theme, k palette) {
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
		a.afterBuild(a.mt5BindAuto)
	}
	// Put away, the bar is the handle and its message: the account and its
	// positions are still read behind it, so what it would have said is
	// still said.
	if s.BarHidden {
		box, _ := a.mt5BarBoxFor(mt5BarStrip)
		a.mt5BarHandle(c, t, k)
		a.mt5NoticeAt(c, t, k, box)
		return
	}
	// The shape the settings ask for, or the strip where the plot has no room
	// for it: every shape is the same ten controls, so a chart too small
	// for the one chosen still has all of them. The two bands are not among
	// them: each is drawn once by the page, along its own edge, so no chart
	// draws either.
	if a.mt5BarPageOn() {
		return
	}
	switch style, box := a.mt5BarShown(); style {
	case mt5BarRail:
		a.mt5BarRailDraw(c, t, k, box)
	case mt5BarCard:
		a.mt5BarCardDraw(c, t, k, box)
	case mt5BarCapsule:
		a.mt5BarCapsuleDraw(c, t, k, box)
	default:
		a.mt5BarStripDraw(c, t, k, box)
	}
}

// mt5BarStripDraw is the strip: one row of controls, two when the plot is too
// narrow for one, three when it is too narrow for the buttons that send as
// well. It is the shape every other one falls back to, and the one whose
// widths the others' were measured against.
func (a *application) mt5BarStripDraw(c *ui.Context, t *ui.Theme, k palette, box mt5BarBox) {
	width := box.W
	l := mt5BarLayoutFor(width)
	panel := ui.Column(c.Key("mt5-trading-bar")).Absolute().Width(width).Padding(0, 8).Radius(10).
		Background(k.field).Border(1, k.line).Clip().
		Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.20)).Label(lang.T("MT5 下单工具栏"))
	h := panel.Bounds().H
	if h <= 0 {
		h = box.H
	}
	left, top := a.mt5BarDrag(panel, box, h)
	panel.Left(left).Top(top).Children(func() {
		a.mt5BarStripRows(c, t, k, l)
	})
	a.mt5NoticeAt(c, t, k, mt5BarBox{X: left, Y: top, W: width, H: h})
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
func (a *application) mt5TopBar(c *ui.Context, t *ui.Theme, k palette) {
	if !a.mt5TopBandOn() {
		return
	}
	a.mt5BandDraw(c, t, k, a.mt5BarTopDraw)
}

// mt5BottomBar is the top band at the page's other edge, drawn the same way and
// in the same page row order: under the charts, since that is where its edge
// is, so that what it takes it takes from them rather than covering them.
func (a *application) mt5BottomBar(c *ui.Context, t *ui.Theme, k palette) {
	if !a.mt5BottomBandOn() {
		return
	}
	a.mt5BandDraw(c, t, k, a.mt5BarBottomDraw)
}

// mt5BandDraw is what both bands do before they paint: find a terminal if the
// bar has none, and build the row as the bar's chart's, though it spans the
// page. A bar with no terminal in it looks for one, as the per-chart one does:
// what it shows until then is "选择终端".
func (a *application) mt5BandDraw(c *ui.Context, t *ui.Theme, k palette,
	draw func(*ui.Context, *ui.Theme, palette, float32)) {
	if s := a.mt5View(); s.Terminal == "" {
		a.afterBuild(a.mt5BindAuto)
	}
	cell := a.mt5BarCell()
	a.on(cell, func() {
		draw(c, t, k, a.area.W)
	})
}

// mt5PositionHandles is what is open, as the bar keeps it: the door to the
// panel that acts on it, and the switch that puts its lines away.
func (a *application) mt5PositionHandles(c *ui.Context, t *ui.Theme, k palette) {
	a.mt5ReduceOpenButton(c, t, k)
	// The refresh that stood here is the account's own: opening the pill reads
	// the account again, and the quote follows every tick. The room goes to
	// the switch that puts the position's own lines away — where it was
	// opened, and the two stops it carries — so that the candles behind them
	// can be read.
	a.mt5PosLinesToggle(c, t, k, 28)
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
func (a *application) mt5BarSwitches(c *ui.Context, t *ui.Theme, k palette, l mt5BarLayout) {
	replayDivider(c, k, l.Compact)
	// The pin is left off the bands: a band is the page's row and spans every
	// chart already, so there is no place for it to stay — pinning it could
	// only change which market 买入 sends to, and the chart being worked in
	// says that on its own. The pin belongs to the shapes that stand in one
	// plot, where being carried off to the next chart is what it prevents.
	if a.shownCells() > 1 && !a.mt5BarPageOn() {
		a.mt5BarPin(c, t, k, 28)
	}
	if a.mt5BarIcon(c, t, k, "mt5-bar-hide", lang.T("隐藏工具条"),
		lang.T("隐藏 MT5 下单工具栏：左下角的小图标会把它带回来"), eyeOffIcon, false, 28) {
		a.afterBuild(a.mt5HideBar)
	}
}

// mt5BarPin is the pin in the bar's corner: pressed, the bar stays on this
// chart while the others are read, so the order being typed is still the one
// this market's, whatever was clicked next. On a band, which stands on no chart
// at all, it holds the market the band reads and orders.
func (a *application) mt5BarPin(c *ui.Context, t *ui.Theme, k palette, w float32) {
	pinned := a.mt5Pin == a.cell
	tip := lang.T("钉住：工具条停在这张图表上，点到别的图表也不动")
	if pinned {
		tip = lang.T("已钉在这张图表上，点一下让它跟着当前图表走")
	}
	b := ui.ButtonBase(c.Key("mt5-pin")).Size(w, 28).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("钉住下单栏")).Tooltip(tip)
	ink := t.TextMuted
	switch {
	case pinned:
		b.Background(k.accent.Alpha(0.14)).Border(1, k.accent.Alpha(0.4))
		ink = k.accent
	case b.Hovered():
		b.Background(k.hover)
		ink = t.Text
	}
	if b.Children(func() {
		ui.Icon(c, pinIcon).Size(15, 15).TextColor(ink)
	}).Clicked() {
		a.afterBuild(a.mt5PinToggle)
	}
}

// mt5ReduceOpenButton is 持仓管理 on the bar: the door to the panel that acts
// on what is open, carrying the count so that a shut panel still says how much
// there is.
func (a *application) mt5ReduceOpenButton(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	open := len(a.mt5Positions())
	m := ui.ButtonBase(c.Key("mt5-reduce-open")).Height(28).PaddingX(9).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("打开持仓管理")).
		Tooltip(lang.T("打开持仓管理：手减、反手，以及之后的减仓线"))
	switch {
	case s.Reduce.Open:
		m.Background(k.chosen).Border(1, k.accent.Alpha(0.5))
	case m.Hovered():
		m.Background(k.bg).Border(1, k.accent.Alpha(0.35))
	default:
		m.Background(k.bg).Border(1, k.line)
	}
	if m.Children(func() {
		fixedText(c, ui.Span{Text: lang.T("持仓管理"), Size: 12, Weight: 600, Color: t.Text})
		if open > 0 {
			fixedText(c, ui.Span{Text: lang.F(" %d", open), Size: 12, Weight: 600, Color: k.accent, Features: "tnum"})
		}
	}).Clicked() {
		a.afterBuild(func() { a.mt5ReduceOpen(!s.Reduce.Open) })
	}
}

// mt5BarIcon is one of the bar's square handles: quiet at rest, a soft wash
// under the pointer, and no frame of its own — the bar is a strip of words and
// pictures, and a row of little boxes is what it was redesigned out of. Its 28
// points are what a row with the room gives it; a row without it is a row of
// narrow handles rather than a handle over the edge.
func (a *application) mt5BarIcon(c *ui.Context, t *ui.Theme, k palette, key, label, tip string, icon *ui.SVG, off bool, w float32) bool {
	b := ui.ButtonBase(c.Key(key)).Size(w, 28).Center().Radius(6).
		Label(label).Tooltip(tip)
	ink := t.TextMuted
	switch {
	case off:
		b.Disabled(true)
		ink = t.TextMuted.Alpha(0.5)
	default:
		b.Cursor(ui.CursorPointer)
		if b.Hovered() {
			b.Background(k.hover)
			ink = t.Text
		}
	}
	return b.Children(func() { ui.Icon(c, icon).Size(15, 15).TextColor(ink) }).Clicked() && !off
}

// mt5BarHandle is where a hidden bar leaves a handle: a small button in the
// chart's lower left corner, out of the candles' way and out of the time
// axis's, that brings the bar back. It keeps saying what the bar would have
// said — how many positions are open, and a lit ring for a message — so a bar
// put away still answers the question of why it did.
func (a *application) mt5BarHandle(c *ui.Context, t *ui.Theme, k palette) {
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
	b := ui.ButtonBase(c.Key("mt5-bar-handle")).Absolute().Left(12).Bottom(float32(timeH)+10).
		Height(38).PaddingX(8).Shrink(0).Center().Radius(9).
		Cursor(ui.CursorPointer).Label(lang.T("显示 MT5 下单工具栏")).Tooltip(tip).
		Background(k.field).Border(1, ring).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.22))
	if b.Hovered() {
		ink = t.Text
		b.Border(1, k.accent.Alpha(0.55)).Background(k.chip)
	}
	if b.Children(func() {
		ui.Icon(c, mt5BarGlyph).Size(28, 28).TextColor(ink)
		if open > 0 {
			fixedText(c, ui.Span{Text: lang.F(" %d", open), Size: 11.5, Weight: 600, Color: ink, Features: "tnum"})
		}
	}).Clicked() {
		a.afterBuild(a.mt5UnhideBar)
	}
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

// The notice itself is drawn by mt5NoticeAt, which knows the box the shape
// left for it: a rail says its words beside it and a docked row says them
// under it, so where they go is the shape's to decide and not the strip's.

// mt5AccountPill names the account an order goes to and opens the account
// panel. The money is not printed here: it moves while it is read, it is in
// the panel one click away, and a figure nobody acts on from the bar only
// makes the bar wider.
func (a *application) mt5AccountPill(c *ui.Context, t *ui.Theme, k palette, l mt5BarLayout) {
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
	b := ui.ButtonBase(c.Key("mt5-account")).Height(28).PaddingX(9).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("MT5 账户")).
		Tooltip(tip)
	switch {
	case s.Open:
		b.Background(k.chosen).Border(1, k.accent.Alpha(0.5))
	case b.Hovered():
		b.Background(k.bg).Border(1, k.accent.Alpha(0.35))
	default:
		b.Background(k.bg).Border(1, k.line)
	}
	if b.Children(func() {
		// A dot before the name: which account this is has to be read before
		// the number is, and a green dot and a red one are read from further
		// away than 模拟 and 实盘 are.
		ui.Box(c).Size(6, 6).Shrink(0).Radius(3).Background(mt5AccountDot(s, t, k)).MarginRight(7)
		fixedText(c, ui.Span{Text: text, Size: 12, Weight: 600, Color: col, Features: "tnum"})
	}).Clicked() {
		s.Open = !s.Open
		if s.Open {
			a.afterBuild(func() { a.refreshMT5() })
		}
	}
}

// mt5AccountDot is the account's own color: the demo's up, the live account's
// down — the one figure on the bar that says what a press would spend — and
// the theme's muting while there is no account to spend it from.
func mt5AccountDot(s *mt5TradeState, t *ui.Theme, k palette) ui.Color {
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
func (a *application) mt5OrderFields(c *ui.Context, t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	a.paperMenuButton(c, t, k, "mt5-size", mt5SizeModeText(s.Size), lang.T("手数怎么定"), &s.Sizes, nil, func() {
		ui.Column(c).Width(150).Padding(4).Gap(2).Children(func() {
			a.mt5SizeMenuRows(c, t, k)
		})
	})
	a.mt5SizeField(c, t, k, l)
}

// mt5OrderSends is what sends the order the fields make: the two buttons of a
// typed one, or the one a drawn order carries with the switch for its target.
// The stops of the next order are drawn on the chart, not typed here: a stop
// under the price says "long" and one over it says "short", which a pair of
// boxes never could. A stacked bar draws them on its second row, beside the
// handles.
func (a *application) mt5OrderSends(c *ui.Context, t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	lines := s.Line != nil
	if !l.Stacked {
		// Two marks that are their icons alone stand apart from the order's
		// fields: without the air they read as part of the field before them.
		if l.Compact {
			ui.Box(c).Width(3).Shrink(0)
		}
		a.mt5LineButton(c, t, k, l.Compact)
		a.mt5PendLineButton(c, t, k, l.Compact)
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
		ui.Box(c).Grow(1)
	}
	if lines {
		// The target's switch sits with the lines' own button, so the pair
		// and what is sent for it are in one place.
		a.mt5LineTPSwitch(c, t, k, "mt5-line-tp-bar", 28, padX, 12.5)
		a.mt5LineSendButton(c, t, k, padX)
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
		if a.mt5SendButton(c, t, k, side, o.key, 28, 0, padX, false, l.Split) {
			a.afterBuild(func() { a.reviewMT5Entry(side) })
		}
	}
}

// mt5PanelDrag is a panel of the chart's moved by the pointer: at is where it
// has been dragged to from the place the layout gives it, and x and top are
// that place. w and h are the panel's size as the frame before this one drew
// it — nothing for a panel being drawn for the first time, whose bounds are
// then held across only. It answers where the panel goes now, kept inside the
// plot: a panel dragged past the edge is a panel whose title cannot be
// reached again.
//
// The offsets are what move the panel, not the transform the runtime puts on
// a Draggable as it paints: a tip is anchored to the box its button was laid
// out in, and a transform moves the button without moving that box.
func mt5PanelDrag(panel ui.Element, at *ui.Point, x, top, w, h, plotW, plotH float32) (float32, float32) {
	if dx, dy, ok := panel.Dragged(); ok {
		at.X, at.Y = at.X+dx, at.Y+dy
	}
	at.X = min(max(at.X, 8-x), max(plotW-8-w-x, 0))
	if h > 0 {
		at.Y = min(max(at.Y, 8-top), max(plotH-8-h-top, 0))
	}
	return x + at.X, top + at.Y
}

// mt5ConfirmDialog asks before an order is sent, with every field the server
// will be told. Confirm can be switched off in the panel; it is on by default.
// It is the bar's orders that are asked about: a position is closed from its
// pill, which asks with its own second press.
//
// It is drawn on the chart the order belongs to, which is the active one: a
// dialog on all eight charts of a layout is eight dialogs to press in, and one
// of them sends the order twice.
func (a *application) mt5ConfirmDialog(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	if s.Pending == nil || a.cell != a.mt5BarCell() {
		return
	}
	p := s.Pending
	title, sendLabel := lang.T("确认 MT5 下单"), lang.T("确认下单")
	w := min(float32(340), a.plotW-16)
	x := max((a.plotW-w)/2, 8)
	// Anchored to the bar's own top rather than to the plot's middle: the
	// dialog grew a row when the money joined it, and a dialog placed by a
	// guess at its height is a dialog that runs under the bar the moment a
	// row is added. From the bottom it can only grow upwards.
	//
	// The pointer moves it, and its drag is an offset on that same bottom
	// edge for the same reason: the frame that draws it has no height yet,
	// and one guessed to place it from the top is the guess this anchoring
	// exists to avoid.
	// The dialog stands over the bar the shape left, not over where the strip
	// would have been: a docked row at the pane's lower edge and a rail at its
	// left are different places to stay clear of.
	_, bar := a.mt5BarShown()
	bottom := a.plotH - bar.Y + float32(timeH) + 6
	panel := ui.Column(c.Key("mt5-confirm")).Absolute().Left(x+s.ConfirmAt.X).
		Bottom(bottom-s.ConfirmAt.Y).Width(w).Padding(16).Gap(6).Radius(10).
		Background(k.field).Border(1, k.accent.Alpha(0.7)).
		Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.32)).Label(title)
	// Its height is the previous frame's, which is what the drag's bounds are
	// held with: where it is drawn from follows the bottom edge either way.
	h := panel.Bounds().H
	left, _ := mt5PanelDrag(panel, &s.ConfirmAt, x, a.plotH-bottom-h, w, h, a.plotW, a.plotH)
	panel.Left(left).Bottom(bottom - s.ConfirmAt.Y).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(t.Text)
		// The dialog is where the press happens, so it is where the account
		// has to be named for what it is: "（MT5 模拟）" over a real login is
		// the one label that would make a trader spend money they thought
		// they were practising with.
		badge, badgeInk := mt5AccountBadge(p.Account), t.TextMuted
		if !p.Account.Demo {
			badgeInk = k.down
		}
		ui.Text(c, lang.F("账户 %d（%s）", p.Account.Login, badge)).FontSize(12).TextColor(badgeInk).SingleLine()
		replayDivider(c, k, false)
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
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, lang.T(r.name)).FontSize(12).TextColor(t.TextMuted).Width(60).Shrink(0).SingleLine()
				ui.Text(c, r.value).FontSize(12.5).FontFeatures("tnum").TextColor(t.Text).Grow(1)
			})
		}
		if p.Note != "" {
			ui.Text(c, p.Note).FontSize(11.5).TextColor(t.TextMuted).MaxWidth(w - 32)
		}
		replayDivider(c, k, false)
		a.mt5ConfirmButtons(c, t, k, "mt5-confirm", sendLabel,
			func() { s.Pending = nil }, a.confirmMT5Trade)
	})
}

// mt5ConfirmButtons is a dialog's cancel and send, the send labelled with what
// it will do. key tells the dialogs apart; cancel and send are what they do,
// since each dialog asks about a different write.
func (a *application) mt5ConfirmButtons(c *ui.Context, t *ui.Theme, k palette, key, sendLabel string, cancel, send func()) {
	ui.Row(c).Gap(8).Children(func() {
		no := ui.ButtonBase(c.Key(key+"-cancel")).Height(30).Grow(1).Center().Radius(6).
			Cursor(ui.CursorPointer).Label(lang.T("取消")).Background(k.bg).Border(1, k.line)
		if no.Children(func() {
			fixedText(c, ui.Span{Text: lang.T("取消"), Size: 12.5, Weight: 600, Color: t.Text})
		}).Clicked() {
			cancel()
		}
		yes := ui.ButtonBase(c.Key(key+"-send")).Height(30).Grow(1).Center().Radius(6).
			Cursor(ui.CursorPointer).Label(sendLabel).
			Background(k.accent.Alpha(0.18)).Border(1, k.accent.Alpha(0.6))
		if yes.Children(func() {
			fixedText(c, ui.Span{Text: sendLabel, Size: 12.5, Weight: 600, Color: k.accent})
		}).Clicked() {
			a.afterBuild(send)
		}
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
func (a *application) mt5AccountPanel(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	// The page's panel is drawn by the page: a panel squeezed into one chart of
	// a layout is the thing the band exists to stop, and it is no smaller for
	// the shapes that still stand in a plot.
	if !s.Open || a.cell != a.mt5BarCell() || a.mt5PanelsPageWide() {
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		return
	}
	// The panel fits the chart it stands on rather than the window: a chart of
	// a layout of eight is 287 points across, and a 380-point panel over it
	// ends under the price axis.
	w := min(float32(380), a.plotW-16)
	x := min(float32(60), a.plotW-w-10)
	panel := mt5AccountCard(c, k, w)
	// The panel stands over the candles it is set against, so the pointer
	// moves it, as it moves the 持仓管理 panel.
	left, top := mt5PanelDrag(panel, &s.AccountAt, max(x, 8), 60, w, panel.Bounds().H, a.plotW, a.plotH)
	panel.Left(left).Top(top).Children(func() {
		a.mt5AccountPanelBody(c, t, k, w)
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
func (a *application) mt5TopAccountPanel(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	if !s.Open || !a.mt5PanelsPageWide() {
		return
	}
	w := min(float32(380), a.area.W-24)
	// Under the band's own row, or at the page's top when a shape of the
	// chart's is asked for and the bar stands in the plot.
	var bandH float32
	if a.mt5TopBandOn() {
		bandH = mt5BandH(a.area.W)
	}
	top := bandH + 6
	if bandH == 0 {
		top = 6
	}
	panel := mt5AccountCard(c, k, w)
	// Its place is the page's, so the room the pointer drags it in is the
	// page's too: the band's own row is where it may not go, and the charts
	// under it are where it stands.
	left, y := mt5PanelDrag(panel, &s.AccountAt, 12, top, w, panel.Bounds().H,
		a.area.W, a.area.H+bandH+a.mt5BottomBandRoom())
	panel.Left(left).Top(y).Children(func() {
		a.mt5AccountPanelBody(c, t, k, w)
	})
}

// mt5AccountCard is the account panel's frame at width w: the window both
// placements stand its contents in.
func mt5AccountCard(c *ui.Context, k palette, w float32) ui.Element {
	return ui.Column(c.Key("mt5-account-panel")).Absolute().Width(w).Padding(14).Gap(8).Radius(10).
		Background(k.field).Border(1, k.line).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.3)).
		Label(lang.T("MT5 账户"))
}

// mt5AccountPanelBody is what the account's window holds, at width w: the
// account, the terminal, the question a real one asks, and the bar's shape.
func (a *application) mt5AccountPanelBody(c *ui.Context, t *ui.Theme, k palette, w float32) {
	s := a.mt5View()
	ui.Row(c).FillWidth().Children(func() {
		ui.Text(c, lang.T("MT5 账户")).FontSize(14).FontWeight(600).TextColor(t.Text).Grow(1)
		if a.replayIconButton(c, t, k, "mt5-acct-close", "关闭", "关闭 MT5 账户面板", clearIcon, false, true) {
			s.Open = false
		}
	})
	if s.Account.Login != 0 {
		ui.Text(c, lang.F("%d  %s", s.Account.Login, s.Account.Server)).FontSize(12.5).TextColor(t.Text).SingleLine()
		ui.Text(c, lang.F("余额 %s", mt5Money(s.Account.Balance, s.Account.Currency))).FontSize(12).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, lang.F("净值 %s · 可用 %s", mt5Num2(s.Account.Equity), mt5Num2(s.Account.FreeMargin))).FontSize(12).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, lang.F("杠杆 1:%d · %s", s.Account.Leverage, mt5PositionModeText2(s.Account.Hedge))).FontSize(12).TextColor(t.TextMuted).SingleLine()
	}
	a.mt5LiveRow(c, t, k)
	replayDivider(c, k, false)
	ui.Text(c, lang.T("终端")).FontSize(12).FontWeight(600).TextColor(t.Text)
	for _, term := range a.mt5Terminals() {
		title := term.Title
		demo := mt5IsDemoTitle(title)
		label := mt5ShortTitle(title)
		row := ui.Row(c.Key("mt5-term-"+title)).FillWidth().Height(30).Padding(0, 8).AlignItems(ui.Center).Radius(4).
			Cursor(ui.CursorPointer).Label(label)
		switch {
		case title == s.Terminal:
			row.Background(k.chosen)
		case row.Hovered():
			row.Background(k.hover)
		}
		row.Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(t.Text).Grow(1).SingleLine()
			badge := lang.T("MT5 模拟")
			bg := k.up.Alpha(0.18)
			ink := k.upInk
			if !demo {
				badge, bg, ink = lang.T("MT5 实盘"), k.down.Alpha(0.18), k.downInk
			}
			ui.Box(c).Padding(3, 6).Radius(4).Background(bg).Children(func() {
				fixedText(c, ui.Span{Text: badge, Size: 10, Weight: 600, Color: ink})
			})
		})
		if row.Clicked() {
			a.afterBuild(func() { a.mt5PickTerminal(title, true) })
		}
	}
	ui.Text(c, lang.T("下单和图表用同一个终端：选这里，图表的行情也跟着换。")).
		FontSize(11).TextColor(t.TextMuted).MaxWidth(w-28).Padding(0, 2, 0, 0)
	replayDivider(c, k, false)
	ui.Text(c, lang.T("下单前二次确认")).FontSize(12).TextColor(t.Text)
	// What it covers, since it no longer covers the whole chart: the
	// bar's own orders and the ones drawn on it, but not a pending line,
	// which is its own confirmation, nor a close from the pill.
	ui.Text(c, lang.T("只管下单栏的买卖单和画线下单；图表上的挂单点一下就发出，平仓、反手、减半各自点两次")).
		FontSize(11).TextColor(t.TextMuted).MaxWidth(w - 28)
	// A real account always asks. The switch may take the question off a
	// demo account, where a mistake costs the lesson and nothing else;
	// it may not take it off the one that spends money.
	real := mt5AccountIsReal(s.Account)
	if paperChoice(c, t, k, "mt5-confirm-toggle", lang.T("开启二次确认"), real || s.Confirm, real) {
		s.Confirm = !s.Confirm
		a.afterBuild(func() { a.mt5SetConfirm(s.Confirm) })
	}
	if real {
		ui.Text(c, lang.T("实盘账户始终二次确认，这个开关只对模拟账户生效。")).
			FontSize(11).TextColor(t.TextMuted).MaxWidth(w - 28)
	}
	replayDivider(c, k, false)
	ui.Text(c, lang.T("下单栏形态")).FontSize(12).FontWeight(600).TextColor(t.Text)
	a.mt5BarShapeRow(c, t, k)
	ui.Text(c, lang.T("换了就是换了，不用确认。浮在图上的一种都能按住拖走；顶部通栏和底部通栏各占页面一行、横跨所有图表；窗格放不下时按横条画，控件一个不少。")).
		FontSize(11).TextColor(t.TextMuted).MaxWidth(w - 28)
}

// mt5LiveRow is the account panel's answer about a real account: locked,
// being asked about, or unlocked. A demo account shows none of it — there is
// nothing to unlock, and a question that is never asked is a question that
// teaches nobody what it is for.
//
// The question names the account's number on the button that answers it. A
// terminal sits one menu click from the other login, and "确认" over a figure
// nobody reads is how the wrong one gets traded.
func (a *application) mt5LiveRow(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	acct := s.Account
	if acct.Login == 0 || acct.Demo {
		return
	}
	if a.mt5LiveUnlocked(acct) {
		ui.Row(c.Key("mt5-live-unlocked")).FillWidth().Height(26).AlignItems(ui.Center).Children(func() {
			ui.Text(c, lang.T("实盘交易已解锁")).FontSize(11.5).TextColor(t.TextMuted).Grow(1).SingleLine()
			a.mt5LiveButton(c, k, "mt5-live-lock", lang.T("锁定"), lang.T("停止用这个实盘账户下单"),
				k.line, t.Text, false, func() {
					a.afterBuild(func() {
						a.mt5LockLive(acct)
						a.refreshMT5()
					})
				})
		})
		return
	}
	if s.LiveAsk {
		ui.Column(c.Key("mt5-live-ask")).FillWidth().Padding(10).Gap(6).Radius(6).
			Background(k.down.Alpha(0.10)).Border(1, k.down.Alpha(0.45)).Children(func() {
			ui.Text(c, lang.F("用实盘账户 %d 交易？", acct.Login)).FontSize(12.5).FontWeight(600).TextColor(t.Text).SingleLine()
			ui.Text(c, lang.F("%s · 余额 %s", acct.Server, mt5Money(acct.Balance, acct.Currency))).
				FontSize(11).TextColor(t.TextMuted).SingleLine()
			ui.Text(c, lang.T("确认后会用真实资金下单，第一笔先用最小手数。")).
				FontSize(11).TextColor(t.TextMuted).MaxWidth(340)
			ui.Row(c.Key("mt5-live-ask-row")).FillWidth().Gap(6).Children(func() {
				a.mt5LiveButton(c, k, "mt5-live-yes", lang.F("确认：用账户 %d", acct.Login),
					lang.T("用真实资金下单，止损失效时会造成真实亏损"), k.down, k.down, true, func() {
						a.afterBuild(func() {
							a.mt5UnlockLive(acct)
							s.LiveAsk = false
							a.refreshMT5()
						})
					})
				a.mt5LiveButton(c, k, "mt5-live-no", lang.T("取消"), lang.T("不改，继续只读"), k.line, t.Text, false, func() {
					s.LiveAsk = false
				})
			})
		})
		return
	}
	ui.Column(c.Key("mt5-live-locked")).FillWidth().Padding(8).Gap(6).Radius(6).
		Background(k.down.Alpha(0.08)).Border(1, k.down.Alpha(0.35)).Children(func() {
		ui.Text(c, lang.T("实盘账户：余额是真实资金，下单现在是锁定的。")).
			FontSize(11.5).TextColor(t.Text).MaxWidth(340)
		a.mt5LiveButton(c, k, "mt5-live-ask-open", lang.T("解锁实盘交易"),
			lang.T("用这个实盘账户下单：要确认账户号"), k.down, k.down, false, func() {
				s.LiveAsk = true
			})
	})
}

// mt5LiveButton is one button of the live block: named, so that the question
// it answers can be found by the name on it, and filled in its own colour
// where the press spends money.
func (a *application) mt5LiveButton(c *ui.Context, k palette, key, label, tip string,
	col, ink ui.Color, solid bool, press func()) {
	b := ui.ButtonBase(c.Key(key)).Height(28).PaddingX(10).Shrink(0).Center().Radius(4).
		Cursor(ui.CursorPointer).Label(label).Tooltip(tip).Border(1, col.Alpha(0.5))
	bg := col.Alpha(0.12)
	switch {
	case solid:
		bg, ink = col, ui.Hex("#ffffff")
	case b.Hovered():
		bg, ink = col, ui.Hex("#ffffff")
	}
	b.Background(bg)
	if b.Children(func() {
		fixedText(c, ui.Span{Text: label, Size: 11.5, Weight: 600, Color: ink})
	}).Clicked() {
		press()
	}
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
