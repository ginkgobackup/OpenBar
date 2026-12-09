package main

import (
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// The account panel keeps what a trader sets there: the numbers it offers for
// the order's size, the terminal an order goes to, and whether it asks before
// sending. Everything in it is a choice, and a choice that is thrown away when
// the panel is closed is not one.
//
// The numbers are a line of text in one box, not a control per number: a
// trader types "0.01 0.05 0.1 0.5" once, and the buttons under the box are
// those numbers to press. What is typed is what is kept, so the box reads the
// same on the next run.

// mt5Preset is one way of sizing an order: the mode it belongs to, and the
// line of numbers the panel keeps for it.
type mt5Preset struct {
	mode  mt5SizeMode
	label string // 固定手数, 杠杆, 风控
	unit  string // 手, 倍, %
	def   string // what the box offers before anything is typed
	text  func(*settings) *string
	field func(*mt5TradeState) *string
}

// mt5Presets are the lines the panel can show — one per way of sizing an
// order, the same numbers pressed in three different meanings. The defaults
// are what a trader reaches for: the smallest lots a market usually trades and
// the round sizes above them, the multiples an account is usually run at, and
// the share of the balance a stop is usually put at.
var mt5Presets = []mt5Preset{
	{
		mode: mt5FixedLots, label: "固定手数", unit: "手", def: "0.01 0.05 0.1 0.5 1",
		text:  func(st *settings) *string { return &st.MT5Lots },
		field: func(s *mt5TradeState) *string { return &s.Volume },
	},
	{
		mode: mt5ByLev, label: "杠杆", unit: "倍", def: "1 2 5 10 20",
		text:  func(st *settings) *string { return &st.MT5Levs },
		field: func(s *mt5TradeState) *string { return &s.Leverage },
	},
	{
		mode: mt5ByRisk, label: "风控", unit: "%", def: "0.5 1 2 5",
		text:  func(st *settings) *string { return &st.MT5Risks },
		field: func(s *mt5TradeState) *string { return &s.RiskPct },
	},
}

// mt5PresetNumbers reads a line of numbers: spaces, commas and the punctuation
// a Chinese keyboard writes, in the order they were typed. What cannot be a
// size is dropped rather than refused — a line half typed is still a line.
func mt5PresetNumbers(text string) []float64 {
	out := []float64{}
	for _, f := range strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case ' ', '\t', ',', '，', '、', ';', '；':
			return true
		}
		return false
	}) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if !mt5HasPreset(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// mt5HasPreset is whether v is one of the numbers a line holds.
func mt5HasPreset(vs []float64, v float64) bool {
	for _, l := range vs {
		if math.Abs(l-v) < 1e-9 {
			return true
		}
	}
	return false
}

// mt5PresetText is a number as it is typed and kept: 0.1, not 0.100000000001.
func mt5PresetText(v float64) string {
	return strconv.FormatFloat(math.Round(v*1e8)/1e8, 'f', -1, 64)
}

// mt5PresetOf is the line the panel shows for a way of sizing an order.
func mt5PresetOf(mode mt5SizeMode) mt5Preset {
	for _, p := range mt5Presets {
		if p.mode == mode {
			return p
		}
	}
	return mt5Presets[0]
}

// mt5PresetValues are the numbers a line offers: what is typed, or the line's
// own where nothing has been typed yet.
func (a *application) mt5PresetValues(p mt5Preset) []float64 {
	if vs := mt5PresetNumbers(*p.text(&a.set)); len(vs) > 0 {
		return vs
	}
	return mt5PresetNumbers(p.def)
}

// mt5Lots are the fixed sizes the panel offers: where the bar's lot field
// starts, and what the picker steps through.
func (a *application) mt5Lots() []float64 {
	return a.mt5PresetValues(mt5Presets[0])
}

// mt5PickPreset sizes the next order the way the line does, with the number it
// names: a size is the mode and the figure together, and taking one without
// the other would size the order by something else.
func (a *application) mt5PickPreset(p mt5Preset, v float64) {
	s := a.mt5View()
	s.Size, *p.field(s) = p.mode, mt5PresetText(v)
	a.save() // the numbers the box holds are the trader's, as far as the file goes
}

// mt5SetConfirm keeps the panel's 二次确认 switch. It is kept as the
// exception — off — so that a settings file written before the switch existed
// still asks before it sends.
func (a *application) mt5SetConfirm(on bool) {
	if a.set.MT5SkipConfirm == !on {
		return
	}
	a.set.MT5SkipConfirm = !on
	a.save()
}

// mt5PresetsInit fills a line that has never been typed, so that the box and
// the buttons under it agree the first time the panel is opened. A line the
// trader emptied stays empty: an empty row is a choice too.
func (a *application) mt5PresetsInit() {
	changed := false
	for _, p := range mt5Presets {
		if t := p.text(&a.set); *t == "" {
			*t, changed = p.def, true
		}
	}
	if changed {
		a.save()
	}
}

// mt5PresetsSection is the panel's numbers: the way the order is being sized,
// the box that line is typed in, and the buttons those numbers make. The box
// follows the bar's mode, since the numbers only mean something as one: a
// fifth of the balance is not five lots.
func (a *application) mt5PresetsSection(c *ui.Context, t *ui.Theme, k palette) {
	s := a.mt5View()
	mode := s.Size
	if mode == "" {
		mode = mt5FixedLots
	}
	p := mt5PresetOf(mode)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, lang.T("预设")).FontSize(12).FontWeight(600).TextColor(t.Text)
		fixedText(c, ui.Span{Text: lang.F("%s（用空格隔开）", lang.T(p.label)), Size: 11, Color: t.TextMuted})
	})
	ui.TextInput(c.Key("mt5-presets"), p.text(&a.set)).FillWidth().Height(28).FontSize(12).
		FontFeatures("tnum").Background(k.bg).Placeholder(p.def).
		Label(lang.F("%s预设", lang.T(p.label))).
		Tooltip(lang.F("%s的预设数字：按顺序出现成下面的按钮，点一下就用它下单", lang.T(p.label)))
	ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
		for _, v := range a.mt5PresetValues(p) {
			text := mt5PresetText(v)
			on := math.Abs(mt5SizeNumber(*p.field(s))-v) < 1e-9 && mode == p.mode
			b := ui.ButtonBase(c.Key("mt5-preset-" + text)).Height(26).PaddingX(9).Shrink(0).Center().Radius(5).
				Cursor(ui.CursorPointer).Label(lang.F("%s %s", text, lang.T(p.unit))).
				Tooltip(lang.F("把%s设成 %s", lang.T(p.label), text))
			ink := t.Text
			switch {
			case on:
				b.Background(k.chosen).Border(1, k.accent.Alpha(0.5))
				ink = k.accent
			case b.Hovered():
				b.Background(k.hover).Border(1, k.line)
			default:
				b.Background(k.bg.Alpha(0.6)).Border(1, k.line)
			}
			if b.Children(func() {
				fixedText(c, span(text, 12, ink, 600))
			}).Clicked() {
				picked := v
				a.afterBuild(func() { a.mt5PickPreset(p, picked) })
			}
		}
	})
}
