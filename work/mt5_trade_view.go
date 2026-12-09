package main

import (
	"strconv"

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

// mt5TradingBar is the MetaTrader 5 toolbar: which account, the order to be
// sent, the two buttons that send it, and the panel that looks after what is
// already open. Nothing here acts on a position — its stops are drawn on the
// chart beside it and its close is named by ticket there — so the bar stays
// the place where an order is made and cannot shut anything blind.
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
	// A bar with no terminal in it looks for one, once: what it shows until
	// then is the pill's own "选择终端", and the finding is done after the
	// frame rather than inside it.
	if s.Terminal == "" {
		a.afterBuild(a.mt5BindAuto)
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
			replayDivider(c, k, compact)
			// What the trader last did outranks what the panel's own reading
			// last found: a filled order is not to be overwritten by a
			// terminal that has since gone quiet. With nothing to say, nothing
			// is shown: the clock of the last read is not news, and a figure
			// nobody acts on from here is a figure that only moves.
			switch {
			case s.Message != "":
				ui.Text(c, s.Message).FontSize(10.5).TextColor(k.accent).Grow(1).SingleLine()
			case s.followErr != "":
				ui.Text(c, s.followErr).FontSize(10.5).TextColor(k.down).Grow(1).SingleLine()
			default:
				ui.Box(c).Grow(1)
			}
			// 持仓管理 opens from here, beside the order it acts on, and says
			// whether it is showing: the panel itself is over the chart. It
			// carries the count, so that what is open is known without it.
			open := len(a.mt5Positions())
			m := ui.ButtonBase(c.Key("mt5-reduce-open")).Height(28).PaddingX(8).Shrink(0).Center().Radius(6).
				Cursor(ui.CursorPointer).Label(lang.T("打开持仓管理")).
				Tooltip(lang.T("打开持仓管理：手减、反手，以及之后的减仓线"))
			switch {
			case s.Reduce.Open:
				m.Background(k.chosen).Border(1, k.accent.Alpha(0.6))
			case m.Hovered():
				m.Background(k.hover).Border(1, k.line)
			default:
				m.Background(k.bg.Alpha(0.5)).Border(1, k.line)
			}
			if m.Children(func() {
				fixedText(c, ui.Span{Text: lang.T("持仓管理"), Size: 12, Weight: 600, Color: t.Text})
				if open > 0 {
					fixedText(c, ui.Span{Text: lang.F(" %d", open), Size: 12, Weight: 600, Color: k.accent, Features: "tnum"})
				}
			}).Clicked() {
				a.afterBuild(func() { a.mt5ReduceOpen(!s.Reduce.Open) })
			}
			// The refresh that stood here is the account's own: opening the
			// pill reads the account again, and the quote follows every tick.
			// The room goes to the switch that puts the position's own lines
			// away — where it was opened, and the two stops it carries — so
			// that the candles behind them can be read.
			a.mt5PosLinesToggle(c, t, k)
			if a.replayIconButton(c, t, k, "mt5-off", "关闭 MT5 下单", "关闭 MT5 下单工具栏", clearIcon, s.Writing, compact) {
				a.afterBuild(a.toggleMT5Trade)
			}
		})
	})
	a.mt5Notice(c, t, k, x, y, width)
}

// mt5Notice is what the bar could not say in its one line. The bar already
// holds an account, a size, a kind, two buttons and a panel opener before the
// message gets a turn, and what is left of a nine hundred point row fits three
// characters: a refusal cut down to three characters is a refusal nobody read.
// So the messages that carry a figure or an unknown outcome are drawn above
// the bar instead, in as many lines as they take, until they are put away.
func (a *application) mt5Notice(c *ui.Context, t *ui.Theme, k palette, x, y, width float32) {
	s := a.mt5View()
	if s.Notice == "" {
		return
	}
	// The bar is anchored from the top of the plot and the notice from the
	// bottom, which is a time axis lower down: the axis height is the
	// difference between the two, and the test that draws the notice checks
	// that its edge lands six points above the bar's.
	ui.Column(c.Key("mt5-notice")).Absolute().Left(x).Width(width).
		Bottom(a.plotH-y+float32(timeH)+6).
		Padding(10, 8).Gap(6).Radius(8).Background(k.field).Label(lang.T("下单消息")).
		Border(1, k.down.Alpha(0.55)).Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.35)).
		Children(func() {
			ui.Text(c, s.Notice).FontSize(11.5).TextColor(t.Text).MaxWidth(width - 20)
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				a.mt5ReduceButton(c, t, k, "mt5-notice-ok", lang.T("知道了"), lang.T("收起这条消息"),
					k.line, t.Text, 24, true, false, func() {
						// The bar's stub is the same message: putting the
						// notice away has to put its fragment away too, or a
						// cut-down line outlives what it stood for.
						s.Notice, s.Message = "", ""
					})
			})
		})
}

// mt5AccountPill names the account an order goes to and opens the account
// panel. The money is not printed here: it moves while it is read, it is in
// the panel one click away, and a figure nobody acts on from the bar only
// makes the bar wider.
func (a *application) mt5AccountPill(c *ui.Context, t *ui.Theme, k palette, compact bool) {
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
		if s.Account.Demo {
			text, col = lang.F("模拟 %d", s.Account.Login), t.Text
		} else {
			text, col = lang.F("实盘 %d", s.Account.Login), k.down
		}
		tip = lang.F("净值 %s · 可用 %s · 点这里看账户与设置",
			mt5Num2(s.Account.Equity), mt5Num2(s.Account.FreeMargin))
	} else if s.Terminal != "" {
		text = lang.T("未连接")
		col = t.TextMuted
	}
	b := ui.ButtonBase(c.Key("mt5-account")).Height(28).PaddingX(8).Shrink(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Label(lang.T("MT5 账户")).
		Tooltip(tip)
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
				// Only what a price box can say is offered here. A stop
				// entry is a pending order whose price has to sit beyond
				// the quote, and the box neither says that nor stops the
				// side being typed backwards; the server is what finds out.
				// A breakout is drawn instead — a box on the chart whose
				// entry stands outside the price is a stop order already.
				for _, kind := range []struct {
					id    mt5trade.Kind
					label string
				}{
					{mt5trade.Market, "市价"},
					{mt5trade.Limit, "限价"},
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
		a.mt5Recall(c, t, k, mt5PresetOf(s.Size), 16)
	case mt5ByLev:
		ui.TextInput(c.Key("mt5-leverage"), &s.Leverage).Width(38).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("杠杆")).Label(lang.T("杠杆倍数")).ReadOnly(s.Writing).
			Tooltip(lang.T("这一单的市值是净值的多少倍；手数向下取整，不会超过这个倍数"))
		ui.Text(c, lang.T("倍")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		a.mt5Recall(c, t, k, mt5PresetOf(s.Size), 16)
	default:
		ui.TextInput(c.Key("mt5-volume"), &s.Volume).Width(50).Height(28).FontSize(12.5).FontFeatures("tnum").
			Background(k.bg).Placeholder(lang.T("MT5 手数")).Label(lang.T("MT5 下单手数")).ReadOnly(s.Writing)
		ui.Text(c, lang.T("手")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		a.mt5Recall(c, t, k, mt5PresetOf(s.Size), 16)
	}
	// The stops of the next order are drawn on the chart, not typed here: a
	// stop under the price says "long" and one over it says "short", which a
	// pair of boxes never could.
	a.mt5LineButton(c, t, k)
	a.mt5PendLineButton(c, t, k)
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
		hotkey     string
	}{
		{"mt5-buy", lang.T("MT5 买入"), k.up, k.upInk, mt5trade.Buy, "B"},
		{"mt5-sell", lang.T("MT5 卖出"), k.down, k.downInk, mt5trade.Sell, "S"},
	} {
		key, label, tip, ready := o.key, o.label, "", true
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
		b := ui.ButtonBase(c.Key(key)).Height(28).PaddingX(padX).Shrink(0).Center().Radius(6).
			Cursor(ui.CursorPointer).Label(label).Border(1, o.tint.Alpha(0.45)).
			Disabled(!ready)
		b.Tooltip(mt5KeyTip(tip, o.hotkey))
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

// mt5ConfirmDialog asks before an order is sent, with every field the server
// will be told. Confirm can be switched off in the panel; it is on by default.
// It is the bar's orders that are asked about: a position is closed from its
// pill, which asks with its own second press.
func (a *application) mt5ConfirmDialog(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	if s.Pending == nil {
		return
	}
	p := s.Pending
	title, sendLabel := lang.T("确认 MT5 下单"), lang.T("确认下单")
	w := float32(340)
	x := (a.plotW - w) / 2
	// Anchored to the bar's own top rather than to the plot's middle: the
	// dialog grew a row when the money joined it, and a dialog placed by a
	// guess at its height is a dialog that runs under the bar the moment a
	// row is added. From the bottom it can only grow upwards.
	_, barY := a.mt5BarAt()
	ui.Column(c.Key("mt5-confirm")).Absolute().Left(max(x, 8)).
		Bottom(a.plotH-barY+float32(timeH)+6).Width(w).Padding(16).Gap(6).Radius(10).
		Background(k.field).Border(1, k.accent.Alpha(0.7)).
		Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.32)).Label(title).Children(func() {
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

// mt5AccountBadge is what an order's confirmation calls the account it goes
// to. A real login read as a demo one is the mistake that spends money.
func mt5AccountBadge(acct mt5trade.Account) string {
	if acct.Demo {
		return lang.T("MT5 模拟")
	}
	return lang.T("MT5 实盘")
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
		// What it covers, since it no longer covers the chart: a trader who
		// turns it off wants the bar to send at once, not a close from the
		// pill to go out on one press.
		ui.Text(c, lang.T("只管下单栏发出的单；持仓信息条的平仓、反手、减半各自点两次")).
			FontSize(11).TextColor(t.TextMuted).MaxWidth(w - 28)
		// A real account always asks. The switch may take the question off a
		// demo account, where a mistake costs the lesson and nothing else;
		// it may not take it off the one that spends money.
		real := s.Account.Login != 0 && !s.Account.Demo
		if paperChoice(c, t, k, "mt5-confirm-toggle", lang.T("开启二次确认"), !real || s.Confirm, real) {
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
						a.refreshMT5(true)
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
							a.refreshMT5(true)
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
