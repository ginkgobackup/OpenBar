package main

import (
	"strconv"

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
	Stacked bool // the handles — 持仓管理, the lines' switch, the eye and the ✕ — take a row of their own below the order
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
// drawn above it (mt5Notice), and a bar put away leaves a handle in the
// chart's corner (mt5BarHandle) rather than a bar with nothing on it.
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
	width, _ := a.mt5BarSize()
	x, y := a.mt5BarAt()
	// Put away, the bar is the handle and its message: the account and its
	// positions are still read behind it, so what it would have said is
	// still said.
	if s.BarHidden {
		a.mt5BarHandle(c, t, k)
		a.mt5Notice(c, t, k, x, y, width)
		return
	}
	l := mt5BarLayoutFor(width)
	// A bar with no room to spare closes its gaps a little: two points
	// between controls is still a gap, and the last of it is what keeps the
	// send button inside the bar.
	gap := float32(3)
	if l.Brief {
		gap = 2
	}
	ui.Column(c.Key("mt5-trading-bar")).Absolute().Left(x).Top(y).Width(width).Padding(0, 8).Radius(10).
		Background(k.field).Border(1, k.line).Clip().
		Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.20)).Label(lang.T("MT5 下单工具栏")).Children(func() {
		ui.Row(c).FillWidth().Height(mt5BarRowH).Gap(gap).AlignItems(ui.Center).Children(func() {
			a.mt5AccountPill(c, t, k, l)
			// The pill is a chip with a border of its own: a narrow bar
			// leaves the line out rather than the room it takes.
			if !l.Brief {
				replayDivider(c, k, l.Compact)
			}
			a.mt5OrderFields(c, t, k, l)
			// What sends it stands at the end of the fields when the row has
			// the room; a bar too narrow for both puts them a row apart, and
			// they fill that row between them, where a row of their own is
			// the room they have.
			if !l.Split {
				a.mt5OrderSends(c, t, k, l)
			}
			// What is open stands at the other end of the bar from what is
			// being sent: the two are one press apart, and the space between
			// them is what says so. A narrow bar puts them a row apart
			// instead, where that space is all that is left.
			if !l.Stacked {
				ui.Box(c).Grow(1)
				a.mt5PositionHandles(c, t, k)
				a.mt5BarSwitches(c, t, k, l)
			}
		})
		if l.Split {
			ui.Row(c).FillWidth().Height(mt5BarRowH).Gap(gap).AlignItems(ui.Center).Children(func() {
				a.mt5OrderSends(c, t, k, l)
			})
		}
		if l.Stacked {
			ui.Row(c).FillWidth().Height(mt5BarRowH).Gap(gap).AlignItems(ui.Center).Children(func() {
				a.mt5PositionHandles(c, t, k)
				// The two ways to place an order take the second row with the
				// handles: a row that holds an account and an order has no
				// room left for the lines that would place it. They stand
				// apart from what is open, which they do not act on.
				replayDivider(c, k, true)
				a.mt5LineButton(c, t, k, true)
				a.mt5PendLineButton(c, t, k, true)
				ui.Box(c).Grow(1)
				a.mt5BarSwitches(c, t, k, l)
			})
		}
	})
	a.mt5Notice(c, t, k, x, y, width)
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
	a.mt5PosLinesToggle(c, t, k)
}

// mt5BarSwitches are the bar's own marks: the pin holds it on this chart, the
// eye puts the bar away without taking MT5 ordering off, and the ✕ takes it
// off. Three different things, three different marks.
func (a *application) mt5BarSwitches(c *ui.Context, t *ui.Theme, k palette, l mt5BarLayout) {
	s := a.mt5View()
	replayDivider(c, k, l.Compact)
	// One chart has nowhere for the bar to move to: the pin is for the
	// layouts where a click elsewhere would take the order with it.
	if a.shownCells() > 1 {
		a.mt5BarPin(c, t, k)
	}
	if a.mt5BarIcon(c, t, k, "mt5-bar-hide", lang.T("隐藏工具条"),
		lang.T("隐藏 MT5 下单工具栏：左下角的小图标会把它带回来"), eyeOffIcon, false) {
		a.afterBuild(a.mt5HideBar)
	}
	if a.mt5BarIcon(c, t, k, "mt5-off", lang.T("关闭 MT5 下单"),
		lang.T("关闭 MT5 下单工具栏"), clearIcon, s.Writing) {
		a.afterBuild(a.toggleMT5Trade)
	}
}

// mt5BarPin is the pin in the bar's corner: pressed, the bar stays on this
// chart while the others are read, so the order being typed is still the one
// this market's, whatever was clicked next.
func (a *application) mt5BarPin(c *ui.Context, t *ui.Theme, k palette) {
	pinned := a.mt5Pin == a.cell
	tip := lang.T("钉住：工具条停在这张图表上，点到别的图表也不动")
	if pinned {
		tip = lang.T("已钉在这张图表上，点一下让它跟着当前图表走")
	}
	b := ui.ButtonBase(c.Key("mt5-pin")).Size(28, 28).Shrink(0).Center().Radius(6).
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
// pictures, and a row of little boxes is what it was redesigned out of.
func (a *application) mt5BarIcon(c *ui.Context, t *ui.Theme, k palette, key, label, tip string, icon *ui.SVG, off bool) bool {
	b := ui.ButtonBase(c.Key(key)).Size(28, 28).Shrink(0).Center().Radius(6).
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

// mt5Notice is where the bar's words go: the bar is a strip of controls, and a
// sentence wedged between two of them is a sentence that cuts a button short.
// What it has to say — the answer to an order, a refusal with a figure in it,
// a read that failed — is drawn above the bar instead, where it can take the
// lines it needs, until the trader puts it away.
func (a *application) mt5Notice(c *ui.Context, t *ui.Theme, k palette, x, y, width float32) {
	s := a.mt5View()
	// What the trader last did outranks what the panel's own reading last
	// found: a filled order is not to be overwritten by a terminal that has
	// since gone quiet. A plain answer is a note; a refusal or an unknown
	// outcome is a warning, and says so in its ring and its dot.
	body, warn := s.Notice, true
	if body == "" {
		switch {
		case s.Message != "":
			body, warn = s.Message, false
		case s.followErr != "":
			body = s.followErr
		}
	}
	if body == "" {
		return
	}
	ring, dot := k.line, k.accent
	if warn {
		ring, dot = k.down.Alpha(0.45), k.down
	}
	// As wide as what it has to say, up to the bar's own width: a strip the
	// width of the bar with four characters in it reads as a message that
	// lost its words.
	tw, _ := c.MeasureText(0, ui.Span{Text: body, Size: 11.5})
	width = min(width, max(tw+72, 200))
	// The bar is anchored from the top of the plot, the notice from the
	// bottom: the time axis is the difference between the two, and six points
	// is the air between the notice's lower edge and the bar's upper one.
	ui.Column(c.Key("mt5-notice")).Absolute().Left(x).Width(width).
		Bottom(a.plotH-y+float32(timeH)+6).
		Padding(9, 8).Radius(8).Background(k.field).Label(lang.T("下单消息")).
		Border(1, ring).Shadow(0, 6, 16, 0, ui.RGBA(0, 0, 0, 0.28)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Shrink(0).Radius(3).Background(dot)
				ui.Text(c, body).FontSize(11.5).TextColor(t.Text).Grow(1).MaxWidth(width - 64)
				// One message, one way out: the note and the notice are the
				// same words in different rooms, so putting one away puts
				// both away.
				if a.mt5BarIcon(c, t, k, "mt5-notice-ok", lang.T("收起这条消息"),
					lang.T("收起这条消息"), clearIcon, false) {
					s.Notice, s.Message = "", ""
				}
			})
		})
}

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
			for _, o := range mt5SizeModes {
				if paperChoice(c, t, k, "mt5-size-"+string(o.mode), lang.T(o.label), s.Size == o.mode, s.Writing) {
					s.Size, s.Sizes = o.mode, false
					// The menu beside the field is that mode's numbers: left
					// open across the change it would offer another mode's.
					s.Recall = false
				}
			}
		})
	})
	switch s.Size {
	case mt5ByRisk:
		ui.TextInput(c.Key("mt5-risk"), &s.RiskPct).Width(38).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("风险")).Label(lang.T("风险占余额的百分比")).ReadOnly(s.Writing).
			Tooltip(lang.T("打到止损时亏掉余额的百分之几；止损由画线下单的两条线决定"))
		ui.Text(c, lang.T("%")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		a.mt5Recall(c, t, k, mt5PresetOf(s.Size), 16, l)
	case mt5ByLev:
		ui.TextInput(c.Key("mt5-leverage"), &s.Leverage).Width(38).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("杠杆")).Label(lang.T("杠杆倍数")).ReadOnly(s.Writing).
			Tooltip(lang.T("这一单的市值是净值的多少倍；手数向下取整，不会超过这个倍数"))
		ui.Text(c, lang.T("倍")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		a.mt5Recall(c, t, k, mt5PresetOf(s.Size), 16, l)
	default:
		ui.TextInput(c.Key("mt5-volume"), &s.Volume).Width(50).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("MT5 手数")).Label(lang.T("MT5 下单手数")).ReadOnly(s.Writing)
		// "0.01 手" says the unit; a brief bar says it in the field's own
		// placeholder and on the buttons, which name the lots they send.
		if !l.Brief {
			ui.Text(c, lang.T("手")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		}
		a.mt5Recall(c, t, k, mt5PresetOf(s.Size), 16, l)
	}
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
	sl := mt5TypedStop(s)
	sized := s.Size == mt5ByRisk || s.Size == mt5ByLev
	for _, o := range []struct {
		key, label string
		tint, ink  ui.Color
		side       mt5trade.Side
	}{
		{"mt5-buy", lang.T("MT5 买入"), k.up, k.upInk, mt5trade.Buy},
		{"mt5-sell", lang.T("MT5 卖出"), k.down, k.downInk, mt5trade.Sell},
	} {
		key, label, tip, ready := o.key, o.label, "", true
		switch {
		case !a.mt5CanWrite():
			ready, tip = false, a.mt5WriteBlocked()
		case sized:
			vol, err := a.mt5SizeFor(o.side, 0, sl)
			if err != nil {
				ready, tip = false, mt5ErrorText(err)
			} else {
				label, tip = lang.F("%s %s", o.label, mt5Num(vol)), lang.F("这一单 %s 手", mt5Num(vol))
			}
		}
		b := ui.ButtonBase(c.Key(key)).Height(28).PaddingX(padX).Center().Radius(6).
			Cursor(ui.CursorPointer).Label(label).Border(1, o.tint.Alpha(0.5)).
			Disabled(!ready)
		if l.Split {
			b.Grow(1)
		} else {
			b.Shrink(0)
		}
		b.Tooltip(tip)
		bg := o.tint.Alpha(0.14)
		if b.Hovered() {
			bg = o.tint.Alpha(0.26)
		}
		b.Background(bg)
		if b.Children(func() {
			fixedText(c, ui.Span{Text: label, Size: 12.5, Weight: 600, Color: o.ink, Features: "tnum"})
		}).Clicked() {
			side := o.side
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
	_, barY := a.mt5BarAt()
	bottom := a.plotH - barY + float32(timeH) + 6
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
	if !s.Open || a.cell != a.mt5BarCell() {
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
	panel := ui.Column(c.Key("mt5-account-panel")).Absolute().Width(w).Padding(14).Gap(8).Radius(10).
		Background(k.field).Border(1, k.line).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.3)).
		Label(lang.T("MT5 账户"))
	// The panel stands over the candles it is set against, so the pointer
	// moves it, as it moves the 持仓管理 panel.
	left, top := mt5PanelDrag(panel, &s.AccountAt, max(x, 8), 60, w, panel.Bounds().H, a.plotW, a.plotH)
	panel.Left(left).Top(top).Children(func() {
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
	})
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
