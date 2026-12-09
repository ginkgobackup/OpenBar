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

// mt5StopEntryRoom is how far, in pixels, the entry for a stop a position does
// not carry is put from the price line: three pill heights, so that the entry
// cannot be read as part of the pill it belongs to.
const mt5StopEntryRoom = 66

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
// pointer for as long as the button is held, and letting go puts it down: the
// drag is the whole gesture, and nothing goes to the server while the line is
// still in hand, since a line under the pointer is not yet the price meant.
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
			s.StopLevels, s.Ghosts = nil, nil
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
	// The stops a position does not carry: where each would start is drawn as
	// a faint line, so that the press that begins one lands on a price rather
	// than on the chart. They are drawn at rest, not while a pill is hovered:
	// a handle that only appears under a pointer that is somewhere else is a
	// handle nobody can reach.
	ghosts := make([]mt5PosStop, 0, 2)
	if code, ok := mt5SymbolOf(a.symbol); ok {
		for _, pos := range a.mt5Positions() {
			if pos.Symbol != code {
				continue
			}
			for _, w := range [...]struct {
				which int
				price float64
			}{{mt5StopSL, pos.SL}, {mt5StopTP, pos.TP}} {
				if w.price > 0 {
					continue // a stop it carries is a line of its own
				}
				price := a.mt5StopStartPrice(pos, w.which)
				if price <= 0 {
					continue
				}
				yy := y(price)
				if math.IsNaN(float64(yy)) || math.IsInf(float64(yy), 0) {
					continue
				}
				col := k.down
				if w.which == mt5StopTP {
					col = k.up
				}
				dash(p, plot.X, yy, plot.X+plot.W, yy, 1, col.Alpha(0.4), "dashed")
				ghost := mt5PosStop{
					Key: fmt.Sprintf("mt5-stop-entry-%d-%d", pos.Ticket, w.which), Ticket: pos.Ticket,
					Which: w.which, Price: price, Pos: pos,
				}
				ghost.Y = max(float32(48), min(yy-a.bounds.Y-11, a.plotH-230))
				ghosts = append(ghosts, ghost)
			}
		}
	}
	s.Ghosts = ghosts
	s.StopLevels = levels
}

// mt5PosStopsOverlay is what each stop says: a grip, which stop it is, and the
// price it acts at. The tag is the handle — a press on it takes the line, as a
// press on the line does — and its ✕ takes the stop off the server, which used
// to mean taking the line in hand and then pressing another button.
func (a *application) mt5PosStopsOverlay(c *ui.Context, t *ui.Theme, k palette) {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	// A tag steps aside from a position's, so that it never prints over the
	// buttons that shut the position.
	used := append([]float32{}, s.TagYs...)
	place := func(y float32) float32 {
		for _, previous := range used {
			if math.Abs(float64(y-previous)) < 25 {
				y = previous + 26
			}
		}
		used = append(used, y)
		// Kept for what is drawn after these: the entries for the stops a
		// position does not carry step aside from a stop's rather than
		// printing over it.
		s.TagYs = append(s.TagYs, y)
		return y
	}
	for i := range s.StopLevels {
		lv := s.StopLevels[i]
		if lv.Price <= 0 {
			continue
		}
		col := k.down
		if lv.Which == mt5StopTP {
			col = k.up
		}
		carried := s.StopCarry != nil && s.StopCarry.Ticket == lv.Ticket && s.StopCarry.Which == lv.Which
		tip := lang.T("按住标签拖动这条线，松开落定")
		hint, ink := "", col
		if carried {
			// A line in hand says what letting go does, and says so in red
			// where the server would refuse the price it is at: the refusal
			// is read before the release, not after it.
			hint = lang.T("松开落定，Esc 放弃")
			if why := a.mt5StopRefusal(lv.Pos, lv.Which, lv.Price); why != "" {
				hint, tip, ink = lang.T("这里不能放"), why, k.down
			}
		}
		// The tag keeps where it was put: one stepped aside from a pill sits
		// where it is drawn, not where its line is.
		lv.Y = place(lv.Y)
		s.StopLevels[i].Y = lv.Y
		row := ui.Row(c.Key(lv.Key)).Absolute().Right(axisW+8).Top(lv.Y).Height(19).
			Padding(0, 6).Gap(5).AlignItems(ui.Center).Radius(4).Background(k.field).
			Border(1, col.Alpha(0.45)).Cursor(ui.CursorPointer).Tooltip(tip).
			// The name says whose stop it is, and which: the tag itself has
			// room for two letters and a price.
			Label(lang.F("%s #%d %s", mt5StopName(lv.Which), lv.Ticket, mt5PriceText(lv.Price, s.Spec.Digits)))
		hover := row.Hovered()
		if hover {
			row.Background(k.chip)
		}
		// The tag is the handle: a press takes the line, and the pointer's
		// letting go puts it down. A press on the ✕ is not a press on the
		// tag — the stop is taken off the server, not moved.
		take := row.Pressed() && !carried
		row.Children(func() {
			ui.Icon(c, gripIcon).Size(9, 9).TextColor(col.Alpha(0.5))
			fixedText(c, span(mt5StopShort(lv.Which), 10.5, col, 650))
			fixedText(c, span(mt5PriceText(lv.Price, s.Spec.Digits), 11, t.Text, 400))
			if hint != "" {
				fixedText(c, span(hint, 10.5, ink, 600))
			}
			if hover && !carried {
				b := mt5PillButton(c, k, lv.Key+"-off",
					lang.F("把 #%d 的%s从服务器上删掉", lv.Ticket, mt5StopName(lv.Which)),
					clearIcon, k.down, false, !a.mt5CanWrite())
				if b.Pressed() {
					take = false
				}
				if b.Clicked() {
					target, which := lv.Pos, lv.Which
					a.afterBuild(func() { a.mt5StopRemoveAt(target, which) })
				}
			}
		})
		if take {
			target, which := lv.Pos, lv.Which
			a.afterBuild(func() { a.mt5StopStart(target, which) })
		}
	}
	// The entries for the stops these positions do not carry, at the price
	// each would start at: a dashed tag on a dashed line, drawn where the
	// stop will be rather than in a row of buttons somewhere else, and drawn
	// whether or not the pointer is anywhere near it — this is the handle for
	// a stop the position does not have, so it has to be on the chart.
	for i := range s.Ghosts {
		gv := s.Ghosts[i]
		if gv.Price <= 0 {
			continue
		}
		col := k.down
		if gv.Which == mt5StopTP {
			col = k.up
		}
		name := mt5StopName(gv.Which)
		key := fmt.Sprintf("mt5-stop-entry-%d-%d", gv.Ticket, gv.Which)
		gv.Y = place(gv.Y)
		s.Ghosts[i].Y = gv.Y
		row := ui.Row(c.Key(key)).Absolute().Right(axisW+8).Top(gv.Y).Height(19).
			Padding(0, 6).Gap(5).AlignItems(ui.Center).Radius(4).Background(k.field).
			Border(1, col.Alpha(0.45)).BorderStyle(ui.BorderDashed).Cursor(ui.CursorPointer).
			Label(lang.F("+ %s %s", name, mt5PriceText(gv.Price, s.Spec.Digits))).
			Tooltip(lang.F("按住拖动，把%s放到想要的价格；松开落定", name))
		if row.Hovered() {
			row.Background(k.chip)
		}
		row.Children(func() {
			fixedText(c, span("+", 11, col, 650))
			fixedText(c, span(name, 10.5, col, 600))
			fixedText(c, span(mt5PriceText(gv.Price, s.Spec.Digits), 10.5, t.TextMuted, 400))
		})
		if row.Pressed() {
			target, which := gv.Pos, gv.Which
			a.afterBuild(func() { a.mt5StopStart(target, which) })
		}
	}
}

// mt5StopShort is a stop's name in the width a tag has for it: the two letters
// every terminal prints on a chart.
func mt5StopShort(which int) string {
	if which == mt5StopSL {
		return "SL"
	}
	return "TP"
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
		// Letting go of the button puts the line down: a drag is the whole
		// gesture, so what is sent is where the pointer left it. A line put
		// down where it already stands sends nothing — the round trip would
		// change nothing and could still fail — and a press that never moved
		// is put back the same way.
		if s.StopCarry == nil {
			return false
		}
		a.mt5StopCommit()
		return true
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

// mt5StopStart takes one of a position's protective prices in the pointer's
// hand, from the tag drawn for it: a stop it already carries is taken where it
// stands, and one it does not carry is drawn from a price the chart can show
// and the server would accept. Nothing is sent until the pointer lets go.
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
	span := a.mt5LineSpan(s.Spec.Bid)
	dist := span * mt5LineStartSpan
	// The entry is a tag on the chart, and one that opens within a couple of
	// pills of the price line cannot be told from the pill: keep three of them
	// between, whatever share of the view 12% comes to.
	if a.mapReady() {
		if m := a.mapper(); m.h > 0 {
			dist = max(dist, span*mt5StopEntryRoom/float64(m.h))
		}
	}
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

// mt5SendStops sends a position's stops and says in the panel what came of
// it; okMsg is what the panel says when the server took them. A panic must
// not be the end of the window, and Writing must come back or the panel is
// shut for good.
func (a *application) mt5SendStops(target mt5trade.Position, sl, tp float64, okMsg string) {
	s := a.mt5View()
	s.Writing = true
	s.Message = lang.T("正在设置止损止盈…")
	client := a.mt5Client()
	a.spawn(func() {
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
	})
}

// mt5StopRemoveAt takes one of a position's protective prices off the server
// and leaves the other as it was. The tag's ✕ is the only way to it now: a
// stop used to be removed by taking its line in hand and pressing another
// button, which is two presses and a guess about which line is held.
func (a *application) mt5StopRemoveAt(p mt5trade.Position, which int) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	sl, tp := p.SL, p.TP
	if which == mt5StopSL {
		if sl <= 0 {
			return // nothing on the server to remove
		}
		sl = 0
	} else {
		if tp <= 0 {
			return
		}
		tp = 0
	}
	a.mt5SendStops(p, sl, tp, lang.F("已取消 #%d 的%s", p.Ticket, mt5StopName(which)))
}
