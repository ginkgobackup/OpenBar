package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// A position's protective prices, drawn where they act. A stop is the one
// thing about a position a trader moves while watching the price, and typing
// it into a box means looking away from the chart to do it. So each stop is a
// line on the chart, taken by a press and carried by the pointer until the
// next press puts it down — the same way the lines drawn for the next order
// are — and putting it down is what sends it to the server.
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

// mt5PosStop is one protective price of one position, as the chart draws it.
type mt5PosStop struct {
	Key    string
	Ticket int64
	Which  int
	Price  float64
	Pos    mt5trade.Position

	// Y is where the last frame drew it, which is what the tag sits on; Off
	// is where the line is when its price is not on the chart: -1 above the
	// pane, 1 below it, 0 drawn across it.
	Y   float32
	Off int
}

// mt5StopCarry is the protective price the pointer has taken. It follows the
// pointer with no button held until the next press puts it down, and putting
// it down is what sends it: nothing goes to the server while a line is still
// being carried, since a line under the pointer is not yet the price meant.
type mt5StopCarry struct {
	Ticket int64
	Which  int
	Price  float64 // where the pointer has it
	From   float64 // the price the server holds
	Symbol string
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
		for _, w := range []struct {
			which int
			price float64
		}{{mt5StopSL, p.SL}, {mt5StopTP, p.TP}} {
			price := w.price
			// The line in the pointer's hand is drawn at the price the
			// pointer has it — and drawn even where the position carries no
			// such stop yet, since it is being drawn for it.
			if c := s.StopCarry; c != nil && c.Ticket == p.Ticket && c.Which == w.which {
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

// mt5StopRefusal says why a protective price may not be sent for p, "" when
// it may: a stop must sit on the side its position needs and a stops level
// away from the quote the server would act on.
func (a *application) mt5StopRefusal(p mt5trade.Position, which int, price float64) string {
	s := a.mt5View()
	sl, tp := p.SL, p.TP
	if which == mt5StopSL {
		sl = price
	} else {
		tp = price
	}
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
// panning can never pull a line off its price. A stop whose price has left
// the pane is pinned to the edge it left by, so that it can still be found and
// carried back.
func (a *application) drawMT5PosStops(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	if !a.mt5ChartVisible() {
		if a.cell == a.activeCell() {
			s.StopLevels = nil
		}
		return
	}
	levels := a.mt5PosStops()
	above, below := 0, 0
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
		pattern := "dashed"
		if c := s.StopCarry; c != nil && c.Ticket == lv.Ticket && c.Which == lv.Which {
			pattern = "solid" // the line in hand is not one of the lines at rest
		}
		switch {
		case yy < plot.Y:
			lv.Off = -1
			edge := plot.Y + 2 + float32(above)*4
			above++
			dash(p, plot.X, edge, plot.X+plot.W, edge, 1, col, pattern)
			mt5EdgeTag(p, plot, edge, mt5PriceText(lv.Price, s.Spec.Digits), col, k)
		case yy > plot.Y+plot.H:
			lv.Off = 1
			edge := plot.Y + plot.H - 2 - float32(below)*4
			below++
			dash(p, plot.X, edge, plot.X+plot.W, edge, 1, col, pattern)
			mt5EdgeTag(p, plot, edge, mt5PriceText(lv.Price, s.Spec.Digits), col, k)
		default:
			lv.Off = 0
			dash(p, plot.X, yy, plot.X+plot.W, yy, 1, col, pattern)
		}
		// The tag is an overlay laid out against the window rather than the
		// plot: keep it on its line where it can, and inside the pane where
		// the line has scrolled out of sight.
		lv.Y = max(float32(48), min(yy-a.bounds.Y-11, a.plotH-230))
	}
	s.StopLevels = levels
}

// mt5PosStopsOverlay is what each stop says: which position it belongs to,
// which stop it is and the price it acts at. The tags sit on the lines they
// name and let the pointer through, so a press on a tag is a press on the line
// under it — a line nobody can take hold of is a line that cannot be moved.
func (a *application) mt5PosStopsOverlay(c *ui.Context, t *ui.Theme, k palette) {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	// A stop's tag steps aside from a position's, so that it never prints
	// over the buttons that shut the position.
	used := append([]float32{}, s.TagYs...)
	place := func(y float32) float32 {
		for _, previous := range used {
			if math.Abs(float64(y-previous)) < 25 {
				y = previous + 26
			}
		}
		used = append(used, y)
		// Kept for what is drawn after these: the reduce lines' tags step
		// aside from a stop's rather than printing over it.
		s.TagYs = append(s.TagYs, y)
		return y
	}
	for _, lv := range s.StopLevels {
		if lv.Price <= 0 {
			continue
		}
		col := k.down
		if lv.Which == mt5StopTP {
			col = k.up
		}
		carried := s.StopCarry != nil && s.StopCarry.Ticket == lv.Ticket && s.StopCarry.Which == lv.Which
		text := lang.F("%s #%d %s", mt5StopName(lv.Which), lv.Ticket, mt5PriceText(lv.Price, s.Spec.Digits))
		tip := lang.T("点一下跟随鼠标，再点一下放下并提交给服务器")
		hint, ink := "", col
		if carried {
			// A line in hand says what the next press does, and says so in
			// red where the server would refuse the price it is at: the
			// refusal is read before the press, not after it.
			hint = lang.T("再点一下放下并提交")
			if why := a.mt5StopRefusal(lv.Pos, lv.Which, lv.Price); why != "" {
				hint, tip, ink = lang.T("这里不能放"), why, k.down
			}
		}
		ui.Row(c.Key(lv.Key)).Absolute().Right(axisW+8).Top(place(lv.Y)).Gap(6).AlignItems(ui.Center).
			Padding(3, 6).Radius(4).Background(k.field).Border(1, col.Alpha(0.7)).
			IgnoreInput(true).Label(tip).Children(func() {
			fixedText(c, ui.Span{Text: text, Size: 11, Weight: 400, Color: t.Text, Features: "tnum"})
			if hint != "" {
				fixedText(c, ui.Span{Text: hint, Size: 11, Weight: 600, Color: ink})
			}
		})
	}
}

// mt5PosStopInput takes the pointer for the stops, before the lines drawn for
// the next order and before the chart pans. A press within reach of a stop
// takes it; from then on it follows the pointer until the next press puts it
// down and sends it. It reports whether it took the event.
func (a *application) mt5PosStopInput(ev ui.InputEvent, inPlot bool) bool {
	s := a.mt5View()
	if !a.mt5ChartVisible() || !a.mapReady() {
		return false
	}
	if a.mt5View().Reduce.Carry != nil {
		return false // one line in one hand
	}
	a.mt5StopStale() // a line whose position is gone is not there to be taken
	if s.StopCarry == nil && ev.Kind != ui.InputPointerDown {
		return false
	}
	// The lines drawn for the next order are the pointer's while they are
	// being placed or carried: two lines in one hand is no line in hand.
	if s.Line != nil && (s.Line.Placing || s.Line.Drag != mt5LineDragNone) {
		return false
	}
	m := a.mapper()
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 || !inPlot {
			return false
		}
		if s.StopCarry != nil {
			a.mt5StopCommit()
			return true
		}
		for _, lv := range s.StopLevels {
			// A stop whose price has left the pane is drawn pinned to the
			// edge it left by, and it is taken where it is drawn.
			yy := max(float32(0), min(m.y(lv.Price), a.plotH))
			if math.Abs(float64(yy-ev.Y)) <= hitTolerance {
				s.StopCarry = &mt5StopCarry{
					Ticket: lv.Ticket, Which: lv.Which, Price: lv.Price,
					From: lv.Price, Symbol: lv.Pos.Symbol,
				}
				return true
			}
		}
		return false
	case ui.InputPointerMove:
		if s.StopCarry == nil {
			return false
		}
		// A carried stop stays under the pointer whatever the buttons are
		// doing, and the pointer is held inside the pane so the line can
		// never be carried off the chart and lost.
		yy := max(float32(0), min(ev.Y, a.plotH))
		if price := mt5LinePrice(s.Spec, m.sc.at(yy, m.ax)); price > 0 {
			s.StopCarry.Price = price
		}
		return true
	case ui.InputPointerUp:
		// The press that took the line is over; the line stays with the
		// pointer until the next press puts it down.
		return s.StopCarry != nil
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
	s.StopCarry = nil
	var p mt5trade.Position
	found := false
	for _, q := range a.mt5Positions() {
		if q.Ticket == c.Ticket {
			p, found = q, true
			break
		}
	}
	if !found {
		s.Message = lang.T("这个持仓已经不在了")
		return
	}
	if math.Abs(c.Price-c.From) <= s.Spec.Point*0.5 {
		return // put back where it was
	}
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	if why := a.mt5StopRefusal(p, c.Which, c.Price); why != "" {
		s.Message = why
		return
	}
	sl, tp := p.SL, p.TP
	if c.Which == mt5StopSL {
		sl = c.Price
	} else {
		tp = c.Price
	}
	a.mt5SendStops(p, sl, tp, lang.F("已把 #%d 的%s改到 %s", p.Ticket, mt5StopName(c.Which),
		mt5PriceText(c.Price, s.Spec.Digits)))
}

// mt5StopStart puts one of a position's protective prices in the pointer's
// hand, from the position's own tag: a stop it already carries is taken where
// it stands, and one it does not carry is drawn from a price the chart can
// show and the server would accept. Nothing is sent until the next press puts
// the line down.
func (a *application) mt5StopStart(p mt5trade.Position, which int) {
	s := a.mt5View()
	if !a.mt5ChartVisible() || !a.mapReady() {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	if s.Line != nil && (s.Line.Placing || s.Line.Drag != mt5LineDragNone) {
		// Two lines in one hand is no line in hand.
		s.Message = lang.T("先点一下图表，把画线下单的线放下")
		return
	}
	from := p.SL
	if which == mt5StopTP {
		from = p.TP
	}
	price := from
	if price <= 0 {
		price = a.mt5StopStartPrice(p, which)
	}
	if price <= 0 {
		s.Message = lang.T("还没有行情报价，无法画线")
		return
	}
	s.StopCarry = &mt5StopCarry{
		Ticket: p.Ticket, Which: which, Price: price, From: from, Symbol: p.Symbol,
	}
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
	dist := a.mt5LineSpan(s.Spec.Bid) * mt5LineStartSpan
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
	a.mt5View().StopCarry = nil
}

// mt5StopRemove takes the carried stop off the server, so the position is left
// with the other one or with none. A stop the server does not hold has
// nothing to remove.
func (a *application) mt5StopRemove() {
	s := a.mt5View()
	c := s.StopCarry
	if c == nil {
		return
	}
	s.StopCarry = nil
	var p mt5trade.Position
	found := false
	for _, q := range a.mt5Positions() {
		if q.Ticket == c.Ticket {
			p, found = q, true
			break
		}
	}
	if !found {
		s.Message = lang.T("这个持仓已经不在了")
		return
	}
	if c.From <= 0 {
		return
	}
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	sl, tp := p.SL, p.TP
	if c.Which == mt5StopSL {
		sl = 0
	} else {
		tp = 0
	}
	a.mt5SendStops(p, sl, tp, lang.F("已取消 #%d 的%s", p.Ticket, mt5StopName(c.Which)))
}

// mt5SendStops sends a position's stops and says in the panel what came of
// it; okMsg is what the panel says when the server took them. As in
// confirmMT5Stops: a panic must not be the end of the window, and Writing must
// come back or the panel is shut for good.
func (a *application) mt5SendStops(target mt5trade.Position, sl, tp float64, okMsg string) {
	s := a.mt5View()
	s.Writing = true
	s.Message = lang.T("正在设置止损止盈…")
	client := a.mt5Client()
	go func() {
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
		a.refreshMT5(true)
	}()
}

// mt5StopLineButtons are a position's two protective prices on its own tag:
// one button each, so a stop and a target are moved apart rather than through
// a dialog that sets both at once. A press puts that line in the pointer's
// hand; while it is there the same slot offers letting it go and — where the
// server holds it — taking it off the server.
func (a *application) mt5StopLineButtons(c *ui.Context, t *ui.Theme, k palette, p mt5trade.Position, height float32) {
	s := a.mt5View()
	blocked := a.mt5WriteBlocked()
	for _, o := range []struct {
		which int
		name  string
		col   ui.Color
		from  float64
	}{
		{mt5StopSL, lang.T("止损"), k.down, p.SL},
		{mt5StopTP, lang.T("止盈"), k.up, p.TP},
	} {
		key := fmt.Sprintf("mt5-stop-btn-%d-%d", p.Ticket, o.which)
		carried := s.StopCarry != nil && s.StopCarry.Ticket == p.Ticket && s.StopCarry.Which == o.which
		if carried {
			// A line in hand is not a price yet: what is offered here is to
			// let it go, and — where the server holds one — to take it off.
			drop := ui.ButtonBase(c.Key(key+"-drop")).Height(height).PaddingX(7).Shrink(0).Center().Radius(4).
				Cursor(ui.CursorPointer).Label(lang.F("取消%s", o.name)).
				Tooltip(lang.T("放弃这次移动：不向服务器发送任何请求，线回到原来的位置")).
				Border(1, o.col.Alpha(0.6)).Background(o.col.Alpha(0.16))
			if drop.Hovered() {
				drop.Background(o.col.Alpha(0.28))
			}
			if drop.Children(func() {
				fixedText(c, ui.Span{Text: lang.F("取消%s", o.name), Size: 11, Weight: 600, Color: o.col})
			}).Clicked() {
				a.afterBuild(a.mt5StopDrop)
			}
			if o.from > 0 {
				rm := ui.ButtonBase(c.Key(key+"-remove")).Height(height).PaddingX(7).Shrink(0).Center().Radius(4).
					Cursor(ui.CursorPointer).Label(lang.F("移除%s", o.name)).
					Tooltip(lang.F("把 #%d 的%s从服务器上删掉", p.Ticket, o.name)).Border(1, k.line)
				if rm.Hovered() {
					rm.Background(k.hover)
				}
				if rm.Children(func() {
					fixedText(c, ui.Span{Text: lang.F("移除%s", o.name), Size: 11, Weight: 600, Color: t.Text})
				}).Clicked() {
					a.afterBuild(a.mt5StopRemove)
				}
			}
			continue
		}
		set := o.from > 0
		tip := lang.F("点一下，在图上画一条%s线跟着鼠标走；再点一下图表放下并提交给服务器", o.name)
		if set {
			tip = lang.F("点一下，这条%s线就跟着鼠标走；再点一下图表放下并提交给服务器", o.name)
		}
		if blocked != "" {
			tip = blocked
		}
		col, border := t.TextMuted, k.line
		if set {
			col, border = o.col, o.col.Alpha(0.45)
		}
		b := ui.ButtonBase(c.Key(key)).Height(height).PaddingX(7).Shrink(0).Center().Radius(4).
			Cursor(ui.CursorPointer).Label(lang.F("给 #%d 画%s线", p.Ticket, o.name)).
			Tooltip(tip).Border(1, border).Disabled(blocked != "")
		if b.Hovered() {
			b.Background(k.hover)
		} else if set {
			b.Background(o.col.Alpha(0.12))
		}
		if b.Children(func() {
			fixedText(c, ui.Span{Text: o.name, Size: 11, Weight: 600, Color: col})
		}).Clicked() {
			// p is a copy of the position as it was read, so the ticket
			// the line is drawn for is the one shown.
			picked, which := p, o.which
			a.afterBuild(func() { a.mt5StopStart(picked, which) })
		}
	}
}
