package main

import (
	"errors"
	"math"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// 画线下单, as the old toolbar's panel had it: one button on the MT5 bar puts
// a stop line and a target line either side of the price on the chart, and
// the order they stand for is sent at market. Which way it goes is not typed
// anywhere — it follows from where the stop sits: a stop under the price is a
// long, a stop over it is a short. A trader thinks in "how much can I lose
// from here", and the side is the answer to that question, not an input.
//
// The lines are the panel's, not a drawing's: they are not saved with the
// chart, they live as long as the order they stand for, and they go when it
// is sent. The size is still the panel's own — by its mode — so one number is
// not kept in two places.
//
// The chart is drawn in the bid, and the server does not trade in the bid
// alone: a buy fills at the ask, and a short's stop and target are reached by
// the ask. A line drawn on the chart would then be crossed a spread later
// than the server acts on it, so a short's stop and target carry the spread,
// as the old toolbar's did, and the confirmation says so.

// What the pointer has taken hold of.
const (
	mt5LineDragNone = iota
	mt5LineDragSL
	mt5LineDragTP
)

// Where the two lines are first put: the stop a share of what the chart shows
// away from the price, the target twice as far, so that both are in sight and
// the pair reads as a trade before anything is dragged.
const (
	mt5LineStartSpan = 0.12
	mt5LineStartRR   = 2.0
)

// mt5LineTagH is the height of the tag drawn on a line, and the tag is the
// handle a trader aims at: it is centred on its line, so it reaches half its
// height either way, which is the reach a press has. The reach is a tag and
// not the hairline a drawing is given because a press that lands on the tag
// reads as a press on the line — the line is aimed at by the number on it.
// Taking it still costs a drag: see grabSlop.
const mt5LineTagH = 22

// mt5LineUnlockFor is how long an opened lock stands before it shuts itself.
// A lock is opened to move one line, which is a couple of seconds' work; a
// lock still open long after that is one someone opened and forgot, and it
// is exactly the line the next stray press would move. Six seconds is that
// couple of seconds twice over: long enough to read the tag, aim and drag a
// line across the chart, short enough that a walked-away-from line is shut
// while the trader is still looking at it.
const mt5LineUnlockFor = 6 * time.Second

// mt5LineLockIcon and mt5LineOpenIcon are the padlock the tag carries: shut
// while the pair holds its price, open while a line can be taken. They are
// drawn at 12, the size the pill's own marks are, and are the only thing on a
// tag that takes a press.
var (
	mt5LineLockIcon = svg("<rect x='4' y='7.2' width='8' height='5.8' rx='1.2'/>" +
		"<path d='M6 7.2V5.6a2 2 0 0 1 4 0v1.6'/>")
	mt5LineOpenIcon = svg("<rect x='4' y='7.2' width='8' height='5.8' rx='1.2'/>" +
		"<path d='M6 7.2V5.6a2 2 0 0 1 3.9-.6'/>")
)

// mt5LineOrder is the pair of lines standing for the next order: the stop and
// the target as they are drawn, and where the last frame put them, which is
// what the tags are laid out over.
type mt5LineOrder struct {
	SL, TP float64

	// Drag is the line in the pointer's hand: neither, the stop, or the
	// target. A press within reach takes one only once the pointer has
	// travelled while the button is down: it follows the pointer for as
	// long as the button is, and the release puts it down. A press that
	// does not travel takes nothing at all — a click on a line, or on the
	// tag that names its price, leaves the pair exactly where it stands.
	Drag int

	// PressY is where on the pane the press that took the line fell, in the
	// chart's own pixels: the press is a click until the pointer has moved
	// grabSlop away from it, and only then does the line start to follow.
	PressY float32

	// Moved is the press become a drag: the pointer has travelled past
	// grabSlop with the button down, so the line is the pointer's until it
	// is let go. A release without it is a click, and a line is not taken
	// by a click.
	Moved bool

	// DragSL and DragTP are the pair as it stood when the line was taken.
	// Escape puts them back: a drag that ends in the wrong place costs
	// nothing until something else is done with the pair.
	DragSL, DragTP float64

	// Dropped is set by the release that puts a dragged line down. The pair
	// then stands where it was left, and Escape is still the way to take
	// that back: a line let go of a pixel or two from where it was meant is
	// the same mistake as one dragged there, and the trader should not have
	// to take it again to undo it. One drop, one Escape.
	Dropped bool

	// Symbol is the market the lines were drawn for: they stand for one
	// order in one market, so they go when the chart is another one.
	Symbol string

	// Placing is the pair still following the pointer: from the press that
	// put them on the chart until a click on the chart stands them where
	// they are. Until then they are not yet the trader's, and a press is
	// the chart's to not act on.
	Placing bool

	// Ratio is how far the target stands from the entry against the stop.
	// It is kept while the pair follows the pointer, so moving the stop
	// carries the target along and the trade keeps the shape it was drawn
	// with rather than stretching.
	Ratio float64

	// NoTP is the target switched off: the line is not drawn, cannot be
	// dragged, and the order goes out with a stop and nothing else. Some
	// trades are run to a stop and closed by hand, and a target the trader
	// does not want must not be sent because a line happened to be there.
	NoTP bool

	// Unlocked is the pair open to the pointer, and it is shut by default.
	// The two lines lie across the whole chart, so a press a tag's height
	// away from one of them takes it — and a chart is panned by pressing
	// exactly there. Shut, the press is the chart's and the pair stays where
	// it is; the tag's own lock opens it, and a line let go of shuts it
	// again, so a pair left open is never a pair moved by the next stray
	// press.
	Unlocked bool

	// UnlockAt is when the lock was last held open: when it was pressed, and
	// again on every frame that finds the pointer on a tag or a move that
	// finds it on a line. It is the clock that shuts the lock, and only the
	// clock: the pointer leaving the tag is the walk down to the line the
	// lock was opened for, not the end of it. What the clock counts from is
	// the last frame or move that found the pointer with the pair, so a pair
	// left open with the mouse resting would stand open till morning.
	UnlockAt time.Time

	// TagHover says the pointer is on one of the pair's tags, and TagOn
	// which: the tags are told of the pointer entering and leaving them by
	// the rows they were drawn in, so a pointer walked from one tag to the
	// next leaves the first after it has entered the second — a plain bool
	// written by both would end up saying nobody is on either.
	TagHover bool
	TagOn    string

	SLY, TPY, EY       float32
	SLOff, TPOff, EOff int

	// Pad is where the padlock was drawn: the press that opens the pair is
	// found by that box rather than by the button, which is gone with the
	// pointer the press turns into a button held down (see mt5Pad).
	Pad mt5Pad
}

// carried says a line is in the pointer's hand.
func (l *mt5LineOrder) carried() bool { return l.Drag != mt5LineDragNone }

// inHand says the pair is still the pointer's: either being placed, or with
// one of its lines carried. Nothing else on the chart may take the pointer
// while it is.
func (l *mt5LineOrder) inHand() bool { return l.Placing || l.Drag != mt5LineDragNone }

// mt5LineSideOf is the side the stop asks for: a stop under the price is a
// long, a stop over it is a short, and a stop at the price is neither. False
// where there is no quote to measure against.
func mt5LineSideOf(sp mt5trade.Spec, sl float64) (mt5trade.Side, bool) {
	if sl <= 0 || sp.Bid <= 0 {
		return "", false
	}
	if sl < sp.Bid {
		return mt5trade.Buy, true
	}
	if sl > sp.Bid {
		return mt5trade.Sell, true
	}
	return "", false
}

// mt5LineEntryPrice is the price the order fills at: the ask for a long, the
// bid for a short.
func mt5LineEntryPrice(sp mt5trade.Spec, side mt5trade.Side) float64 {
	return mt5OrderRef(sp, side, 0)
}

// mt5LineFix puts the target back on the side the trade needs after a drag:
// one carried past the entry would stand on the losing side, where a target
// is not a target. It is mirrored across the entry at the same distance, so
// the pair stays a trade and the trader does not have to make it one by hand.
func mt5LineFix(sp mt5trade.Spec, sl, tp float64) (float64, float64) {
	side, ok := mt5LineSideOf(sp, sl)
	if !ok || tp <= 0 {
		return sl, tp
	}
	entry := mt5LineEntryPrice(sp, side)
	dir := direction(side)
	if (tp-entry)*dir > 0 {
		return sl, tp
	}
	dist := math.Abs(tp - entry)
	if dist <= 0 {
		return sl, tp // nothing to mirror: the checks refuse it, and say why
	}
	return sl, mt5LinePrice(sp, entry+dir*dist)
}

// mt5LineStart is where the pair is first put: either side of the price, at a
// distance the chart can show. A market's own minimum stop distance is
// honoured, so the lines do not start somewhere the server would refuse.
func mt5LineStart(sp mt5trade.Spec, span float64) (float64, float64, bool) {
	if sp.Bid <= 0 || span <= 0 {
		return 0, 0, false
	}
	dist := span * mt5LineStartSpan
	if least := sp.Points(sp.StopsLevel) * 2; least > dist {
		dist = least
	}
	sl := mt5LinePrice(sp, sp.Bid-dist)
	tp := mt5LinePrice(sp, sp.Bid+dist*mt5LineStartRR)
	if sl <= 0 || tp <= 0 || sl >= sp.Bid {
		return 0, 0, false
	}
	return sl, tp, true
}

// mt5LineSpan is what the chart shows from top to bottom, in price: the
// distance the lines are first spread over. It falls back to a share of the
// price where no frame has laid the chart out yet.
func (a *application) mt5LineSpan(bid float64) float64 {
	if a.mapReady() {
		m := a.mapper()
		if d := math.Abs(m.sc.at(0, m.ax) - m.sc.at(m.h, m.ax)); d > 0 {
			return d
		}
	}
	return bid * 0.01
}

// mt5LineFollow carries the pair to a stop the pointer put at sl, keeping the
// shape the pair was drawn with: the target stands as far from the entry as
// the stop does, times the ratio. The market's own minimum stop distance is
// honoured for the target too, so following the pointer cannot leave the pair
// somewhere the server would refuse. Where the stop sits on the price there is
// no side to mirror to, and the target is left as it was for the checks to
// refuse with a reason.
func mt5LineFollow(sp mt5trade.Spec, sl, ratio, tp float64) (float64, float64) {
	side, ok := mt5LineSideOf(sp, sl)
	if !ok || ratio <= 0 {
		return sl, tp
	}
	entry := mt5LineEntryPrice(sp, side)
	dist := math.Abs(entry-sl) * ratio
	if least := sp.Points(sp.StopsLevel) * 2; least > dist {
		dist = least
	}
	if dist <= 0 {
		return sl, tp
	}
	out := mt5LinePrice(sp, entry+direction(side)*dist)
	if out <= 0 {
		return sl, tp
	}
	return sl, out
}

// mt5LineRatio is the shape the pair has: how far the target stands from the
// entry against the stop. The start ratio where either is missing.
func mt5LineRatio(sp mt5trade.Spec, sl, tp float64) float64 {
	side, ok := mt5LineSideOf(sp, sl)
	if !ok {
		return mt5LineStartRR
	}
	entry := mt5LineEntryPrice(sp, side)
	stop := math.Abs(entry - sl)
	if stop <= 0 {
		return mt5LineStartRR
	}
	r := math.Abs(tp-entry) / stop
	if r <= 0 || math.IsNaN(r) || math.IsInf(r, 0) {
		return mt5LineStartRR
	}
	return r
}

// toggleMT5LineOrder puts the two lines either side of the price, or takes
// them away again. Nothing is saved: they stand for the next order only.
// Fresh lines follow the pointer until a click on the chart stands them.
func (a *application) toggleMT5LineOrder() {
	// The panel is built from this state, and an element is built once: what
	// is written here shows on the next frame only if the panel is built
	// again.
	defer a.publishUI()
	s := a.mt5View()
	if s.Line != nil {
		s.Line = nil
		return
	}
	if !a.mt5ChartVisible() {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	sl, tp, ok := mt5LineStart(s.Spec, a.mt5LineSpan(s.Spec.Bid))
	if !ok {
		s.Message = lang.T("还没有行情报价，无法画线")
		return
	}
	code, _ := mt5SymbolOf(a.symbol)
	s.Line = &mt5LineOrder{
		SL: sl, TP: tp, Symbol: code,
		Placing: true, Ratio: mt5LineRatio(s.Spec, sl, tp),
		// The target is drawn as the switch was last left: a trader who
		// runs to a stop and closes by hand does not want it back on every
		// time the pair is put on the chart.
		NoTP: a.set.MT5NoTP,
	}
	// A pair drawn on a chart whose lines are put away would be drawn out of
	// sight: drawing one is asking to see it.
	s.HideLines = false
	s.Message = ""
}

// mt5LineSetTP switches the target on or off. Off, the order carries a stop
// only; on again, the target comes back where the pair's own shape puts it,
// so it is never handed back on the losing side of the stop that was drawn.
// The choice is kept, so that the next pair drawn starts as this one was left
// rather than with the target the chart happens to start with.
func (a *application) mt5LineSetTP(on bool) {
	s := a.mt5View()
	if s.Line == nil || s.Line.NoTP == !on {
		return
	}
	s.Line.NoTP = !on
	a.keepMT5NoTP(!on)
	if on {
		ratio := s.Line.Ratio
		if ratio <= 0 {
			ratio = mt5LineStartRR
		}
		s.Line.SL, s.Line.TP = mt5LineFollow(s.Spec, s.Line.SL, ratio, s.Line.TP)
	}
}

// keepMT5NoTP keeps the target's switch as it was left. It is kept as the
// exception — off — so that a settings file from before the switch still
// starts with a target, which is what the pair is drawn with anyway.
func (a *application) keepMT5NoTP(off bool) {
	if a.set.MT5NoTP == off {
		return
	}
	a.set.MT5NoTP = off
	a.save()
}

// mt5LineStale says the lines are not there to be used, and drops them where
// they are: they stand for one order in one market on one panel, so a chart
// switched to another market, or a panel shut, leaves nothing for them to
// mean.
func (a *application) mt5LineStale() bool {
	s := a.mt5View()
	if s.Line == nil {
		return true
	}
	code, ok := mt5SymbolOf(a.symbol)
	if !ok || code != s.Line.Symbol || !s.On {
		s.Line = nil
		return true
	}
	return false
}

// mt5LineOrderNote says, in the confirmation, that a short's stops were moved
// to the side of the quote the server acts on. "" for a long, whose stops are
// reached by the bid the chart draws, and where the spread is nil.
func mt5LineOrderNote(sp mt5trade.Spec, side mt5trade.Side) string {
	if side != mt5trade.Sell || mt5LineSpread(sp) <= 0 {
		return ""
	}
	return lang.T("图表按买价画：卖出的止损止盈已加上点差，K 线触线即成交")
}

// mt5LineOrderRequest is the order the lines stand for: at market, on the
// side the stop asks for, with the stops the lines carry and the size the
// panel's mode works out. It reads the panel and the chart and sends nothing.
func (a *application) mt5LineOrderRequest() (mt5trade.Request, error) {
	s := a.mt5View()
	if s.Line == nil {
		return mt5trade.Request{}, errors.New(lang.T("还没有画线：先点「画线下单」"))
	}
	symbol, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("MT5 下单只能在 MetaTrader 5 的品种图上"))
	}
	side, ok := mt5LineSideOf(s.Spec, s.Line.SL)
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("止损线要拖到现价的上方或下方"))
	}
	if err := mt5LineMarketRefused(s.Spec, side); err != nil {
		return mt5trade.Request{}, err
	}
	// A short's stop and target are reached by the ask, so they carry the
	// spread; a long's are reached by the bid, which is what the chart draws.
	tp := s.Line.TP
	if s.Line.NoTP {
		tp = 0 // the target is switched off: the order carries a stop only
	}
	_, sl, tp := mt5LinePrices(s.Spec, side, 0, s.Line.SL, tp)
	sl, tp = mt5LinePrice(s.Spec, sl), mt5LinePrice(s.Spec, tp)
	req := mt5trade.Request{
		Symbol: symbol, Side: side, Kind: mt5trade.Market,
		SL: sl, TP: tp, Comment: "openbar-line", Magic: mt5Magic,
	}
	vol, err := a.mt5SizeFor(side, 0, sl)
	if err != nil {
		return mt5trade.Request{}, err
	}
	req.Volume = vol
	if err := mt5StopsSide(side, mt5OrderRef(s.Spec, side, 0), sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	if err := mt5CheckStops(s.Spec, side, 0, sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	return req, nil
}

// reviewMT5LineOrder opens the confirmation for the order the lines stand
// for. With Confirm off it goes straight to send, through the same checks.
func (a *application) reviewMT5LineOrder() {
	// The confirmation is a window the panel builds: it shows when the panel
	// is built again from this state.
	defer a.publishUI()
	s := a.mt5View()
	if !a.mt5CanWrite() {
		return
	}
	req, err := a.mt5LineOrderRequest()
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	if why := a.mt5NettingBlock(req.Side); why != "" {
		s.Message = why
		return
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec, Note: mt5LineOrderNote(s.Spec, req.Side)}
	if !a.mt5AskBeforeSend() {
		a.confirmMT5Trade()
	}
}

// mt5LineButton is the panel's own way into the lines: one press puts the
// stop and the target either side of the price, another takes them away. It
// stands where the typed stops used to, since a stop drawn on the chart says
// what a stop typed in a box could not — which way the trade goes.
func (a *application) mt5LineButton(t *ui.Theme, k palette, compact bool) {
	s := a.mt5View()
	on := s.Line != nil
	// The button is named for what it draws, and reads 画线 on the bar: the
	// long name is the tooltip's and the tester's, the short one is what the
	// row of controls has room for.
	name := lang.T("画线下单")
	label := lang.T("画线|Draw line")
	if on {
		name, label = lang.T("取消画线"), lang.T("取消画线")
	}
	col := t.Text
	padX := float32(9)
	if compact {
		padX = 6
	}
	b := ui.ButtonBase().Key("mt5-line").Style(mygostyle.Height(28), mygostyle.PaddingX(padX), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(name).
		Tooltip(lang.T("在现价上下各画一条线并跟随鼠标，点一下图表落定（Esc 取消）：止损线在现价下方是买多，在上方是卖空；落定后按住止损线或止盈线拖动即可移动，松手落下，点线或标签不会移动它，Esc 把线放回移动前的位置，然后按市价下单"))
	switch {
	case on:
		b.Style(mygostyle.Background(k.chosen), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.5)))
		col = k.accent
	default:
		b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
	}
	b.Children(func() {
		ui.Icon(mt5LineIcon).Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.TextColor(col))
		if !compact {
			fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(col))}).Style(mygostyle.MarginLeft(5))
		}
	}).OnClick(func() {
		defer a.publishUI()
		a.toggleMT5LineOrder()
	})
}

// mt5LineSendButton is the panel's send for the drawn order: one button,
// since the side is the stop's and not a thing to press twice.
func (a *application) mt5LineSendButton(t *ui.Theme, k palette, padX float32) {
	s := a.mt5View()
	if s.Line == nil {
		return
	}
	req, err := a.mt5LineOrderRequest()
	blocked := a.mt5WriteBlocked()
	side, sided := mt5LineSideOf(s.Spec, s.Line.SL)
	label, tip, ready := lang.T("按画线下单"), "", blocked == "" && err == nil
	tint, ink := k.accent, k.accent
	if sided {
		sideText := lang.T("买入")
		tint, ink = k.up, k.upInk
		if side == mt5trade.Sell {
			sideText, tint, ink = lang.T("卖出"), k.down, k.downInk
		}
		label = sideText + " " + mt5Num(req.Volume)
		if err == nil {
			tip = lang.F("%s %s 手，市价，%s", sideText, mt5Num(req.Volume), mt5LineStopsText(s.Spec, req))
		}
	}
	switch {
	case blocked != "":
		tip = blocked
	case err != nil:
		tip = mt5ErrorText(err)
	}
	if s.Line.Placing {
		ready, tip = false, lang.T("先在图表上点击一下，把两条线落定")
	}
	if s.Line.carried() {
		// A line still carried is not the price the trader means yet.
		ready, tip = false, lang.T("先松开鼠标，把这条线放下")
	}
	b := ui.ButtonBase().Key("mt5-line-send-bar").Style(mygostyle.Height(28), mygostyle.PaddingX(padX), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(tint.Alpha(0.45))).Disabled(!ready)
	b.Tooltip(tip)
	bg, hover := tint.Alpha(0.16), tint.Alpha(0.28)
	b.Style(mygostyle.Background(bg), mygostyle.Hover(mygostyle.Background(hover)))
	b.Children(func() {
		fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))})
	}).OnClick(func() {
		defer a.publishUI()
		a.reviewMT5LineOrder()
	})
	// The button that sends a drawn order stands for the side the lines make:
	// the dialog it opens stands beside it as it would beside 买 or 卖.
	anchor := "mt5-buy"
	if sided && side == mt5trade.Sell {
		anchor = "mt5-sell"
	}
	a.mt5AnchorOn(anchor, b)
	// What the order would run at, right after the button that sends it. The
	// lines are read as they stand this frame, so the figure moves with them
	// while they still follow the pointer: the multiple is something to read
	// before the lines are put down, not after.
	a.mt5LeverageChip(t, k, req, err)
}

// mt5LeverageWidth is the room the multiple keeps: the widest figure it is
// likely to show, so that a size crossing a power of ten does not step the bar
// it sits in.
const mt5LeverageWidth float32 = 44

// mt5LeverageChip is what an order would run at: the position's worth against
// the equity behind it. It says so even where the order cannot be sent yet,
// since a size that is still being drawn is still a size.
func (a *application) mt5LeverageChip(t *ui.Theme, k palette, req mt5trade.Request, err error) {
	s := a.mt5View()
	text, ink := "—", t.TextMuted
	if err == nil {
		at := mt5OrderRef(s.Spec, req.Side, 0)
		if lev := mt5Leverage(s.Spec, req.Volume, at, s.Account.Equity); lev > 0 {
			text, ink = mt5LeverageText(lev), t.Text
		}
	}
	tip := lang.T("按现在的线和账户净值算：这一单的市值是净值的多少倍")
	ui.Row().Key("mt5-line-leverage").Style(mygostyle.Shrink(0), mygostyle.Gap(3), mygostyle.Align(mygostyle.Center)).Tooltip(tip).Children(func() {
		fixedText(ui.Span{Text: lang.T("杠杆"), Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.TextColor(t.TextMuted))})
		fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(11.5), mygostyle.TextColor(ink), mygostyle.FontWeight(600))}).Style(mygostyle.Width(mt5LeverageWidth))
	})
}

// mt5LineAt is which of the pair's lines a press at pane pixel y falls on, and
// neither where it falls on none. The line is the first handle and the tag that
// names it the second: the column steps a tag aside from a pill, from another
// line's tag, and from the order's row, so a tag that no longer stands on its
// line still has to be able to take the line — a number is aimed at, and the
// hairline under it is the hardest thing on the chart to hit, under a candle's
// wick or among the other lines this module lays across the same price.
//
// Of two lines a few points apart the nearer is the one meant, since taking the
// first of the list would take the one the pointer is not on. band is how far
// from a handle still counts: half a tag to take a line, more to say the
// pointer is still with the pair rather than leaving it.
func (a *application) mt5LineAt(l *mt5LineOrder, y, band float32) int {
	m := a.mapper()
	s := a.mt5View()
	best, bestD, found := mt5LineDragNone, float32(0), false
	take := func(which int, d float32) {
		if d <= band && (!found || d < bestD) {
			best, bestD, found = which, d, true
		}
	}
	for _, c := range []struct {
		which int
		key   string
		price float64
		off   int
	}{
		{mt5LineDragSL, "mt5-line-sl", l.SL, l.SLOff},
		{mt5LineDragTP, "mt5-line-tp", l.TP, l.TPOff},
	} {
		if c.which == mt5LineDragTP && l.NoTP {
			continue // a target switched off is not drawn and not grabbed
		}
		// A line the pane does not show is not drawn and not taken: a handle
		// on the edge would grab a price that is not on the chart.
		if c.off == 0 {
			if yy := m.y(c.price); yy >= 0 && yy <= a.plotH {
				mid := a.mt5TagTop(yy-mt5LineTagH/2) + mt5LineTagH/2
				take(c.which, float32(math.Abs(float64(mid-y))))
			}
		}
		// And the tag, as the pass laid it out rather than as the line is.
		if tag, laid := s.mt5LineOf(mt5LinePend, c.key); laid && tag.TagY >= 0 {
			mid := tag.TagY + mt5LineTagH/2
			take(c.which, float32(math.Abs(float64(mid-y))))
		}
	}
	return best
}

// mt5LineToggleLock opens and shuts the pair's lock. A line is moved by a hand
// that said it meant to: the two of them lie across the whole chart, and a
// press that starts a pan a tag's height from one of them would otherwise move
// it instead. The lock is on the tag itself, so opening it is a press on the
// line's own name, and a line let go of shuts it again.
func (a *application) mt5LineToggleLock() {
	s := a.mt5View()
	if s.Line == nil || s.Line.inHand() {
		return
	}
	s.Line.Unlocked = !s.Line.Unlocked
	s.Line.UnlockAt = time.Now()
}

// mt5LineLockShut closes a lock that has stopped being held, and what shuts it
// is the clock. The pointer leaving the tag does not: unlocking is the first
// half of a drag, and the walk from the tag down to the line is the second —
// a lock shut on the way folds the tag back and takes the line with it, so the
// trader opens it again for one drag, several times over. What winds the clock
// is the pointer still being with the pair: the frame that reads a tag
// (mt5LineOverlay's tags) and the move that finds it within reach of a line
// (mt5LineLockTouch). A pair opened and then left alone is the pair the next
// stray press finds, so an open lock outlives its use by mt5LineUnlockFor and
// no longer.
func (a *application) mt5LineLockShut(l *mt5LineOrder) {
	if l.Unlocked && time.Since(l.UnlockAt) > mt5LineUnlockFor {
		l.Unlocked = false
	}
}

// mt5LineLockTouch winds the clock of a lock the pointer is still within reach
// of. A hand on the line the lock opens is a hand still working on it, so a
// pointer resting there — aiming, reading the price it would move — keeps the
// lock it is about to use. It does not shut one: the lock outlives the pointer
// leaving both the tag and the line, and what shuts it is the clock
// (mt5LineLockShut), the padlock pressed again, and the line being put down.
func (a *application) mt5LineLockTouch(l *mt5LineOrder, y float32) {
	if !l.Unlocked || l.TagHover || l.carried() {
		return
	}
	if a.mt5LineAt(l, y, mt5LineTagH+8) != mt5LineDragNone {
		l.UnlockAt = time.Now()
	}
}

// mt5LineInput takes the pointer for the two lines, before the drawings and
// before the chart pans. While the pair is still being placed it follows the
// pointer, and a press stands it where it is. After that it is shut until the
// lock on its tag is opened: a press on either line then takes it, and from
// then on it follows the pointer — dragged and let go, it is put down where it
// was left, and the pair shuts again. Escape puts it back where it was taken
// from. It reports whether it took the event.
func (a *application) mt5LineInput(ev ui.PointerEvent, inPlot bool) bool {
	// The switch put every line of the module away, and a chart with nothing
	// on it has nothing to take: a press where a line used to be is a press
	// on the candles. What was in the pointer's hand was let go with them.
	if a.mt5View().HideLines {
		return false
	}
	// The line a pending order would be placed at is the newest thing on the
	// chart and the pointer's first, then the lines that close a position,
	// then a position's own stops, and the pair drawn for the next order
	// last.
	if a.mt5PendLineInput(ev, inPlot) {
		return true
	}
	if a.mt5ReduceLineInput(ev, inPlot) {
		return true
	}
	// A position's own stops are the pointer's first: they belong to
	// something already held, and a line drawn for the next order is not
	// placed over them.
	if a.mt5PosStopInput(ev, inPlot) {
		return true
	}
	// A waiting order's stops belong to something the server holds, after the
	// position's own and before the pair drawn for the next order.
	if a.mt5OrderStopInput(ev, inPlot) {
		return true
	}
	s := a.mt5View()
	if a.mt5LineStale() || !a.mt5ChartVisible() || !a.mapReady() {
		return false
	}
	m := a.mapper()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || !inPlot {
			return false
		}
		if s.Line.Placing {
			// The pair has been following the pointer; a press stands it
			// where it is, and from then on either line can be taken by a
			// press of its own. The press is taken so that the chart does
			// not also start a pan or drop a drawing under it.
			s.Line.Placing = false
			return true
		}
		if s.Line.carried() {
			// A press while a line is still in hand is a release that never
			// arrived — the button came up outside the window. The line is
			// put down where it stands rather than left holding the pointer:
			// nothing may stay in hand with no button keeping it there.
			s.Line.Drag, s.Line.Moved = mt5LineDragNone, false
			s.Line.Dropped = true
			s.Line.Unlocked = false
			return true
		}
		// The padlock is pressed by where it was drawn: it is drawn while
		// the pointer is on its tag, and the press is the frame in which
		// the pointer is a button held down (see mt5Pad).
		if pad := s.Line.Pad; pad.hits(ev.X+a.bounds.X, ev.Y+a.bounds.Y) {
			a.mt5LineToggleLock()
			a.repaint()
			return true
		}
		// A pair that is shut does not answer the pointer at all: the lines lie
		// across the whole chart, and a press a tag's height from one of them
		// is how the chart is panned. What opens it is the lock on its own
		// tag, which is a press the trader made on the line's name rather than
		// one the chart happened to receive. A lock that was opened and then
		// left alone is shut before the press is read, so a pair nobody is
		// holding is never a pair this press moves.
		a.mt5LineLockShut(s.Line)
		if !s.Line.Unlocked {
			return false
		}
		take := a.mt5LineAt(s.Line, ev.Y, mt5LineTagH/2)
		if take == mt5LineDragNone {
			return false
		}
		// Where the pair stands is kept with the line that was taken:
		// Escape puts both back where they were. Where the press fell is
		// kept as well: the line does not move until the pointer has
		// travelled grabSlop away from it, so a press that never moves
		// takes nothing.
		s.Line.Drag = take
		s.Line.DragSL, s.Line.DragTP = s.Line.SL, s.Line.TP
		s.Line.PressY = ev.Y
		s.Line.Moved = false
		s.Line.Dropped = false
		return true
	case ui.PointerMove:
		if s.Line.Placing {
			if !inPlot {
				return false
			}
			price := mt5LinePrice(s.Spec, m.sc.at(ev.Y, m.ax))
			if price <= 0 {
				return false
			}
			sl, tp := s.Line.SL, s.Line.TP
			s.Line.SL, s.Line.TP = mt5LineFollow(s.Spec, price, s.Line.Ratio, s.Line.TP)
			if s.Line.SL != sl || s.Line.TP != tp {
				a.mt5LineMoved()
			}
			// Not taken: the crosshair still follows the pointer, and the
			// chart has nothing to pan while no button is down.
			return false
		}
		if !s.Line.carried() {
			// The lock is wound by a pointer within reach of the line it opens,
			// and it is not shut by the pointer walking away from the tag:
			// what shuts it is the clock (mt5LineLockShut), so that the walk
			// from the tag down to the line is not a lock shut under the hand.
			a.mt5LineLockTouch(s.Line, ev.Y)
			return false
		}
		// A line in hand is a pointer still holding its lock: however long
		// the drag takes, the clock starts again with every move, so the
		// gesture is never cut off halfway by the timer.
		s.Line.UnlockAt = time.Now()
		// A press is a click until the pointer has travelled: the line is
		// the pointer's only once the button has been held long enough to
		// say so, and until then the press is taken and nothing moves. The
		// move is taken either way, so that the chart does not pan under a
		// line about to be dragged.
		if !s.Line.Moved {
			if math.Abs(float64(ev.Y-s.Line.PressY)) <= grabSlop {
				return true
			}
			s.Line.Moved = true
		}
		// The carried line stays under the pointer whatever the buttons are
		// doing, and the pointer is held inside the pane so the line can
		// never be carried off the chart and lost.
		yy := max(float32(0), min(ev.Y, a.plotH))
		price := mt5LinePrice(s.Spec, m.sc.at(yy, m.ax))
		if price <= 0 {
			return true
		}
		sl, tp := s.Line.SL, s.Line.TP
		if s.Line.Drag == mt5LineDragSL {
			s.Line.SL = price
		} else {
			s.Line.TP = price
		}
		s.Line.Ratio = mt5LineRatio(s.Spec, s.Line.SL, s.Line.TP)
		// A stop carried over the price turns the order over, and the
		// target it leaves behind would stand on the losing side.
		s.Line.SL, s.Line.TP = mt5LineFix(s.Spec, s.Line.SL, s.Line.TP)
		if s.Line.SL != sl || s.Line.TP != tp {
			a.mt5LineMoved()
		}
		return true
	case ui.PointerRelease:
		if !s.Line.carried() {
			return false
		}
		// Letting go of a line that was dragged puts it down where it was
		// left: the hand that moved it is the hand that meant it, and one
		// press is the whole gesture. A press that never moved takes
		// nothing, so the release leaves the pair not only where it stood
		// but out of hand as well — a line that answers a click is a line
		// edited by every stray movement of the mouse.
		moved := s.Line.Moved
		s.Line.Drag, s.Line.Moved = mt5LineDragNone, false
		s.Line.Dropped = moved
		// 落线自动上锁: a line is put down and the pair shuts behind it, so
		// the next press on the chart — the one that starts a pan, or
		// reads a candle — is the chart's and not the line's.
		s.Line.Unlocked = false
		return true
	}
	return false
}

// mt5LineDrop puts the pair back where the line was taken from and sends
// nothing. A line is moved by eye, so the price it is left at is not always
// the price meant, and Escape is the way to say so — whether the line is still
// in hand or has just been put down.
func (a *application) mt5LineDrop() {
	s := a.mt5View()
	l := s.Line
	if l == nil || (!l.carried() && !l.Dropped) {
		return
	}
	l.SL, l.TP = l.DragSL, l.DragTP
	l.Ratio = mt5LineRatio(s.Spec, l.SL, l.TP)
	l.Drag, l.Dropped = mt5LineDragNone, false
	// Escape ends the gesture as letting go does, so the lock shuts with
	// it: a pair that has just been put back is not one still being moved.
	l.Unlocked = false
}

// mt5LineCancel takes back a pair that is still following the pointer. It has
// never been stood on the chart, so there is no price it was taken from and
// nothing to put back: the lines go, and the module is as it was before the
// button.
func (a *application) mt5LineCancel() {
	s := a.mt5View()
	if s.Line == nil || !s.Line.Placing {
		return
	}
	s.Line = nil
}

// drawMT5LineOrder paints the two lines across the plot, in the very frame
// and with the very price->pixel map the candles are drawn with, so zooming
// or panning can never pull a line off its price. A line whose price has left
// the pane is not drawn: it would stand for a price the chart is not showing.
func (a *application) drawMT5LineOrder(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	if s.HideLines || a.mt5LineStale() || !a.mt5ChartVisible() {
		return
	}
	// Where the fill price would put a tag of its own, which is only what says
	// which side of the stop the row that sends the order stands on: the row is
	// the stop's own second row and never a tag on the price (mt5LinePairSide).
	fill := a.mt5TagTop(y(s.Spec.Bid) - a.baseY - 11)
	for _, l := range []struct {
		key   string
		price float64
		col   mygostyle.Color
		yy    *float32
		off   *int
	}{
		{"mt5-line-sl", s.Line.SL, k.down, &s.Line.SLY, &s.Line.SLOff},
		{"mt5-line-tp", s.Line.TP, k.up, &s.Line.TPY, &s.Line.TPOff},
		{"mt5-line-order", s.Spec.Bid, k.accent, &s.Line.EY, &s.Line.EOff},
	} {
		if l.yy == &s.Line.TPY && s.Line.NoTP {
			continue // a target switched off is not drawn at all
		}
		yy := y(l.price)
		if math.IsNaN(float64(yy)) || math.IsInf(float64(yy), 0) {
			continue
		}
		// A price the pane does not show is not drawn: a line held at the
		// edge would stand for a price that is nowhere on the chart. `off`
		// still says which edge it left by, so its tag is not drawn either.
		off := 0
		switch {
		case yy < plot.Y:
			off = -1
		case yy > plot.Y+plot.H:
			off = 1
		default:
			pattern := "dashed"
			if l.price == s.Spec.Bid {
				pattern = "dotted" // the price the order fills at is not a line to drag
			}
			dash(p, plot.X, yy, plot.X+plot.W, yy, 1, l.col, pattern)
		}
		*l.yy = a.mt5TagTop(yy - a.baseY - 11)
		*l.off = off
		// The tag of each of the three joins the frame's one column, with the
		// tags of the module's other lines: a pair drawn over a position's
		// pill steps aside from it here rather than printing on it.
		//
		// The two prices name a price the pane shows, and a tag for one it
		// does not is a tag naming something nowhere on the chart. The order's
		// is kept even off the pane: it is the row the order is sent from, and
		// a pair carried past the edge of the chart must still be placeable —
		// held at the edge, as it always was.
		//
		// The order's row is the stop's other row and not a tag of its own: the
		// two are placed as one block (mt5Line.Block), so the column can no more
		// put something between the stop and the row that sends the order than
		// it could part a tag from itself. Where the stop's line is off the pane
		// there is no tag to carry it, and the row is left on the price.
		line := mt5Line{
			Kind: mt5LinePend, Key: l.key,
			Y: *l.yy, Off: int8(off),
			Line: off == 0,
			Tag:  off == 0 || l.key == "mt5-line-order",
			// The pair is what the trader is drawing: its tags take their places
			// before the ones that only name a price already on the chart, so
			// that the stop stands on its own line instead of on the far side of
			// a column of pills and reductions.
			Rank: mt5TagWorking,
			Hold: s.Line.Placing && l.key != "mt5-line-order" ||
				l.key == "mt5-line-sl" && s.Line.Drag == mt5LineDragSL ||
				l.key == "mt5-line-tp" && s.Line.Drag == mt5LineDragTP,
		}
		if l.key == "mt5-line-sl" && off == 0 {
			line.Block, line.Side = "mt5-line-order", mt5LinePairSide(fill, *l.yy)
		}
		s.Lines = append(s.Lines, line)
	}
}

// mt5LinePairSide is which side of the stop's tag the row that sends the order
// stands on: the side the fill price is on — the band between the stop and the
// price, where the chart prints nothing else — and the far side of the stop
// where that band is too thin to hold a row.
//
// The row used to stand on the fill price, which is a live quote: every tick
// moved it, and a button that moves with the market is one the hand chases
// across the chart instead of pressing. It is the stop's own row now, and the
// stop is also the line the side of the order is read from, so the row stands
// with the line that decides it. Side is -1 for a row above the stop's tag, 1
// for one below it.
func mt5LinePairSide(entry, stop float32) int8 {
	side := int8(1)
	if entry < stop {
		side = -1 // the fill price is over the stop: a long's row goes above it
	}
	if math.Abs(float64(entry-stop)) < float64(mt5TagStep+mt5LineTagH) {
		side = -side
	}
	return side
}

// mt5LineOrderOverlay is what each line says and what can be done with it:
// the stop with what it would lose, the target with what it would make and
// the ratio between them, and the order itself — on the side the stop asks
// for, in the lots the panel's mode works out.
func (a *application) mt5LineOrderOverlay(t *ui.Theme, k palette) {
	s := a.mt5View()
	if s.HideLines || a.mt5LineStale() || !a.mt5ChartVisible() {
		// The tag went with the pair, and the padlock with the tag: a lock
		// nobody can see is not one to press.
		if s.Line != nil {
			s.Line.Pad = mt5Pad{}
		}
		return
	}
	side, sided := mt5LineSideOf(s.Spec, s.Line.SL)
	req, err := a.mt5LineOrderRequest()
	blocked := a.mt5WriteBlocked()
	// What the frame finds is used below, once the tags have said where the
	// pointer is: the tags are drawn from TagHover, which the pointer itself
	// keeps up to date as it enters and leaves them.

	slText := lang.F("止损 %s", mt5PriceText(s.Line.SL, s.Spec.Digits))
	tpText := lang.F("止盈 %s", mt5PriceText(s.Line.TP, s.Spec.Digits))
	riskText, gainText, rrText := "", "", ""
	if err == nil {
		worth := mt5TickWorth(s.Spec)
		entry := mt5LineEntryPrice(s.Spec, side)
		if worth > 0 && entry > 0 {
			risk := req.Volume * math.Abs(entry-req.SL) * worth
			riskText = mt5SignedMoney(-risk, s.Account.Currency)
			// A target switched off makes nothing, and there is no ratio
			// to speak of: the tag says the stop alone.
			if !s.Line.NoTP {
				gain := req.Volume * math.Abs(req.TP-entry) * worth
				gainText = mt5SignedMoney(gain, s.Account.Currency)
				if risk > 0 {
					rrText = lang.F("盈亏比 1:%s", mt5Num2(gain/risk))
				}
			}
		}
	}

	// A tag says what its line is worth, and the notes after it say something
	// about the line itself rather than the trade: a short's stop says the
	// price the terminal will hold, a line in hand says what the next press
	// does — both in the muted ink of a state and not the line's own color.
	tag := func(key string, col mygostyle.Color, tip string, notes []string, texts ...string) {
		// The tag stands where the paint put it, in the frame's one column
		// (mt5LinePass): a stop and a target a few points apart step aside
		// from each other there, and from every other tag of the module.
		line, laid := s.mt5LineOf(mt5LinePend, key)
		if !laid || line.TagY < 0 {
			return
		}
		// The pointer on this tag, which is what shows the lock. It is also
		// what winds the lock's clock: a tag being read is not a tag left
		// alone, and the pointer itself (mt5UpdateHover) only reports a move,
		// so a hand resting here while the market ticks would otherwise have
		// the lock run out from under it.
		hover := s.Line.TagOn == key
		if hover {
			s.Line.UnlockAt = time.Now()
		}
		// The tag sits on the line it names, so it lets the pointer through:
		// a press on a tag is a press on the line under it, which is how the
		// target is taken. The lock is the one thing on a tag that takes a
		// press of its own, and it takes it because it is the press that
		// says the line is meant to move.
		a.mt5TagRow(mt5TagRow{
			Line: line, Y: line.TagY, PadY: 3, PadX: 6, Gap: 6,
			Label: tip, Bg: k.field, Border: col.Alpha(0.7),
			Build: func(dy func() float32) {
				// Hidden until the pointer is on the tag, and shown for as
				// long as the pair is open: the lock is how a line is moved
				// by intent, so the state it is in has to be readable — a
				// pair left open says so, and says how to shut it again.
				// While the pair is still following the pointer there is
				// nothing to lock: it is not yet the trader's.
				//
				// It leads the row rather than ending it: the tag is taken
				// hold of near the axis, where the price prints, and a press
				// there is the press that drags the line — it must not land
				// on the lock instead.
				if !s.Line.Placing && (hover || s.Line.Unlocked) {
					open := s.Line.Unlocked
					mark, said := mt5LineLockIcon, lang.T("解锁：按下这把锁，之后才能拖动这条线")
					if open {
						mark, said = mt5LineOpenIcon, lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")
					}
					// Where it was drawn is what the press opens it by: the
					// press is read by the module's own input, before the
					// pointer is a button held down and no longer a pointer on
					// a tag (see mt5Pad).
					mt5PillButton(k, key+"-lock", said, mark, col, open, false).PassThrough(true).
						// Where it is drawn is what the press opens it by, and
						// a button built this frame has no box yet: the pad is
						// the one it painted in.
						DrawOver(func(_ *ui.Painter, r ui.Rect) {
							if r.W > 0 && r.H > 0 {
								// The row is posed to follow its line, and a
								// pad recorded without that is recorded where
								// the row was laid out rather than where it
								// stands.
								r.Y += dy()
								s.Line.Pad = mt5Pad{Key: key, R: r}
							}
						})
				}
				for i, text := range texts {
					if text == "" {
						continue
					}
					ink := t.Text
					if i > 0 {
						ink = col
					}
					fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(400), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))}).PassThrough(true)
				}
				for _, note := range notes {
					if note == "" {
						continue
					}
					fixedText(ui.Span{Text: note, Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.FontWeight(400), mygostyle.TextColor(t.TextMuted))}).PassThrough(true)
				}
			},
		})
	}
	slNotes := []string{}
	slTip := lang.T("止损线：先在信息条上解锁，再按住拖动，松手放下；在现价下方是买多，在上方是卖空")
	// A short's stop is carried a spread above the line, since the ask is what
	// reaches it; the price the terminal will hold is therefore not the price
	// drawn, and the tag says which one it is. A long's is the line itself,
	// so there is nothing to say.
	if sided && side == mt5trade.Sell && err == nil && mt5LineSpread(s.Spec) > 0 {
		slNotes = append(slNotes, lang.F("终端 %s", mt5PriceText(req.SL, s.Spec.Digits)))
		slTip += lang.T("；空单按卖价成交，终端里的止损比这条线高一个点差")
	}
	// The line in hand says what letting go does, and the way back from it:
	// a price moved by eye is read while it moves, not after it has landed.
	if s.Line.Drag == mt5LineDragSL {
		slNotes = append(slNotes, lang.T("松开放下，Esc 放回原位"))
	}
	tag("mt5-line-sl", k.down, slTip, slNotes, slText, riskText)
	if !s.Line.NoTP {
		var tpNotes []string
		if s.Line.Drag == mt5LineDragTP {
			tpNotes = append(tpNotes, lang.T("松开放下，Esc 放回原位"))
		}
		tag("mt5-line-tp", k.up, lang.T("止盈线：先在信息条上解锁，再按住拖动，松手放下；要在现价的另一侧"), tpNotes, tpText, gainText, rrText)
	}
	// The tags have said where the pointer is, so this is the frame that can
	// tell an open lock still being held from one nobody has touched: the
	// padlock goes with the state, and the state follows the clock.
	if !s.Line.carried() {
		a.mt5LineLockShut(s.Line)
	}
	// The order itself, on the line of the price it fills at.
	label, tip, ready := lang.T("按画线下单"), "", blocked == "" && err == nil
	tint, ink := k.accent, k.accent
	if sided {
		sideText := lang.T("买入")
		tint, ink = k.up, k.upInk
		if side == mt5trade.Sell {
			sideText, tint, ink = lang.T("卖出"), k.down, k.downInk
		}
		label = sideText + " " + mt5Num(req.Volume)
		if err == nil {
			tip = lang.F("%s %s 手，市价，%s", sideText, mt5Num(req.Volume), mt5LineStopsText(s.Spec, req))
		}
	}
	switch {
	case blocked != "":
		tip = blocked
	case err != nil:
		tip = mt5ErrorText(err)
	}
	if s.Line.Placing {
		// Nothing is the trader's until the pair has been stood on the
		// chart: an order sent from lines still following the pointer
		// would be sent at whatever the pointer last crossed.
		ready, tip = false, lang.T("先在图表上点击一下，把两条线落定")
	}
	if s.Line.carried() {
		ready, tip = false, lang.T("先松开鼠标，把这条线放下")
	}
	// The order's own tag, on the price it would fill at, out of the same
	// column: it steps aside from the pair's two tags rather than printing on
	// them.
	if row, laid := s.mt5LineOf(mt5LinePend, "mt5-line-order"); laid && row.TagY >= 0 {
		a.mt5TagRow(mt5TagRow{
			Line: row, Y: row.TagY, PadY: 3, PadX: 6, Gap: 4,
			Label: lang.T("按画线下单"), Bg: k.field, Border: tint.Alpha(0.7),
			Build: func(func() float32) {
				a.mt5LineOrderButtons(t, k, tint, ink, label, tip, ready)
			},
		})
	}
}

// mt5LineOrderButtons is what the order's tag holds: what a press would do, and
// the three presses it offers.
func (a *application) mt5LineOrderButtons(t *ui.Theme, k palette, tint, ink mygostyle.Color, label, tip string, ready bool) {
	s := a.mt5View()
	{
		// While the pair is still following the pointer the row says what
		// a press does, since nothing is the trader's yet.
		if s.Line.Placing {
			fixedText(ui.Span{Text: lang.T("移动鼠标定位，点击图表落定，Esc 取消"), Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(400), mygostyle.TextColor(t.TextMuted))})
		}
		if s.Line.carried() {
			fixedText(ui.Span{Text: lang.T("松手就落定，Esc 放回原位"), Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(400), mygostyle.TextColor(t.TextMuted))})
		}
		b := ui.ButtonBase().Key("mt5-line-send").Style(mygostyle.Height(22), mygostyle.PaddingX(8), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(tint.Alpha(0.45))).Disabled(!ready)
		if tip != "" {
			b.Tooltip(tip)
		}
		bg, hover := tint.Alpha(0.16), tint.Alpha(0.28)
		b.Style(mygostyle.Background(bg), mygostyle.Hover(mygostyle.Background(hover)))
		b.Children(func() {
			fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))})
		}).OnClick(func() {
			defer a.publishUI()
			a.reviewMT5LineOrder()
		})
		a.mt5LineTPSwitch(t, k, "mt5-line-tp-switch", 22, 8, 11)
		no := ui.ButtonBase().Key("mt5-line-cancel").Style(mygostyle.Height(22), mygostyle.PaddingX(8), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("取消画线")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line))
		no.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
		no.Children(func() {
			fixedText(ui.Span{Text: lang.T("取消画线"), Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))})
		}).OnClick(func() {
			defer a.publishUI()
			s.Line = nil
		})
	}
}

// mt5LineStopsText says what an order carries, for a tooltip: the stop, and
// the target where one is set. A target switched off is said as such, so a
// tooltip never shows a price the order will not be sent with.
func mt5LineStopsText(sp mt5trade.Spec, req mt5trade.Request) string {
	if req.TP <= 0 {
		return lang.F("止损 %s，不设止盈", mt5PriceText(req.SL, sp.Digits))
	}
	return lang.F("止损 %s，止盈 %s", mt5PriceText(req.SL, sp.Digits), mt5PriceText(req.TP, sp.Digits))
}

// mt5LineTPSwitch is the target's switch, beside whatever sends the order:
// on, the target line is drawn and the order carries it; off, the order goes
// out with a stop alone and the line is gone. It is a switch rather than a
// delete, so a target drawn and then dropped can be had back where the pair's
// shape puts it, without drawing the pair again.
func (a *application) mt5LineTPSwitch(t *ui.Theme, k palette, key string, height, padX, size float32) {
	s := a.mt5View()
	if s.Line == nil {
		return
	}
	on := !s.Line.NoTP
	label := lang.T("止盈")
	tip := lang.T("止盈开关：关掉后只发止损，不设止盈；再打开时止盈回到按盈亏比算的位置")
	col, icon := k.up, checkIcon
	if !on {
		col, icon = t.TextMuted, closeIcon
	}
	b := ui.ButtonBase().Key(key).Style(mygostyle.Height(height), mygostyle.PaddingX(padX), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(height/4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Tooltip(tip).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(col.Alpha(0.45)))
	if on {
		b.Style(mygostyle.Background(col.Alpha(0.14)))
	}
	b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
	b.Children(func() {
		fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(size), mygostyle.FontWeight(600), mygostyle.TextColor(col))})
		ui.Icon(icon).Style(mygostyle.Width(size), mygostyle.Height(size), mygostyle.TextColor(col))
	}).OnClick(func() {
		defer a.publishUI()
		a.mt5LineSetTP(!on)
	})
}
