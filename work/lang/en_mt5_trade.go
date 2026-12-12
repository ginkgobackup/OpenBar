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
		"MT5 账户":       "MT5 account",
		"查看 MT5 账户与设置": "See the MT5 account and its settings",
		"净值 %s · 可用 %s · 点这里看账户与设置": "Equity %s · free %s · click for the account and its settings",
		"关闭 MT5 下单":    "Close MT5 ordering",
		"关闭 MT5 下单工具栏": "Close the MT5 order toolbar",
		// The eye and the handle are one pair: the bar put away, and the way
		// back to it. Each names what it does to the bar, not the bar.
		"隐藏工具条": "Hide the toolbar",
		"隐藏 MT5 下单工具栏：左下角的小图标会把它带回来": "Hide the MT5 order toolbar: the small icon in the chart's corner brings it back",
		// The pin holds the bar on one chart of a layout: the words say what
		// it is doing to the bar, which is not hiding it and not closing it.
		"钉住下单栏": "Pin the order bar",
		"钉住：工具条停在这张图表上，点到别的图表也不动": "Pin it: the bar stays on this chart whichever chart is clicked",
		"已钉在这张图表上，点一下让它跟着当前图表走":   "Pinned to this chart; click to let it follow the active chart again",
		"显示 MT5 下单工具栏":            "Show the MT5 order toolbar",
		"MT5 画线":                  "The MT5 lines on the chart",
		"隐藏 MT5 的所有画线（持仓、止损止盈、挂单、减仓线和全平线），减仓线和全平线照旧在后台监控": "Hide every line MT5 draws: positions, stops and targets, orders, cut and close lines — the cut and close lines are still watched in the background",
		"显示 MT5 的所有画线（持仓、止损止盈、挂单、减仓线和全平线）":                "Show every line MT5 draws: positions, stops and targets, orders, cut and close lines",
		"关闭 MT5 账户面板": "Close the MT5 account panel",
		"选择终端":        "Choose terminal",
		"未选择终端":       "No terminal chosen",
		"未连接":         "Not connected",
		"下单和图表用同一个终端：选这里，图表的行情也跟着换。": "Orders and the chart use one terminal: pick one here and the chart reads it too.",
		// The login is named, not only "Demo": two accounts on one machine
		// look alike in every other figure, and a live one says so in the
		// bar itself.
		"模拟 %d": "Demo %d",
		"实盘 %d": "Live %d",

		"MT5 手数":   "Lot size",
		"MT5 下单手数": "Order size",
		"手":        "lots",
		"请填写有效的手数": "Enter a valid lot size",
		"手数 %s 已经不在 %s 现在允许的范围里，请重新定手数": "A size of %s is outside what %s allows now; set it again",
		"账户已经换了，这张单不再发，请重新下单":           "The account has changed, so this order is not sent; place it again",
		"图表已经换了品种，这张单不再发":               "The chart is on another market now, so this order is not sent",
		"止损价格":   "Stop-loss price",
		"止盈价格":   "Take-profit price",
		"止损价格无效": "The stop-loss price is not valid",
		"止盈价格无效": "The take-profit price is not valid",
		"止盈 止损":  "Take profit / stop loss",

		// The stops of the next order, and the stops of a position already
		// held: two different things, each named for what it acts on.
		"新单止损止盈": "New order stops",
		"设置止损止盈": "Set stops",
		"止损止盈":   "Stops",
		"没有持仓的 ticket，无法设置止损止盈":  "No ticket on the position, so its stops cannot be set",
		"正在设置止损止盈…":              "Setting the stops…",
		"设置止损止盈时出错，详见 crash.log": "Setting the stops failed; see crash.log",
		"止损 %s · 止盈 %s":          "SL %s · TP %s",
		"止损 %s · 无止盈":            "SL %s · no TP",
		"无止损 · 止盈 %s":            "No SL · TP %s",
		"没有止损止盈":                 "No stops",

		// The lines drawn on the chart for the next order: the stop says
		// which way it goes, and the target stands on the other side. The bar
		// names them in one word, 画线.
		"画线下单":           "Draw order lines",
		"画线|Draw line":   "Draw line",
		"取消画线":           "Cancel the lines",
		"按画线下单":          "Send the drawn order",
		"还没有行情报价，无法画线":   "No quote yet, so there is nothing to draw the lines around",
		"还没有画线：先点「画线下单」": "No lines drawn yet: press \"Draw order lines\" first",
		"止损线要拖到现价的上方或下方": "Drag the stop line above or below the price",
		"止损线：先在信息条上解锁，再按住拖动，松手放下；在现价下方是买多，在上方是卖空": "Stop line: unlock it on the info tag first, then hold and drag it, letting go to put it down; under the price it is a long, over it a short",
		"止盈线：先在信息条上解锁，再按住拖动，松手放下；要在现价的另一侧":        "Target line: unlock it on the info tag first, then hold and drag it, letting go to put it down; it belongs on the other side of the price",
		"解锁：按下这把锁，之后才能拖动这条线":                      "Unlock: press this padlock, and the line can then be dragged",
		"已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁":          "Unlocked: the line can be dragged; dropping it locks it again, and so does leaving it alone for a moment",
		"止损 %s":    "Stop %s",
		"止盈 %s":    "Target %s",
		"盈亏比 1:%s": "R:R 1:%s",
		"图表按买价画：卖出的止损止盈已加上点差，K 线触线即成交": "The chart is drawn in the bid: a short's stop and target have the spread added, so a bar touching the line fills it",
		"打到止损时亏掉余额的百分之几；止损由画线下单的两条线决定": "How much of the balance a stop would lose; the stop is the line drawn for the order",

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
		"只管下单栏的买卖单和画线下单；图表上的挂单点一下就发出，平仓、反手、减半各自点两次": "For the bar's buy and sell and the orders drawn on the chart; a pending line goes out on one press, while close, reverse and half each ask with a second press of their own",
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

		"已成交：%s %s %s 手，成交价 %s":             "Filled: %s %s %s lots at %s",
		"部分成交：%s %s %s 手，成交价 %s，还有 %s 手没成交": "Partly filled: %s %s %s lots at %s, with %s lots left unfilled",
		"已平仓 #%d，成交价 %s":                    "Closed #%d at %s",
		"#%d 只平掉了 %s 手，还剩 %s 手":             "#%d: only %s lots closed, %s lots still open",
		"%s 离现价不足 %d 点，本品种要求至少这么远":          "%s is closer than %d points to the quote, which this market does not allow",
		// A waiting order is filled at its own price, so its stop and target
		// are judged against that price rather than the quote.
		"%s 要高于挂单价 %s":   "%s has to be above the order's price of %s",
		"%s 要低于挂单价 %s":   "%s has to be below the order's price of %s",
		"%s 离挂单价不足 %d 点": "%s is closer than %d points to the order's price",

		// Which position a close shuts is the whole of what the trader picks:
		// the list names each by its ticket, and the pill's ✕ asks twice.
		"按住面板的空白处拖动，可以把它移到别处": "Press the panel's empty space and drag to move it",
		"平仓 #%d":            "Close #%d",
		"再点一次：#%d 平仓":       "Press again: close #%d",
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
		"下单检查失败：%v":                          "Checking the order failed: %v",
		"下单请求失败：%v":                          "Sending the order failed: %v",
		"方向无效：%s":                            "Invalid side: %s",
		"订单类型无效：%s":                          "Invalid order type: %s",
		"手数 %s 无效：%s 的最小手数 %s、步长 %s、最大 %s":   "Invalid lot size %s: %s trades at least %s, in steps of %s, at most %s",
		"平仓手数无效：%s":                          "Invalid lot size to close: %s",
		"终端现在登录的是账户 %s（%s），不是 %s：拒绝发单":       "The terminal is logged into account %s (%s), not %s: the order was refused",
		"终端登录的实盘账户 %s（%s）还没解锁：先在「MT5 账户」面板确认这个账户": "The terminal is logged into real account %s (%s), which is not unlocked: confirm it in the MT5 account panel first",
		"%s 的服务器禁止交易":     "The server forbids trading %s",
		"%s 只允许卖出（服务器限制）": "%s is sell-only (the server's rule)",
		"%s 只允许买入（服务器限制）": "%s is buy-only (the server's rule)",
		"%s 只允许平仓（服务器限制）": "%s is close-only (the server's rule)",
		"%s 没有报价：市场可能已关闭": "%s has no quote: the market may be closed",
		"%s（服务器：%s）":      "%s (server: %s)",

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
		// A broker's markets as a terminal lists them: the metals, the groups
		// they come in, and the CFDs a chart of them is titled with, and the
		// settings that choose which terminal they come from.
		"贵金属":  "Metals",
		"能源":   "Energy",
		"交叉外汇": "Crosses",
		"模拟账户": "Demo account",
		"手数 %s 不在 %s 的 %s~%s 之内（步长 %s）": "Lot %s is outside %s's %s~%s (step %s)",
		"黄金/美元":      "Gold / US Dollar",
		"白银/美元":      "Silver / US Dollar",
		"黄金/欧元":      "Gold / Euro",
		"铂金/美元":      "Platinum / US Dollar",
		"钯金/美元":      "Palladium / US Dollar",
		"WTI原油":      "WTI Crude Oil",
		"布伦特原油":      "Brent Crude Oil",
		"天然气":        "Natural Gas",
		"比特币":        "Bitcoin",
		"以太坊":        "Ethereum",
		"美元/新加坡元":    "US Dollar / Singapore Dollar",
		"美元/港币":      "US Dollar / Hong Kong Dollar",
		"美元/墨西哥比索":   "US Dollar / Mexican Peso",
		"美元/南非兰特":    "US Dollar / South African Rand",
		"美元/土耳其里拉":   "US Dollar / Turkish Lira",
		"道琼斯工业指数":    "Dow Jones",
		"纳斯达克100指数":  "Nasdaq 100",
		"标普500指数":    "S&P 500",
		"罗素2000指数":   "Russell 2000",
		"德国DAX40指数":  "DAX 40",
		"英国富时100指数":  "FTSE 100",
		"法国CAC40指数":  "CAC 40",
		"欧洲斯托克50指数":  "Euro Stoxx 50",
		"日经225指数":    "Nikkei 225",
		"澳洲ASX200指数": "ASX 200",
		"富时中国A50指数":  "FTSE China A50",
		"本机装着的 MetaTrader 5 终端里的行情：黄金、外汇、股指 CFD、原油，券商报什么价，图上就是什么价，不用交易所 API。终端要开着并登录，只有 Windows 有这条路。品种搜 MT5:XAUUSD 或 黄金。": "The markets of the MetaTrader 5 terminal installed here: gold, forex, index CFDs, oil, at the prices the broker quotes, with no exchange API in between. The terminal has to be open and logged in, and only Windows has this route. Search MT5:XAUUSD or gold.",
		"MT5 行情只在 Windows 上可用。": "MT5's markets are only on Windows.",
		"自动（第一个应答的终端）":          "Automatic (the first terminal that answers)",
		"服务器时差":                 "Server clock offset",
		"写成 2h、2h30m 这样的钟点跨度":   "Write an offset such as 2h or 2h30m",
		"按 +%s 算，不测":            "Taken as +%s, not measured",
		"MT5":                   "MT5",
		"MetaTrader 5":          "MetaTrader 5",
		"没找到运行中的终端：先打开并登录 MetaTrader 5。": "No running terminal found: open MetaTrader 5 and log in first.",
		"MT5 终端": "MT5 terminal",
		"找到 %d 个终端；两个以上要选一个，选错了看到的是另一个账户的报价。": "Found %d terminals; pick one when there is more than one, since the wrong one shows another account's quotes.",
		"留空自动测：券商服务器时间比 UTC 快的钟点":             "Leave empty to measure it: how far the broker's server clock runs ahead of UTC",

		// How the next order's size is decided, and what it is decided from.
		// The mode that is the lots typed is called 手数, which the panel's
		// closing by lots already says: one word for one thing.
		"风控":    "Risk",
		"手数怎么定": "How the size is decided",
		// The numbers the bar's size field has been set to, beside the field.
		"最近用过的%s": "Recent %s",
		"最近用过的%s：点一下就用这个数下单": "Recent %s: one press sizes the order with it",
		// The multiple the drawn order runs at, read beside its button.
		"杠杆": "Leverage",
		"按现在的线和账户净值算：这一单的市值是净值的多少倍": "On the lines as they stand and the account's equity: how many times the equity this order's worth is",
		"风险占余额的百分比":        "Risk as a percent of the balance",
		"杠杆倍数":             "Leverage multiple",
		"倍":                "×",
		"%.1f 倍":           "%.1f×",
		"这一单 %s 手":         "This order is %s lots",
		"账户 1:%d":          "Account 1:%d",
		"账户 1:%d · 这一单 %s": "Account 1:%d · this order %s",
		"这一单的市值是净值的多少倍；手数向下取整，不会超过这个倍数":            "How many times the equity this order's worth is; the size is cut down, never above this multiple",
		"风控模式必须先设止损：没有止损就不知道这一单能亏多少":               "Risk sizing needs a stop-loss first: without one there is no telling what the order may lose",
		"请填写 0 到 100 之间的风险比例":                      "Enter a risk between 0 and 100 percent",
		"请填写有效的杠杆倍数":                               "Enter a valid leverage",
		"按 %s%% 风险算不出 %s 的手数：不足最小手数 %s，或还没读到品种的规则": "No size for %s at %s%% risk: under the minimum of %s lots, or the market's rules are not read yet",
		"按 %s 倍杠杆算不出 %s 的手数：不足最小手数 %s，或还没读到品种的规则":  "No size for %s at %s× leverage: under the minimum of %s lots, or the market's rules are not read yet",
		"还没有行情报价，无法计算手数":                           "No quote yet, so the size cannot be worked out",
		"还没有读到品种的规则":                               "The market's rules have not been read yet",
		"正在读这个品种的规则":                               "Reading this market's rules",
		"还没有行情报价，无法判断止损止盈离现价多远":                    "No quote yet, so how far a stop or target has to sit cannot be judged",

		// Why an order cannot be sent right now, as a button says it.
		"上一笔交易还没回来": "The last trade has not come back yet",
		"正在读取账户":    "Reading the account",
		"终端不允许交易":   "The terminal does not allow trading",

		// 画线下单: the pair drawn on the chart for the next order.
		"在现价上下各画一条线并跟随鼠标，点一下图表落定（Esc 取消）：止损线在现价下方是买多，在上方是卖空；落定后按住止损线或止盈线拖动即可移动，松手落下，点线或标签不会移动它，Esc 把线放回移动前的位置，然后按市价下单": "Puts a line either side of the price and follows the pointer until a click on the chart stands them (Escape cancels): a stop under the price is a long, a stop over it is a short; once stood, hold the stop or the target and drag it, and let go to put it down. A click on a line or its tag moves nothing; Escape puts the line back where it was moved from. Then send at market",
		"移动鼠标定位，点击图表落定":        "Move the pointer to place them, click the chart to stand them",
		"移动鼠标定位，点击图表落定，Esc 取消": "Move the pointer to place them, click the chart to stand them, Escape cancels",
		// The price the terminal will hold for a short's stop: the line plus
		// the spread the ask reaches it by.
		"终端 %s": "Terminal %s",
		"；空单按卖价成交，终端里的止损比这条线高一个点差": "; a short is closed at the ask, so the stop the terminal holds sits one spread above this line",
		"先在图表上点击一下，把两条线落定":         "Click the chart first, to stand the two lines",
		"%s %s 手，市价，%s":            "%s %s lots, at market, %s",
		"止损 %s，止盈 %s":              "stop %s, target %s",
		"止损 %s，不设止盈":               "stop %s, no target",
		"止盈开关：关掉后只发止损，不设止盈；再打开时止盈回到按盈亏比算的位置": "Target switch: off, only the stop is sent and no target is set; on again, the target comes back where the reward-to-risk ratio puts it",
		"先松开鼠标，把这条线放下":   "Let go of the mouse first, to put this line down",
		"松手就落定，Esc 放回原位": "Let go and it stands; Escape puts it back",
		// A position's own stops: the line is the handle, the pointer drags
		// it, and letting go of the button is what sends it. A stop the
		// position does not carry is drawn from the pill's mark, and a press
		// on the chart is what puts that one down — its tag follows the
		// pointer, so the tag takes no pointer of its own.
		"松开落定，Esc 放弃":           "Release to stand it, Escape to abandon the move",
		"画一条线：落在开仓价上方是%s，下方是%s": "Draws a line: over the entry price it becomes %s, under it %s",
		"已给 #%d 设上%s %s":        "Set #%d's %s at %s",
		// The rail at the end of a pill: which of the two protective prices
		// the position has, said in words for whoever cannot read its colour.
		"未设止损和止盈":  "No stop-loss and no take-profit",
		"只设了止损":    "Stop-loss only",
		"只设了止盈":    "Take-profit only",
		"止损和止盈都已设": "Stop-loss and take-profit both set",
		// A position's tag on the chart: what it says at rest, and the three
		// things it offers while the pointer is on it.
		"反手 #%d：平掉这一仓，反向开同样多": "Reverse #%d: shut it and open the same size the other way",
		"再点一次：#%d 反手":         "Click again: reverse #%d",
		"减半 #%d：平掉一半":         "Halve #%d: close half of it",
		"再点一次：#%d 减半":         "Click again: halve #%d",
		"这里不能放":               "It cannot be put here",
		"这个持仓已经不在了":           "This position is no longer there",
		"已把 #%d 的%s改到 %s":     "Moved #%d's %s to %s",
		// 画线下单: an order from a long or short box drawn on the chart.
		"只有多头和空头画线可以下单":          "Only a long or a short box can place an order",
		"这个画线还没有入场价、止盈和止损":       "This drawing has no entry, target and stop yet",
		"画线的入场价、止损和止盈都要有价格":      "The box's entry, stop and target all need a price",
		"还没有行情报价，无法判断画线入场价的委托类型": "No quote yet, so the kind of order the box's entry asks for cannot be told",
		"%s 不允许交易":               "%s does not allow trading",
		"%s 只允许买入":               "%s allows buying only",
		"%s 只允许卖出":               "%s allows selling only",
		"%s 只允许平仓":               "%s allows closing only",
		"%s %s 手，%s，止损 %s，止盈 %s": "%s %s lots, %s, stop %s, target %s",
		"画线按图表的买价画：买入的委托价、卖出的止损止盈已加上点差，K 线触线即成交": "The box is drawn in the chart's bid: a buy's order price and a sell's stop and target have the spread added, so a bar touching the line fills it",

		// A stop on the wrong side of the price, whatever the market's own
		// minimum distance is.
		"止损在现价的错误一侧：多单的止损要低于现价，空单的止损要高于现价": "The stop is on the wrong side of the price: a long's stop must sit below it, a short's above it",
		"止盈在现价的错误一侧：多单的止盈要高于现价，空单的止盈要低于现价": "The target is on the wrong side of the price: a long's target must sit above it, a short's below it",

		// A position's own stops, drawn on the chart and carried by the
		// pointer, taken from the position's tag.
		"先点一下图表，把画线下单的线放下": "Click the chart first, to put down the lines drawn for the order",
		"已取消 #%d 的%s":      "Cancelled #%d's %s",
		"把 #%d 的%s从服务器上删掉": "Take #%d's %s off the server",

		// 持仓管理: the list of what can be done to each position.
		"本工具":           "This app",
		"手动":            "Manual",
		"减仓手数要是大于 0 的数": "The size to close must be a number above 0",
		"注意：#%d 来自外部（magic=%d），反手会用本工具的 magic 反向新开一仓。再点一次执行": "Note: #%d comes from elsewhere (magic=%d); a reversal opens a new position under this tool's magic. Click again to run it",
		"减仓手数不是有效的数字": "The size to close is not a valid number",
		"这个账户按最老的持仓先平：不能指定某一笔部分平仓，只能全平": "This account closes the oldest position first: a chosen position cannot be partly closed, only closed in full",
		"这个账户按最老的持仓先平：只能先平 #%d":         "This account closes the oldest position first: only #%d can be closed now",
		"正在减仓 #%d %s 手…":                     "Closing #%d %s lots…",
		"减仓时出错，详见 crash.log":                 "The partial close failed; see crash.log",
		"已减仓 #%d %s 手，成交价 %s":                "Closed #%d %s lots at %s",
		"减仓 #%d 只成交了 %s 手，成交价 %s，剩下的还在持仓里":   "#%d: only %s lots closed at %s; the rest is still open",
		"没有持仓的 ticket，无法反手":                  "The position carries no ticket, so it cannot be reversed",
		"正在反手 #%d…":                          "Reversing #%d…",
		"反手时出错，详见 crash.log":                 "The reversal failed; see crash.log",
		"反手失败：#%d 没有平掉（%s），没有反向开仓":           "Reversal failed: #%d was not closed (%s), and nothing was opened the other way",
		"反手没有执行：#%d 一手都没平掉，没有反向开仓":           "No reversal: not a lot of #%d closed, so nothing was opened the other way",
		"已平掉 #%d %s 手，但反向开仓失败：%s":            "Closed #%d %s lots, but opening the other way failed: %s",
		"已平掉 #%d %s 手，但反向开仓失败：%s；这个品种现在没有持仓": "Closed #%d %s lots, but opening the other way failed: %s; this market has no position now",
		"已反手：平掉 #%d %s 手，反向 %s %s 手，成交价 %s":  "Reversed: closed #%d %s lots and went %s %s lots at %s",
		"持仓管理":   "Positions",
		"打开持仓管理": "Open the position panel",
		"打开持仓管理：手减、反手，以及之后的减仓线": "Open the position panel: cut, reverse, and the reduce lines to come",
		"关闭持仓管理":      "Close the position panel",
		"%d 笔 · %s 手": "%d positions · %s lots",
		"减少：百分比每次 5，手数每次一个步长":                 "Less: 5 points of a percentage, or one step of a lot",
		"增加：百分比每次 5，手数每次一个步长":                 "More: 5 points of a percentage, or one step of a lot",
		"减仓手数或百分比":                            "Lots or percentage to close",
		"直接输入数字；带 % 按百分比算，带「手」按手数算；不带就按当前模式算": "Type a number: with % it is a percentage, with 手 or lot it is lots, and bare it is read in the current mode",
		"手数": "Lots",
		"现在按手数减仓；点一下改成按百分比": "Closing by lots now; click to close by percentage",
		"现在按百分比减仓；点一下改成按手数": "Closing by percentage now; click to close by lots",
		"按仓位的 %.0f%% 减仓":    "Close %.0f%% of the position",
		"点差 %s 点":           "Spread %s points",
		" · 每手点差成本 %s":      " · %s per lot",
		"单号":                "Ticket",
		"盈亏":                "P/L",
		"来源":                "Source",
		"这个品种没有持仓":          "No positions in this market",
		"减仓线：下一阶段开放":        "Reduce line: comes with the next stage",
		"减仓":                "Reduce",
		"全平":                "Close all",
		"手减":                "Cut",
		"确认?":               "Sure?",
		"立刻按上面的手数或百分比减仓；点一下确认，再点一下执行":          "Close the size above at once; click to arm, click again to send",
		"平掉这一笔，再反向开同样手数；点一下确认，再点一下执行":          "Close this position and open the same size the other way; click to arm, click again to send",
		"立刻按市价平掉整笔（只这一笔，不按上面的手数）；点一下确认，再点一下执行": "Close this position whole at market (this one only, not the size above); click to arm, click again to send",
		"关闭 #%d 的%s": "Remove #%d's %s",
		"按最老持仓先平的账户：只能全平":             "Oldest-first account: full closes only",
		"服务器自己挑最老的那笔平掉，所以不能指定某一笔部分平仓": "The server picks the oldest position to close, so a chosen one cannot be partly closed",
		"上一页": "Previous page",
		"下一页": "Next page",
		"清空线": "Clear lines",
		"先点一下图表，把手里的线放下":               "Click the chart first to put down the line in hand",
		"这条线离现价太近：再远一点，触线即平":           "This line is too close to the price: put it further away, it closes on touch",
		"已取消 #%d 的%s线":                 "Cancelled #%d's %s line",
		"#%d 已经不在持仓里了，%s线随之取消":         "#%d is no longer open, so its %s line is dropped with it",
		"已取消全部减仓线和全平线":                 "Cancelled every reduce line and close-all line",
		"余量":                           "Remainder",
		"%s线触发：正在平掉 #%d %s 手…":         "%s line reached: closing #%d %s lots…",
		"%s线触发，但 #%d 没有平掉：%s":          "%s line reached, but #%d was not closed: %s",
		"已平掉 #%d %s 手，成交价 %s":          "Closed #%d %s lots at %s",
		"#%d 只成交了 %s 手：剩下 %s 手留了一条余量线": "#%d only filled %s lots: a remainder line was left for the other %s lots",
		"%s线触发：已平掉 #%d %s 手，成交价 %s":    "%s line reached: closed #%d %s lots at %s",
		"收盘后平": "On close",
		"收盘后平仓：K 线收盘越过这条线才确认，之后触及该 K 线的极值即平；关掉则触线即平": "Close on bar close: it is confirmed only when a bar closes beyond this line, and then it closes when the price touches that bar's extreme; off, it closes on touch",
		"取消这条线":         "Cancel this line",
		"取消这条线：不再监控":    "Cancel this line: it is no longer watched",
		"不会触发":          "Will not fire",
		"已确认，等 %s":      "Confirmed, waiting for %s",
		"按住拖动，松手落定":     "Hold and drag, release to stand it",
		"松开放下，Esc 放回原位": "Let go to put it down, Escape to put it back",
		"松手落定":          "Release to stand it",
		"点一下图表，把这条线放下":  "Click the chart to put this line down",
		// A line's money: the whole position at the line's price, and what
		// the lots the line closes are worth there.
		"全部 %s":      "Total %s",
		"平掉 %s 手 %s": "Closed %s lots %s",
		"盈亏按这条线的价格估算：全部指整笔持仓，平掉指这条线减掉的那部分；含隔夜利息和手续费，按手数摊分":   "P/L is estimated at the line's price: Total is the whole position, Closed is the part this line takes off; swap and commission included, shared by size",
		"在图上画一条减仓线：价格到线时按上面的手数或百分比减仓；点一下画线，再点一下图表落定":         "Draw a reduce line on the chart: when the price reaches it, the size or percentage above is closed; click to draw, click the chart to stand it",
		"在图上画一条全平线：价格到线时平掉整笔；只在软件内监控，不发送止损止盈；点一下画线，再点一下图表落定": "Draw a close-all line on the chart: when the price reaches it the whole position is closed; it is watched here only and sends no stop or target; click to draw, click the chart to stand it",
		"（不会触发）":     " (will not fire)",
		"（已确认，等 %s）": " (confirmed, waiting for %s)",
		"在图上点这条线可以移动它；下面两个按钮是让它等收盘，和取消": "Click this line on the chart to move it; the two buttons beside it make it wait for a close, and cancel it",
		"收盘":          "Close",
		"取消全部减仓线和全平线": "Cancel every reduce line and close-all line",
		// The lines are watched by a background job of their own, not by the
		// panel: it says so, and says why when a market could not be read.
		"后台监控中：%d 条线": "Watched in the background: %d lines",
		"后台监控中断：%s":   "The background watch is stopped: %s",
		"线在后台监控：面板关着、图表切到别的品种时也照常触发": "The lines are watched in the background: they still fire with this panel closed and the chart on another market",
		// What an older lines file left behind: stops on the server that this
		// version does not watch, take back, or know the prices of.
		"旧版有 %d 条全平线给服务器留过止损，本版不再管理：请到终端里核对这些持仓的止损": "An earlier version left %d full-close lines' stops on the server and this one does not manage them: check those positions' stops in the terminal",
		"旧版放线时会把线价发给服务器当止损；现在全平线只在软件里监控，那些止损不会被撤销":  "An earlier version sent a line's price to the server as a stop; a full-close line is watched here only now, and those stops are not withdrawn",
		"知道了":    "Got it",
		"收起这条提示": "Dismiss this note",

		// 挂单: what the market is waiting for, drawn on the chart.
		"挂单":                 "Pending",
		"类型":                 "Type",
		"方向":                 "Side",
		"价格":                 "Price",
		"撤单 #%d（点两次）":        "Cancel #%d (press twice)",
		"再点一次：撤单 #%d":        "Press again to cancel #%d",
		"正在撤单 #%d…":          "Cancelling #%d…",
		"已撤单 #%d":            "Cancelled #%d",
		"撤单时出错，详见 crash.log": "Cancelling failed; see crash.log",
		"没有挂单的 ticket，无法撤单":  "The pending order carries no ticket, so it cannot be cancelled",
		"按住%s线拖动，松手落定；✕ 清掉":        "Hold the %s line and drag it, let go to stand it; ✕ clears it",
		"正在改 #%d 的止损止盈…":           "Changing #%d's stops…",
		"已改 #%d：止损 %s，止盈 %s":       "#%d's stops set: stop %s, target %s",
		"改挂单的止损止盈时出错，详见 crash.log": "#%d's stops could not be changed; see crash.log",
		"这张挂单已经不在了":                "That pending order is gone",

		// 画线挂单: one line becomes a real pending order at its price. The
		// bar names it in one word, 挂单.
		"画线挂单":          "Pending line",
		"挂单|Pending":    "Pending",
		"取消挂单":          "Cancel the line",
		"放弃挂单":          "Drop the order",
		"挂单 %s":         "Order %s",
		"%s 挂单 %s @ %s": "%s pending %s @ %s",
		"按这个方向挂单：%s":    "Place the order this way: %s",
		"移动鼠标定位，点一下图表落定；落下后点线还能再移动，方向在买/卖上切换，止损止盈在下面两行": "Move the pointer to place it, and click the chart to stand it; a stood line can be picked up again, Buy and Sell switch the side, and the two rows below are its stop and target",
		"画一条%s线：点一下图表放下":       "Draw the %s line: click the chart to put it down",
		"重新拿起%s线；点一下图表放下，✕ 清掉": "Pick the %s line up again; click the chart to put it down, or ✕ to clear it",
		"清掉%s": "Clear the %s",
		"移动鼠标定位，点一下图表落定": "Move the pointer to where it belongs, then click the chart to stand it",
		"先在图表上点击一下，把线落定": "Click the chart once to stand the line first",
		"在现价之外画一条线：线跟随鼠标，点一下图表落定；落下后按住线还能再拖，买/卖在标签上切换，价格越过现价是止损单、不到是限价单；发出后由服务器持有，程序关着也会成交": "Draw a line away from the quote: it follows the pointer and a click on the chart stands it; once stood, hold it to drag it again. Buy and Sell switch on the tag; beyond the quote is a stop order and short of it a limit. Once sent the server holds it, so it fills with OpenBar shut",
		"还没有挂单线：先点「画线挂单」":            "No pending line yet: press 画线挂单 first",
		"挂单价要拖到现价之外：太近了会立刻成交":        "The order's price has to be away from the quote: this close it would fill at once",
		"挂单价离现价太近：本品种要求至少 %d 点":      "The order's price is too close to the quote: this market asks for at least %d points",
		"挂单价已经不在现价之外了：这张单不再成立，请重新画线": "The market has moved past the order's price, so this order no longer holds; draw the line again",
		"已挂单：%s %s %s 手，委托价 %s":      "Order placed: %s %s %s lots at %s",

		// A real account: locked until somebody answers for it by name, and
		// asked about on every order even when the switch says otherwise.
		"实盘账户还没解锁：在「MT5 账户」面板里确认用这个账户交易": "This real account is not unlocked yet: confirm it in the MT5 account panel before trading",
		"结果未知…":  "Outcome unknown…",
		"收起这条消息": "Dismiss this message",
		"下单消息":   "Ordering message",
		"价格离现价只有 %s 点，本品种在 %s 点内冻结一切改单和撤单：往远处放": "The price is only %s points from the quote, and this market freezes every change and cancellation within %s points: move it further out",
		"这笔请求正被服务器处理：等几秒再看持仓，不要重复提交":            "The server is still processing this request: wait a few seconds and check the positions; do not submit it again",
		"订单或持仓被冻结：价格离现价太近，本品种在这个距离内不接受改单":       "The order or position is frozen: the price is too close to the quote, and this market does not accept changes within that distance",
		"实盘账户：余额是真实资金，下单现在是锁定的。":                "Real account: the balance is real money, and ordering is locked.",
		"解锁实盘交易": "Unlock real trading",
		"用这个实盘账户下单：要确认账户号":       "Trade this real account: its number has to be confirmed",
		"用实盘账户 %d 交易？":           "Trade with real account %d?",
		"%s · 余额 %s":             "%s · balance %s",
		"确认后会用真实资金下单，第一笔先用最小手数。": "Once confirmed this panel trades real money. Start with the smallest lot.",
		"用真实资金下单，止损失效时会造成真实亏损":   "Trades real money: a stop that fails is a real loss",
		"确认：用账户 %d":              "Confirm: use account %d",
		"不改，继续只读":                "Leave it, read-only",
		"实盘交易已解锁":                "Real trading unlocked",
		"锁定":                     "Lock",
		"停止用这个实盘账户下单":            "Stop trading this real account",
		"实盘账户始终二次确认，这个开关只对模拟账户生效。": "A real account always asks for confirmation; this switch applies to demo accounts only",

		// A netting account holds a market one way at a time, so an opposite
		// order there is not the new trade the panel shows a risk for.
		"净额账户上这笔单会先平掉现有的 %s %s 手（#%d），不是新开仓；要反手请用持仓条的「反手」": "On a netting account this order shrinks the %s %s lots already open (#%d) instead of opening a new trade; to reverse, use 「反手」 on the position row",

		// The toolbar's shape, as the bar's account panel offers it: the same
		// ten controls placed differently, the name of each placement, and
		// why the press needs nothing after it.
		"下单工具栏":     "Order toolbar",
		"下单栏形态":     "Order bar shape",
		"MT5 下单栏形态": "MT5 order bar shape",
		"换了就是换了，不用确认。横条浮在图上，按住可以拖走；顶部通栏和底部通栏各占页面一行、横跨所有图表。": "The press is the change — nothing to confirm. The strip floats over the chart and can be dragged aside; the top and bottom bands each take a row of the page and span every chart.",
		"横条":   "Strip",
		"顶部通栏": "Top band",
		"底部通栏": "Bottom band",

		// A send that timed out may have been taken.
		"下单结果未知（%v）：服务器可能已经收到，先看持仓和挂单，不要直接重发": "The order's outcome is unknown (%v): the server may already have it — check the positions and pending orders before sending again",

		// The codes a real account answers with.
		"与服务器没有连接：检查终端是否在线":          "No connection to the trade server: check that the terminal is online",
		"这个账户只允许实盘操作：模拟账户被服务器拒绝":     "This account allows real trading only: the server refused a demo one",
		"订单类型或价格无效：服务器不接受这笔单":        "Invalid order type or price: the server will not take this order",
		"这笔持仓已经平掉了：刷新后再看":            "That position is already closed: refresh to see what is left",
		"平仓手数无效：与这笔持仓允许的数量不符":        "Invalid close volume: not a size this position allows",
		"这个账户只允许平仓，不允许开新仓":           "This account allows closing only, not opening",
		"这个账户按最老的持仓先平（FIFO），不能指定这一笔": "This account closes the oldest position first (FIFO): this one cannot be chosen",
		"这个账户不允许对冲：反方向的单会先平掉现有持仓":    "This account does not allow hedging: an opposite order closes what is open first",
	} {
		if _, taken := en[zh]; taken {
			continue
		}
		en[zh] = enText
	}
}
