package main

import (
	"testing"

	"candle/lang"
)

// The bar is a strip of controls, and a sentence printed between them cuts a
// button short: what the bar has to say is drawn above it, at the width it
// needs, and the bar keeps its one row of buttons whole.
func TestMT5BarPrintsNoSentenceInItsRow(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Message = lang.T("结果未知…")
	tt.Frame()
	tt.Frame()
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatal("the bar was not drawn")
	}
	msg, ok := tt.Find(s.Message)
	if !ok {
		t.Fatalf("the message was lost with the room it used to take: %v", tt.Texts())
	}
	if msg.Y+msg.H > bar.Y && msg.Y < bar.Y+bar.H {
		t.Fatalf("the bar still prints its message in its row: bar %.1f..%.1f, message %.1f..%.1f",
			bar.Y, bar.Y+bar.H, msg.Y, msg.Y+msg.H)
	}
	// And it is still the message it was: a notice that outlives the words it
	// stood for is a notice nobody can dismiss.
	if !tt.HasText(s.Message) {
		t.Fatalf("the message is not on screen at all: %v", tt.Texts())
	}
	shot(t, tt, "mt5-bar-message")
}

// The eye puts the bar away without taking MT5 ordering off, and leaves a
// handle in the chart's corner; the handle brings it back as it was left, the
// order in it and all.
func TestMT5BarPutsItselfAwayBehindAHandle(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Volume = "0.37"
	if _, ok := tt.Find(lang.T("MT5 下单工具栏")); !ok {
		t.Fatal("the bar was not drawn")
	}
	if err := tt.Click(lang.T("隐藏工具条")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !s.BarHidden || !s.On {
		t.Fatalf("the eye did not put the bar away while keeping the panel on: hidden %v, on %v", s.BarHidden, s.On)
	}
	if _, still := tt.Find(lang.T("MT5 下单工具栏")); still {
		t.Fatal("the bar is still drawn")
	}
	h, ok := tt.Find(lang.T("显示 MT5 下单工具栏"))
	if !ok {
		t.Fatalf("no handle to bring the bar back: %v", tt.Texts())
	}
	left := chartLeft(a)
	if h.X < left || h.X > left+40 {
		t.Fatalf("the handle is not in the chart's left corner: x %.1f, the plot starts at %.1f", h.X, left)
	}
	shot(t, tt, "mt5-bar-hidden")

	if err := tt.Click(lang.T("显示 MT5 下单工具栏")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if s.BarHidden {
		t.Fatal("the handle did not bring the bar back")
	}
	if _, back := tt.Find(lang.T("MT5 下单工具栏")); !back {
		t.Fatal("the bar is not drawn again")
	}
	if s.Volume != "0.37" {
		t.Fatalf("the order was untyped by hiding the bar: volume %q", s.Volume)
	}
	shot(t, tt, "mt5-bar-restored")
}

// A handle that says nothing is a bar that cannot be asked why it went away:
// the count of what is open stands on it, as it stands on the bar.
func TestMT5BarHandleCarriesTheCount(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestPositions(a)
	s := a.mt5View()
	s.BarHidden = true
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.T("显示 MT5 下单工具栏")); !ok {
		t.Fatalf("no handle: %v", tt.Texts())
	}
	if !tt.HasText(lang.F(" %d", len(a.mt5Positions()))) {
		t.Fatalf("the handle does not carry what is open: %v", tt.Texts())
	}
}

// Closing the bar and putting it away are two different things, and the ✕ is
// the one that turns MT5 ordering off: a bar reopened from the top bar comes
// back shown, not still hidden behind a handle.
func TestMT5BarReopensShownAfterBeingClosed(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.BarHidden = true
	tt.Frame()
	tt.Frame()
	a.toggleMT5Trade() // the ✕
	tt.Frame()
	if s.On || s.BarHidden {
		t.Fatalf("closing left it hidden: on %v, hidden %v", s.On, s.BarHidden)
	}
	a.toggleMT5Trade() // the top bar's button
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.T("MT5 下单工具栏")); !ok {
		t.Fatalf("the bar came back behind its own handle: %v", tt.Texts())
	}
}

// mt5BarControls are what a bar is read by, wide enough to all be there at
// once: the account, the order, the two buttons that send it, and the handles
// on what is open.
var mt5BarControls = []string{
	"MT5 账户", "手数怎么定", "MT5 下单手数",
	"画线下单", "画线挂单", "MT5 买入", "MT5 卖出",
	"打开持仓管理", "MT5 画线", "隐藏工具条", "关闭 MT5 下单",
}

// The bar keeps every control inside itself at every width the app runs at.
// A control that runs over the price axis is a control nobody can read, and a
// ✕ that lands outside the bar is a bar that cannot be shut: the strip gives
// words up before controls, and takes a second row before it spills.
func TestMT5BarKeepsItsControlsInside(t *testing.T) {
	for _, w := range []int{1000, 1120, 1200, 1320, 1450, 1920} {
		_, tt := mt5TestOpenIn(t, w, 820)
		bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
		if !ok {
			t.Fatalf("window %d: the bar was not drawn", w)
		}
		for _, name := range mt5BarControls {
			r, ok := tt.Find(lang.T(name))
			if !ok {
				t.Fatalf("window %d: %q is not on the bar at all: %v", w, name, tt.Texts())
			}
			if r.X < bar.X-0.5 || r.X+r.W > bar.X+bar.W+0.5 ||
				r.Y < bar.Y-0.5 || r.Y+r.H > bar.Y+bar.H+0.5 {
				t.Errorf("window %d: %q stands outside the bar: control %.0f..%.0f × %.0f..%.0f, bar %.0f..%.0f × %.0f..%.0f",
					w, name, r.X, r.X+r.W, r.Y, r.Y+r.H, bar.X, bar.X+bar.W, bar.Y, bar.Y+bar.H)
			}
		}
	}
}

// A chart of a layout of four or eight is a fraction of the window across, and
// the bar is what that fraction leaves: a bar wider than its own plot is a bar
// whose edge is under the price axis, and a 卖出 cut to a sliver there is a
// trade nobody can send. The two buttons that send take a row of their own
// rather than the edge of one.
func TestMT5BarKeepsItsControlsInsideANarrowChart(t *testing.T) {
	for _, l := range []struct{ id, name string }{{"4", "four charts"}, {"8", "eight charts"}} {
		a, tt := mt5TestOpenIn(t, 1913, 966)
		a.setLayout(l.id)
		tt.Frame()
		tt.Frame()
		bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
		if !ok {
			t.Fatalf("%s: the bar was not drawn", l.name)
		}
		cell := a.cells[a.active].bounds
		if bar.X < cell.X-0.5 || bar.X+bar.W > cell.X+a.plotW+0.5 {
			t.Fatalf("%s: the bar runs over its plot: bar %.0f..%.0f, plot %.0f..%.0f",
				l.name, bar.X, bar.X+bar.W, cell.X, cell.X+a.plotW)
		}
		for _, name := range mt5BarControls {
			r, ok := tt.Find(lang.T(name))
			if !ok {
				t.Fatalf("%s: %q is not on the bar at all: %v", l.name, name, tt.Texts())
			}
			if r.X < bar.X-0.5 || r.X+r.W > bar.X+bar.W+0.5 ||
				r.Y < bar.Y-0.5 || r.Y+r.H > bar.Y+bar.H+0.5 {
				t.Errorf("%s: %q stands outside the bar: control %.0f..%.0f × %.0f..%.0f, bar %.0f..%.0f × %.0f..%.0f",
					l.name, name, r.X, r.X+r.W, r.Y, r.Y+r.H, bar.X, bar.X+bar.W, bar.Y, bar.Y+bar.H)
			}
		}
		// Both buttons that send are wide enough to be read, not slivers of
		// themselves: a 卖出 three points across is the price axis over it.
		for _, name := range []string{"MT5 买入", "MT5 卖出"} {
			if r, _ := tt.Find(lang.T(name)); r.W < 60 {
				t.Errorf("%s: %q is %.0f points across, too narrow to press", l.name, name, r.W)
			}
		}
		// The pin is a chart of a layout's, so it is on this bar and inside
		// it: a pin under the price axis is a bar that cannot be held.
		if r, ok := tt.Find(lang.T("钉住下单栏")); !ok {
			t.Errorf("%s: the pin is not on the bar: %v", l.name, tt.Texts())
		} else if r.X < bar.X-0.5 || r.X+r.W > bar.X+bar.W+0.5 ||
			r.Y < bar.Y-0.5 || r.Y+r.H > bar.Y+bar.H+0.5 {
			t.Errorf("%s: the pin stands outside the bar: pin %.0f..%.0f × %.0f..%.0f, bar %.0f..%.0f × %.0f..%.0f",
				l.name, r.X, r.X+r.W, r.Y, r.Y+r.H, bar.X, bar.X+bar.W, bar.Y, bar.Y+bar.H)
		}
		// The size is the field the order is read from, and it is not a
		// sliver either: a price box beside it used to squeeze it to nothing.
		if f, ok := tt.Find(lang.T("MT5 下单手数")); !ok || f.W < 34 {
			t.Errorf("%s: the size field is %.0f points across, too narrow to read", l.name, f.W)
		}
		shot(t, tt, "mt5-bar-narrow-"+l.id)
	}
}

// A bar that runs out of one row takes a second: the account and the order it
// sends on the first, what is open and the two ways to draw an order on the
// second. The two rows are one card, and the bar says how tall it is so that
// the notice above it and the dialog over it still start where it ends.
func TestMT5BarTakesASecondRowWhenItRunsOut(t *testing.T) {
	_, wide := mt5TestOpenIn(t, 1920, 820)
	wbar, _ := wide.Find(lang.T("MT5 下单工具栏"))
	if wbar.H >= mt5BarRowH*2 {
		t.Fatalf("a wide window stacked the bar: height %.0f", wbar.H)
	}

	_, tt := mt5TestOpenIn(t, 1100, 820)
	bar, _ := tt.Find(lang.T("MT5 下单工具栏"))
	if bar.H < wbar.H+mt5BarRowH {
		t.Fatalf("a narrow window kept one row: height %.0f against %.0f", bar.H, wbar.H)
	}
	buy, _ := tt.Find(lang.T("MT5 买入"))
	positions, _ := tt.Find(lang.T("打开持仓管理"))
	if buy.Y >= positions.Y+positions.H {
		t.Fatalf("the order and what is open are on one row: buy at %.0f, 持仓管理 at %.0f", buy.Y, positions.Y)
	}
	// The second row is a row of the bar, not a second bar: the two are one
	// card, one shadow, one place to put away.
	line, _ := tt.Find(lang.T("画线下单"))
	if line.Y < buy.Y {
		t.Fatalf("the line order did not follow the order down: %.0f against %.0f", line.Y, buy.Y)
	}
	shot(t, tt, "mt5-bar-stacked")
}
