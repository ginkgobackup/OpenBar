package lang

func init() {
	// Only words no other file already says belong here: en is one map, and
	// a second entry for a word silently replaces the first, whichever init
	// runs last. "平仓" is the paper account's Flatten, "买入" its Buy: the
	// MT5 panel says its own words instead of borrowing them, and the guard
	// below keeps a later file from taking them back.
	for zh, enText := range map[string]string{
		"MT5 下单":    "MT5 order",
		"MT5 下单工具栏": "MT5 order toolbar",
		"MT5 下单只能在 MetaTrader 5 的品种图上": "MT5 orders work on MetaTrader 5 charts only",
		"MT5 账户":          "MT5 account",
		"查看 MT5 账户、余额与持仓": "See the MT5 account, balance and positions",
		"刷新 MT5 账户与持仓":    "Refresh the MT5 account and positions",
		"关闭 MT5 下单":       "Close MT5 ordering",
		"关闭 MT5 下单工具栏":    "Close the MT5 order toolbar",
		"关闭 MT5 账户面板":     "Close the MT5 account panel",
		"选择终端":            "Choose terminal",
		"未选择终端":           "No terminal chosen",
		"读取中":             "Reading",
		"未连接":             "Not connected",

		"MT5 手数":      "Lot size",
		"MT5 下单手数":    "Order size",
		"手":           "lots",
		"请填写有效的手数":    "Enter a valid lot size",
		"MT5 委托价格":    "Order price",
		"限价单需要填写有效价格": "A limit order needs a valid price",
		"入场止损止盈":      "Entry stops",
		"止损价格":        "Stop-loss price",
		"止盈价格":        "Take-profit price",
		"止损价格无效":      "The stop-loss price is not valid",
		"止盈价格无效":      "The take-profit price is not valid",
		"止损止盈已设":      "Stops set",
		"止盈 止损":       "Take profit / stop loss",
		"止损止盈随第一笔市价单一起交给服务器": "Stops travel with the first market order and stay on the server",

		"市价":      "Market",
		"限价":      "Limit",
		"止损单":     "Stop",
		"止损限价":    "Stop limit",
		"MT5 买入":  "Buy",
		"MT5 卖出":  "Sell",
		"多":       "Long",
		"空":       "Short",
		"MT5 平仓":  "Close",
		"正在平仓…":   "Closing…",
		"正在提交订单…": "Submitting the order…",

		"确认 MT5 下单": "Confirm the MT5 order",
		"确认下单":      "Send order",
		"下单前二次确认":   "Confirm before sending",
		"开启二次确认":    "Ask before sending",
		"账户 %d（%s）": "Account %d (%s)",
		"MT5 模拟":    "Demo",
		"MT5 实盘":    "Live",
		"市价（约 %s）":  "Market (about %s)",

		"余额 %s":         "Balance %s",
		"净值 %s · 可用 %s": "Equity %s · free %s",
		"杠杆 1:%d · %s":  "Leverage 1:%d · %s",
		"对冲账户":          "Hedging account",
		"净额账户":          "Netting account",
		"终端":            "Terminal",

		"已成交：%s %s %s 手，成交价 %s":      "Filled: %s %s %s lots at %s",
		"已平仓 #%d，成交价 %s":             "Closed #%d at %s",
		"%s 离现价不足 %d 点，本品种要求至少这么远":   "%s is closer than %d points to the quote, which this market does not allow",
		"终端登录的是实盘账户：本面板只做模拟账户，已拒绝交易": "The terminal is logged into a live account: this panel trades demo accounts only, so the order was refused",

		// Which position a close shuts is the whole of what the trader picks:
		// the list names each by its ticket, and a close is asked about too.
		"%d 个持仓":                     "%d positions",
		"多个持仓请在 MT5 账户面板里逐个平仓":     "With several positions open, close them one by one in the MT5 account panel",
		"确认 MT5 平仓":                  "Confirm the MT5 close",
		"确认平仓":                      "Confirm close",
		"平仓 #%d":                     "Close #%d",
		"%s %s 手":                     "%s %s lots",
		"没有持仓的 ticket，无法平仓":           "No ticket on the position, so it cannot be closed",
	} {
		if _, taken := en[zh]; taken {
			continue
		}
		en[zh] = enText
	}
}
