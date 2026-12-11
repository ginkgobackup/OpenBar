package main

import (
	"math"
	"strconv"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// The bar's size field remembers the numbers it is set to, and the menu beside
// the field is those numbers: newest first, one press away, so that the size
// sent a hundred times is not typed a hundred times.
//
// Nothing here is edited. There is no list to keep up and no box to fill in: the
// bar writes the list as it is used — a figure put in the field and sent, or a
// figure typed and submitted — and a number that stops being used falls off the
// end. What is kept in the settings is what the trader did, not what the trader
// had to remember to write down.
//
// One list per way of sizing an order, since a number only means something as
// one of the three: a fifth of the balance is not five lots.

// mt5MaxRecall is how many numbers a list holds before the oldest drops off.
// A menu does not scroll: it is read at a glance or it is the wrong menu.
const mt5MaxRecall = 8

// mt5Preset is one way of sizing an order: the mode it belongs to, and the
// numbers the field has been set to in that mode.
type mt5Preset struct {
	mode  mt5SizeMode
	label string // 手数, 杠杆, 风控
	unit  string // 手, 倍, %
	// def is where the list starts: the smallest lots a market usually
	// trades and the round sizes above them, the multiples an account is
	// usually run at, and the share of the balance a stop is usually put at.
	// It is offered, not written down: the first number the trader sets
	// becomes the list's newest, and the defaults trail it.
	def   []float64
	seen  func(*settings) *[]float64
	field func(*mt5TradeState) *string
}

// mt5Presets are the three ways of sizing an order, in the order the mode menu
// offers them.
var mt5Presets = []mt5Preset{
	{
		mode: mt5FixedLots, label: "手数", unit: "手", def: []float64{0.01, 0.05, 0.1, 0.5, 1},
		seen:  func(st *settings) *[]float64 { return &st.MT5LotSizes },
		field: func(s *mt5TradeState) *string { return &s.Volume },
	},
	{
		mode: mt5ByLev, label: "杠杆", unit: "倍", def: []float64{1, 2, 3, 5, 10},
		seen:  func(st *settings) *[]float64 { return &st.MT5LevSizes },
		field: func(s *mt5TradeState) *string { return &s.Leverage },
	},
	{
		mode: mt5ByRisk, label: "风控", unit: "%", def: []float64{0.5, 1, 2, 5},
		seen:  func(st *settings) *[]float64 { return &st.MT5RiskSizes },
		field: func(s *mt5TradeState) *string { return &s.RiskPct },
	},
}

// mt5PresetText is a number as it is typed and kept: 0.1, not 0.100000000001.
func mt5PresetText(v float64) string {
	return strconv.FormatFloat(math.Round(v*1e8)/1e8, 'f', -1, 64)
}

// mt5PresetOf is the way an order is sized: the lot one where the bar has not
// chosen yet, as the bar itself reads it.
func mt5PresetOf(mode mt5SizeMode) mt5Preset {
	for _, p := range mt5Presets {
		if p.mode == mode {
			return p
		}
	}
	return mt5Presets[0]
}

// mt5Remembered are the numbers the menu offers: what the bar has been set to,
// or the defaults where it has never been set.
func (a *application) mt5Remembered(p mt5Preset) []float64 {
	if vs := *p.seen(&a.set); len(vs) > 0 {
		return vs
	}
	return p.def
}

// mt5Remember puts a number at the front of its list: what was just used is
// what is reached for next. A number already in the list moves rather than
// repeats, and the oldest falls off at the end.
func (a *application) mt5Remember(p mt5Preset, v float64) {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	old := a.mt5Remembered(p)
	next := []float64{v}
	for _, o := range old {
		if math.Abs(o-v) < 1e-9 {
			continue
		}
		if len(next) == mt5MaxRecall {
			break
		}
		next = append(next, o)
	}
	if len(next) == len(old) {
		same := true
		for i := range next {
			if math.Abs(next[i]-old[i]) > 1e-9 {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	*p.seen(&a.set) = next
	a.save()
}

// mt5RememberSize writes down the figure the bar is set to, for the way it is
// sizing the order: the lots, the multiple, or the share of the balance. It is
// called where an order is made, which is when the figure has been decided.
func (a *application) mt5RememberSize() {
	s := a.mt5View()
	p := mt5PresetOf(s.Size)
	if v := mt5SizeNumber(*p.field(s)); v > 0 {
		a.mt5Remember(p, v)
	}
}

// mt5UseRemembered sizes the order with a number the menu offered, and moves it
// to the front: it was reached for, so it is the nearest one next time.
func (a *application) mt5UseRemembered(p mt5Preset, v float64) {
	s := a.mt5View()
	s.Size, *p.field(s) = p.mode, mt5PresetText(v)
	s.Recall = false
	a.mt5Remember(p, v)
}

// mt5Lots are the fixed sizes the bar knows: the newest first, so that a bar
// opened again starts at the size last sent.
func (a *application) mt5Lots() []float64 {
	return a.mt5Remembered(mt5Presets[0])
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

// mt5RecallIcon is the caret the size field carries: the field holds a number,
// this says there are more of them behind it.
var mt5RecallIcon = svg("<path d='M4.4 6.3 8 9.9l3.6-3.6'/>")

// mt5Recall is the caret beside the size field and the numbers behind it. It
// is the whole of the preset: nothing is typed here, and the menu is what the
// field has been set to, in the order it was last used. A brief bar gives the
// caret up rather than the field: the numbers are on the field's own menu.
func (a *application) mt5Recall(t *ui.Theme, k palette, p mt5Preset, width float32, l mt5BarLayout) {
	if l.Brief {
		return
	}
	s := a.mt5View()
	b := ui.ButtonBase().Key("mt5-recall").Style(mygostyle.Width(width), mygostyle.Height(28), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(6), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.F("最近用过的%s", lang.T(p.label))).
		Tooltip(lang.F("最近用过的%s：点一下就用这个数下单", lang.T(p.label))).Group()
	if s.Recall {
		b.Style(mygostyle.Background(k.chosen))
	}
	b.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
	b.Children(func() {
		ink := t.TextMuted
		if s.Recall {
			ink = t.Text
		}
		caret := ui.Icon(mt5RecallIcon).Style(mygostyle.Width(11), mygostyle.Height(11), mygostyle.TextColor(ink))
		if !s.Recall {
			caret.Style(mygostyle.GroupHover(mygostyle.TextColor(t.Text)))
		}
	})
	b.OnClick(func() {
		defer a.publishUI()
		s.Recall = !s.Recall
	})
	ui.Popover(b, a.popup(&s.Recall), func(panel ui.Element) {
		ui.Column().Style(mygostyle.Width(94), mygostyle.Padding(4), mygostyle.Gap(2)).Children(func() {
			now := mt5SizeNumber(*p.field(s))
			for _, v := range a.mt5Remembered(p) {
				text := mt5PresetText(v)
				label := lang.F("%s %s", text, lang.T(p.unit))
				row := ui.Row().Key("mt5-recall-"+text).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(26), mygostyle.Padding(0, 8), mygostyle.Align(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label)
				ink := t.Text
				if math.Abs(now-v) < 1e-9 && mt5PresetOf(s.Size).mode == p.mode {
					row.Style(mygostyle.Background(k.chosen))
					ink = k.accent
				}
				row.Style(mygostyle.Hover(mygostyle.Background(k.hover)))
				row.Children(func() {
					fixedText(span(label, 12.5, ink, 600))
				})
				row.OnClick(func() {
					defer a.publishUI()
					picked := v
					a.mt5UseRemembered(p, picked)
				})
			}
		})
	})
}
