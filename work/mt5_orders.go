package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// 挂单 on the chart: every order the account is waiting with, drawn where it
// will fill, with the two things a waiting order needs — a way off the book,
// and stops that can be moved.
//
// An order is not a position: nothing is held and no money has moved. It is
// drawn apart from them — a dashed line in the accent colour, named by its
// kind and its size — and its tag carries what the terminal lets a trader do
// to it: cancel it (twice, as a position's close asks twice) and set or move
// its stop and target. The stops are lines of their own, dashed in the
// colours a position's are, and dragging one sends the modify when it is put
// down.
//
// The book is read with every follow (mt5_follow.go), so an order placed in
// the terminal itself is drawn here too.

// mt5OrderLevel is one pending order as the last frame drew it: the price of
// its line, and where its tag sits. The tag is laid out over the line, so the
// overlay reads what the painter wrote rather than mapping the price again.
type mt5OrderLevel struct {
	Order mt5trade.Order
	Y     float32
	Off   int // -1 above the pane, 1 below it, 0 drawn across it
}

// mt5OrderStopCarry is one of a waiting order's protective prices in the
// pointer's hand: where the pointer has it, and what the server holds, which
// is what putting it back where it was sends nothing for. Fresh is a line
// being drawn from nothing, which follows the pointer until a press stands
// it; the one taken off the chart is put down by letting go.
type mt5OrderStopCarry struct {
	Ticket int64
	Which  int
	Price  float64
	From   float64
	Symbol string
	Fresh  bool

	// PressY is where the pane was pressed to take the line, and Moved is
	// that press become a drag: a line already on the chart is the pointer's
	// only once the button has been held and has travelled grabSlop.
	PressY float32
	Moved  bool
}

// mt5OrdersOf is every pending order of the chart's market, highest price
// first: the list reads down the chart, and a chart that reorders itself
// between two refreshes is not one a trader can reach into.
func (a *application) mt5OrdersOf() []mt5trade.Order {
	code, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return nil
	}
	s := a.mt5View()
	out := make([]mt5trade.Order, 0, len(s.Orders))
	for _, o := range s.Orders {
		if o.Symbol == code && o.Price > 0 {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Price != out[j].Price {
			return out[i].Price > out[j].Price
		}
		return out[i].Ticket < out[j].Ticket
	})
	return out
}

// mt5OrderKindShort is an order's kind in the room a tag gives it.
func mt5OrderKindShort(k mt5trade.Kind) string {
	switch k {
	case mt5trade.Limit:
		return lang.T("限价")
	case mt5trade.Stop:
		return lang.T("止损单")
	case mt5trade.StopLim:
		return lang.T("止损限价")
	}
	return lang.T("市价")
}

// mt5OrderByTicket is the waiting order a ticket names, as the last read
// brought it.
func (a *application) mt5OrderByTicket(ticket int64) (mt5trade.Order, bool) {
	for _, o := range a.mt5OrdersOf() {
		if o.Ticket == ticket {
			return o, true
		}
	}
	return mt5trade.Order{}, false
}

// mt5OrderArmCancel is the tag's ✕: the first press arms it, and the second
// takes the order off the book. An order is not undone by another press the
// way a position is, so it asks twice — and the arm goes when the pointer
// leaves the tag or after a few seconds, like a pill's.
func (a *application) mt5OrderArmCancel(o mt5trade.Order) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	if s.OrderArm == o.Ticket {
		s.OrderArm = 0
		a.mt5CancelOrder(o)
		return
	}
	s.OrderArm, s.OrderArmAt = o.Ticket, time.Now()
}

// mt5OrderDisarm puts an armed ✕ back: the pointer left it.
func (a *application) mt5OrderDisarm() { a.mt5View().OrderArm = 0 }

// mt5OrderStops are o's protective prices as the chart shows them, in the same
// prices a line put down on it is sent as: a short's stop and target are
// reached by the ask, which is a spread above the bid the chart draws, so what
// the terminal holds comes back a spread and what it is given goes up a
// spread. A long's are reached by the bid and pass through untouched.
func mt5OrderStops(sp mt5trade.Spec, o mt5trade.Order) (float64, float64) {
	return mt5SideChartPrice(sp, o.Side, o.SL), mt5SideChartPrice(sp, o.Side, o.TP)
}

// mt5OrderStopsWire is the pair the server is told for a stop and target drawn
// at these chart prices: the mirror of mt5OrderStops, and the only place a
// line's price is turned back into the price the terminal holds.
func mt5OrderStopsWire(sp mt5trade.Spec, side mt5trade.Side, sl, tp float64) (float64, float64) {
	return mt5SideServerPrice(sp, side, sl), mt5SideServerPrice(sp, side, tp)
}

// mt5OrderStopStart takes one of an order's protective prices in the
// pointer's hand: the one the server holds is taken where it stands, and one
// it does not carry is drawn from a price the chart can show. Pressing the
// chip again puts the line down without sending.
func (a *application) mt5OrderStopStart(o mt5trade.Order, which int) {
	s := a.mt5View()
	if s.OrderCarry != nil && s.OrderCarry.Ticket == o.Ticket && s.OrderCarry.Which == which {
		s.OrderCarry = nil
		return
	}
	sl, tp := mt5OrderStops(s.Spec, o)
	held := sl
	if which == mt5StopTP {
		held = tp
	}
	if held <= 0 {
		held = a.mt5OrderStopStartPrice(o, which)
		if held <= 0 {
			return
		}
		s.OrderCarry = &mt5OrderStopCarry{Ticket: o.Ticket, Which: which, Price: held, Symbol: o.Symbol, Fresh: true}
		return
	}
	s.OrderCarry = &mt5OrderStopCarry{Ticket: o.Ticket, Which: which, Price: held, From: held, Symbol: o.Symbol}
}

// mt5OrderStopStartPrice is where a protective price the order does not carry
// is first put: a share of what the chart shows away from the order's own
// price, on the side it belongs, and never nearer than the market's minimum.
func (a *application) mt5OrderStopStartPrice(o mt5trade.Order, which int) float64 {
	sp := a.mt5View().Spec
	dist := a.mt5LineSpan(sp.Bid) * mt5LineStartSpan
	if least := sp.Points(sp.StopsLevel) * 2; least > dist {
		dist = least
	}
	// A line is put down against the price the chart shows, not the one the
	// server waits at: a buy's entry is a spread over the bid it is drawn on.
	entry := mt5SideChartPrice(sp, o.Side, o.Price)
	if dist <= 0 || entry <= 0 {
		return 0
	}
	dir := direction(o.Side)
	if which == mt5StopSL {
		return mt5LinePrice(sp, entry-dir*dist)
	}
	return mt5LinePrice(sp, entry+dir*dist*mt5LineStartRR)
}

// mt5OrderStopClear sends a modify that takes one of the two away: nought is
// how the server reads "none".
func (a *application) mt5OrderStopClear(o mt5trade.Order, which int) {
	s := a.mt5View()
	sl, tp := mt5OrderStops(s.Spec, o)
	if which == mt5StopSL {
		sl = 0
	} else {
		tp = 0
	}
	sl, tp = mt5OrderStopsWire(s.Spec, o.Side, sl, tp)
	if why := a.mt5OrderStopRefusal(o, sl, tp); why != "" {
		s.Message = why
		return
	}
	a.mt5SendOrderStops(o, sl, tp)
}

// mt5OrderStopRefusal says why the server would not take these protective
// prices for o, "" when it would: on the side the order's own price needs,
// and far enough from that price.
func (a *application) mt5OrderStopRefusal(o mt5trade.Order, sl, tp float64) string {
	s := a.mt5View()
	if err := mt5StopsSide(o.Side, o.Price, sl, tp); err != nil {
		return mt5ErrorText(err)
	}
	if err := mt5CheckStops(s.Spec, o.Side, o.Price, sl, tp); err != nil {
		return mt5ErrorText(err)
	}
	return ""
}

// mt5OrderStopCommit puts the carried line down and sends the modify. A line
// put back where it was sends nothing: a round trip that changes nothing is
// one that can still fail.
func (a *application) mt5OrderStopCommit() {
	s := a.mt5View()
	c := s.OrderCarry
	if c == nil {
		return
	}
	s.OrderCarry = nil
	o, ok := a.mt5OrderByTicket(c.Ticket)
	if !ok {
		s.Message = lang.T("这张挂单已经不在了")
		return
	}
	price := mt5LinePrice(s.Spec, c.Price)
	if price <= 0 {
		return
	}
	if !c.Fresh && math.Abs(price-c.From) <= s.Spec.Point*0.5 {
		return // put back where it was
	}
	// The carried price is a line on the chart; the pair the server is told is
	// that line on the side it acts on, so the stop it holds is the one that
	// takes the order out where it was drawn.
	sl, tp := mt5OrderStops(s.Spec, o)
	if c.Which == mt5StopSL {
		sl = price
	} else {
		tp = price
	}
	sl, tp = mt5OrderStopsWire(s.Spec, o.Side, sl, tp)
	if why := a.mt5OrderStopRefusal(o, sl, tp); why != "" {
		s.Message = why
		return
	}
	a.mt5SendOrderStops(o, sl, tp)
}

// mt5SendOrderStops sends a waiting order's protective prices and says in the
// panel what came of it. A panic must not be the end of the window, and
// Writing must come back or the panel is shut for good.
func (a *application) mt5SendOrderStops(o mt5trade.Order, sl, tp float64) {
	s := a.mt5View()
	digits := s.Spec.Digits
	s.Writing = true
	s.Message = lang.F("正在改 #%d 的止损止盈…", o.Ticket)
	a.repaint()
	c := a.mt5Client()
	target := o
	msg := lang.F("已改 #%d：止损 %s，止盈 %s", o.Ticket, mt5StopText(sl, digits), mt5StopText(tp, digits))
	a.spawn(func() {
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 modify order", r)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("改挂单的止损止盈时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer c.Disconnect()
		if _, err := c.ModifyOrder(ctx, target, 0, sl, tp); err != nil {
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

// mt5OrderStopInput takes the pointer for a waiting order's protective lines,
// before the lines of a position and the pair drawn for the next order. A line
// already on the chart is moved by a drag — the press lands within reach, the
// pointer travels grabSlop, and the release sends the modify — so a press that
// never moves reads the line and changes nothing. One drawn from nothing
// follows the pointer until a press stands it. It reports whether it took the
// event.
func (a *application) mt5OrderStopInput(ev ui.PointerEvent, inPlot bool) bool {
	s := a.mt5View()
	if !a.mt5ChartVisible() || !a.mapReady() {
		return false
	}
	m := a.mapper()
	if c := s.OrderCarry; c != nil {
		switch ev.Kind {
		case ui.PointerMove:
			// A line being drawn follows the pointer with no button held; a
			// stop at rest waits for the button to be held and to travel.
			if !c.Fresh && !c.Moved {
				if math.Abs(float64(ev.Y-c.PressY)) <= grabSlop {
					return true
				}
				c.Moved = true
			}
			yy := max(float32(0), min(ev.Y, a.plotH))
			if price := mt5LinePrice(s.Spec, m.sc.at(yy, m.ax)); price > 0 {
				c.Price = price
			}
			return true
		case ui.PointerPress:
			if ev.Button != 0 {
				return false
			}
			// A line being drawn is stood by this press; one already on the
			// chart is armed again, since its release never arrived or the
			// send it ended in was refused.
			if c.Fresh {
				a.mt5OrderStopCommit()
			} else {
				c.Moved = false
				c.PressY = ev.Y
			}
			return true
		case ui.PointerRelease:
			if c.Fresh {
				// A line drawn from nothing had no place of its own: a press
				// stands it, not a release.
				return true
			}
			// Letting go of a line dragged away from where it was taken from
			// sends the modify; one let go of where it was taken from was
			// never moved, and a round trip that changes nothing can still
			// fail.
			if c.Price != c.From {
				a.mt5OrderStopCommit()
			} else {
				s.OrderCarry = nil
			}
			return true
		}
		return false
	}
	if ev.Kind != ui.PointerPress || ev.Button != 0 || !inPlot {
		return false
	}
	// One line in one hand: what a position or the next order holds is not
	// taken while it is held.
	if s.StopCarry != nil || s.Reduce.Carry != nil || s.PendLine != nil ||
		(s.Line != nil && s.Line.inHand()) {
		return false
	}
	for _, lv := range s.OrderLevels {
		o := lv.Order
		sl, tp := mt5OrderStops(s.Spec, o)
		for _, w := range []struct {
			which int
			price float64
		}{{mt5StopSL, sl}, {mt5StopTP, tp}} {
			if w.price <= 0 {
				continue
			}
			yy := max(float32(0), min(m.y(w.price), a.plotH))
			if math.Abs(float64(yy-ev.Y)) > hitTolerance {
				continue
			}
			s.OrderCarry = &mt5OrderStopCarry{
				Ticket: o.Ticket, Which: w.which, Price: w.price, From: w.price, Symbol: o.Symbol,
				PressY: ev.Y,
			}
			return true
		}
	}
	return false
}

// drawMT5Orders paints a dashed line at each waiting order's price, and the
// stop and target the server holds for it in the colours a position's are. A
// line being carried is solid. A price the pane does not show is not drawn at
// all: an order far from the screen has no line to lay over the candles, and
// its tag says where it is.
func (a *application) drawMT5Orders(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	if !a.mt5ChartVisible() {
		if a.cell == a.activeCell() {
			s.OrderLevels = nil
		}
		return
	}
	orders := a.mt5OrdersOf()
	levels := make([]mt5OrderLevel, 0, len(orders))
	paint := func(price float64, col mygostyle.Color, pattern string) (float32, bool) {
		yy := y(price)
		if math.IsNaN(float64(yy)) || math.IsInf(float64(yy), 0) {
			return 0, false
		}
		switch {
		case yy < plot.Y:
			return 0, false
		case yy > plot.Y+plot.H:
			return 0, false
		}
		if !s.HideLines {
			dash(p, plot.X, yy, plot.X+plot.W, yy, 1, col, pattern)
		}
		return yy, true
	}
	for _, o := range orders {
		lv := mt5OrderLevel{Order: o}
		yy, shown := paint(o.Price, k.accent, "")
		if !shown {
			lv.Off = 1
			if y(o.Price) < plot.Y {
				lv.Off = -1
			}
			levels = append(levels, lv)
			continue
		}
		lv.Y = a.mt5TagTop(yy - a.bounds.Y - 10)
		sl, tp := mt5OrderStops(s.Spec, o)
		slCarried, tpCarried := false, false
		if c := s.OrderCarry; c != nil && c.Ticket == o.Ticket {
			if c.Which == mt5StopSL {
				sl, slCarried = c.Price, true
			} else {
				tp, tpCarried = c.Price, true
			}
		}
		if sl > 0 {
			pattern := "dashed"
			if slCarried {
				pattern = "solid"
			}
			paint(sl, k.down, pattern)
		}
		if tp > 0 {
			pattern := "dashed"
			if tpCarried {
				pattern = "solid"
			}
			paint(tp, k.up, pattern)
		}
		levels = append(levels, lv)
	}
	s.OrderLevels = levels
}

// mt5OrdersOverlay is what each waiting order says and what can be done with
// it: its side, kind, size and price, the ✕ that cancels it in two presses,
// and the two protective prices, set or moved by the chips under it. The tag
// lets the pointer through to the line it names; its buttons take their own
// presses.
func (a *application) mt5OrdersOverlay(t *ui.Theme, k palette) {
	s := a.mt5View()
	if !a.mt5ChartVisible() || s.HideLines || len(s.OrderLevels) == 0 {
		return
	}
	used := append([]float32{}, s.TagYs...)
	// An order's tag is two rows tall: it steps aside by its whole height,
	// and reserves all of it, so the tag drawn after it cannot cover its
	// stop and target — a button under another tag is a button nobody can
	// press.
	placeOrder := func(y float32) float32 {
		for _, previous := range used {
			if math.Abs(float64(y-previous)) < 54 {
				y = previous + 54
			}
		}
		used = append(used, y, y+26, y+52)
		return y
	}
	blocked := a.mt5WriteBlocked()
	armedNow := int64(0)
	for _, lv := range s.OrderLevels {
		if lv.Off != 0 || lv.Order.Price <= 0 {
			continue
		}
		o := lv.Order
		y := min(placeOrder(lv.Y), max(a.plotH-58, 0))
		s.TagYs = append(s.TagYs, y, y+26, y+52)

		side, sideCol := lang.T("买"), k.up
		if o.Side == mt5trade.Sell {
			side, sideCol = lang.T("卖"), k.down
		}
		armed := s.OrderArm == o.Ticket
		if armed {
			armedNow = o.Ticket
		}
		tag := ui.Column().Key(fmt.Sprintf("mt5-order-%d", o.Ticket)).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(axisW+8), mygostyle.Top(y), mygostyle.Padding(4, 6), mygostyle.Gap(3), mygostyle.Radius(4), mygostyle.Background(k.field), mygostyle.BorderWidth(1), mygostyle.BorderColor(k.accent.Alpha(0.65))).
			Label(lang.F("#%d %s %s %s @ %s", o.Ticket, side, mt5OrderKindShort(o.Kind),
				mt5Num(o.Volume), mt5PriceText(o.Price, s.Spec.Digits)))
		tag.OnHover(func(in bool) {
			switch {
			case in:
				s.OrderTagOn = o.Ticket
			case s.OrderTagOn == o.Ticket:
				s.OrderTagOn = 0
			}
			a.repaint()
		})
		tag.Children(func() {
			row := ui.Row().Style(mygostyle.Gap(5), mygostyle.Align(mygostyle.Center))
			row.Children(func() {
				fixedText(span(side, 10.5, sideCol, 650))
				fixedText(span(mt5OrderKindShort(o.Kind), 10.5, k.accent, 650))
				fixedText(span(mt5Num(o.Volume), 10.5, t.Text, 400))
				fixedText(span(mt5PriceText(o.Price, s.Spec.Digits), 11, t.Text, 400))
				fixedText(span(lang.F("#%d", o.Ticket), 10, t.TextMuted, 400))
				tip := lang.F("撤单 #%d（点两次）", o.Ticket)
				if armed {
					tip = lang.F("再点一次：撤单 #%d", o.Ticket)
				}
				if blocked != "" {
					tip = blocked
				}
				b := mt5PillButton(k, fmt.Sprintf("mt5-order-cancel-%d", o.Ticket), tip,
					clearIcon, k.down, armed, blocked != "")
				b.OnClick(func() {
					defer a.publishUI()
					target := o
					a.mt5OrderArmCancel(target)
				})
			})
			ui.Row().Style(mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).Children(func() {
				a.mt5OrderStopChip(t, k, o, mt5StopSL)
				a.mt5OrderStopChip(t, k, o, mt5StopTP)
			})
		})
		if armed && s.OrderTagOn != o.Ticket && s.OrderCarry == nil {
			// The pointer left the tag: an arm that outlived it would fire on
			// a button nobody is looking at.
			a.mt5OrderDisarm()
		}
	}
	if s.OrderArm != 0 && armedNow != s.OrderArm {
		// The order it was waiting on is gone from the book.
		a.mt5OrderDisarm()
	}
	if s.OrderArm != 0 && time.Since(s.OrderArmAt) > mt5ReduceArmedFor {
		a.mt5OrderDisarm()
	}
}

// mt5OrderStopChip is one of an order's protective prices: a switch that
// takes its line in the pointer's hand (or puts it down), the price it stands
// at, and the ✕ that sends it away.
func (a *application) mt5OrderStopChip(t *ui.Theme, k palette, o mt5trade.Order, which int) {
	s := a.mt5View()
	sl, tp := mt5OrderStops(s.Spec, o)
	price, col := sl, k.down
	name := lang.T("止损")
	if which == mt5StopTP {
		price, col = tp, k.up
		name = lang.T("止盈")
	}
	carrying := false
	if carry := s.OrderCarry; carry != nil && carry.Ticket == o.Ticket && carry.Which == which {
		carrying, price = true, carry.Price
	}
	text := name + " +"
	if price > 0 {
		text = lang.F("%s %s", name, mt5PriceText(price, s.Spec.Digits))
	}
	tip := lang.F("画一条%s线：点一下图表放下", name)
	if price > 0 {
		tip = lang.F("按住%s线拖动，松手落定；✕ 清掉", name)
	}
	b := ui.ButtonBase().Key(fmt.Sprintf("mt5-order-stop-%d-%s", o.Ticket, mt5StopName(which))).Style(mygostyle.Height(18), mygostyle.PaddingX(5), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.Cursor(mygostyle.CursorPointer)).
		Label(tip).Tooltip(tip).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(col.Alpha(0.45)))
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
		target, w := o, which
		a.mt5OrderStopStart(target, w)
	})
	if price > 0 {
		x := mt5PillButton(k,
			fmt.Sprintf("mt5-order-stop-off-%d-%s", o.Ticket, mt5StopName(which)),
			lang.F("清掉%s", name), clearIcon, k.down, false, false)
		x.OnClick(func() {
			defer a.publishUI()
			target, w := o, which
			a.mt5OrderStopClear(target, w)
		})
	}
}
