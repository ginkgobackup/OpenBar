package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5BarSize is the toolbar's width and its one-line height. It takes the
// room it has under the plot rather than a fixed one, so the order's fields
// and the buttons stay on one line as the window changes.
func (a *application) mt5BarSize() (float32, float32) {
	return max(float32(320), min(float32(900), a.plotW-20)), 40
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

// mt5TradingBar is the MetaTrader 5 panel: which account, the typed order, the
// buy and sell buttons and, once there is one, the open position with its
// close button.
//
// It shows on MT5 charts only. An exchange's chart has no MT5 lot size and no
// MT5 terminal, so offering the buttons there would only produce an error.
func (a *application) mt5TradingBar(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	if !s.On || a.cell != a.activeCell() {
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		return
	}
	width, _ := a.mt5BarSize()
	compact := width < 700
	x, y := a.mt5BarAt()
	ui.Column(c.Key("mt5-trading-bar")).Absolute().Left(x).Top(y).Width(width).Padding(0, 6).Radius(8).
		Background(k.field).Border(1, k.accent.Alpha(0.6)).
		Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.25)).Label(lang.T("MT5 下单工具栏")).Children(func() {
		ui.Row(c).FillWidth().Height(40).Gap(2).AlignItems(ui.Center).Children(func() {
			a.mt5AccountPill(c, t, k, compact)
			replayDivider(c, k, compact)
			a.mt5OrderControls(c, t, k, compact)
			// One position of this market can be shut from here, since there
			// is nothing to pick between. More than one is a choice, and a
			// choice made on a toolbar the size of a line is made blind: the
			// panel lists them, each with its own ticket.
			if pos := a.mt5Positions(); len(pos) == 1 {
				replayDivider(c, k, compact)
				a.mt5PositionControls(c, t, k, compact, pos[0])
			} else if len(pos) > 1 {
				replayDivider(c, k, compact)
				ui.Text(c, lang.F("%d 个持仓", len(pos))).FontSize(12).TextColor(t.TextMuted).
					Shrink(0).SingleLine().Tooltip(lang.T("多个持仓请在 MT5 账户面板里逐个平仓"))
			}
			replayDivider(c, k, compact)
			// What the trader last did outranks what the panel's own reading
			// last found: a filled order is not to be overwritten by a
			// terminal that has since gone quiet.
			status, ink := a.mt5Status(), t.TextMuted
			if s.Message != "" {
				status, ink = s.Message, k.accent
			} else if s.followErr != "" {
				status, ink = s.followErr, k.down
			}
			ui.Text(c, status).FontSize(10.5).TextColor(ink).Grow(1).SingleLine()
			if a.replayIconButton(c, t, k, "mt5-refresh", "刷新", "刷新 MT5 账户与持仓", refreshIcon, s.Querying || s.Writing, compact) {
				a.afterBuild(func() { a.refreshMT5(true) })
			}
			if a.replayIconButton(c, t, k, "mt5-off", "关闭 MT5 下单", "关闭 MT5 下单工具栏", clearIcon, s.Writing, compact) {
				a.afterBuild(a.toggleMT5Trade)
			}
		})
	})
}

// mt5Status is the terse state beside the buttons: how long ago the account
// was read, and whether the panel is reading it by itself. A follow that has
// stopped says why, rather than leaving figures that no longer move looking
// like live ones.
func (a *application) mt5Status() string {
	s := a.mt5View()
	if s.Terminal == "" {
		return lang.T("未选择终端")
	}
	if !s.Updated.IsZero() {
		return s.Updated.Format("15:04:05")
	}
	return lang.T("读取中")
}

// mt5AccountPill shows the account, its equity and whether it is a demo one,
// and opens the account menu.
func (a *application) mt5AccountPill(c *ui.Context, t *ui.Theme, k palette, compact bool) {
	s := a.mt5View()
	text := lang.T("选择终端")
	col := t.Text
	if s.Account.Login != 0 {
		// The login is named, not only "模拟": two demo accounts on one
		// machine look alike in every other figure, and the one an order
		// goes to has to be plain before it is pressed.
		text = lang.F("模拟 %d · %s", s.Account.Login, mt5Num2(s.Account.Equity))
		col = t.Text
	} else if s.Terminal != "" {
		text = lang.T("未连接")
		col = t.TextMuted
	}
	b := ui.ButtonBase(c.Key("mt5-account")).Height(28).PaddingX(8).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("MT5 账户")).
		Tooltip(lang.T("查看 MT5 账户、余额与持仓"))
	switch {
	case s.Open:
		b.Background(k.chosen).Border(1, k.accent.Alpha(0.6))
	case b.Hovered():
		b.Background(k.hover).Border(1, k.line)
	default:
		b.Background(k.bg.Alpha(0.5)).Border(1, k.line)
	}
	if b.Children(func() {
		fixedText(c, ui.Span{Text: text, Size: 12, Weight: 600, Color: col, Features: "tnum"})
	}).Clicked() {
		s.Open = !s.Open
		if s.Open {
			a.afterBuild(func() { a.refreshMT5(true) })
		}
	}
}

// mt5OrderControls is the typed order: its kind, its size, its stops and the
// two buttons that send it. With the lines drawn it is the drawn order
// instead: the kind and the typed stops are not asked for, since the lines
// carry both, and one button sends what they stand for.
func (a *application) mt5OrderControls(c *ui.Context, t *ui.Theme, k palette, compact bool) {
	s := a.mt5View()
	lines := s.Line != nil
	if !lines {
		a.paperMenuButton(c, t, k, "mt5-kind", mt5KindText(s.Kind), lang.T("订单类型"), &s.Kinds, nil, func() {
			ui.Column(c).Width(160).Padding(4).Gap(2).Children(func() {
				for _, kind := range []struct {
					id    mt5trade.Kind
					label string
				}{
					{mt5trade.Market, "市价"},
					{mt5trade.Limit, "限价"},
					{mt5trade.Stop, "止损单"},
				} {
					if paperChoice(c, t, k, "mt5-kind-"+string(kind.id), lang.T(kind.label), s.Kind == kind.id, s.Writing) {
						s.Kind, s.Kinds = kind.id, false
						if kind.id != mt5trade.Market && s.Price == "" {
							if p, ok := a.livePrice(); ok {
								s.Price = mt5PriceText(p, s.Spec.Digits)
							}
						}
					}
				}
			})
		})
		if s.Kind != mt5trade.Market {
			ui.TextInput(c.Key("mt5-price"), &s.Price).Width(84).Height(28).FontSize(12).FontFeatures("tnum").
				Background(k.bg).Placeholder(lang.T("价格")).Label(lang.T("MT5 委托价格")).ReadOnly(s.Writing)
		}
	}
	a.paperMenuButton(c, t, k, "mt5-size", mt5SizeModeText(s.Size), lang.T("手数怎么定"), &s.Sizes, nil, func() {
		ui.Column(c).Width(150).Padding(4).Gap(2).Children(func() {
			for _, o := range mt5SizeModes {
				if paperChoice(c, t, k, "mt5-size-"+string(o.mode), lang.T(o.label), s.Size == o.mode, s.Writing) {
					s.Size, s.Sizes = o.mode, false
				}
			}
		})
	})
	switch s.Size {
	case mt5ByRisk:
		ui.TextInput(c.Key("mt5-risk"), &s.RiskPct).Width(56).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("风险")).Label(lang.T("风险占余额的百分比")).ReadOnly(s.Writing).
			Tooltip(lang.T("打到止损时亏掉余额的百分之几；止损由画线下单的两条线决定"))
		ui.Text(c, lang.T("%")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
	case mt5ByLev:
		ui.TextInput(c.Key("mt5-leverage"), &s.Leverage).Width(56).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("杠杆")).Label(lang.T("杠杆倍数")).ReadOnly(s.Writing).
			Tooltip(lang.T("这一单的市值是净值的多少倍；手数向下取整，不会超过这个倍数"))
		ui.Text(c, lang.T("倍")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
	default:
		ui.TextInput(c.Key("mt5-volume"), &s.Volume).Width(66).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("MT5 手数")).Label(lang.T("MT5 下单手数")).ReadOnly(s.Writing)
		ui.Text(c, lang.T("手")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
	}
	// The stops of the next order are drawn on the chart, not typed here: a
	// stop under the price says "long" and one over it says "short", which a
	// pair of boxes never could.
	a.mt5LineButton(c, t, k)
	padX := float32(9)
	if compact {
		padX = 6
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
	px, sl := mt5TypedPrice(s), mt5TypedStop(s)
	sized := s.Size == mt5ByRisk || s.Size == mt5ByLev
	for _, o := range []struct {
		key, label string
		tint, ink  ui.Color
		side       mt5trade.Side
	}{
		{"mt5-buy", lang.T("MT5 买入"), k.up, k.upInk, mt5trade.Buy},
		{"mt5-sell", lang.T("MT5 卖出"), k.down, k.downInk, mt5trade.Sell},
	} {
		label, tip, ready := o.label, "", true
		switch {
		case !a.mt5CanWrite():
			ready, tip = false, a.mt5WriteBlocked()
		case sized:
			vol, err := a.mt5SizeFor(o.side, px, sl)
			if err != nil {
				ready, tip = false, mt5ErrorText(err)
			} else {
				label, tip = lang.F("%s %s", o.label, mt5Num(vol)), lang.F("这一单 %s 手", mt5Num(vol))
			}
		}
		b := ui.ButtonBase(c.Key(o.key)).Height(28).PaddingX(padX).Shrink(0).Center().Radius(6).
			Cursor(ui.CursorPointer).Label(label).Border(1, o.tint.Alpha(0.45)).
			Disabled(!ready)
		if tip != "" {
			b.Tooltip(tip)
		}
		bg := o.tint.Alpha(0.16)
		if b.Hovered() {
			bg = o.tint.Alpha(0.28)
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

// mt5StopsLabel says what the stops menu holds: set, or not. It names the
// order, since the other stops in this panel belong to positions already held.
func (a *application) mt5StopsLabel() string {
	s := a.mt5View()
	if s.SL != "" || s.TP != "" {
		return lang.T("新单止损止盈已设")
	}
	return lang.T("新单止损止盈")
}

// mt5StopsButton opens the stops dialog for p. Every position has one, since
// its stops are its own: no pair of stops can stand for several positions.
func (a *application) mt5StopsButton(c *ui.Context, t *ui.Theme, k palette, key string, p mt5trade.Position, height float32) {
	// p is a copy of the position as it was read, so the ticket the dialog
	// names is the one shown: a refresh between the click and the dialog
	// must not turn it into whichever position sits in that slot now.
	picked := p
	b := ui.ButtonBase(c.Key(key)).Height(height).PaddingX(7).Shrink(0).Center().Radius(4).
		Cursor(ui.CursorPointer).Label(lang.F("设置 #%d 的止损止盈", p.Ticket)).
		Tooltip(lang.T("设置这个持仓的止损止盈")).Border(1, k.line).Disabled(!a.mt5CanWrite())
	if b.Hovered() {
		b.Background(k.hover)
	}
	if b.Children(func() {
		fixedText(c, ui.Span{Text: lang.T("止损止盈"), Size: 11, Weight: 600, Color: t.Text})
	}).Clicked() {
		a.afterBuild(func() { a.reviewMT5Stops(picked) })
	}
}

// mt5PositionControls shows the open position's size and gain, and the buttons
// that change it: its stops, and the close.
func (a *application) mt5PositionControls(c *ui.Context, t *ui.Theme, k palette, compact bool, p mt5trade.Position) {
	side := lang.T("多")
	if p.Side == mt5trade.Sell {
		side = lang.T("空")
	}
	ui.Text(c, lang.F("%s %s", side, mt5Num(p.Volume))).FontSize(12).TextColor(t.Text).Shrink(0).SingleLine()
	if !compact {
		ui.Text(c, mt5SignedMoney(p.Profit, a.mt5View().Account.Currency)).FontSize(12).FontFeatures("tnum").
			TextColor(k.move(p.Profit)).Shrink(0).SingleLine()
	}
	a.mt5StopsButton(c, t, k, "mt5-stops-pos", p, 28)
	b := ui.ButtonBase(c.Key("mt5-close")).Height(28).PaddingX(9).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("MT5 平仓")).Border(1, k.line).Disabled(!a.mt5CanWrite())
	if b.Hovered() {
		b.Background(k.hover)
	}
	if b.Children(func() {
		fixedText(c, ui.Span{Text: lang.T("MT5 平仓"), Size: 12, Weight: 600, Color: t.Text})
	}).Clicked() {
		// p is a copy of the position as it was read, so the ticket sent
		// is the one shown: a refresh between the click and the send must
		// not turn it into whichever position sits in that slot now.
		picked := p
		a.afterBuild(func() { a.reviewMT5Close(picked) })
	}
}

// mt5ConfirmDialog asks before an order is sent, with every field the server
// will be told. Confirm can be switched off in the panel; it is on by default.
func (a *application) mt5ConfirmDialog(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	if s.Pending == nil {
		return
	}
	p := s.Pending
	// A close names its position by ticket: the dialog says which one, so
	// that what is shut is read before it is shut.
	title, sendLabel := lang.T("确认 MT5 下单"), lang.T("确认下单")
	if p.Closing != nil {
		title, sendLabel = lang.T("确认 MT5 平仓"), lang.T("确认平仓")
	}
	w := float32(340)
	x := (a.plotW - w) / 2
	y := max((a.plotH-300)/2, 60)
	ui.Column(c.Key("mt5-confirm")).Absolute().Left(max(x, 8)).Top(y).Width(w).Padding(16).Gap(10).Radius(10).
		Background(k.field).Border(1, k.accent.Alpha(0.7)).
		Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.32)).Label(title).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(t.Text)
		ui.Text(c, lang.F("账户 %d（%s）", p.Account.Login, lang.T("MT5 模拟"))).FontSize(12).TextColor(t.TextMuted).SingleLine()
		replayDivider(c, k, false)
		if p.Closing != nil {
			cl := p.Closing
			side := lang.T("多")
			if cl.Side == mt5trade.Sell {
				side = lang.T("空")
			}
			for _, row := range []struct{ name, value string }{
				{"持仓", lang.F("#%d", cl.Ticket)},
				{"品种", mt5SymbolText(cl.Symbol)},
				{"方向", lang.F("%s %s 手", side, mt5Num(cl.Volume))},
				{"开仓价", mt5PriceText(cl.PriceOpen, p.Spec.Digits)},
				{"现价", mt5PriceText(cl.PriceNow, p.Spec.Digits)},
				{"盈亏", mt5SignedMoney(cl.Profit, p.Account.Currency)},
			} {
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, lang.T(row.name)).FontSize(12).TextColor(t.TextMuted).Width(60).Shrink(0).SingleLine()
					ui.Text(c, row.value).FontSize(12.5).FontFeatures("tnum").TextColor(t.Text).Grow(1)
				})
			}
			replayDivider(c, k, false)
			a.mt5ConfirmButtons(c, t, k, "mt5-confirm", sendLabel,
				func() { s.Pending = nil }, a.confirmMT5Trade)
			return
		}
		for _, row := range []struct{ name, value string }{
			{"品种", mt5SymbolText(p.Request.Symbol)},
			{"方向", mt5SideText(p.Request.Side)},
			{"类型", mt5KindText(p.Request.Kind)},
			{"MT5 手数", mt5Num(p.Request.Volume)},
			{"价格", mt5OrderPriceText(p)},
			{"止损", mt5StopText(p.Request.SL, p.Spec.Digits)},
			{"止盈", mt5StopText(p.Request.TP, p.Spec.Digits)},
			{"杠杆", mt5OrderLeverageText(p)},
		} {
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, lang.T(row.name)).FontSize(12).TextColor(t.TextMuted).Width(60).Shrink(0).SingleLine()
				ui.Text(c, row.value).FontSize(12.5).FontFeatures("tnum").TextColor(t.Text).Grow(1)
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

// mt5StopsDialog edits the protective prices of one position: which position
// it is, what it carries now, what will be sent, and the button that sends it.
// It is the whole of setting stops on something already held, and it is its
// own asking, so no second dialog stands over it.
func (a *application) mt5StopsDialog(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	p := s.StopsFor
	if p == nil {
		return
	}
	w := float32(320)
	x := (a.plotW - w) / 2
	y := max((a.plotH-290)/2, 60)
	side := lang.T("多")
	if p.Side == mt5trade.Sell {
		side = lang.T("空")
	}
	ui.Column(c.Key("mt5-stops-dialog")).Absolute().Left(max(x, 8)).Top(y).Width(w).Padding(16).Gap(10).Radius(10).
		Background(k.field).Border(1, k.accent.Alpha(0.7)).
		Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.32)).Label(lang.T("设置止损止盈")).Children(func() {
		ui.Text(c, lang.F("设置 #%d 的止损止盈", p.Ticket)).FontSize(14).FontWeight(600).TextColor(t.Text)
		ui.Text(c, lang.F("%s %s %s 手 · 现价 %s", mt5SymbolText(p.Symbol), side, mt5Num(p.Volume),
			mt5PriceText(p.PriceNow, s.Spec.Digits))).FontSize(12).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, lang.F("当前：%s", mt5StopsLine(*p, s.Spec.Digits))).FontSize(12).TextColor(t.TextMuted).SingleLine()
		replayDivider(c, k, false)
		for _, in := range []struct {
			key, name string
			text      *string
		}{{"mt5-stops-sl", "止损价格", &s.StopsSL}, {"mt5-stops-tp", "止盈价格", &s.StopsTP}} {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, lang.T(in.name)).FontSize(11).TextColor(t.TextMuted)
				ui.TextInput(c.Key(in.key), in.text).FillWidth().Height(28).FontSize(12).FontFeatures("tnum").
					Background(k.bg).Placeholder(lang.T("留空即撤掉")).Label(lang.T(in.name)).ReadOnly(s.Writing)
			})
		}
		ui.Text(c, lang.T("留空的那一项会被撤掉")).FontSize(10.5).TextColor(t.TextMuted)
		replayDivider(c, k, false)
		a.mt5ConfirmButtons(c, t, k, "mt5-stops", lang.T("确认设置"),
			func() { s.StopsFor = nil }, a.confirmMT5Stops)
	})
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

// mt5AccountPanel is the account's own window: balance, free margin, the open
// positions and the terminals to choose from.
func (a *application) mt5AccountPanel(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	if !s.Open {
		return
	}
	w := float32(380)
	x := min(float32(60), a.plotW-w-10)
	ui.Column(c.Key("mt5-account-panel")).Absolute().Left(max(x, 8)).Top(60).Width(w).Padding(14).Gap(8).Radius(10).
		Background(k.field).Border(1, k.line).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.3)).
		Label(lang.T("MT5 账户")).Children(func() {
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
		replayDivider(c, k, false)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, lang.T("持仓")).FontSize(12).FontWeight(600).TextColor(t.Text).Grow(1)
			// The 持仓管理 panel is where a position is cut down or turned
			// over; the list here stays the plain one, a row per position.
			m := ui.ButtonBase(c.Key("mt5-reduce-open")).Height(24).PaddingX(8).Shrink(0).Center().Radius(6).
				Cursor(ui.CursorPointer).Label(lang.T("打开持仓管理")).
				Tooltip(lang.T("打开持仓管理：手减、反手，以及之后的减仓线")).
				Border(1, k.accent.Alpha(0.45)).Background(k.accent.Alpha(0.12))
			if m.Hovered() {
				m.Background(k.accent.Alpha(0.24))
			}
			if m.Children(func() {
				fixedText(c, ui.Span{Text: lang.T("持仓管理"), Size: 11.5, Weight: 600, Color: k.accent})
			}).Clicked() {
				a.afterBuild(func() { a.mt5ReduceOpen(!s.Reduce.Open) })
			}
		})
		a.mt5PositionList(c, t, k)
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
				a.afterBuild(func() { a.pickMT5Terminal(title) })
			}
		}
		replayDivider(c, k, false)
		ui.Text(c, lang.T("下单前二次确认")).FontSize(12).TextColor(t.Text)
		if paperChoice(c, t, k, "mt5-confirm-toggle", lang.T("开启二次确认"), s.Confirm, false) {
			s.Confirm = !s.Confirm
		}
	})
}

// mt5PositionList is every open position of the chart's market, each with the
// ticket that would be closed and a button of its own. A hedging account holds
// several in one market at once, and which of them a close shuts is the whole
// of what the trader is choosing.
func (a *application) mt5PositionList(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	pos := a.mt5Positions()
	if len(pos) == 0 {
		ui.Text(c, lang.T("没有持仓")).FontSize(12).TextColor(t.TextMuted).SingleLine()
		return
	}
	for _, p := range pos {
		picked := p
		side := lang.T("多")
		if p.Side == mt5trade.Sell {
			side = lang.T("空")
		}
		row := ui.Row(c.Key(fmt.Sprintf("mt5-pos-%d", p.Ticket))).FillWidth().
			Padding(5, 6).Radius(4).Label(lang.F("#%d %s %s", p.Ticket, p.Symbol, side))
		if row.Hovered() {
			row.Background(k.hover)
		}
		row.Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				// What it is, what it is worth, and what can be done to it.
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, lang.F("#%d", p.Ticket)).FontSize(11).FontFeatures("tnum").
						TextColor(t.TextMuted).Shrink(0).SingleLine()
					ui.Text(c, lang.F("%s %s", side, mt5Num(p.Volume))).FontSize(12).
						TextColor(t.Text).Shrink(0).SingleLine()
					ui.Text(c, mt5SignedMoney(p.Profit, s.Account.Currency)).FontSize(11).FontFeatures("tnum").
						TextColor(k.move(p.Profit)).Grow(1).SingleLine()
					a.mt5StopsButton(c, t, k, fmt.Sprintf("mt5-pos-stops-%d", p.Ticket), picked, 22)
					b := ui.ButtonBase(c.Key(fmt.Sprintf("mt5-pos-close-%d", p.Ticket))).Height(22).PaddingX(7).
						Shrink(0).Center().Radius(4).Cursor(ui.CursorPointer).
						Label(lang.F("平仓 #%d", p.Ticket)).Border(1, k.line).Disabled(!a.mt5CanWrite())
					if b.Hovered() {
						b.Background(k.hover)
					}
					if b.Children(func() {
						fixedText(c, ui.Span{Text: lang.T("MT5 平仓"), Size: 11, Weight: 600, Color: t.Text})
					}).Clicked() {
						a.afterBuild(func() { a.reviewMT5Close(picked) })
					}
				})
				// Where it stands, and the stops it carries: what a trader
				// reads before deciding whether to change them.
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, lang.F("%s → %s", mt5PriceText(p.PriceOpen, s.Spec.Digits),
						mt5PriceText(p.PriceNow, s.Spec.Digits))).FontSize(11).FontFeatures("tnum").
						TextColor(t.TextMuted).Shrink(0).SingleLine()
					ui.Text(c, mt5StopsLine(p, s.Spec.Digits)).FontSize(11).FontFeatures("tnum").
						TextColor(t.TextMuted).Grow(1).SingleLine()
				})
			})
		})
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
	if mt5SaysDemo(f) {
		return lang.T("模拟账户")
	}
	return f
}

// mt5SaysDemo is whether a title's field says the account is a demo one:
// "demo" as brokers without Chinese write it, 模拟 as the demo terminal here
// is titled.
func mt5SaysDemo(f string) bool {
	low := strings.ToLower(f)
	return strings.Contains(low, "demo") || strings.Contains(f, "模拟")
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

// pickMT5Terminal binds the panel to a terminal and reads it: the login comes
// from the title, and a live terminal's orders are refused by the client.
func (a *application) pickMT5Terminal(title string) {
	s := a.mt5View()
	s.Terminal, s.Login = title, mt5LoginOf(title)
	s.Open = false
	s.Account, s.Spec, s.Positions, s.Orders = mt5trade.Account{}, mt5trade.Spec{}, nil, nil
	s.Message = ""
	a.mt5RememberTerminal(title)
	a.stopMT5Follow()
	a.refreshMT5(true)
	a.startMT5Follow()
}

// mt5VolumeStepText is the market's lot step, for the size field's hint.
func mt5VolumeStepText(sp mt5trade.Spec) string {
	return strconv.FormatFloat(sp.VolumeStep, 'f', -1, 64)
}
