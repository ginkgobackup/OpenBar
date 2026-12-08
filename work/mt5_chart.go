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

// mt5PositionOverlay is the tag of each position on the chart: its ticket,
// side, size and gain, and the buttons that change it. The line itself is
// painted by drawMT5Positions; this only sits on it.
func (a *application) mt5PositionOverlay(c *ui.Context, t *ui.Theme, k palette) {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	used := []float32{}
	for _, lv := range s.Levels {
		if lv.Price <= 0 || lv.Revision != s.Updated.UnixNano() {
			continue
		}
		picked := lv.Pos
		y := lv.Y
		// Tags step aside from one another: several positions of one market
		// can sit within a few points of each other.
		for _, previous := range used {
			if math.Abs(float64(y-previous)) < 25 {
				y = previous + 26
			}
		}
		used = append(used, y)
		side := lang.T("多")
		if picked.Side == mt5trade.Sell {
			side = lang.T("空")
		}
		ui.Row(c.Key(lv.Key)).Absolute().Right(axisW+8).Top(y).Gap(4).AlignItems(ui.Center).
			Padding(3, 6).Radius(4).Background(k.field).Border(1, k.accent.Alpha(0.7)).
			Label(lang.F("#%d %s %s", picked.Ticket, side, mt5Num(picked.Volume))).Children(func() {
			ui.Text(c, lang.F("#%d", picked.Ticket)).FontSize(11).FontFeatures("tnum").
				TextColor(t.TextMuted).Shrink(0).SingleLine()
			ui.Text(c, lang.F("%s %s", side, mt5Num(picked.Volume))).FontSize(11).
				TextColor(t.Text).Shrink(0).SingleLine()
			ui.Text(c, mt5SignedMoney(picked.Profit, s.Account.Currency)).FontSize(11).FontFeatures("tnum").
				TextColor(k.move(picked.Profit)).Shrink(0).SingleLine()
			// Every tag says the same things: where it was opened, where it
			// stands, and — when the entry price is off the chart, where its
			// line is pinned to the edge — which way it lies.
			arrow, why := "", ""
			switch {
			case lv.Off < 0:
				arrow, why = "▲", lang.T("开仓价在图表上方")
			case lv.Off > 0:
				arrow, why = "▼", lang.T("开仓价在图表下方")
			}
			ui.Text(c, arrow+" "+mt5PriceText(picked.PriceOpen, s.Spec.Digits)+" → "+
				mt5PriceText(picked.PriceNow, s.Spec.Digits)).FontSize(11).FontFeatures("tnum").
				TextColor(t.TextMuted).Shrink(0).SingleLine().Tooltip(why)
			a.mt5StopsButton(c, t, k, fmt.Sprintf("mt5-level-stops-%d", picked.Ticket), picked, 22)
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
}
