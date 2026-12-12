package main

import (
	"bytes"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// 进入 MT5 品种就把下单栏带出来，面板里的选择留着。

// clickAt presses the middle of b and lets the frames that follow act on it.
func clickAt(tt *ui.Tester, b ui.Rect) {
	tt.MoveTo(testPoint(b.X+b.W/2, b.Y+b.H/2))
	tt.Frame()
	tt.ClickAt(testPoint(b.X+b.W/2, b.Y+b.H/2))
	tt.Frame()
	tt.Frame()
}

// A market the terminal trades opens with its bar: a trader who opens gold
// means to trade gold.
func TestMT5BarComesUpWithTheMarket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	a.toggleMT5Trade() // shut, as a trader leaves it
	if s.On {
		t.Fatal("the bar did not shut")
	}
	a.open("MT5:EURUSD", "1h")
	if !s.On {
		t.Fatal("another MT5 market did not bring the bar up")
	}
	// Closed on a chart, it stays closed on that chart: coming back to it is
	// not an arrival, and the button is still there for the trader who wants
	// it back.
	a.toggleMT5Trade()
	a.open("MT5:EURUSD", "1h")
	if s.On {
		t.Fatal("a bar closed on this chart came back by itself")
	}
	a.open("MT5:XAUUSD", "1h")
	if !s.On {
		t.Fatal("another MT5 market did not bring the bar up")
	}
	// A chart that is not the terminal's leaves it alone: it is shut, and
	// stays shut, for a market with no order to place.
	a.toggleMT5Trade()
	a.open("BTCUSDT", "1h")
	if s.On {
		t.Fatal("a chart with no MT5 order opened the bar")
	}
}

// The sizes the bar is set to come back beside the field: the caret opens the
// numbers last used, newest first, and one press puts one back in the field.
// Nothing is typed into a list — the bar writes it as it is used.
func TestMT5BarRecallsTheNumbersItWasSetTo(t *testing.T) {
	a, tt := mt5TestOpen(t)
	a.file = filepath.Join(t.TempDir(), "settings.json")
	s := a.mt5View()
	s.Size = mt5FixedLots
	a.publishUI()
	for _, v := range []string{"0.07", "0.13"} {
		s.Volume = v
		a.publishUI()
		a.mt5RememberSize()
	}
	if got := a.set.MT5LotSizes; len(got) < 2 || got[0] != 0.13 || got[1] != 0.07 {
		t.Fatalf("the sizes were kept as %v, want 0.13 then 0.07", got)
	}
	// Sending the same size again moves it to the front rather than adding a
	// second of it; the defaults it was set over trail it.
	s.Volume = "0.07"
	a.publishUI()
	a.mt5RememberSize()
	if got := a.set.MT5LotSizes; got[0] != 0.07 || got[1] != 0.13 || slices.Index(got[1:], 0.07) >= 0 {
		t.Fatalf("a size used twice is kept as %v", got)
	}
	// And the list stops at what a menu can be read at.
	for i := 1; i <= mt5MaxRecall+3; i++ {
		a.mt5Remember(mt5Presets[0], float64(i)/10+0.01)
	}
	if got := len(a.set.MT5LotSizes); got != mt5MaxRecall {
		t.Fatalf("the list grew to %d, want %d", got, mt5MaxRecall)
	}

	// The menu is that list, and a row sets the field.
	s.Size, s.Volume = mt5FixedLots, "0.5"
	a.publishUI()
	tt.Frame()
	tt.Frame()
	caret, ok := tt.Find(lang.F("最近用过的%s", lang.T("手数")))
	if !ok {
		t.Fatalf("no caret beside the lot field: %v", tt.Texts())
	}
	clickAt(tt, caret)
	if !s.Recall {
		t.Fatal("the caret did not open the numbers")
	}
	newest := mt5PresetText(a.set.MT5LotSizes[0])
	row, ok := tt.Find(lang.F("%s %s", newest, lang.T("手")))
	if !ok {
		t.Fatalf("no %s in the menu: %v", newest, tt.Texts())
	}
	shot(t, tt, "mt5-size-recall")
	clickAt(tt, row)
	if s.Size != mt5FixedLots || s.Volume != newest {
		t.Fatalf("the row left the order at %q in mode %q", s.Volume, s.Size)
	}
	if s.Recall {
		t.Fatal("the menu stayed open after a number was taken from it")
	}

	// The other two ways of sizing have their own numbers: the same figure
	// means a multiple in one and a share of the balance in another.
	s.Size, s.Leverage = mt5ByLev, "7"
	a.publishUI()
	a.mt5RememberSize()
	if len(a.set.MT5LevSizes) == 0 || a.set.MT5LevSizes[0] != 7 {
		t.Fatalf("the multiple was kept as %v", a.set.MT5LevSizes)
	}
	if got := a.set.MT5LotSizes; len(got) != mt5MaxRecall || slices.Contains(got, 7) {
		t.Fatalf("a multiple went into the lots: %v", got)
	}
}

// A bar opened again starts at the numbers last set in it: the memory is the
// field's own, not a list kept elsewhere.
func TestMT5BarOpensAtTheSizeLastSent(t *testing.T) {
	a, _ := mt5TestOpen(t)
	a.file = filepath.Join(t.TempDir(), "settings.json")
	s := a.mt5View()
	s.Size, s.Volume = mt5FixedLots, "0.42"
	a.publishUI()
	a.mt5RememberSize()
	s.Volume, s.Leverage, s.RiskPct = "", "", ""
	a.publishUI()
	a.mt5Show()
	if s.Volume != "0.42" {
		t.Fatalf("the bar opened at %q lots, want 0.42", s.Volume)
	}
	if s.Leverage != mt5PresetText(mt5Presets[1].def[0]) || s.RiskPct != mt5PresetText(mt5Presets[2].def[0]) {
		t.Fatalf("the other fields opened at %q and %q", s.Leverage, s.RiskPct)
	}
}

// The size on the button is the size the server gets. The market's step used
// to be checked here and left off the number, so the bar offered 0.015 lots
// and the terminal bought 0.01 — and in fixed lots the box, which is where
// the size is read, kept saying 0.015.
func TestMT5SizeIsCutToTheStepBeforeItIsShown(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Size, s.Volume = mt5FixedLots, "0.015"
	a.publishUI()
	if vol, err := a.mt5SizeFor(mt5trade.Buy, 0, 0); err != nil || vol != 0.01 {
		t.Fatalf("0.015 lots sized as %v (%v), want the 0.01 the step leaves", vol, err)
	}
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatalf("the order did not reach the confirmation: %v", s.Message)
	}
	if got := s.Pending.Request.Volume; got != 0.01 {
		t.Fatalf("the order went out as %v lots, want 0.01", got)
	}
	if s.Volume != "0.01" {
		t.Fatalf("the box still says %q after the step cut the size", s.Volume)
	}
}

// The multiples the bar offers out of the box: three is a size a stop is often
// put at, twenty is one nothing is, so the third replaces the fifth.
func TestMT5LeverageOffersThreeNotTwenty(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Size, s.Leverage = mt5ByLev, "1"
	a.publishUI()
	s.Recall = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.F("%s %s", "3", lang.T("倍"))); !ok {
		t.Fatalf("no 3x in the menu: %v", tt.Texts())
	}
	if _, ok := tt.Find(lang.F("%s %s", "20", lang.T("倍"))); ok {
		t.Fatal("20x is still offered")
	}
	shot(t, tt, "mt5-lev-recall")
}

// The switch the panel keeps is kept: closing the bar and opening it again
// leaves it where the trader put it, and so does the next run.
func TestMT5ConfirmSwitchIsKept(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open, s.Confirm = true, true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	row, ok := tt.Find(lang.T("开启二次确认"))
	if !ok {
		t.Fatalf("no switch in the panel: %v", tt.Texts())
	}
	shot(t, tt, "mt5-account-panel")
	clickAt(tt, row)
	if s.Confirm {
		t.Fatal("the switch did not turn the confirmation off")
	}
	if !a.set.MT5SkipConfirm {
		t.Fatal("the switch was not written to the settings")
	}
	// Shut the bar and bring it back: the choice stands.
	a.toggleMT5Trade()
	a.toggleMT5Trade()
	if !s.On || s.Confirm {
		t.Fatalf("opening the bar again put the confirmation back: on %v, confirm %v", s.On, s.Confirm)
	}
}

// The switch says what the bar will do, and on a demo account it is the
// trader's own switch: it may be turned off, and it says so when it is. A
// switch that reads "on" over a bar that sends at once is the one way the
// question gets lost without anyone noticing.
func TestMT5DemoConfirmSwitchShowsWhatItDoes(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	row, ok := tt.Find(lang.T("开启二次确认"))
	if !ok {
		t.Fatalf("no switch in the panel: %v", tt.Texts())
	}
	if !s.Account.Demo {
		t.Fatal("this test is about a demo account")
	}
	// The switch is drawn, not read: on and off have to be two pictures.
	s.Confirm = true
	a.publishUI()
	on := rowPixels(tt, row)
	s.Confirm = false
	a.publishUI()
	off := rowPixels(tt, row)
	if bytes.Equal(on, off) {
		t.Fatal("the switch looks the same whether the bar asks or sends at once")
	}
	// Off is where it now stands, so a press puts the question back.
	clickAt(tt, row)
	if !s.Confirm {
		t.Fatal("a switch showing off did not turn the confirmation on")
	}
	if bytes.Equal(rowPixels(tt, row), off) {
		t.Fatal("the switch still looks off after the confirmation came back")
	}
}

// A real account always asks, and its switch is not the trader's to turn: it
// reads on whichever way the demo one was left.
func TestMT5RealConfirmSwitchCannotBeTurnedOff(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open, s.Confirm = true, false
	a.publishUI()
	s.Account = mt5trade.Account{Login: 50152895, Server: "TradeMaxGlobal-Live", Currency: "USD", Balance: 2000}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	row, ok := tt.Find(lang.T("开启二次确认"))
	if !ok {
		t.Fatalf("no switch in the panel: %v", tt.Texts())
	}
	// A demo switch left off reads as off; this one may not.
	offDemo := rowPixels(tt, row)
	s.Account = mt5trade.Account{Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true, Currency: "USD", Balance: 15156.27}
	a.publishUI()
	if demo := rowPixels(tt, row); bytes.Equal(offDemo, demo) {
		t.Fatal("a real account's switch reads off over an account that always asks")
	}
	s.Account = mt5trade.Account{Login: 50152895, Server: "TradeMaxGlobal-Live", Currency: "USD", Balance: 2000}
	a.publishUI()
	tt.Frame()
	row, ok = tt.Find(lang.T("开启二次确认"))
	if !ok {
		t.Fatalf("no switch in the panel: %v", tt.Texts())
	}
	clickAt(tt, row)
	if s.Confirm {
		t.Fatal("a real account's switch turned the confirmation off")
	}
	if !a.mt5AskBeforeSend() {
		t.Fatal("a real account was left with no confirmation")
	}
}

// mt5PanelTitles are what the panel draws over a chart: the account's switch,
// the confirmation of an order about to be sent, and what is open.
var mt5PanelTitles = []string{"MT5 账户", "确认 MT5 下单", "持仓管理"}

// mt5TestPanelsOpen puts all three up in a window of the size given, every
// chart of the layout holding bars: a panel is opened on the chart being
// worked in, and the rest of the window is what shows whether it stayed there.
func mt5TestPanelsOpen(t *testing.T, w, h int, layout string) (*application, *ui.Tester) {
	t.Helper()
	a, tt := mt5TestOpenIn(t, w, h)
	if layout != "" {
		a.setLayout(layout)
	}
	for _, c := range a.cells[:a.shownCells()] {
		iv, _ := intervalOf(c.interval)
		c.loading, c.bars, c.atStart, c.stream = false, fakeBars(600, iv.ms), true, live
	}
	s := a.mt5View()
	s.Open, s.Reduce.Open = true, true
	a.publishUI()
	s.Pending = &mt5Pending{
		Request: mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Sell, Kind: mt5trade.Market, Volume: 0.44},
		Account: s.Account, Spec: s.Spec,
	}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	return a, tt
}

// panelCopies is every copy of a panel on screen, wherever it was drawn: the
// bar carries a button of the account's name, so the copies are not one each.
func panelCopies(tt *ui.Tester) map[string][]ui.Rect {
	titles := make([]string, 0, len(mt5PanelTitles))
	for _, name := range mt5PanelTitles {
		titles = append(titles, lang.T(name))
	}
	out := map[string][]ui.Rect{}
	for _, info := range tt.AccessAll() {
		if slices.Contains(titles, info.Name) {
			out[info.Name] = append(out[info.Name], info.Bounds)
		}
	}
	return out
}

// checkPanelsInsideTheChart fails if a copy of a panel stands outside the
// chart being worked in. The three that are the page's on a layout are checked
// apart: 持仓管理 at 708 points and the account panel beside it do not fit a
// quarter chart, and neither does the confirmation — what a plot clips is the
// controls at their foot, the panel whose own shape row cannot be pressed (see
// mt5PanelsPageWide).
func checkPanelsInsideTheChart(t *testing.T, what string, a *application, tt *ui.Tester) {
	t.Helper()
	in := a.activeCell().bounds
	page := a.mt5PanelsPageWide()
	for name, rects := range panelCopies(tt) {
		if page && (name == lang.T("MT5 账户") || name == lang.T("持仓管理") || name == lang.T("确认 MT5 下单")) {
			continue
		}
		for _, r := range rects {
			if r.X < in.X-0.5 || r.X+r.W > in.X+in.W+0.5 ||
				r.Y < in.Y-0.5 || r.Y+r.H > in.Y+in.H+0.5 {
				t.Errorf("%s: a %q stands outside the active chart: %.0f..%.0f × %.0f..%.0f, the chart being %.0f..%.0f × %.0f..%.0f",
					what, name, r.X, r.X+r.W, r.Y, r.Y+r.H, in.X, in.X+in.W, in.Y, in.Y+in.H)
			}
		}
	}
}

// checkTheAccountPanelIsThePages fails if the account panel is still held to
// one chart of a layout: it is the panel the page's own row frees, and one
// narrower than the panel is not the panel.
func checkTheAccountPanelIsThePages(t *testing.T, what string, tt *ui.Tester) {
	t.Helper()
	var widest float32
	for _, r := range panelCopies(tt)[lang.T("MT5 账户")] {
		widest = max(widest, r.W)
	}
	if widest < 380-1 {
		t.Errorf("%s: the widest account panel is %.0f across: it is still a chart's, not the page's", what, widest)
	}
}

// checkThePositionsPanelIsThePages fails if 持仓管理 is still held to one chart:
// its rows are the whole position and the stops under each, and a panel cut to
// a quarter of the window shows half a position as a row that wraps three
// times. It is the account panel's width where the page has the room.
func checkThePositionsPanelIsThePages(t *testing.T, what string, tt *ui.Tester) {
	t.Helper()
	var widest float32
	for _, r := range panelCopies(tt)[lang.T("持仓管理")] {
		widest = max(widest, r.W)
	}
	if widest < float32(mt5ReducePanelWidth)-1 {
		t.Errorf("%s: the widest 持仓管理 is %.0f across; its own width is %.0f and a chart of a layout has not got it",
			what, widest, float32(mt5ReducePanelWidth))
	}
}

// A panel belongs to the chart it was opened on, and to that one alone. With
// eight charts on screen the account panel and the confirmation used to be
// drawn in all eight — one order to confirm in eight places, a panel over
// candles it had nothing to do with — while 持仓管理 stayed where it was
// opened. The three are guarded the same way now, and the guard is the chart
// being worked in rather than the first one the layout laid out.
//
// The account panel, 持仓管理 and the confirmation have since been let out of
// the chart: at 380 points by some 470, 708 for the positions and 340 for the
// question, none fits a quarter of the window, and what a plot clips is the
// controls at their foot. Each is once on screen still, standing where the page
// puts it, and the three check functions above are what say so.
func TestMT5PanelsStayOnTheChartTheyWereOpenedOn(t *testing.T) {
	// One chart: there is nowhere else for a panel to be, so these are the
	// counts a chart of a layout has to keep.
	_, single := mt5TestPanelsOpen(t, 1913, 966, "")
	base := map[string]int{}
	for _, s := range single.Texts() {
		base[s]++
	}
	for _, name := range mt5PanelTitles {
		if base[lang.T(name)] == 0 {
			t.Fatalf("%q was not drawn at all on a chart of its own: %v", name, single.Texts())
		}
	}

	for _, l := range []struct{ id, name string }{{"4", "four charts"}, {"8", "eight charts"}} {
		a, tt := mt5TestPanelsOpen(t, 1913, 966, l.id)
		count := map[string]int{}
		for _, s := range tt.Texts() {
			count[s]++
		}
		for _, name := range mt5PanelTitles {
			if count[lang.T(name)] != base[lang.T(name)] {
				t.Errorf("%s: %q is drawn %d times, against %d on a chart of its own",
					l.name, name, count[lang.T(name)], base[lang.T(name)])
			}
		}
		checkPanelsInsideTheChart(t, l.name, a, tt)
		checkTheAccountPanelIsThePages(t, l.name, tt)
		checkThePositionsPanelIsThePages(t, l.name, tt)
		// Selecting another chart takes them with it: they follow the chart
		// being worked in, which is not the first the layout drew.
		a.setActive(a.shownCells() - 1)
		tt.Frame()
		tt.Frame()
		checkPanelsInsideTheChart(t, l.name+", the last chart selected", a, tt)
		shot(t, tt, "mt5-panels-"+l.id)
	}
}

// rowPixels is what a row of the panel was drawn as, the frame it was drawn on
// settled: the switch is a picture, and this is how a test reads it.
func rowPixels(tt *ui.Tester, row ui.Rect) []byte {
	// Two frames: the first lays the row out where it is now, the second draws
	// it in the state this frame is about.
	tt.Frame()
	tt.Frame()
	img := tt.Image()
	b := img.Bounds()
	x0, y0 := max(int(row.X), b.Min.X), max(int(row.Y), b.Min.Y)
	x1, y1 := min(int(row.X+row.W), b.Max.X), min(int(row.Y+row.H), b.Max.Y)
	out := make([]byte, 0, max(x1-x0, 0)*max(y1-y0, 0)*3)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			out = append(out, byte(r>>8), byte(g>>8), byte(bl>>8))
		}
	}
	return out
}

// widestCopy is the panel itself rather than the bar's button of the same
// name: a panel is the wide copy of the two.
func widestCopy(tt *ui.Tester, name string) (ui.Rect, bool) {
	var out ui.Rect
	found := false
	for _, r := range panelCopies(tt)[lang.T(name)] {
		if !found || r.W > out.W {
			out, found = r, true
		}
	}
	return out, found
}

// A panel the pointer has moved out of its way is put back at the handle that
// opened it the next time it is opened. What a trader shuts is not a place the
// panel remembers: opened again where it was left, it covers the same candles
// again, or is looked for in a corner the hand put it in hours ago.
func TestMT5APanelOpenedAgainOpensAtItsHandle(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	first, ok := widestCopy(tt, "MT5 账户")
	if !ok {
		t.Fatalf("the account panel was not drawn: %v", tt.Texts())
	}
	// A caption rather than a button: the press is the panel's, and the panel
	// is what moves.
	grip, ok := tt.Find(lang.T("下单前二次确认"))
	if !ok {
		t.Fatalf("no caption to take the panel by: %v", tt.Texts())
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(x+60, y+40))
	tt.Frame()
	tt.Frame()
	tt.Release(testPoint(x+60, y+40))
	tt.Frame()
	tt.Frame()
	moved, ok := widestCopy(tt, "MT5 账户")
	if !ok {
		t.Fatalf("the panel went while it was dragged: %v", tt.Texts())
	}
	if moved == first {
		t.Fatalf("the panel did not move for the pointer: %+v", moved)
	}
	s.Open = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	again, ok := widestCopy(tt, "MT5 账户")
	if !ok {
		t.Fatalf("the panel did not come back: %v", tt.Texts())
	}
	if again != first {
		// The edge nearest the pill is the one the panel is snapped by, and the
		// far edge is the panel's own height: what a market does between the
		// two opens is a row more or less, drawn upward from that edge.
		near := func(x, y float32) bool { return x-y < 0.5 && y-x < 0.5 }
		if !near(again.X, first.X) || !near(again.Y+again.H, first.Y+first.H) ||
			!near(again.W, first.W) {
			t.Fatalf("the panel opened again at %.0f..%.0f by %.0f; the pill's place is %.0f..%.0f by %.0f",
				again.X, again.X+again.W, again.Y+again.H,
				first.X, first.X+first.W, first.Y+first.H)
		}
	}
	if at := s.AccountAt; at != (ui.Point{}) {
		t.Fatalf("the panel kept the drag it was shut with: %+v", at)
	}
}

// The account panel sits over the chart; so the pointer moves it out of the

// way, as it moves the 持仓管理 panel: what it is set to is read off the
// candles, and a panel that cannot be put aside covers them.
func TestMT5AccountPanelIsDragged(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	// A caption rather than the switch under it: a press on a button is the
	// button's, and the panel stays where it is. The caption is also what the
	// move is measured by — the bar carries a button of the same name.
	grip, ok := tt.Find(lang.T("下单前二次确认"))
	if !ok {
		t.Fatalf("the panel's caption was not drawn: %v", tt.Texts())
	}
	before := grip
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	const dx, dy = 41.0, 27.0
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(x+dx, y+dy))
	tt.Frame()
	tt.Frame()
	held, ok := tt.Find(lang.T("下单前二次确认"))
	if !ok {
		t.Fatalf("the panel went while it was dragged: %v", tt.Texts())
	}
	if gx, gy := float64(held.X-before.X), float64(held.Y-before.Y); math.Abs(gx-dx) > 2 || math.Abs(gy-dy) > 2 {
		t.Fatalf("the panel moved (%.1f, %.1f) for a drag of (%.0f, %.0f)", gx, gy, dx, dy)
	}
	tt.Release(testPoint(x+dx, y+dy))
	tt.Frame()
	if at := s.AccountAt; at.X == 0 && at.Y == 0 {
		t.Fatal("the panel did not keep where the pointer put it")
	}
	// However far it is taken, it stays where it can be caught again: the
	// corner of the plot is as far as it goes, and past that the pointer
	// moves nothing. The steps are kept inside the window, since a move
	// outside it is a move the window never hears of.
	const step = 30.0
	hold := func(px, py float32) {
		tt.Press(testPoint(px, py), 0)
		tt.Frame()
		for i := 0; i < 12; i++ {
			px -= step
			py -= step
			tt.MoveTo(testPoint(px, py))
			tt.Frame()
			tt.Frame()
		}
		tt.Release(testPoint(px, py))
		tt.Frame()
		tt.Frame()
	}
	caught, ok := tt.Find(lang.T("下单前二次确认"))
	if !ok {
		t.Fatalf("the panel went while it was dragged: %v", tt.Texts())
	}
	hold(caught.X+caught.W/2, caught.Y+caught.H/2)
	at := s.AccountAt
	if x+at.X < 8-0.5 || 60+at.Y < 8-0.5 {
		t.Fatalf("the panel left the plot: at %+v, from %+v", at, ui.Point{X: x, Y: 60})
	}
	// Another throw of the same length at the same corner moves nothing.
	corner, _ := tt.Find(lang.T("下单前二次确认"))
	hold(corner.X+corner.W/2, corner.Y+corner.H/2)
	if again := s.AccountAt; again != at {
		t.Fatalf("the panel was still moving at the corner: %+v, then %+v", at, again)
	}
}

// The drawn order's multiple is read beside the button that sends it, and it
// is read before the lines are put down: while they are still following the
// pointer the figure is worked out from them as they stand.
func TestMT5DrawnOrderReadsItsLeverage(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	// Sized by risk, so the figure moves with the stop the pointer carries.
	s.Size, s.RiskPct, s.Volume = mt5ByRisk, "1", "0.01"
	a.publishUI()
	s.Line = &mt5LineOrder{SL: 3780.00, TP: 3790.00, Symbol: "XAUUSD", Placing: true}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("杠杆")) {
		t.Fatalf("no multiple beside the button: %v", tt.Texts())
	}
	read := func() string {
		req, err := a.mt5LineOrderRequest()
		if err != nil {
			t.Fatalf("no request for the lines: %v", err)
		}
		at := mt5OrderRef(s.Spec, req.Side, 0)
		return mt5LeverageText(mt5Leverage(s.Spec, req.Volume, at, s.Account.Equity))
	}
	near := read()
	if !tt.HasText(near) {
		t.Fatalf("the multiple %q is not on the bar: %v", near, tt.Texts())
	}
	shot(t, tt, "mt5-line-leverage")

	// The stop comes halfway to the price: the size doubles, and the
	// multiple with it, with the lines still in the air.
	s.Line.SL = 3781.00
	a.publishUI()
	tt.Frame()
	tt.Frame()
	far := read()
	if far == near {
		t.Fatalf("the multiple did not move with the stop: %q", far)
	}
	if !tt.HasText(far) {
		t.Fatalf("the moved multiple %q is not on the bar: %v", far, tt.Texts())
	}
}
