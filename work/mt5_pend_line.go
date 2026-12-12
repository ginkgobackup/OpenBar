package main

import (
	"errors"
	"math"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// 画线挂单: one line on the chart, and a real pending order at its price.
//
// A line drawn here is not watched by this app. It is sent to the terminal as
// a limit or a stop order — whichever the price, the side and the quote make
// it — and from then on the server holds it: it fills with OpenBar shut, it
// stands in MetaTrader's own book, and it is read back by the 挂单 panel like
// any other order.
//
// That is the difference from the reduce lines, which are watched here: an
// order is a thing the server can keep, and a line that the server keeps is a
// line that does not need this window open.
//
// The draft carries its own stop and target, drawn as lines of their own and
// sent with the order: an order that fills in a spike without one is a trade
// nobody planned. Sizing by risk is measured from that stop, so the stop is
// what the risk mode asks for first.

// mt5PendLine is the draft: the price the pointer last put the entry at, the
// two protective prices, and the side the trader chose. It is not an order
// yet — nothing is sent until the tag's button is pressed.
type mt5PendLine struct {
	Price  float64
	SL, TP float64
	Symbol string
	Side   mt5trade.Side

	// Held is the entry line in the pointer's hand. A line just drawn
	// arrives held and follows the pointer with no button down until a press
	// stands it; a stood line is taken up again only for the drag that moves
	// it, and the release puts it down.
	Held bool

	// Placing is the line still following the pointer from the button that
	// drew it: it has no price of its own yet, it is stood by a press, and
	// the button coming up is not a press. A line at rest is the pointer's
	// only for a drag — PressY is where that press fell and Moved is that
	// press become one — so reading the draft costs it nothing.
	Placing bool
	PressY  float32
	Moved   bool

	// Carry is the protective line in the pointer's hand — mt5StopSL or
	// mt5StopTP. At most one of Held and Carry is ever set.
	Carry int

	// Kept is where the carried line stood when it was taken, and where a
	// release puts it back when it was dragged somewhere the order could not
	// be sent with: a stop on the wrong side of the entry is not a price to
	// leave standing on the chart — it reads as a protection the order does
	// not have — so the line goes back to the price it came from, and the bar
	// says which rule it broke.
	Kept float64

	Y float32
}

// holding is whether one of the three lines is in the pointer's hand. Nothing
// is sent while one is: a line under the pointer is not yet the price meant.
func (l *mt5PendLine) holding() bool { return l.Held || l.Carry != mt5StopNone }

// mt5PendLineKind is the order a line at price becomes on one side: a buy
// beyond the ask waits for the price to come up to it (a stop), one short of
// the ask waits for the price to come down to it (a limit), and the mirror
// for a sell. False where the price is at the quote, inside the spread: an
// order there would fill at once, which is the market buttons' job.
func mt5PendLineKind(sp mt5trade.Spec, side mt5trade.Side, price float64) (mt5trade.Kind, bool) {
	if price <= 0 || (side != mt5trade.Buy && side != mt5trade.Sell) {
		return "", false
	}
	ref := sp.Ask
	if side == mt5trade.Sell {
		ref = sp.Bid
	}
	if ref <= 0 || sp.Point <= 0 {
		return "", false
	}
	band := sp.Points(sp.SpreadPoints)
	if band <= 0 {
		band = sp.Point
	}
	d := (price - ref) * direction(side)
	if math.Abs(d) <= band {
		return "", false
	}
	if d > 0 {
		return mt5trade.Stop, true
	}
	return mt5trade.Limit, true
}

// mt5PendLineStale says the draft is not there to be used, and drops one that
// stands for nothing: the panel is shut, or the chart is on another market.
func (a *application) mt5PendLineStale() bool {
	s := a.mt5View()
	if s.PendLine == nil {
		return true
	}
	code, ok := mt5SymbolOf(a.symbol)
	if !ok || code != s.PendLine.Symbol || !s.On {
		s.PendLine = nil
		return true
	}
	return false
}

// toggleMT5PendLine puts the draft on the chart or takes it away. It arrives
// already where a stop order is usually wanted — above the quote, on the buy
// side — and the tag beside it says the side, the kind and the size, so that
// what it would send is read before it is sent.
func (a *application) toggleMT5PendLine() {
	// The draft is a tag the panel builds: it shows when the panel is built
	// again from this state.
	defer a.publishUI()
	s := a.mt5View()
	if s.PendLine != nil {
		s.PendLine = nil
		return
	}
	if !a.mt5ChartVisible() {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	sp := s.Spec
	if sp.Bid <= 0 || sp.Ask <= 0 {
		s.Message = lang.T("还没有行情报价，无法画线")
		return
	}
	dist := a.mt5LineSpan(sp.Bid) * mt5LineStartSpan
	if least := sp.Points(sp.StopsLevel) * 2; least > dist {
		dist = least
	}
	if dist <= 0 {
		s.Message = lang.T("还没有行情报价，无法画线")
		return
	}
	price := mt5LinePrice(sp, sp.Ask+dist)
	if price <= 0 {
		s.Message = lang.T("还没有行情报价，无法画线")
		return
	}
	code, _ := mt5SymbolOf(a.symbol)
	s.PendLine = &mt5PendLine{Price: price, Symbol: code, Side: mt5trade.Buy, Held: true, Placing: true}
	// A draft drawn on a chart whose lines are put away would be drawn out of
	// sight, and it is the pointer's from the moment it arrives: drawing one
	// is asking to see it.
	s.HideLines = false
	s.Message = ""
}

// mt5PendLineSetSide chooses which way the order will go. The price stays
// where it is: the same line over the market is a buy stop or a sell limit,
// and the tag says which one it is now.
func (a *application) mt5PendLineSetSide(side mt5trade.Side) {
	s := a.mt5View()
	if s.PendLine == nil || s.PendLine.Side == side {
		return
	}
	s.PendLine.Side = side
}

// mt5PendLineStopPrice is where a protective line first appears: a share of
// what the chart shows away from the entry, on the side it belongs, and never
// nearer than the market's own minimum. The target is twice as far, so that
// the pair reads as a trade before anything is dragged.
func (a *application) mt5PendLineStopPrice(l *mt5PendLine, which int) float64 {
	sp := a.mt5View().Spec
	dist := a.mt5LineSpan(sp.Bid) * mt5LineStartSpan
	if least := sp.Points(sp.StopsLevel) * 2; least > dist {
		dist = least
	}
	if dist <= 0 || l.Price <= 0 {
		return 0
	}
	dir := direction(l.Side)
	if which == mt5StopSL {
		return mt5LinePrice(sp, l.Price-dir*dist)
	}
	return mt5LinePrice(sp, l.Price+dir*dist*mt5LineStartRR)
}

// mt5PendLineSetStop takes one of the two protective lines in the pointer's
// hand: one not drawn yet arrives at a price the chart can show, and one
// already drawn is taken where it stands. A second press on the same chip
// puts it down again, so the chip is the line's own switch.
func (a *application) mt5PendLineSetStop(which int) {
	s := a.mt5View()
	l := s.PendLine
	if l == nil {
		return
	}
	l.Held = false
	if l.Carry == which {
		l.Carry = mt5StopNone
		return
	}
	price := l.SL
	if which == mt5StopTP {
		price = l.TP
	}
	if price <= 0 {
		price = a.mt5PendLineStopPrice(l, which)
	}
	if price <= 0 {
		return
	}
	if which == mt5StopSL {
		l.SL = price
	} else {
		l.TP = price
	}
	l.Kept = price
	l.Carry = which
}

// mt5PendStopBack takes a protective line out of a place the order could not be
// sent with: it goes back to the price it was drawn at — a price the order was
// carrying until the hand moved it — or, where it was never drawn anywhere, off
// the chart. Either way the bar says which rule it broke.
//
// A stop on the wrong side of the entry reads as a protection the order does
// not have, and nothing else on the chart says otherwise: the send button is
// grey for it, and a grey button is a sign the trader has to look away from the
// line to see.
func (a *application) mt5PendStopBack(l *mt5PendLine, why string) {
	if why == "" {
		return
	}
	switch {
	case l.Kept > 0 && l.Carry == mt5StopSL:
		l.SL = l.Kept
	case l.Kept > 0:
		l.TP = l.Kept
	case l.Carry == mt5StopSL:
		l.SL = 0
	default:
		l.TP = 0
	}
	a.mt5View().Message = why
	a.mt5LineMoved()
}

// mt5PendStopWhy is what is wrong with one of the draft's protective prices,
// in the words the panel refuses the order in: the line says which rule it
// breaks, and it is the same rule the button is grey for. The hand is told
// while it can still move the line, and the release that finds it still wrong
// puts the line back (mt5PendLineInput).
//
// Only the carried line is judged. The other may break its own rule at the
// same time, and a stop told off for the target's price would send the hand to
// the wrong line.
func (a *application) mt5PendStopWhy(l *mt5PendLine, which int) string {
	if l == nil || (which != mt5StopSL && which != mt5StopTP) {
		return ""
	}
	sp := a.mt5View().Spec
	price := mt5LinePrice(sp, l.Price)
	if price <= 0 {
		return ""
	}
	// The prices are read the way the request reads them — a buy fills at the
	// ask and a sell's protection is reached by it — so the line on the chart
	// and the refusal talk about the same prices.
	price, sl, tp := mt5LinePrices(sp, l.Side, price, l.SL, l.TP)
	price, sl, tp = mt5LinePrice(sp, price), mt5LinePrice(sp, sl), mt5LinePrice(sp, tp)
	if which == mt5StopSL {
		tp = 0
	} else {
		sl = 0
	}
	if err := mt5StopsSide(l.Side, price, sl, tp); err != nil {
		return err.Error()
	}
	if err := mt5StopsClearOf(sp, price, l.Side, sl, tp); err != nil {
		return err.Error()
	}
	return ""
}

// mt5PendLineClearStop takes a protective price away: the order goes without
// it, which is what an empty line means.
func (a *application) mt5PendLineClearStop(which int) {
	s := a.mt5View()
	l := s.PendLine
	if l == nil {
		return
	}
	if which == mt5StopSL {
		l.SL = 0
	} else {
		l.TP = 0
	}
	if l.Carry == which {
		l.Carry = mt5StopNone
	}
}

// mt5PendLineRequest is the order the draft stands for, built and checked. It
// reads the panel and very little else and sends nothing: the tag asks it on
// every frame, so that a button that cannot be pressed says why.
func (a *application) mt5PendLineRequest() (mt5trade.Request, error) {
	s := a.mt5View()
	if s.PendLine == nil {
		return mt5trade.Request{}, errors.New(lang.T("还没有挂单线：先点「画线挂单」"))
	}
	symbol, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("MT5 下单只能在 MetaTrader 5 的品种图上"))
	}
	sp := s.Spec
	l := s.PendLine
	price := mt5LinePrice(sp, l.Price)
	if price <= 0 {
		return mt5trade.Request{}, errors.New(lang.T("还没有行情报价，无法画线"))
	}
	side := l.Side
	if err := mt5LineMarketRefused(sp, side); err != nil {
		return mt5trade.Request{}, err
	}
	// The line is drawn on the bid the chart shows, and the server acts on the
	// other side of the quote: a buy is filled at the ask, a sell's stop and
	// target are reached by it. Sent as drawn, a buy waiting at a line would
	// fill a spread early, and a sell's stop would take the position out a
	// spread before the line it was put on — the line would say one price and
	// the terminal would act on another.
	price, sl, tp := mt5LinePrices(sp, side, price, l.SL, l.TP)
	price, sl, tp = mt5LinePrice(sp, price), mt5LinePrice(sp, sl), mt5LinePrice(sp, tp)
	kind, ok := mt5PendLineKind(sp, side, price)
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("挂单价要拖到现价之外：太近了会立刻成交"))
	}
	ref := sp.Ask
	if side == mt5trade.Sell {
		ref = sp.Bid
	}
	if ref > 0 {
		if gap := sp.Points(sp.StopsLevel); gap > 0 && math.Abs(price-ref) < gap {
			return mt5trade.Request{}, errors.New(lang.F("挂单价离现价太近：本品种要求至少 %d 点", sp.StopsLevel))
		}
	}
	// A risk is measured from the stop, so the risk mode cannot size an order
	// that has none — and an order that fills in a spike without a stop is a
	// trade nobody planned. Every other mode is free to go bare.
	if sl <= 0 && s.Size == mt5ByRisk {
		return mt5trade.Request{}, errors.New(lang.T("风控模式必须先设止损：没有止损就不知道这一单能亏多少"))
	}
	if err := mt5StopsSide(side, price, sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	if err := mt5CheckStops(sp, side, price, sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	req := mt5trade.Request{
		Symbol: symbol, Side: side, Kind: kind, Price: price,
		SL: sl, TP: tp, Comment: "openbar-pending", Magic: mt5Magic,
	}
	vol, err := a.mt5SizeFor(side, price, sl)
	if err != nil {
		return mt5trade.Request{}, err
	}
	req.Volume = vol
	return req, nil
}

// reviewMT5PendLine sends the order the line stands for. The line is its own
// confirmation: the trader stood it on a price, and the tag names the side,
// the kind that price makes and the price the server will be told to wait at.
// Nothing fills on the press — a pending order rests until the price reaches
// it and comes off before then — so the press that would open a dialog sends,
// through the checks the dialog would have answered for. The second
// confirmation belongs to the bar, whose orders are fired at market.
func (a *application) reviewMT5PendLine() {
	s := a.mt5View()
	if a.mt5PendLineStale() || !a.mt5CanWrite() {
		return
	}
	if s.PendLine.holding() {
		// A line still following the pointer stands at whatever it last
		// crossed: it is not yet the price the trader means.
		s.Message = lang.T("先在图表上点击一下，把线落定")
		return
	}
	req, err := a.mt5PendLineRequest()
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	// Handed over as the order waiting to be sent, which is what the checks
	// before the write read, and then as the write itself: there is no frame
	// between the two for a dialog to be drawn in.
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	a.confirmMT5Trade()
}

// mt5PendLineInput takes the pointer for the draft, before the lines of a
// position and the pair drawn for the next order. One of its three lines is
// the pointer's only for the drag that takes it — the press lands within reach,
// the pointer travels grabSlop, and the release puts the line down where it was
// left — so a click on a line or on its tag moves nothing. The line the draft
// was drawn with follows the pointer without a button and is stood by a press.
// It reports whether it took the event.
func (a *application) mt5PendLineInput(ev ui.PointerEvent, inPlot bool) bool {
	s := a.mt5View()
	if !a.mt5ChartVisible() || !a.mapReady() || a.mt5PendLineStale() {
		return false
	}
	l := s.PendLine
	m := a.mapper()
	near := func(price float64, at float32) bool {
		yy := max(float32(0), min(m.y(price), a.plotH))
		return math.Abs(float64(yy-at)) <= hitTolerance
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || !inPlot {
			return false
		}
		if l.Placing || l.holding() {
			// The press that stands a line still following the pointer; a line
			// at rest is not put down by a press at all, and one still in hand
			// here means its release was lost.
			//
			// A protective line is not stood where the order could not be sent
			// with it: the press that would have put it down puts it back where
			// it was drawn instead, and the bar says which rule it broke. The
			// line first set from the panel's chip is drawn no button at all,
			// so the press is the only moment it could have landed — and a stop
			// left on the wrong side of the entry reads as a protection the
			// order does not have. A line with nowhere to go back to is taken
			// off the chart, which is the one price the order is allowed to be
			// without.
			if why := a.mt5PendStopWhy(l, l.Carry); why != "" {
				a.mt5PendStopBack(l, why)
			}
			l.Placing, l.Held, l.Carry = false, false, mt5StopNone
			return true
		}
		// One line in one hand: the stops and the pair of the next order are
		// not taken while another line is being placed.
		if s.StopCarry != nil || s.Reduce.Carry != nil ||
			(s.Line != nil && s.Line.inHand()) {
			return false
		}
		l.PressY, l.Moved = ev.Y, false
		switch {
		case near(l.Price, ev.Y):
			l.Held = true
			return true
		case l.SL > 0 && near(l.SL, ev.Y):
			l.Carry, l.Kept = mt5StopSL, l.SL
			return true
		case l.TP > 0 && near(l.TP, ev.Y):
			l.Carry, l.Kept = mt5StopTP, l.TP
			return true
		}
		return false
	case ui.PointerMove:
		if !inPlot || !l.holding() {
			return false
		}
		// A line being drawn follows the pointer with no button held; a
		// line at rest waits for the button to be held and to travel.
		if !l.Placing && !l.Moved {
			if math.Abs(float64(ev.Y-l.PressY)) <= grabSlop {
				return false
			}
			l.Moved = true
		}
		// The pointer is held inside the pane so a line can never be carried
		// off the chart and lost. The move is not taken: the crosshair keeps
		// following the pointer, which is what says where the line is about
		// to be put.
		yy := max(float32(0), min(ev.Y, a.plotH))
		price := mt5LinePrice(s.Spec, m.sc.at(yy, m.ax))
		if price <= 0 {
			return false
		}
		was := [3]float64{l.Price, l.SL, l.TP}
		switch {
		case l.Held:
			l.Price = price
		case l.Carry == mt5StopSL:
			l.SL = price
		case l.Carry == mt5StopTP:
			l.TP = price
		}
		if now := [3]float64{l.Price, l.SL, l.TP}; now != was {
			a.mt5LineMoved()
		}
		return false
	case ui.PointerRelease:
		// Letting go of a dragged line stands it where it was left; a press
		// that never moved leaves the line standing where it was, and out of
		// hand either way. A line still being drawn waits for its press.
		if l.Placing {
			return true
		}
		// A protective line let go of where the order could not be sent with it
		// is not left there: it goes back to the price it was taken from, and
		// the bar says which rule it broke. Nothing has been told to the server
		// — the draft is not an order yet — so putting it back costs the trader
		// only the drag.
		a.mt5PendStopBack(l, a.mt5PendStopWhy(l, l.Carry))
		l.Held, l.Carry, l.Moved = false, mt5StopNone, false
		return true
	}
	return false
}

// drawMT5PendLine paints the draft across the plot. The entry is solid, unlike
// the dashed lines of the orders it stands among: it is the one line that is
// being edited rather than resting. The stop and target are dashed in their
// own colours, as a position's are. A price the pane does not show is pinned
// to the edge it left by, so it can still be found and carried back.
func (a *application) drawMT5PendLine(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	// The switch put the draft away with the rest of them: it is a line the
	// module draws, and it will be back where it stands when they come back.
	if s.HideLines || a.mt5PendLineStale() || !a.mt5ChartVisible() {
		return
	}
	l := s.PendLine
	paint := func(price float64, col mygostyle.Color, pattern string) (float32, bool) {
		yy := y(price)
		if math.IsNaN(float64(yy)) || math.IsInf(float64(yy), 0) {
			return 0, false
		}
		switch {
		case yy < plot.Y:
			yy = plot.Y + 2
		case yy > plot.Y+plot.H:
			yy = plot.Y + plot.H - 2
		}
		dash(p, plot.X, yy, plot.X+plot.W, yy, 1, col, pattern)
		return yy, true
	}
	if _, ok := paint(l.Price, k.accent, "solid"); !ok {
		return
	}
	// The tag sits on the entry line; the protective lines are read by its
	// second row, so they carry no tag of their own.
	l.Y = a.mt5TagTop(y(l.Price) - a.baseY - 10)
	// The draft's tag joins the frame's one column, taking two rows: the
	// order, and the protection under it. While the draft is following the
	// pointer — being placed, or carried by a drag — its tag stands on it
	// rather than stepping aside, since the price it prints is the price the
	// hand is choosing.
	s.Lines = append(s.Lines, mt5Line{
		Kind: mt5LinePend, Key: "mt5-pend-line",
		Y: l.Y, Line: true, Tag: true, Span: 2,
		Hold: l.Placing || l.Held,
	})
	var carryY float32
	if l.SL > 0 {
		yy, _ := paint(l.SL, k.down, "dashed")
		if l.Carry == mt5StopSL {
			carryY = yy
		}
	}
	if l.TP > 0 {
		yy, _ := paint(l.TP, k.up, "dashed")
		if l.Carry == mt5StopTP {
			carryY = yy
		}
	}
	// A protective line under the hand is told which rule it is breaking while
	// there is still time to move it, in the words the bar refuses the order
	// in. It is painted on the line rather than built as a tag: a tag would
	// take a row of the frame's column and push every other one aside on each
	// frame of the drag (mt5PaintCarryHint).
	if l.Carry != mt5StopNone && !l.Placing && carryY > 0 {
		if why := a.mt5PendStopWhy(l, l.Carry); why != "" {
			mt5PaintCarryHint(p, plot, a.ptrPoint(plot), why, k)
		}
	}
}

// mt5PendLineOverlay is the draft's tag: the side it will go, the price, the
// kind that price makes it, the size, and the two protective lines — the same
// pair a position's pill offers — with the button that sends it.
func (a *application) mt5PendLineOverlay(t *ui.Theme, k palette) {
	s := a.mt5View()
	if s.HideLines || !a.mt5ChartVisible() || a.mt5PendLineStale() {
		return
	}
	l := s.PendLine
	// Where it stands is the pass's: the draft is one of the frame's lines,
	// and its tag is two rows — the order, and the protection it carries —
	// so what is laid out after it steps aside from both (mt5LinePass).
	line, laid := s.mt5LineOf(mt5LinePend, "mt5-pend-line")
	if !laid || line.TagY < 0 {
		return
	}
	y := min(line.TagY, max(a.plotH-52, 0))
	// It follows the line it names rather than being built where the line
	// stood: a build held for the hand (mt5HoldsBump) is then still a tag that
	// moves with the market, so waiting costs it nothing.
	dy := a.mt5FollowLine(mt5LinePend, "mt5-pend-line", y, 0)

	req, err := a.mt5PendLineRequest()
	blocked := a.mt5WriteBlocked()
	held := l.holding()
	kind, kindOK := mt5PendLineKind(s.Spec, l.Side, l.Price)
	kindText := "—"
	if kindOK {
		kindText = mt5KindText(kind)
	}
	tip := lang.T("移动鼠标定位，点一下图表落定；落下后点线还能再移动，方向在买/卖上切换，止损止盈在下面两行")
	if held {
		tip = lang.T("移动鼠标定位，点一下图表落定")
	}
	tag := ui.Column().Key("mt5-pend-line").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(axisW+8), mygostyle.Top(y), ui.LivePose(func() mygostyle.Transform { return mygostyle.Transform{Y: dy()} }), mygostyle.Padding(4, 6), mygostyle.Gap(3), mygostyle.Radius(4), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.8))).
		Label(lang.F("%s 挂单 %s @ %s", mt5SideText(l.Side), kindText,
			mt5PriceText(l.Price, s.Spec.Digits))).
		Tooltip(tip).
		// The tag takes the pointer itself, so the chart never hears it: this
		// is the only thing that says the hand is on a tag, and without it a
		// read of the terminal is a tag built again under the hand — the
		// buttons blink as they are made anew, and a press taken in one build
		// is a press the release cannot find (mt5PointerOnTags).
		OnHover(a.mt5TagButtons)
	tag.Children(func() {
		ui.Row().Style(mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).Children(func() {
			for _, o := range []struct {
				side  mt5trade.Side
				text  string
				color mygostyle.Color
			}{
				{mt5trade.Buy, lang.T("买"), k.up},
				{mt5trade.Sell, lang.T("卖"), k.down},
			} {
				o := o
				on := l.Side == o.side
				col, ink := k.line, t.TextMuted
				if on {
					col, ink = o.color, mt5FillInk(k, o.color, o.color)
				}
				b := ui.ButtonBase().Key("mt5-pend-side-"+string(o.side)).Style(mygostyle.Height(18), mygostyle.PaddingX(6), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.Cursor(mygostyle.CursorPointer)).
					Label(lang.F("按这个方向挂单：%s", mt5SideText(o.side))).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(col))
				if on {
					b.Style(mygostyle.Background(o.color))
				} else {
					b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
				}
				b.Children(func() {
					fixedText(ui.Span{Text: o.text, Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(ink))})
				}).OnClick(func() {
					defer a.publishUI()
					side := o.side
					a.mt5PendLineSetSide(side)
				})
			}
			fixedText(span(mt5PriceText(l.Price, s.Spec.Digits), 11.5, t.Text, 500))
			// A buy waits on the other side of the quote, a spread above the
			// line it was drawn on, and the tag says so here: it sends on the
			// press, so there is no dialog left to name the price the server
			// is told. A sell waits at the bid the line stands at, and has no
			// second price to name.
			if err == nil && req.Price > 0 && req.Price != mt5LinePrice(s.Spec, l.Price) {
				fixedText(span("→ "+mt5PriceText(req.Price, s.Spec.Digits), 10.5, t.TextMuted, 500))
			}
			fixedText(span(kindText, 10.5, k.accent, 600))
			label := lang.T("挂单")
			if err == nil {
				label = lang.F("挂单 %s", mt5Num(req.Volume))
			}
			tip := ""
			switch {
			case held:
				tip = lang.T("先在图表上点击一下，把线落定")
			case blocked != "":
				tip = blocked
			case err != nil:
				tip = mt5ErrorText(err)
			}
			ready := !held && blocked == "" && err == nil
			// The button carries the side the line is drawn for — a buy's green,
			// a sell's red — as the two on the bar it stands in for do: the side
			// is what the press spends, and it is read before the press rather
			// than after it.
			tint := k.up
			if l.Side == mt5trade.Sell {
				tint = k.down
			}
			send := ui.ButtonBase().Key("mt5-pend-send").Style(mygostyle.Height(18), mygostyle.PaddingX(7), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(tint.Alpha(0.5))).
				Disabled(!ready).Group()
			if tip != "" {
				send.Tooltip(tip)
			}
			send.Style(mygostyle.Background(tint.Alpha(0.16)))
			if ready {
				send.Style(mygostyle.Hover(mygostyle.Background(tint)))
			}
			send.Children(func() {
				ink := tint
				if !ready {
					ink = t.TextMuted
				}
				word := fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.FontFeatures("tnum"))})
				word.Style(mygostyle.TextColor(ink))
				if ready {
					word.Style(mygostyle.GroupHover(mygostyle.TextColor(mt5FillInk(k, tint, ink))))
				}
			}).OnClick(func() {
				defer a.publishUI()
				a.reviewMT5PendLine()
			})
			b := mt5PillButton(k, "mt5-pend-cancel", lang.T("放弃挂单"),
				clearIcon, k.down, false, false)
			b.OnClick(func() {
				defer a.publishUI()
				s.PendLine = nil
			})
		})
		ui.Row().Style(mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).Children(func() {
			a.mt5PendStopChip(t, k, l, mt5StopSL)
			a.mt5PendStopChip(t, k, l, mt5StopTP)
		})
	})
}

// mt5PendLineSendButton is the bar's send for the draft, where the two that
// fire at the quote stand. A line being drawn is the order: a buy or a sell
// pressed at the quote would send an order the trader is not drawing, and the
// press the hand is looking for is the one that sends what is on the chart. The
// lots the line carries are written on it, as they are on the pair's, since the
// size is decided once and read on the button that spends it.
func (a *application) mt5PendLineSendButton(t *ui.Theme, k palette, padX float32, grow bool) {
	s := a.mt5View()
	if s.PendLine == nil {
		return
	}
	req, err := a.mt5PendLineRequest()
	blocked := a.mt5WriteBlocked()
	label, tip, ready := lang.T("挂单"), "", blocked == "" && err == nil
	if err == nil {
		label = lang.F("挂单 %s", mt5Num(req.Volume))
	}
	switch {
	case blocked != "":
		tip = blocked
	case err != nil:
		tip = mt5ErrorText(err)
	}
	if s.PendLine.holding() {
		// A line still following the pointer stands at whatever it last
		// crossed: it is not yet the price the trader means.
		ready, tip = false, lang.T("先在图表上点击一下，把线落定")
	}
	// The colour is the side the line is drawn for: a buy's green, a sell's red,
	// the same as the two buttons this one stands in for, so the press that
	// spends is the colour of what it spends.
	tint, ink := k.up, k.upInk
	if s.PendLine.Side == mt5trade.Sell {
		tint, ink = k.down, k.downInk
	}
	b := ui.ButtonBase().Key("mt5-pend-line-send-bar").Style(mygostyle.Height(28), mygostyle.PaddingX(padX), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(tint.Alpha(0.45))).Disabled(!ready)
	if grow {
		b.Style(mygostyle.Grow(1))
	} else {
		b.Style(mygostyle.Shrink(0))
	}
	if tip != "" {
		b.Tooltip(tip)
	}
	b.Style(mygostyle.Background(tint.Alpha(0.16)), mygostyle.Hover(mygostyle.Background(tint.Alpha(0.28))))
	b.Children(func() {
		fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))})
	}).OnClick(func() {
		defer a.publishUI()
		a.reviewMT5PendLine()
	})
}

// mt5PendStopChip is one of the draft's protective prices: a switch that
// takes its line in the pointer's hand (or puts it down), the price it stands
// at, and the ✕ that takes it away. It is the pair a position's pill offers,
// written out, because a tag on a line being drawn has room a pill does not.
func (a *application) mt5PendStopChip(t *ui.Theme, k palette, l *mt5PendLine, which int) {
	s := a.mt5View()
	name, price, col := lang.T("止损"), l.SL, k.down
	if which == mt5StopTP {
		name, price, col = lang.T("止盈"), l.TP, k.up
	}
	text := name + " +"
	if price > 0 {
		text = lang.F("%s %s", name, mt5PriceText(price, s.Spec.Digits))
	}
	carrying := l.Carry == which
	tip := lang.F("画一条%s线：点一下图表放下", name)
	if price > 0 {
		tip = lang.F("重新拿起%s线；点一下图表放下，✕ 清掉", name)
	}
	b := ui.ButtonBase().Key("mt5-pend-stop-"+mt5StopName(which)).Style(mygostyle.Height(18), mygostyle.PaddingX(5), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.Cursor(mygostyle.CursorPointer)).Label(tip).Tooltip(tip).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(col.Alpha(0.45)))
	ink := col
	switch {
	case price <= 0:
		ink = t.TextMuted
		b.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line))
		b.Style(mygostyle.Background(k.bg.Alpha(0.4)))
	case carrying:
		b.Style(mygostyle.Background(col.Alpha(0.3)))
		b.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(col))
	}
	if price > 0 && !carrying {
		b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
	}
	b.Children(func() {
		fixedText(ui.Span{Text: text, Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))})
	}).OnClick(func() {
		defer a.publishUI()
		a.mt5PendLineSetStop(which)
	})
	if price > 0 {
		x := mt5PillButton(k, "mt5-pend-stop-off-"+mt5StopName(which),
			lang.F("清掉%s", name), clearIcon, k.down, false, false)
		x.OnClick(func() {
			defer a.publishUI()
			a.mt5PendLineClearStop(which)
		})
	}
}

// mt5PendLineButton is the bar's way into the draft: one press puts a line
// where a stop order is usually wanted, another takes it away.
func (a *application) mt5PendLineButton(t *ui.Theme, k palette, compact bool) {
	s := a.mt5View()
	on := s.PendLine != nil
	// Named for what it draws, read 挂单 on the bar: the long name is the
	// tooltip's and the tester's, the short one is what the row has room for.
	name := lang.T("画线挂单")
	label := lang.T("挂单|Pending")
	if on {
		name, label = lang.T("取消挂单"), lang.T("取消挂单")
	}
	col := t.Text
	padX := float32(9)
	if compact {
		padX = 6
	}
	b := ui.ButtonBase().Key("mt5-pend-line-toggle").Style(mygostyle.Height(28), mygostyle.PaddingX(padX), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(name).
		Tooltip(lang.T("在现价之外画一条线：线跟随鼠标，点一下图表落定；落下后按住线还能再拖，买/卖在标签上切换，价格越过现价是止损单、不到是限价单；发出后由服务器持有，程序关着也会成交"))
	switch {
	case on:
		b.Style(mygostyle.Background(k.chosen), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.5)))
		col = k.accent
	default:
		b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
	}
	b.Children(func() {
		ui.Icon(mt5PendIcon).Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.TextColor(col))
		if !compact {
			fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(col))}).Style(mygostyle.MarginLeft(5))
		}
	}).OnClick(func() {
		defer a.publishUI()
		a.toggleMT5PendLine()
	})
}
