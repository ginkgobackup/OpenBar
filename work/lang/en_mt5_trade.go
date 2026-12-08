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
		// The login is named beside the equity: two demo accounts on one
		// machine look alike in every other figure.
		"模拟 %d · %s": "Demo %d · %s",

		"MT5 手数":      "Lot size",
		"MT5 下单手数":    "Order size",
		"手":           "lots",
		"请填写有效的手数":    "Enter a valid lot size",
		"MT5 委托价格":    "Order price",
		"限价单需要填写有效价格": "A limit order needs a valid price",
		"止损价格":        "Stop-loss price",
		"止盈价格":        "Take-profit price",
		"止损价格无效":      "The stop-loss price is not valid",
		"止盈价格无效":      "The take-profit price is not valid",
		"止盈 止损":       "Take profit / stop loss",

		// The stops of the next order, and the stops of a position already
		// held: two different things, each named for what it acts on.
		"新单止损止盈":   "New order stops",
		"新单止损止盈已设": "New order stops set",
		"随下一笔订单一起交给服务器，不改动已有持仓":  "Sent with the next order; positions already held are left alone",
		"只随下一笔订单发出；已有持仓请在持仓行里设置": "Only goes out with the next order; set stops on a position from its own row",
		"设置 #%d 的止损止盈":           "Set stops on #%d",
		"设置这个持仓的止损止盈":            "Set this position's stops",
		"设置止损止盈":                 "Set stops",
		"止损止盈":                   "Stops",
		"确认设置":                   "Confirm",
		"没有持仓的 ticket，无法设置止损止盈":  "No ticket on the position, so its stops cannot be set",
		"止损止盈没有改动":               "The stops are unchanged",
		"正在设置止损止盈…":              "Setting the stops…",
		"已设置 #%d 的止损止盈":          "Stops set on #%d",
		"设置止损止盈时出错，详见 crash.log": "Setting the stops failed; see crash.log",
		"留空即撤掉":                  "Empty removes it",
		"留空的那一项会被撤掉":             "Whichever is left empty is removed",
		"当前：%s":                  "Now: %s",
		"%s %s %s 手 · 现价 %s":     "%s %s %s lots · now %s",
		"止损 %s · 止盈 %s":          "SL %s · TP %s",
		"止损 %s · 无止盈":            "SL %s · no TP",
		"无止损 · 止盈 %s":            "No SL · TP %s",
		"没有止损止盈":                 "No stops",
		"开仓价在图表上方":               "The entry price is above the chart",
		"开仓价在图表下方":               "The entry price is below the chart",

		"市价":                 "Market",
		"限价":                 "Limit",
		"止损单":                "Stop",
		"止损限价":               "Stop limit",
		"MT5 买入":             "Buy",
		"MT5 卖出":             "Sell",
		"多":                  "Long",
		"空":                  "Short",
		"MT5 平仓":             "Close",
		"正在平仓…":              "Closing…",
		"正在提交订单…":            "Submitting the order…",
		"下单时出错，详见 crash.log": "The order failed; see crash.log",
		"平仓时出错，详见 crash.log": "The close failed; see crash.log",
		"读取 MT5 时出错，详见 crash.log": "Reading MT5 failed; see crash.log",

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
		"%d 个持仓": "%d positions",
		"多个持仓请在 MT5 账户面板里逐个平仓": "With several positions open, close them one by one in the MT5 account panel",
		"确认 MT5 平仓":         "Confirm the MT5 close",
		"确认平仓":              "Confirm close",
		"平仓 #%d":            "Close #%d",
		"%s %s 手":           "%s %s lots",
		"没有持仓的 ticket，无法平仓": "No ticket on the position, so it cannot be closed",

		// Why a call to the terminal failed. Package mt5trade answers in
		// codes, since it is asked by a panel that speaks two languages, and
		// the wording is here.
		"MT5 下单只在 Windows 上可用":               "MT5 ordering is only on Windows",
		"MT5 终端没有应答：先在电脑上打开并登录 MetaTrader 5": "No MetaTrader 5 terminal answered: open one and log in first",
		"没有指定交易品种":                           "No market named",
		"%s 无法加入终端的市场报价：%v":                  "%s could not be added to the terminal's Market Watch: %v",
		"%s 的规格读取失败：%v":                      "Reading %s's rules failed: %v",
		"账户信息读取失败：%v":                        "Reading the account failed: %v",
		"持仓读取失败：%v":                          "Reading the positions failed: %v",
		"挂单读取失败：%v":                          "Reading the pending orders failed: %v",
		"保证金计算失败：%v":                         "Calculating the margin failed: %v",
		"盈亏计算失败：%v":                          "Calculating the profit failed: %v",
		"下单检查失败：%v":                          "Checking the order failed: %v",
		"下单请求失败：%v":                          "Sending the order failed: %v",
		"方向无效：%s":                            "Invalid side: %s",
		"订单类型无效：%s":                          "Invalid order type: %s",
		"手数 %s 无效：%s 的最小手数 %s、步长 %s、最大 %s":   "Invalid lot size %s: %s trades at least %s, in steps of %s, at most %s",
		"平仓手数无效：%s":                          "Invalid lot size to close: %s",
		"终端现在登录的是账户 %s（%s），不是 %s：拒绝发单":       "The terminal is logged into account %s (%s), not %s: the order was refused",
		"终端登录的是实盘账户 %s（%s）：只允许模拟账户，拒绝发单": "The terminal is logged into live account %s (%s): only demo accounts are traded, so the order was refused",
		"%s 的服务器禁止交易":                      "The server forbids trading %s",
		"%s 只允许卖出（服务器限制）":                  "%s is sell-only (the server's rule)",
		"%s 只允许平仓（服务器限制）":                  "%s is close-only (the server's rule)",
		"%s 没有报价：市场可能已关闭":                  "%s has no quote: the market may be closed",
		"%s离现价 %s 点以内，本品种要求至少 %s 点（%s，%s）": "%s is within %s points of the quote; this market wants at least %s (%s, %s)",
		"%s在 %s 的错误一侧":                     "%s is on the wrong side of %s",
		"%s（服务器：%s）":                       "%s (server: %s)",

		// What the trade server's retcode means, in the words the terminal
		// itself would use.
		"价格已变动（requote），需按新价重报": "The price moved (requote): report it again at the new one",
		"请求被服务器拒绝":              "The server rejected the request",
		"订单已取消":                 "The order was cancelled",
		"订单已成交":                 "The order was filled",
		"请求已完成":                 "The request was completed",
		"仅部分成交":                 "Only partly filled",
		"订单处理出错":                "The order could not be processed",
		"请求超时":                  "The request timed out",
		"请求无效":                  "The request was invalid",
		"请求中的价格无效":              "The request's price was invalid",
		"手数无效：不在最小手数与步长之内":      "Invalid lot size: outside the minimum and its step",
		"止损或止盈价格无效":             "The stop loss or take profit price was invalid",
		"不允许交易（账户或品种被禁止）":       "Trading is not allowed (the account or the market is disabled)",
		"市场已关闭":                 "The market is closed",
		"资金不足":                  "Not enough funds",
		"价格已变动":                 "The price moved",
		"没有可用的报价":               "No quote is available",
		"下单过多，请稍后":              "Too many orders: try again shortly",
		"本品种不允许自动交易":            "This market does not allow automated trading",
		"服务器已禁用自动交易":            "The server has disabled automated trading",
		"终端已禁用自动交易：打开 MetaTrader 5 的「自动交易」按钮": "The terminal has disabled automated trading: switch on MetaTrader 5's AutoTrading button",
		"不支持的成交方式（filling）：终端与服务器不一致":         "Unsupported filling mode: the terminal and the server disagree",
		"服务器返回未知错误": "The server returned an unknown error",
	} {
		if _, taken := en[zh]; taken {
			continue
		}
		en[zh] = enText
	}
}
