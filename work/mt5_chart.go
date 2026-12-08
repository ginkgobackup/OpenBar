package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5Level is one open position drawn on the chart: the price it was opened
// at, and where its tag sits. A hedging account holds several in one market
// at once, so each carries its ticket: which of them a close shuts is the
// whole of what a trader is choosing.
type mt5Level struct {
	Key    string
	Ticket int64
	Price  float64
	Y      float32
	Pos    mt5trade.Position

	// Off is where the line is when the price it sits at is not on the
	// chart: -1 above the pane, 1 below it, 0 drawn across it. A position
	// opened far from the price on screen has no line to show, and its tag
	// says which way it lies rather than leaving a tag with nothing under it.
	Off int

	// Revision is when the positions were read, so that a tag is never drawn
	// where a line no longer is.
	Revision int64
}

// mt5TagHolds is whether a tag may be drawn for a level. The tags are laid
// out from the lines as the last frame drew them, and the panel re-reads the
// terminal on its own every second: a read that lands between two frames must
// not cost the tags a frame. What the gate is for is a position that is gone
// — closed, or the panel bound to another terminal — so it asks that, and
// nothing else. A gate on the read's own timestamp blanked every tag once a
// second, which is a tag nobody can read or click.
func (a *application) mt5TagHolds(lv mt5Level) bool {
	if lv.Price <= 0 {
		return false
	}
	for _, p := range a.mt5Positions() {
		if p.Ticket == lv.Ticket {
			return p.Symbol == lv.Pos.Symbol && p.PriceOpen > 0
		}
	}
	return false
}

// mt5ChartVisible is whether this chart is one the MT5 panel trades: the
// panel is on, this is the cell it belongs to, and the market is the
// terminal's. Nothing is drawn anywhere else: an exchange's chart has no MT5
// positions, and a replay's bars are not the terminal's.
func (a *application) mt5ChartVisible() bool {
	s := a.mt5View()
	if !s.On || a.cell != a.activeCell() || a.replay.active || a.replay.picking {
		return false
	}
	_, ok := mt5SymbolOf(a.symbol)
	return ok
}

// mt5Levels is every position of this chart's market, oldest ticket first,
// each at the price it was opened at.
func (a *application) mt5Levels() []mt5Level {
	code, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return nil
	}
	s := a.mt5View()
	out := make([]mt5Level, 0, len(s.Positions))
	for _, p := range a.mt5Positions() {
		// The panel reads positions for the market it was last refreshed
		// for: a chart switched since then must not draw another's.
		if p.Symbol != code || p.PriceOpen <= 0 {
			continue
		}
		out = append(out, mt5Level{
			Key: fmt.Sprintf("mt5-level-%d", p.Ticket), Ticket: p.Ticket,
			Price: p.PriceOpen, Pos: p, Revision: s.Updated.UnixNano(),
		})
	}
	return out
}

// drawMT5Positions draws a line at each open position's entry price, in the
// colour of its gain. It runs inside drawChart, in the very same frame and
// with the very same price->pixel map as the candles, so zooming or panning
// can never pull a line off its price.
func (a *application) drawMT5Positions(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	if !a.mt5ChartVisible() {
		if a.cell == a.activeCell() {
			s.Levels = nil
		}
		return
	}
	levels := a.mt5Levels()
	above, below := 0, 0
	for i := range levels {
		lv := &levels[i]
		yy := y(lv.Price)
		if math.IsNaN(float64(yy)) || math.IsInf(float64(yy), 0) {
			continue
		}
		col := k.move(lv.Pos.Profit)
		switch {
		case yy < plot.Y:
			// The entry price is above the chart: the line is pinned to the
			// top edge, so that every position has one, and its price is
			// written against the axis there. Several of them stack.
			lv.Off = -1
			edge := plot.Y + 2 + float32(above)*4
			above++
			dash(p, plot.X, edge, plot.X+plot.W, edge, 1, col, "dotted")
			mt5EdgeTag(p, plot, edge, mt5PriceText(lv.Price, s.Spec.Digits), col, k)
		case yy > plot.Y+plot.H:
			lv.Off = 1
			edge := plot.Y + plot.H - 2 - float32(below)*4
			below++
			dash(p, plot.X, edge, plot.X+plot.W, edge, 1, col, "dotted")
			mt5EdgeTag(p, plot, edge, mt5PriceText(lv.Price, s.Spec.Digits), col, k)
		default:
			lv.Off = 0
			dash(p, plot.X, yy, plot.X+plot.W, yy, 1, col, "dotted")
		}
		// The tag is an overlay, laid out against the window rather than the
		// plot: keep it on the line where it can, and inside the pane where
		// the line has scrolled out of sight.
		lv.Y = max(float32(48), min(yy-a.bounds.Y-11, a.plotH-230))
	}
	s.Levels = levels
	// The stops of the same positions, drawn in the same frame and with the
	// same map, so a stop is never off its price by a frame.
	a.drawMT5PosStops(p, plot, y, k)
	// And the lines that close a position when the price gets there, drawn
	// in the same frame and with the same map.
	a.drawMT5ReduceLines(p, plot, y, k)
}

// mt5EdgeTag paints the price of a line pinned to the chart's edge, right
// against the price axis, in the same frame and with the same mapping as the
// line: a number with no line under it would be a number to distrust.
func mt5EdgeTag(p *ui.Painter, plot ui.Rect, yy float32, text string, col ui.Color, k palette) {
	sp := span(text, 11.5, col, 600)
	tw, _ := p.MeasureText(0, sp)
	const padX, tagH = float32(7), float32(20)
	w := tw + 2*padX
	x := plot.X + plot.W - axisW - 8 - w
	p.Fill(ui.Rect{X: x - 1, Y: yy - tagH/2 - 1, W: w + 2, H: tagH + 2}, k.accent.Alpha(0.7), 5)
	p.Fill(ui.Rect{X: x, Y: yy - tagH/2, W: w, H: tagH}, k.field, 4)
	label(p, x+padX, yy, sp, alignStart)
}

// mt5SteadyText is a figure that changes with every tick, in a box that does
// not: it is given the width of the widest figure the chart is showing, so
// that a gain moving between -9.99 and -1000.00 cannot drag the row it sits
// in sideways. The tag is anchored to the price axis, so a row that grows and
// shrinks slides its ticket and its buttons out from under a pointer that is
// on one of them. The width is the widest of what is on the chart rather than
// the widest a figure could ever be: a box kept for a hundred million would
// hold a gap wider than the figures in it.
func mt5SteadyText(c *ui.Context, text string, width float32, size float32, weight int, col ui.Color) ui.Element {
	return ui.RichText(c, ui.Span{Text: text, Size: size, Weight: weight, Color: col, Features: "tnum"}).
		SingleLine().Shrink(0).Width(width)
}

// mt5Widest measures the widest of the strings a steady field will show, as
// the field draws them. Digits are of one width under tnum, so the longest
// string is the widest one.
func mt5Widest(c *ui.Context, texts []string, size float32, weight int) float32 {
	longest := ""
	for _, s := range texts {
		if len(s) > len(longest) {
			longest = s
		}
	}
	w, _ := c.MeasureText(0, ui.Span{Text: longest, Size: size, Weight: weight, Features: "tnum"})
	return float32(math.Ceil(float64(w))) + 1
}

// mt5DigitsOf is how many figures a value has before its point, so that room
// can be kept for one as large again.
func mt5DigitsOf(v float64) int {
	n := 1
	for v >= 10 {
		v /= 10
		n++
	}
	return n
}

// mt5PositionOverlay is the tag of each position on the chart: its ticket,
// side, size and gain, and the buttons that change it. The line itself is
// painted by drawMT5Positions; this only sits on it.
func (a *application) mt5PositionOverlay(c *ui.Context, t *ui.Theme, k palette) {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	// What each tag will say, gathered before any is drawn: the fields that
	// change with the market are given one width for all of them, so that a
	// tag keeps its place while its figures move.
	type tagText struct {
		lv     mt5Level
		picked mt5trade.Position
		side   string
		gain   string
		prices string
		arrow  string
		why    string
	}
	var tags []tagText
	for _, lv := range s.Levels {
		if !a.mt5TagHolds(lv) {
			continue
		}
		picked := lv.Pos
		side := lang.T("多")
		if picked.Side == mt5trade.Sell {
			side = lang.T("空")
		}
		// Every tag says the same things: where it was opened, where it
		// stands, and — when the entry price is off the chart, where its
		// line is pinned to the edge — which way it lies. The arrow is part
		// of the steady width: it comes and goes as the chart is panned,
		// and a row that changed width then would move every time the entry
		// price crossed the edge of the pane.
		arrow, why := "", ""
		switch {
		case lv.Off < 0:
			arrow, why = "▲", lang.T("开仓价在图表上方")
		case lv.Off > 0:
			arrow, why = "▼", lang.T("开仓价在图表下方")
		}
		tags = append(tags, tagText{
			lv: lv, picked: picked, side: side,
			gain:   mt5SignedMoney(picked.Profit, s.Account.Currency),
			prices: arrow + " " + mt5PriceText(picked.PriceOpen, s.Spec.Digits) + " → " + mt5PriceText(picked.PriceNow, s.Spec.Digits),
			arrow:  arrow, why: why,
		})
	}
	gains, prices := make([]string, len(tags)), make([]string, len(tags))
	for i := range tags {
		gains[i], prices[i] = tags[i].gain, tags[i].prices
	}
	// The box is kept for a gain as large as the account's equity, not merely
	// for the widest gain on the chart: a position's own gain crosses a power
	// of ten every so often, and the row would step each time it did. Equity
	// crosses one far more rarely, and a gain that outgrows the account is not
	// a figure to be sliding a row for.
	gains = append(gains, mt5SignedMoney(-(math.Pow(10, float64(mt5DigitsOf(s.Account.Equity)))-0.01),
		s.Account.Currency))
	// And for prices as large as the widest of the market's own, with the
	// arrow that only an off-chart position carries: a price crossing a power
	// of ten, or a line leaving the pane, must not move the row either.
	top := 0.0
	for i := range tags {
		top = max(top, tags[i].picked.PriceOpen, tags[i].picked.PriceNow)
	}
	if top > 0 {
		room := math.Pow(10, float64(mt5DigitsOf(top))) - math.Pow(10, -float64(max(s.Spec.Digits, 0)))
		prices = append(prices, "▼ "+mt5PriceText(room, s.Spec.Digits)+" → "+mt5PriceText(room, s.Spec.Digits))
	}
	gainW := mt5Widest(c, gains, 11, 400)
	priceW := mt5Widest(c, prices, 11, 400)

	used := []float32{}
	// Where the tags were put, for the ones drawn after these: a stop's tag
	// steps aside from a position's rather than printing over its buttons.
	s.TagYs = s.TagYs[:0]
	for _, tg := range tags {
		lv, picked := tg.lv, tg.picked
		y := lv.Y
		// Tags step aside from one another: several positions of one market
		// can sit within a few points of each other.
		for _, previous := range used {
			if math.Abs(float64(y-previous)) < 25 {
				y = previous + 26
			}
		}
		used = append(used, y)
		s.TagYs = append(s.TagYs, y)
		ui.Row(c.Key(lv.Key)).Absolute().Right(axisW+8).Top(y).Gap(4).AlignItems(ui.Center).
			Padding(3, 6).Radius(4).Background(k.field).Border(1, k.accent.Alpha(0.7)).
			Label(lang.F("#%d %s %s", picked.Ticket, tg.side, mt5Num(picked.Volume))).Children(func() {
			ui.Text(c, lang.F("#%d", picked.Ticket)).FontSize(11).FontFeatures("tnum").
				TextColor(t.TextMuted).Shrink(0).SingleLine()
			ui.Text(c, lang.F("%s %s", tg.side, mt5Num(picked.Volume))).FontSize(11).
				TextColor(t.Text).Shrink(0).SingleLine()
			mt5SteadyText(c, tg.gain, gainW, 11, 400, k.move(picked.Profit))
			mt5SteadyText(c, tg.prices, priceW, 11, 400, t.TextMuted).Tooltip(tg.why)
			a.mt5StopLineButtons(c, t, k, picked, 22)
			b := ui.ButtonBase(c.Key(fmt.Sprintf("mt5-level-close-%d", picked.Ticket))).Height(22).PaddingX(7).
				Shrink(0).Center().Radius(4).Cursor(ui.CursorPointer).
				Label(lang.F("平仓 #%d", picked.Ticket)).Border(1, k.line).Disabled(!a.mt5CanWrite())
			if b.Hovered() {
				b.Background(k.hover)
			}
			if b.Children(func() {
				// The tag names the ticket it would shut, as the panel's rows
				// do: a close is never offered without saying which position
				// it closes.
				fixedText(c, ui.Span{Text: lang.F("平仓 #%d", picked.Ticket), Size: 11, Weight: 600, Color: t.Text})
			}).Clicked() {
				// The tag holds the position as it was read, so the ticket
				// sent is the one shown: a refresh between the click and the
				// send must not turn it into whichever position sits in that
				// slot now.
				a.afterBuild(func() { a.reviewMT5Close(picked) })
			}
		})
	}
	// The stops of the same positions, which are carried on the chart rather
	// than typed into the dialog.
	a.mt5PosStopsOverlay(c, t, k)
}
