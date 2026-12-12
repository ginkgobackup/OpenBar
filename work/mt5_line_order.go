package main

import (
	"errors"
	"math"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// 画线下单: a long or short box drawn on an MT5 chart is an order waiting to
// be sent. It already says where to get in, where the stop is and where the
// target is, so the only thing left to choose is the size — and that is the
// panel's own, by its mode, so one number is not kept in two places.
//
// The kind of order follows from where the box's entry sits against the
// quote: at it, the order goes at market; beyond it, a stop order waits for
// price to come to it; short of it, a limit order does. A box is drawn where
// the trader means to trade, so an order that filled somewhere else would not
// be the one that was drawn.
//
// The chart is drawn in the bid, and the server does not trade in the bid
// alone: a buy is filled at the ask, and a sell's stop and target are reached
// by the ask. A line drawn on the chart would then be crossed a spread later
// than the server acts on it, so the spread is added to those prices — as the
// terminal's own panel does — and the confirmation says so.

// mt5LineSide is the side a box asks for: a long box buys, a short one sells.
func mt5LineSide(kind string) (mt5trade.Side, bool) {
	switch kind {
	case "long":
		return mt5trade.Buy, true
	case "short":
		return mt5trade.Sell, true
	}
	return "", false
}

// mt5LineSpread is how far the ask is from the bid, 0 where the terminal has
// not said or the two are one price.
func mt5LineSpread(sp mt5trade.Spec) float64 {
	spread := sp.Ask - sp.Bid
	if spread <= 0 {
		return 0
	}
	return spread
}

// mt5LinePrices is the box's prices as the server must be told them. A buy
// is filled at the ask, so its entry is a spread beyond the line the trader
// drew; a sell's stop and target are reached by the ask, so those are. What
// the chart shows is the bid, and the line on it is what is meant to be
// touched. A price of 0 is no price — a stop left empty stays empty rather
// than becoming the spread itself.
func mt5LinePrices(sp mt5trade.Spec, side mt5trade.Side, entry, sl, tp float64) (float64, float64, float64) {
	spread := mt5LineSpread(sp)
	if spread <= 0 {
		return entry, sl, tp
	}
	if side == mt5trade.Sell {
		if sl > 0 {
			sl += spread
		}
		if tp > 0 {
			tp += spread
		}
		return entry, sl, tp
	}
	if entry > 0 {
		entry += spread
	}
	return entry, sl, tp
}

// mt5ServerPrice is the price the server must be given for a protective price
// a trader put down at price on the chart. A long is closed at the bid the
// chart draws, so its line is the price meant; a short is closed at the ask, so
// its line has to be carried a spread higher to be reached where it stands —
// and to take the trader out there rather than a spread early. A price of 0 is
// no price and stays one.
func mt5ServerPrice(sp mt5trade.Spec, p mt5trade.Position, price float64) float64 {
	return mt5SideServerPrice(sp, p.Side, price)
}

// mt5ChartPrice is where a protective price the server holds is drawn: the
// reverse of mt5ServerPrice. A short's stop is held a spread above the line it
// was put down on, so reading that price back as a line would draw it a spread
// away from where it takes the position out — and a line taken from there and
// put down again would carry the stop a spread further every time. A long's is
// the bid the chart draws and needs nothing done to it.
func mt5ChartPrice(sp mt5trade.Spec, p mt5trade.Position, price float64) float64 {
	return mt5SideChartPrice(sp, p.Side, price)
}

// mt5SideServerPrice and mt5SideChartPrice are the same two rules for a price
// whose side is known without a position: a waiting order's stop is read from
// the terminal and put back for its own side, and an order is a side before it
// is ever a trade.
func mt5SideServerPrice(sp mt5trade.Spec, side mt5trade.Side, price float64) float64 {
	if price <= 0 {
		return 0
	}
	if side == mt5trade.Sell {
		return mt5LinePrice(sp, price+mt5LineSpread(sp))
	}
	return mt5LinePrice(sp, price)
}

func mt5SideChartPrice(sp mt5trade.Spec, side mt5trade.Side, price float64) float64 {
	if price <= 0 {
		return 0
	}
	if side == mt5trade.Sell {
		return mt5LinePrice(sp, price-mt5LineSpread(sp))
	}
	return price
}

// mt5ProfitAtChart is mt5ProfitAt for a price drawn on the chart. The chart
// draws the bid, and a short is closed at the ask — a spread above the line
// it was put down on — so what a short's line is worth is read at the price
// the server will act on, not at the one the line stands at. Read at the line
// the figure is a spread better than the terminal's own, on a stop and on a
// target alike, and the tag that is supposed to say what the line costs would
// quietly promise the spread back.
//
// A long's line is the price it acts at, and it is left exactly as it was
// drawn: a figure that only some sides of the book round would move by a
// penny of its own whenever the line moved.
func mt5ProfitAtChart(sp mt5trade.Spec, p mt5trade.Position, price float64) (float64, bool) {
	if p.Side != mt5trade.Sell {
		return mt5ProfitAt(sp, p, price)
	}
	return mt5ProfitAt(sp, p, mt5ServerPrice(sp, p, price))
}

// mt5LineOrderKind is the order a box's entry asks for: market where the entry
// sits within the spread of the quote, a stop order beyond it, a limit order
// short of it. entry is the price the server would fill at. False without a
// quote to measure against.
func mt5LineOrderKind(sp mt5trade.Spec, side mt5trade.Side, entry float64) (mt5trade.Kind, bool) {
	ref := sp.Bid
	if side == mt5trade.Buy {
		ref = sp.Ask
	}
	if ref <= 0 || entry <= 0 {
		return mt5trade.Market, false
	}
	band := sp.Points(sp.SpreadPoints)
	if band <= 0 {
		band = sp.Point
	}
	switch d := (entry - ref) * direction(side); {
	case math.Abs(d) <= band:
		return mt5trade.Market, true
	case d > 0:
		return mt5trade.Stop, true
	default:
		return mt5trade.Limit, true
	}
}

// mt5LineMarketRefused says why a market takes no order of this side.
func mt5LineMarketRefused(sp mt5trade.Spec, side mt5trade.Side) error {
	switch sp.TradeMode {
	case 0:
		return errors.New(lang.F("%s 不允许交易", sp.Symbol))
	case 1:
		if side == mt5trade.Sell {
			return errors.New(lang.F("%s 只允许买入", sp.Symbol))
		}
	case 2:
		if side == mt5trade.Buy {
			return errors.New(lang.F("%s 只允许卖出", sp.Symbol))
		}
	case 3:
		return errors.New(lang.F("%s 只允许平仓", sp.Symbol))
	}
	return nil
}

// mt5LinePrice is a price to the market's own decimals: the server takes
// what it is given, and a price with more digits than the market has is one
// it refuses.
func mt5LinePrice(sp mt5trade.Spec, v float64) float64 {
	if v <= 0 || sp.Digits <= 0 {
		return v
	}
	p := math.Pow(10, float64(sp.Digits))
	return math.Round(v*p) / p
}

// mt5LineRequest is the order a box asks for: the side its kind names, the
// kind its entry asks for, the stop and target it carries, and the size the
// panel's mode works out. It reads the panel and the chart and sends nothing.
func (a *application) mt5LineRequest(d *drawing) (mt5trade.Request, error) {
	s := a.mt5View()
	symbol, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("MT5 下单只能在 MetaTrader 5 的品种图上"))
	}
	side, ok := mt5LineSide(d.Kind)
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("只有多头和空头画线可以下单"))
	}
	if len(d.Pts) < 3 {
		return mt5trade.Request{}, errors.New(lang.T("这个画线还没有入场价、止盈和止损"))
	}
	if err := mt5LineMarketRefused(s.Spec, side); err != nil {
		return mt5trade.Request{}, err
	}
	entry, tp, sl := d.Pts[0].P, d.Pts[1].P, d.Pts[2].P
	if entry <= 0 || sl <= 0 || tp <= 0 {
		return mt5trade.Request{}, errors.New(lang.T("画线的入场价、止损和止盈都要有价格"))
	}
	entry, sl, tp = mt5LinePrices(s.Spec, side, entry, sl, tp)
	entry, sl, tp = mt5LinePrice(s.Spec, entry), mt5LinePrice(s.Spec, sl), mt5LinePrice(s.Spec, tp)
	kind, quoted := mt5LineOrderKind(s.Spec, side, entry)
	if !quoted {
		return mt5trade.Request{}, errors.New(lang.T("还没有行情报价，无法判断画线入场价的委托类型"))
	}
	req := mt5trade.Request{
		Symbol: symbol, Side: side, Kind: kind,
		SL: sl, TP: tp, Comment: "openbar-line", Magic: mt5Magic,
	}
	if kind != mt5trade.Market {
		req.Price = entry
	}
	vol, err := a.mt5SizeFor(side, req.Price, sl)
	if err != nil {
		return mt5trade.Request{}, err
	}
	req.Volume = vol
	if err := mt5StopsSide(side, mt5OrderRef(s.Spec, side, req.Price), sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	if err := mt5CheckStops(s.Spec, side, req.Price, sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	return req, nil
}

// mt5LineNote says, in the confirmation, that the prices were moved to the
// side of the quote the server acts on. "" where the spread is nil and
// nothing was moved.
func mt5LineNote(sp mt5trade.Spec) string {
	if mt5LineSpread(sp) <= 0 {
		return ""
	}
	return lang.T("画线按图表的买价画：买入的委托价、卖出的止损止盈已加上点差，K 线触线即成交")
}

// reviewMT5Line opens the confirmation for the order a box asks for. With
// Confirm off it goes straight to send, through the same checks.
func (a *application) reviewMT5Line(d drawing) {
	// The dialog is a window the panel builds: it shows when the panel is
	// built again from this state.
	defer a.publishUI()
	s := a.mt5View()
	if !a.mt5CanWrite() {
		return
	}
	req, err := a.mt5LineRequest(&d)
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	if why := a.mt5NettingBlock(req.Side); why != "" {
		s.Message = why
		return
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec, Note: mt5LineNote(s.Spec)}
	if !a.mt5AskBeforeSend() {
		a.confirmMT5Trade()
	}
}

// mt5LineOrderControls is the MT5 part of a long or short box's bar: the
// button that sends the order the box stands for, in the lots the panel's
// mode works out. Nothing shows off an MT5 chart, or while the panel is shut
// — there is no terminal to send to. The size is not typed here: the bar is
// already full, and a number kept in two places is a number that can disagree.
func (a *application) mt5LineOrderControls(t *ui.Theme, k palette, d *drawing) {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	side, ok := mt5LineSide(d.Kind)
	if !ok {
		return
	}
	req, err := a.mt5LineRequest(d)
	blocked := a.mt5WriteBlocked()
	sideText, tint, ink := lang.T("买入"), k.up, k.upInk
	if side == mt5trade.Sell {
		sideText, tint, ink = lang.T("卖出"), k.down, k.downInk
	}
	label, tip, ready := sideText, "", blocked == "" && err == nil
	switch {
	case blocked != "":
		tip = blocked
	case err != nil:
		tip = mt5ErrorText(err)
	default:
		label = sideText + " " + mt5Num(req.Volume)
		tip = lang.F("%s %s 手，%s，止损 %s，止盈 %s", sideText, mt5Num(req.Volume),
			mt5KindText(req.Kind), mt5PriceText(req.SL, s.Spec.Digits), mt5PriceText(req.TP, s.Spec.Digits))
	}
	b := ui.ButtonBase().Key("mt5-line-order").Style(mygostyle.Height(26), mygostyle.PaddingX(9), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(tint.Alpha(0.45))).Disabled(!ready)
	if tip != "" {
		b.Tooltip(tip)
	}
	bg, hover := tint.Alpha(0.16), tint.Alpha(0.28)
	b.Style(mygostyle.Background(bg), mygostyle.Hover(mygostyle.Background(hover)))
	b.Children(func() {
		fixedText(ui.Span{Text: label, Style: mygostyle.Of(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(ink), mygostyle.FontFeatures("tnum"))})
	}).OnClick(func() {
		defer a.publishUI()
		// A copy, since the box may be dragged between the click and the
		// frame that acts on it.
		picked := cloneDrawing(*d)
		a.reviewMT5Line(picked)
	})
}
