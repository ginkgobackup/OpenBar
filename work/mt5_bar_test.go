package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The bar is a strip of controls, and a sentence printed between them cuts a
// button short: what the bar has to say is drawn above it, at the width it
// needs, and the bar keeps its one row of buttons whole.
func TestMT5BarPrintsNoSentenceInItsRow(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Message = lang.T("结果未知…")
	a.publishUI()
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

// A plain answer is news, not a notice board: it stands above the bar long
// enough to be read twice and then puts itself away, so that the strip is not
// a sentence over the candles all session with a ✕ to press between trades.
func TestMT5NoticePutsAPlainAnswerAway(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	body := lang.F("已成交：%s %s %s 手，成交价 %s",
		mt5SideText(mt5trade.Buy), "XAUUSD", "0.01", "3782.86")
	s.Message = body
	a.publishUI()
	tt.Frame()
	if !tt.HasText(body) {
		t.Fatalf("the answer was not drawn: %v", tt.Texts())
	}
	// Still there while it is still news.
	tt.Advance(mt5NoticeFor * 3 / 4)
	tt.Frame()
	if !tt.HasText(body) || s.Message == "" {
		t.Fatalf("the answer went before its time: %q", s.Message)
	}
	// And gone after, with no press and no frame of the trader's: the notice
	// keeps its own time and puts itself away when it is up.
	tt.Advance(mt5NoticeFor / 2)
	if s.Message != "" {
		t.Fatalf("the answer is still the panel's message: %q", s.Message)
	}
	if tt.HasText(body) {
		t.Fatalf("the answer is still over the chart: %v", tt.Texts())
	}
}

// A refusal, an unknown outcome and a terminal that cannot be read are not
// news: they are the words the next press is made against, so they stand
// until the trader puts them away, however long that is.
func TestMT5NoticeKeepsARefusalUntilItIsPutAway(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Notice = lang.T("结果未知…")
	a.publishUI()
	s.followErr = lang.T("读取 MT5 时出错，详见 crash.log")
	a.publishUI()
	tt.Frame()
	tt.Advance(10 * mt5NoticeFor)
	tt.Frame()
	if s.Notice == "" || s.followErr == "" {
		t.Fatalf("a warning went away on its own: notice %q, read %q", s.Notice, s.followErr)
	}
	if !tt.HasText(lang.T("结果未知…")) {
		t.Fatalf("the warning is no longer drawn: %v", tt.Texts())
	}
	// And the ✕ is still the way out of it.
	tt.MoveTo(testPoint(0, 0))
	tt.Frame()
	s.Notice, s.Message, s.followErr = "", "", ""
	a.publishUI()
	tt.Frame()
	if tt.HasText(lang.T("结果未知…")) {
		t.Fatalf("the warning outlived the ✕: %v", tt.Texts())
	}
	// A book that cannot be read is the same kind of word: it is the read's
	// own complaint, and it goes when the read comes back, not when the
	// clock says so.
	read := lang.T("读取 MT5 时出错，详见 crash.log")
	s.Message, s.readErr = read, read
	a.publishUI()
	tt.Frame()
	tt.Advance(10 * mt5NoticeFor)
	tt.Frame()
	if s.Message != read || !tt.HasText(read) {
		t.Fatalf("a read's complaint went away with the clock: %q", s.Message)
	}
}

// The eye puts the bar away without taking MT5 ordering off, and leaves a
// handle in the chart's corner; the handle brings it back as it was left, the
// order in it and all.
func TestMT5BarPutsItselfAwayBehindAHandle(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Volume = "0.37"
	a.publishUI()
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
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.T("显示 MT5 下单工具栏")); !ok {
		t.Fatalf("no handle: %v", tt.Texts())
	}
	if !tt.HasText(lang.F(" %d", len(a.mt5Positions()))) {
		t.Fatalf("the handle does not carry what is open: %v", tt.Texts())
	}
}

// The bar has no close: the ✕ that turned MT5 ordering off stood beside the
// eye, one press from it, and a bar turned off between two orders is a bar the
// trader then has to find again. The eye stays — out of sight is not off — and
// so does every shape's copy of it.
func TestMT5BarHasNoCloseButton(t *testing.T) {
	for _, style := range []struct{ key, name string }{
		{mt5BarStrip, "the strip"},
		{mt5BarRail, "the rail"},
		{mt5BarCard, "the card"},
		{mt5BarBottom, "the bottom band"},
		{mt5BarCapsule, "the capsule"},
	} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.set.MT5Bar = style.key
		a.publishUI()
		tt.Frame()
		tt.Frame()
		if style.key == mt5BarCapsule {
			if err := tt.Click(lang.T("更多下单设置")); err != nil {
				t.Fatalf("%s: %v", style.name, err)
			}
			tt.Frame()
			tt.Frame()
		}
		for _, gone := range []string{"关闭 MT5 下单", "显示 MT5 下单工具栏"} {
			if _, ok := tt.Find(lang.T(gone)); ok {
				t.Errorf("%s still offers %q: %v", style.name, gone, tt.Texts())
			}
		}
		if _, ok := tt.Find(lang.T("隐藏工具条")); !ok {
			t.Errorf("%s lost the eye: %v", style.name, tt.Texts())
		}
		if !a.mt5View().On {
			t.Errorf("%s turned MT5 ordering off", style.name)
		}
	}
}

// A bar is read by the controls it is made of: the account, the order, the two
// buttons that send it, the handles on what is open, and the eye that puts it
// out of sight.
var mt5BarControls = []string{
	"MT5 账户", "手数怎么定", "MT5 下单手数",
	"画线下单", "画线挂单", "MT5 买入", "MT5 卖出",
	"打开持仓管理", "MT5 画线", "隐藏工具条",
}

// The bar keeps every control inside itself at every width the app runs at.
// A control that runs over the price axis is a control nobody can read: the
// strip gives words up before controls, and takes a second row before it
// spills.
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
//
// This is the strip asked for on a layout — nothing asked for is the page's
// band, which is tested where the band is — so the bar here is the one that has
// to live in the fraction.
func TestMT5BarKeepsItsControlsInsideANarrowChart(t *testing.T) {
	for _, l := range []struct{ id, name string }{{"4", "four charts"}, {"8", "eight charts"}} {
		a, tt := mt5TestOpenIn(t, 1913, 966)
		a.set.MT5Bar = mt5BarStripAsked
		a.publishUI()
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

// MT5 ordering is turned off where it was turned on: 工具 › MT5 下单. The bar
// itself keeps no ✕ — the one that stood beside the eye was a press away from
// putting a half-typed order out of sight — but a trader must still be able to
// take MT5 ordering away altogether, and the menu is where that lives.
func TestMT5OrderingIsTurnedOffFromTheToolsMenu(t *testing.T) {
	a, tt := mt5TestOpenIn(t, 1500, 900)
	s := a.mt5View()
	if !s.On {
		t.Fatal("the bar did not come up with its market")
	}
	shut := func() {
		t.Helper()
		if err := tt.Click(lang.T("工具")); err != nil {
			t.Fatalf("no 工具 menu: %v", err)
		}
		tt.Frame()
		tt.Frame()
		if err := tt.Click(lang.T("MT5 下单")); err != nil {
			t.Fatalf("no MT5 下单 item: %v (%v)", err, tt.Texts())
		}
		tt.Frame()
		tt.Frame()
	}
	shut()
	if s.On {
		t.Fatalf("工具 › MT5 下单 left the bar on: %v", tt.Texts())
	}
	if _, ok := tt.Find(lang.T("MT5 下单工具栏")); ok {
		t.Fatal("the bar is still drawn with MT5 ordering off")
	}
	// And the way back is the same item: a switch that only went one way
	// would be a feature put away for good.
	shut()
	if !s.On {
		t.Fatal("工具 › MT5 下单 did not bring the bar back")
	}
	if _, ok := tt.Find(lang.T("MT5 下单工具栏")); !ok {
		t.Fatal("the bar is not drawn with MT5 ordering on again")
	}
}

// A press is two events in two frames: the pointer is down for as long as a
// hand takes, and the frames between them build the bar again. Whatever the
// press took hold of goes with the frame it was built in, and the release
// reaches an element nobody sees any more — every button of the bar is one
// that lights under the finger and does nothing, and a field loses the focus
// it was given before the first letter can reach it.
func TestMT5BarTakesAPressAcrossAFrame(t *testing.T) {
	a, tt := mt5TestOpenIn(t, 1280, 800)
	s := a.mt5View()
	s.Open = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find(lang.T("MT5 账户"))
	if !ok {
		t.Fatalf("the bar has no account button: %v", tt.Texts())
	}
	// Down in one frame, up in another, with the terminal's own read landing
	// between them: the bar is written while the hand is still on it.
	tt.PressButton(r.Center(), 0, 1)
	a.publishUI()
	tt.Frame()
	tt.ReleaseButton(r.Center(), 0)
	tt.Frame()
	tt.Frame()
	if !a.mt5View().Open {
		t.Fatal("a press held across a frame opened nothing: the bar was built anew under the hand")
	}
}

// And the market is the other hand on the bar: a quote that moves writes the
// place of every tag laid over the chart, and a bar built again from that is
// a bar built again many times a second — under the press of a hand that is
// on it for a tenth of a second, a whole trade.
func TestMT5BarTakesAPressWhileTheMarketMoves(t *testing.T) {
	a, tt, _ := mt5TestStopLines(t)
	s := a.mt5View()
	s.Open = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find(lang.T("MT5 账户"))
	if !ok {
		t.Fatalf("the bar has no account button: %v", tt.Texts())
	}
	tt.PressButton(r.Center(), 0, 1)
	mt5TestTicks(a, tt, 6)
	tt.ReleaseButton(r.Center(), 0)
	tt.Frame()
	tt.Frame()
	if !a.mt5View().Open {
		t.Fatal("a press the market moved under opened nothing")
	}
}

// mt5TestTicks moves the quote n times, a frame after each, as a terminal
// reads and the chart repaints.
func mt5TestTicks(a *application, tt *ui.Tester, n int) {
	for i := 0; i < n; i++ {
		s := a.mt5View()
		s.Spec.Bid += 0.10
		s.Spec.Ask += 0.10
		a.repaint()
		tt.Frame()
	}
}

// And the picture moving is the tags' business alone: a frame that painted a
// tag somewhere else asks for the tags again and leaves the bar where it
// stands, since a bar built again under a hand that is on it is a press the
// release never finds.
func TestMT5PaintRebuildsTheTagsAndNotTheBar(t *testing.T) {
	a, tt, _ := mt5TestStopLines(t)
	tt.Frame()
	bar, tags := a.mt5Revision.Peek(), a.mt5Tags.Peek()
	// A read lands and the frame after it paints the lines somewhere else.
	a.mt5View().Drawn++
	a.mt5Painted()
	a.bumpMT5Now()
	if got := a.mt5Revision.Peek(); got != bar {
		t.Fatalf("a paint built the bar again: %d -> %d", bar, got)
	}
	if a.mt5Tags.Peek() == tags {
		t.Fatal("a paint that moved the tags asked for nothing: they stand where the last one put them")
	}
}

// And a field keeps the focus the press gave it: a size typed at the bar is
// read back as the size of what is sent, however the market moves between
// the letters.
func TestMT5BarFieldTakesATypedSizeWhileTheMarketMoves(t *testing.T) {
	a, tt, _ := mt5TestStopLines(t)
	s := a.mt5View()
	s.Volume = ""
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if err := tt.Focus(lang.T("MT5 下单手数")); err != nil {
		t.Fatal(err)
	}
	for i, key := range "0.25" {
		if i > 0 {
			mt5TestTicks(a, tt, 2)
		}
		tt.Type(string(key))
		tt.Frame()
	}
	tt.Frame()
	tt.Frame()
	if got := a.mt5View().Volume; got != "0.25" {
		t.Fatalf("the field read %q after typing 0.25", got)
	}
}

// A panel measured taller than the bounds its place was worked out from is a
// panel whose bounds are held to that measure — not one built again to hold
// them. Built again, the measure would drive the frame after it, and that
// frame would measure a panel nothing had been written into: the panes would
// be built on every one of them, and a hand on a button would never reach the
// press that follows.
func TestMT5APanelIsNotBuiltAgainForBeingMeasured(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestPositions(a)
	s := a.mt5View()
	s.Open = true
	a.publishUI()
	// The one build a measure may ask for: what the place a panel stands at
	// is worked out from is its height, and the first frame that draws it is
	// the first that knows it.
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	for i := 0; i < 20; i++ {
		tt.Frame()
		if a.mt5BumpPosted || a.mt5BumpPending != 0 || a.mt5BumpHeld != 0 {
			t.Fatalf("frame %d of a panel nothing was written to asked for it again: posted=%v pending=%d held=%d",
				i, a.mt5BumpPosted, a.mt5BumpPending, a.mt5BumpHeld)
		}
	}
}

// A pointer on a button is not a write: the button under it reads as one and
// nothing of the panel is built again. Built again, the hover is a state the
// frame after it re-reads — the element the pointer is on goes with the frame,
// the one that stands next is not the one it was on, and the pane shimmers
// between the two for as long as the hand rests there.
func TestMT5HoveringAButtonDoesNotBuildThePanel(t *testing.T) {
	for _, style := range []struct{ key, name string }{
		{mt5BarStrip, "the strip"},
		{mt5BarRail, "the rail"},
		{mt5BarCard, "the card"},
		{mt5BarCapsule, "the capsule"},
	} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.set.MT5Bar = style.key
		mt5TestPositions(a)
		s := a.mt5View()
		s.Open = true
		a.publishUI()
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		if style.key == mt5BarCapsule {
			if err := tt.Click(lang.T("更多下单设置")); err != nil {
				t.Fatalf("%s: %v", style.name, err)
			}
			tt.Frame()
			tt.Frame()
		}
		var names []string
		seen := map[string]bool{}
		for _, info := range tt.AccessAll() {
			if info.Name == "" || seen[info.Name] || info.Bounds.W <= 0 || info.Role != ui.RoleButton {
				continue
			}
			seen[info.Name] = true
			names = append(names, info.Name)
		}
		if len(names) < 3 {
			t.Fatalf("%s: %d buttons to put the pointer on: %v", style.name, len(names), tt.Texts())
		}
		for _, name := range names {
			if _, ok := tt.Find(name); !ok {
				continue
			}
			if err := tt.Hover(name); err != nil {
				t.Fatalf("%s: %v", style.name, err)
			}
			for i := 0; i < 3; i++ {
				tt.Frame()
			}
			if a.mt5BumpPosted || a.mt5BumpPending != 0 || a.mt5BumpHeld != 0 {
				t.Fatalf("%s: the pointer on %q asked for the panel again: posted=%v pending=%d held=%d",
					style.name, name, a.mt5BumpPosted, a.mt5BumpPending, a.mt5BumpHeld)
			}
		}
	}
}

// The trade is written four times a second by the terminal's own read, whether
// or not anything moved — twice for the panel's follow and twice for the lines'
// watch — and every write builds the panel again. What a hand is on cannot be
// built again under it: the button goes with the frame, and the one that stands
// next is a different element, so the hover goes with it, the tip that was
// opening closes, and a press that began on one ends on nothing. The build
// waits for the hand to leave, and what it waited for is built as it does.
func TestMT5ABuildWaitsForTheHandOnTheBar(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestPositions(a)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	r, ok := tt.Find(lang.T("手数怎么定"))
	if !ok {
		t.Fatalf("the bar has no size menu to put the pointer on: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if a.mt5BumpPosted || a.mt5BumpPending != 0 || a.mt5BumpHeld != 0 {
		t.Fatalf("the pointer on a button asked for the panel: posted=%v pending=%d held=%d",
			a.mt5BumpPosted, a.mt5BumpPending, a.mt5BumpHeld)
	}
	// Five seconds of it, as the follow and the watch post it.
	for i := 0; i < 20; i++ {
		a.post(func() {})
		tt.Frame()
		if a.mt5BumpPosted || a.mt5BumpPending != 0 {
			t.Fatalf("frame %d built the bar under the hand: posted=%v pending=%d",
				i, a.mt5BumpPosted, a.mt5BumpPending)
		}
		if a.mt5BumpHeld == 0 {
			t.Fatalf("frame %d published nothing for the hand to hold: the read is not landing", i)
		}
	}
	// Off it, and what waited is built: the figures the hand was on are the
	// figures of the frame it left, not of the frame it arrived.
	tt.MoveTo(testPoint(chartLeft(a)+a.plotW/2, a.bounds.Y+a.plotH/2))
	tt.Frame()
	if a.mt5BumpHeld != 0 {
		t.Fatalf("the hand left the bar and it is still held: held=%d", a.mt5BumpHeld)
	}
}
