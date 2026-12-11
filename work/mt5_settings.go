package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

// The MetaTrader 5 parts of the settings dialog live here, not in
// settings_view.go: a new upstream release rewrites that file, and every line
// of ours inside it is a conflict to resolve by hand. What is left of ours
// there is four calls.

// mt5SettingsOpened notes the terminal and the skew as the dialog opens, for
// 取消 to put back. The bar's shape is not one of them: it is chosen from the
// bar's own account panel, where the press is the change.
func (a *application) mt5SettingsOpened() {
	a.beforeMT5 = [2]string{a.set.MT5Terminal, a.mt5SkewText()}
}

// mt5SettingsKept applies what the dialog changed, on 确认.
func (a *application) mt5SettingsKept() {
	if [2]string{a.set.MT5Terminal, a.mt5SkewText()} == a.beforeMT5 {
		return
	}
	a.mt5.SetTerminal(a.set.MT5Terminal)
	a.mt5.SetSkew(a.set.MT5Skew)
	if a.reopenMT5 != nil {
		a.reopenMT5() // their charts, of another terminal, load again
	}
	// The panel trades where the charts read: a terminal chosen here is a
	// change of the account the bar's orders go to as well.
	a.mt5FollowChartTerminal()
}

// mt5SettingsCancelled puts the terminal and the skew back, on 取消.
func (a *application) mt5SettingsCancelled() {
	a.set.MT5Terminal = a.beforeMT5[0]
	if d, err := time.ParseDuration(a.beforeMT5[1]); err == nil && a.beforeMT5[1] != "" {
		a.set.MT5Skew = &d
	} else {
		a.set.MT5Skew = nil
	}
}

// mt5SettingsSection is the MetaTrader 5 part of the 数据源 page: which
// terminal the quotes come from, and how far its server clock runs ahead.
func (a *application) mt5SettingsSection(c *ui.Context, t *ui.Theme, k palette) {
	section(c, t, "MetaTrader 5")
	ui.Text(c, lang.T("本机装着的 MetaTrader 5 终端里的行情：黄金、外汇、股指 CFD、原油，券商报什么价，图上就是什么价，不用交易所 API。终端要开着并登录，只有 Windows 有这条路。品种搜 MT5:XAUUSD 或 黄金。")).
		FontSize(12).TextColor(t.TextMuted).MaxWidth(440).Padding(0, 0, 8, 0)
	terms := market.MT5Terminals()
	switch {
	case market.MT5Unsupported:
		ui.Text(c, lang.T("MT5 行情只在 Windows 上可用。")).FontSize(12).TextColor(t.TextMuted).MaxWidth(440)
	case len(terms) == 0:
		ui.Text(c, lang.T("没找到运行中的终端：先打开并登录 MetaTrader 5。")).FontSize(12).TextColor(k.down).MaxWidth(440)
	default:
		// The terminals by title, whose own text lang.T leaves as it is.
		opts := []option{{"", lang.T("自动（第一个应答的终端）")}}
		for _, tm := range terms {
			opts = append(opts, option{tm.Title, tm.Title})
		}
		row(c, "终端", func() {
			a.dropdown(c, "MT5 终端", opts, a.set.MT5Terminal, func(v string) {
				a.set.MT5Terminal = v
			}).Width(400).MaxWidth(400)
		})
		ui.Text(c, lang.F("找到 %d 个终端；两个以上要选一个，选错了看到的是另一个账户的报价。", len(terms))).
			FontSize(12).TextColor(t.TextMuted).MaxWidth(440).Padding(0, 0, 6, 0)
	}
	row(c, "服务器时差", func() {
		ui.TextInput(c.Key("mt5-skew"), &a.mt5SkewInput).Width(120).Height(28).FontSize(13).FontFeatures("tnum").
			Background(k.field).Placeholder(lang.T("自动")).Label(lang.T("服务器时差"))
		if d, err := time.ParseDuration(a.mt5SkewInput); a.mt5SkewInput == "" {
			ui.Text(c, lang.T("留空自动测：券商服务器时间比 UTC 快的钟点")).FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
		} else if err != nil {
			ui.Text(c, lang.T("写成 2h、2h30m 这样的钟点跨度")).FontSize(12).TextColor(k.down).Grow(1).MinWidth(0)
		} else {
			ui.Text(c, lang.F("按 +%s 算，不测", d.String())).FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
		}
	})
}

// mt5SkewText is the server skew as the settings show it: as typed, a
// duration ("2h"), or "" to measure it.
func (a *application) mt5SkewText() string { return a.mt5SkewInput }
