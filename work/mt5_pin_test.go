package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// 多图窗口里，工具条钉在哪张图上就留在哪张图：读别的市场时下单的那一张
// 不动。不钉时它跟着当前图表，和以前一样。

// mt5BarRect is where the bar was drawn, and how many charts drew one: a bar
// drawn on two charts is a bar that is not pinned to either.
func mt5BarRect(tt *ui.Tester) (ui.Rect, int, bool) {
	tt.Frame()
	r, ok := tt.Find(lang.T("MT5 下单工具栏"))
	n := 0
	for _, s := range tt.Texts() {
		if s == lang.T("MT5 下单工具栏") {
			n++
		}
	}
	return r, n, ok
}

// inBox is whether r lies within b, a point of air either side for the border
// a frame draws outside an element.
func inBox(r, b ui.Rect) bool {
	return r.W > 0 && r.H > 0 && r.X >= b.X-1 && r.Y >= b.Y-1 &&
		r.X+r.W <= b.X+b.W+1 && r.Y+r.H <= b.Y+b.H+1
}

// mt5PinApp is two charts of the terminal's markets, side by side, with the
// bar on: the layout a pin is for.
func mt5PinApp(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	a := layoutApp("2h", [2]string{"MT5:EURUSD", "1h"})
	a.file = filepath.Join(t.TempDir(), "settings.json")
	s := a.mt5View()
	*s = mt5TradeState{}
	a.on(a.cells[0], func() {
		a.open("MT5:XAUUSD", "1h")
		a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	})
	// The panel is one state for the whole process, so what a test left in it
	// reaches the next one.
	*s = mt5TradeState{Confirm: true}
	s.On = true
	a.publishUI()
	s.Terminal = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	a.publishUI()
	s.Login = 60150934
	a.publishUI()
	s.Account = mt5trade.Account{
		Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true,
		Currency: "USD", Balance: 15156.27, Equity: 15156.27, FreeMargin: 15000,
		Leverage: 500, Trading: true, Expert: true, Hedge: true,
	}
	a.publishUI()
	s.Spec = mt5trade.Spec{
		Symbol: "XAUUSD", Digits: 2, Point: 0.01, MinVolume: 0.01, VolumeStep: 0.01,
		MaxVolume: 80, Bid: 3782.55, Ask: 3782.86, FillingMode: 2, TradeMode: 4,
		TickSize: 0.01, TickValue: 1,
	}
	a.publishUI()
	// The strip is asked for by name so that it stands in the plot: the band
	// spans every chart at once, so there is nothing about it to pin. This is
	// the strip's behaviour the pin is for — the bar stays on the chart that
	// was worked in while the others are read.
	a.set.MT5Bar = mt5BarStripAsked
	a.publishUI()
	s.Side, s.Volume = mt5trade.Buy, "0.01"
	a.publishUI()
	withMT5Terminals(t, []market.MT5Terminal{{Title: s.Terminal}})
	a.setActive(0)
	return a, newTester(a, false)
}

// A bar let go of the pin follows the chart that was clicked; pinned, it
// stays on its own while the others are read.
func TestMT5PinHoldsTheBarOnItsChart(t *testing.T) {
	a, tt := mt5PinApp(t)

	a.setActive(1)
	r, n, ok := mt5BarRect(tt)
	if !ok || n != 1 || !inBox(r, a.cells[1].bounds) {
		t.Fatalf("the bar is at %v drawn %d times, want once on the second chart %v", r, n, a.cells[1].bounds)
	}

	a.setActive(0)
	a.mt5Pin = a.cells[0]
	a.setActive(1)
	r, n, ok = mt5BarRect(tt)
	if !ok || n != 1 || !inBox(r, a.cells[0].bounds) {
		t.Fatalf("a pinned bar is at %v drawn %d times, want once on the first chart %v", r, n, a.cells[0].bounds)
	}
	if a.active != 1 {
		t.Fatalf("the pin moved the active chart to %d", a.active)
	}
}

// A pin on a chart the layout no longer shows is no pin: the bar goes where
// the shown chart is, rather than nowhere.
func TestMT5PinLetsGoWhenItsChartIsHidden(t *testing.T) {
	a, tt := mt5PinApp(t)
	a.mt5Pin = a.cells[1]
	a.setActive(1)
	a.on(a.cells[1], func() { a.setLayout("1") }) // one chart: the pinned one is not shown
	if a.mt5Pin != nil {
		t.Fatal("the pin held a chart the layout no longer shows")
	}
	if got := a.mt5BarCell(); got != a.cells[0] {
		t.Fatalf("the bar is on %p, want the shown chart %p", got, a.cells[0])
	}
	if _, n, ok := mt5BarRect(tt); !ok || n != 1 {
		t.Fatalf("the bar is drawn %d times, want once", n)
	}
}

// A chart pinned to a market that is not the terminal's cannot hold the bar:
// there is no order to place on it.
func TestMT5PinLetsGoOffTheTerminalMarket(t *testing.T) {
	a, _ := mt5PinApp(t)
	a.mt5Pin = a.cells[1]
	a.on(a.cells[1], func() { a.open("BTCUSDT", "1h") })
	if got := a.mt5BarCell(); got != a.activeCell() {
		t.Fatalf("the bar is held on %q, a chart with no MT5 order", got.symbol)
	}
}

// The read, the sizing and the orders are of the market the bar stands on,
// which pinned is not the one being read.
func TestMT5PinReadsTheMarketItIsOn(t *testing.T) {
	a, _ := mt5PinApp(t)
	a.mt5Pin = a.cells[0]
	a.setActive(1)
	if got := a.mt5BarSymbol(); got != "MT5:XAUUSD" {
		t.Fatalf("the bar reads %q, want MT5:XAUUSD", got)
	}
	if a.activeCell().symbol != "MT5:EURUSD" {
		t.Fatalf("the active chart is %q, want MT5:EURUSD", a.activeCell().symbol)
	}
}

// A pinned chart keeps its position lines while another chart is read: the
// chart that was clicked draws none of the module, and it must not clear the
// pills the pinned chart laid down. Cleared there, they came back on the next
// paint and went again — a pill that shook for as long as another chart was
// the active one.
func TestMT5PinKeepsThePositionsOnTheirChart(t *testing.T) {
	a, tt := mt5PinApp(t)
	a.mt5View().Positions = []mt5trade.Position{{
		Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
		PriceOpen: 78200, PriceNow: 78219.71, Profit: 8.67,
	}}
	a.mt5Pin = a.cells[0]
	a.publishUI()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	s := a.mt5View()
	if len(s.Levels) == 0 {
		t.Fatalf("the pinned chart drew no position lines")
	}
	a.setActive(1)
	for i := 0; i < 6; i++ {
		tt.Frame()
		if len(s.Levels) == 0 {
			t.Fatalf("frame %d: the other chart cleared the pinned chart's positions", i)
		}
	}
	if !tt.HasText(mt5PillLabel(s.Positions[0])) {
		t.Fatalf("the pill of the pinned chart is gone: %v", tt.Texts())
	}
}

// The pin's own button holds the bar where it is drawn, and lets it go on the
// second press.
func TestMT5PinButton(t *testing.T) {
	a, tt := mt5PinApp(t)
	if a.mt5Pin != nil {
		t.Fatal("a bar starts unpinned")
	}
	click(t, tt, lang.T("钉住下单栏"))
	if a.mt5Pin != a.cells[a.active] {
		t.Fatalf("the pin is %p, want the chart the bar is on %p", a.mt5Pin, a.cells[a.active])
	}
	click(t, tt, lang.T("钉住下单栏"))
	if a.mt5Pin != nil {
		t.Fatal("the second press did not let the bar go")
	}
}

// A pin is for a layout of more than one chart: with one there is nowhere for
// the bar to move to.
func TestMT5PinButtonOnlyOnALayout(t *testing.T) {
	a := layoutApp("1")
	a.file = filepath.Join(t.TempDir(), "settings.json")
	s := a.mt5View()
	*s = mt5TradeState{Confirm: true}
	s.On = true
	a.publishUI()
	a.on(a.cells[0], func() {
		a.open("MT5:XAUUSD", "1h")
		a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	})
	withMT5Terminals(t, nil)
	tt := newTester(a, false)
	tt.Frame()
	if _, ok := tt.Find(lang.T("钉住下单栏")); ok {
		t.Fatal("one chart has no pin: there is no other chart to move the bar to")
	}
}
