package main

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// The toolbar's shape is a setting, and every shape is the same ten
// controls: a shape that lost one would be a shape the trader cannot trade
// with, and a shape whose controls stand outside the pane is a shape whose
// 卖出 is under the price axis.
func TestMT5BarShapesDrawEveryControlInsideThePlot(t *testing.T) {
	for _, style := range []struct{ key, name string }{
		{mt5BarStrip, "the strip"},
		{mt5BarTop, "the top band"},
		{mt5BarBottom, "the bottom band"},
		{mt5BarRail, "the rail"},
		{mt5BarCard, "the card"},
		{mt5BarCapsule, "the capsule"},
	} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.set.MT5Bar = style.key
		a.publishUI()
		tt.Frame()
		tt.Frame()
		if shown, _ := a.mt5BarShown(); shown != style.key {
			t.Fatalf("%s: drawn as %q at %.0f × %.0f", style.name, shown, a.plotW, a.plotH)
		}
		// The capsule keeps the size, the two ways to draw an order and what
		// is open behind its ⌃: the press is the shape's, and what it opens is
		// the rest of the controls.
		if style.key == mt5BarCapsule {
			if err := tt.Click(lang.T("更多下单设置")); err != nil {
				t.Fatalf("%s: %v", style.name, err)
			}
			tt.Frame()
			tt.Frame()
		}
		cell := a.cells[a.active].bounds
		// The shapes that float stand in the plot and are held to it. The two
		// bands are the page's own rows — one above every chart, one below
		// them — so the frame their controls must stay inside is the band's: a
		// control above the plot is a control inside the page.
		frame := ui.Rect{X: cell.X, Y: cell.Y, W: a.plotW, H: a.plotH}
		if style.key == mt5BarTop || style.key == mt5BarBottom {
			band, ok := tt.Find(lang.T("MT5 下单工具栏"))
			if !ok {
				t.Fatalf("%s: the band was not drawn: %v", style.name, tt.Texts())
			}
			frame = band
			switch {
			case style.key == mt5BarTop && band.Y+band.H > cell.Y+0.5:
				t.Errorf("the top band ends at %.0f, past the plot's top at %.0f", band.Y+band.H, cell.Y)
			case style.key == mt5BarBottom && band.Y < cell.Y+a.plotH-0.5:
				t.Errorf("the bottom band begins at %.0f, inside the plot that ends at %.0f",
					band.Y, cell.Y+a.plotH)
			}
		}
		for _, name := range mt5BarControls {
			r, ok := tt.Find(lang.T(name))
			if !ok {
				t.Fatalf("%s: %q is not on the bar at all: %v", style.name, name, tt.Texts())
			}
			if r.X < frame.X-0.5 || r.X+r.W > frame.X+frame.W+0.5 ||
				r.Y < frame.Y-0.5 || r.Y+r.H > frame.Y+frame.H+0.5 {
				t.Errorf("%s: %q stands outside the shape: control %.0f..%.0f × %.0f..%.0f, shape %.0f..%.0f × %.0f..%.0f",
					style.name, name, r.X, r.X+r.W, r.Y, r.Y+r.H,
					frame.X, frame.X+frame.W, frame.Y, frame.Y+frame.H)
			}
		}
		// Both buttons that send are wide enough to be read, not slivers of
		// themselves: a 卖出 three points across is the price axis over it.
		for _, name := range []string{"MT5 买入", "MT5 卖出"} {
			if r, _ := tt.Find(lang.T(name)); r.W < 40 {
				t.Errorf("%s: %q is %.0f points across, too narrow to press", style.name, name, r.W)
			}
		}
		shot(t, tt, "mt5-bar-shape-"+style.key)
	}
}

// A plot with no room for the shape chosen is drawn as the strip, which is the
// one shape that holds all ten controls at any size: a chart of eight is 287
// points across, and a card or a rail there would put half the controls outside
// it. The capsule is the exception — it is small enough for the narrowest pane.
func TestMT5BarShapeFallsBackToTheStripWhenThePlotIsSmall(t *testing.T) {
	a, tt := mt5TestOpenIn(t, 1913, 966)
	a.setLayout("8")
	tt.Frame()
	tt.Frame()
	for _, style := range []struct{ key, want string }{
		// The strip is asked for by name here: nothing chosen is a layout of
		// eight charts' band, which is the whole point of the band.
		{mt5BarStripAsked, mt5BarStrip},
		// The bands never fall back: they are the page's rows rather than the
		// chart's, and the page has room for them at any layout. A shape that
		// fits is a shape kept.
		{mt5BarTop, mt5BarTop},
		{mt5BarBottom, mt5BarBottom},
		{mt5BarRail, mt5BarRail},
		{mt5BarCard, mt5BarCard},
		{mt5BarCapsule, mt5BarCapsule},
	} {
		a.set.MT5Bar = style.key
		a.publishUI()
		tt.Frame()
		tt.Frame()
		if shown, _ := a.mt5BarShown(); shown != style.want {
			t.Fatalf("a chart of eight drew %q for %q, want %q", shown, style.key, style.want)
		}
		// The capsule keeps the rest behind its ⌃: the press is the shape's,
		// and what it opens is the controls it has no room for.
		if style.key == mt5BarCapsule {
			if err := tt.Click(lang.T("更多下单设置")); err != nil {
				t.Fatalf("%q: %v", style.key, err)
			}
			tt.Frame()
			tt.Frame()
		}
		// Whatever it was drawn as, every control is there: a shape that
		// does not fit costs the shape, never a button.
		for _, name := range mt5BarControls {
			if _, ok := tt.Find(lang.T(name)); !ok {
				t.Fatalf("%q on a chart of eight lost %q: %v", style.key, name, tt.Texts())
			}
		}
	}
}

// A shape that stands over the candles is a shape the pointer moves: the card
// covers the last bars of a chart read closely, and the trader who wants them
// back drags it aside rather than shutting the panel.
func TestMT5BarShapeCanBeDraggedOffTheCandles(t *testing.T) {
	a, tt := mt5TestOpenIn(t, 1500, 900)
	a.set.MT5Bar = mt5BarCard
	a.publishUI()
	tt.Frame()
	tt.Frame()
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("the card was not drawn: %v", tt.Texts())
	}
	// The card's own corner, in its padding: the pointer is on the card and
	// not on one of the buttons that stand in it.
	x, y := bar.X+4, bar.Y+4
	const dx, dy = 60.0, -80.0
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(x+dx, y+dy))
	tt.Frame()
	tt.Frame()
	held, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("the card went while it was dragged: %v", tt.Texts())
	}
	if gx, gy := float64(held.X-bar.X), float64(held.Y-bar.Y); gx != dx || gy != dy {
		t.Fatalf("the card moved (%.1f, %.1f) for a drag of (%.0f, %.0f)", gx, gy, dx, dy)
	}
	tt.Release(testPoint(x+dx, y+dy))
	tt.Frame()
	s := a.mt5View()
	if s.BarAt.X == 0 && s.BarAt.Y == 0 {
		t.Fatal("the card did not keep where the pointer put it")
	}
	shot(t, tt, "mt5-bar-card-dragged")

	// However far it is taken it stays inside the plot, where it can be
	// caught again: a card dragged under the price axis is a card whose 卖出
	// cannot be pressed.
	hold := func(px, py float32) {
		tt.Press(testPoint(px, py), 0)
		tt.Frame()
		for i := 0; i < 14; i++ {
			px += 40
			py += 40
			tt.MoveTo(testPoint(px, py))
			tt.Frame()
			tt.Frame()
		}
		tt.Release(testPoint(px, py))
		tt.Frame()
		tt.Frame()
	}
	caught, _ := tt.Find(lang.T("MT5 下单工具栏"))
	hold(caught.X+4, caught.Y+4)
	if r, ok := tt.Find(lang.T("MT5 下单工具栏")); ok {
		cell := a.cells[a.active].bounds
		if r.X < cell.X-0.5 || r.X+r.W > cell.X+a.plotW+0.5 ||
			r.Y < cell.Y-0.5 || r.Y+r.H > cell.Y+a.plotH+0.5 {
			t.Fatalf("the card left the plot: %.0f..%.0f × %.0f..%.0f, plot %.0f..%.0f × %.0f..%.0f",
				r.X, r.X+r.W, r.Y, r.Y+r.H, cell.X, cell.X+a.plotW, cell.Y, cell.Y+a.plotH)
		}
	}
}

// The shape is chosen where the bar is read, not in the settings dialog: the
// press is the change, and the bar behind the panel changes under the pointer.
// A shape picked in a dialog and confirmed afterwards is a shape the trader
// never saw before it was kept.
func TestMT5BarShapeIsChosenFromTheAccountPanel(t *testing.T) {
	a, tt := mt5TestOpenIn(t, 1500, 900)
	a.openSettings()
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(lang.T("MT5 下单栏形态")); ok {
		t.Fatalf("the settings dialog still offers the shape: %v", tt.Texts())
	}
	a.closeSettings(false)
	tt.Frame()

	if err := tt.Click(lang.T("MT5 账户")); err != nil {
		t.Fatalf("the account panel did not open: %v", err)
	}
	tt.Frame()
	tt.Frame()
	for _, style := range mt5BarStyles {
		if _, ok := tt.Find(mt5BarStyleName(style)); !ok {
			t.Fatalf("no chip for %q: %v", mt5BarStyleName(style), tt.Texts())
		}
	}
	if err := tt.Click(mt5BarStyleName(mt5BarCard)); err != nil {
		t.Fatalf("the card's chip could not be pressed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.set.MT5Bar != mt5BarCard {
		t.Fatalf("the chip did not take: %q", a.set.MT5Bar)
	}
	if a.dialog {
		t.Fatal("the shape was chosen through a dialog")
	}
	if shown, _ := a.mt5BarShown(); shown != mt5BarCard {
		t.Fatalf("the bar is drawn as %q after the press", shown)
	}
	shot(t, tt, "mt5-bar-shape-from-panel")
}

// A layout of four gives each chart a plot of its own, and a bar kept inside
// one of them is a bar the other three do not have: a rail is 76 points that
// must be inside one plot, and a plot of four in a 1500-point window is under
// 700. The band is the page's own row — drawn once, across every chart, and
// above them rather than over them, so that nothing of it covers a candle.
func TestMT5TopBandSpansEveryChartOfTheLayout(t *testing.T) {
	a, tt := mt5TestOpenIn(t, 1500, 900)
	a.setLayout("4")
	a.set.MT5Bar = mt5BarTop
	a.publishUI()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if shown, _ := a.mt5BarShown(); shown != mt5BarTop {
		t.Fatalf("the top band is drawn as %q", shown)
	}
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("no band on four charts: %v", tt.Texts())
	}
	if n := countText(tt.Texts(), lang.T("MT5 下单工具栏")); n != 1 {
		t.Fatalf("%d bars on four charts: the band is the page's, and the page has one", n)
	}
	// Across the page, not inside a chart: the band is the width of the
	// charts together, which is more than twice one of them.
	if bar.W < a.plotW*1.5 {
		t.Fatalf("the band is %.0f across and one chart's plot %.0f: it stands in a chart", bar.W, a.plotW)
	}
	if bar.X < a.area.X-0.5 || bar.X+bar.W > a.area.X+a.area.W+0.5 {
		t.Errorf("the band at %.0f..%.0f is not the width of the page, %.0f..%.0f",
			bar.X, bar.X+bar.W, a.area.X, a.area.X+a.area.W)
	}
	// Above them: what the band takes it takes from the page, and every
	// chart begins under it.
	if bar.Y+bar.H > a.area.Y+0.5 {
		t.Fatalf("the band ends at %.0f and the charts begin at %.0f: it covers them", bar.Y+bar.H, a.area.Y)
	}
	// And it is the same ten controls as every other shape, all of them
	// inside the row.
	for _, name := range mt5BarControls {
		r, ok := tt.Find(lang.T(name))
		if !ok {
			t.Fatalf("the band lost %q: %v", name, tt.Texts())
		}
		if r.X < bar.X-0.5 || r.X+r.W > bar.X+bar.W+0.5 ||
			r.Y < bar.Y-0.5 || r.Y+r.H > bar.Y+bar.H+0.5 {
			t.Errorf("%q stands outside the band: control %.0f..%.0f × %.0f..%.0f, band %.0f..%.0f × %.0f..%.0f",
				name, r.X, r.X+r.W, r.Y, r.Y+r.H, bar.X, bar.X+bar.W, bar.Y, bar.Y+bar.H)
		}
	}
	shot(t, tt, "mt5-bar-top-band-4")
}

// The panel the account pill opens is the page's too, where the bar is the
// band's: a chart of eight leaves 271 points for a panel of 380, and a panel
// squeezed into one chart is what the band exists to stop. The measure is the
// hint the panel ends with, whose width is the panel's own less its padding.
func TestMT5TopBandKeepsTheAccountPanelWhole(t *testing.T) {
	hint := lang.T("换了就是换了，不用确认。浮在图上的一种都能按住拖走；顶部通栏和底部通栏各占页面一行、横跨所有图表；窗格放不下时按横条画，控件一个不少。")
	a, tt := mt5TestOpenIn(t, 1500, 900)
	a.setLayout("8")
	a.set.MT5Bar = mt5BarTop
	a.publishUI()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("no band on eight charts: %v", tt.Texts())
	}
	if err := tt.Click(lang.T("MT5 账户")); err != nil {
		t.Fatalf("the account panel did not open: %v", err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	words, ok := tt.Find(hint)
	if !ok {
		t.Fatalf("the panel is not drawn: %v", tt.Texts())
	}
	// 380 points of panel less its 14 of padding either side: the panel is
	// the one it is on a single chart, not the one an eighth of a window
	// leaves.
	if words.W < 380-28-2 {
		t.Errorf("the panel's hint is %.0f across: the panel is squeezed into a chart of %.0f", words.W, a.plotW)
	}
	if words.Y < bar.Y+bar.H-0.5 {
		t.Errorf("the panel at %.0f stands over the band, which ends at %.0f", words.Y, bar.Y+bar.H)
	}
	shot(t, tt, "mt5-bar-top-band-panel")
}

// The band's height is the rows its controls take: at every width the window
// runs at it is one row, and the arithmetic that folds it to two and three is
// the strip's own — a band a row short would clip the buttons that send.
func TestMT5TopBandTakesTheRowsItsControlsNeed(t *testing.T) {
	// The window's own range: 960 is its least, and the chart area is what
	// the band measures, so every one of these is one row of controls.
	for _, w := range []int{960, 1100, 1500} {
		a, tt := mt5TestOpenIn(t, w, 700)
		a.set.MT5Bar = mt5BarTop
		a.publishUI()
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
		if !ok {
			t.Fatalf("%d points: no band: %v", w, tt.Texts())
		}
		if bar.H < float32(mt5BarRowH)-0.5 {
			t.Errorf("%d points: the band is %.0f high and its row %d", w, bar.H, mt5BarRowH)
		}
		for _, name := range mt5BarControls {
			r, ok := tt.Find(lang.T(name))
			if !ok {
				t.Fatalf("%d points: the band lost %q: %v", w, name, tt.Texts())
			}
			if r.X < bar.X-0.5 || r.X+r.W > bar.X+bar.W+0.5 ||
				r.Y < bar.Y-0.5 || r.Y+r.H > bar.Y+bar.H+0.5 {
				t.Errorf("%d points: %q stands outside the band: control %.0f..%.0f × %.0f..%.0f, band %.0f..%.0f × %.0f..%.0f",
					w, name, r.X, r.X+r.W, r.Y, r.Y+r.H, bar.X, bar.X+bar.W, bar.Y, bar.Y+bar.H)
			}
		}
		// And the charts begin where the band ends.
		if bar.Y+bar.H > a.area.Y+0.5 {
			t.Errorf("%d points: the band ends at %.0f and the charts begin at %.0f", w, bar.Y+bar.H, a.area.Y)
		}
		shot(t, tt, "mt5-top-band-"+strconv.Itoa(w))
	}
	// Narrower than the window can be: the rows the layout folds to, and the
	// height that holds them.
	for _, c := range []struct {
		w    float32
		rows int
	}{{200, 3}, {420, 3}, {500, 2}, {560, 2}, {900, 1}, {1500, 1}} {
		if got, want := mt5BandH(c.w), float32(c.rows*mt5BarRowH)+float32(4*(c.rows-1)); got != want {
			t.Errorf("%.0f points: the band is %.0f high for %d rows, the strip's own layout takes %.0f",
				c.w, got, c.rows, want)
		}
	}
}

// Nothing chosen is what a file written before the band holds — this machine's
// own has no MT5Bar key in it at all — and nothing chosen on a layout of
// several is the page's band: a trader who never picked a shape is not a
// trader who wants the bar in one chart of four, where the other three do not
// have it. A layout of one keeps the strip in the plot, where it has always
// been, and the file is not written for either: nothing chosen stays nothing.
func TestMT5BarIsThePagesBandWhenNothingIsChosen(t *testing.T) {
	a, tt := mt5TestOpenIn(t, 1500, 900)
	if a.set.MT5Bar != mt5BarStrip {
		t.Fatalf("a fresh settings holds %q for the bar, not nothing", a.set.MT5Bar)
	}
	tt.Frame()
	tt.Frame()
	if shown, _ := a.mt5BarShown(); shown != mt5BarStrip {
		t.Fatalf("a chart of one with nothing chosen draws the bar as %q", shown)
	}
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("no strip on a chart of one: %v", tt.Texts())
	}
	if bar.W > a.plotW+0.5 {
		t.Fatalf("the strip is %.0f across on a %.0f-point plot", bar.W, a.plotW)
	}

	a.setLayout("4")
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if a.set.MT5Bar != mt5BarStrip {
		t.Fatalf("the layout wrote %q into the settings: nothing chosen is nothing kept", a.set.MT5Bar)
	}
	if shown, _ := a.mt5BarShown(); shown != mt5BarTop {
		t.Fatalf("a layout of four with nothing chosen draws the bar as %q", shown)
	}
	band, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("no band on four charts with nothing chosen: %v", tt.Texts())
	}
	if n := countText(tt.Texts(), lang.T("MT5 下单工具栏")); n != 1 {
		t.Fatalf("%d bars on four charts with nothing chosen", n)
	}
	if band.W < a.plotW*1.5 {
		t.Fatalf("the bar is %.0f across and one chart's plot %.0f: it stands in a chart", band.W, a.plotW)
	}

	// The strip asked for by name is the way back into the chart: nothing
	// chosen would put the band there again, so the chip must say the strip.
	a.set.MT5Bar = mt5BarStripAsked
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if shown, _ := a.mt5BarShown(); shown != mt5BarStrip {
		t.Fatalf("the strip asked for on a layout of four draws as %q", shown)
	}
	if bar, _ := tt.Find(lang.T("MT5 下单工具栏")); bar.W > a.plotW+0.5 {
		t.Fatalf("the strip asked for is %.0f across on a %.0f-point plot", bar.W, a.plotW)
	}
}

// The shape is chosen from a panel the bar frees, so the panel is the page's
// wherever the layout is: a panel clipped by a quarter of the window is a
// panel whose chips measure nothing at all. The band — the one shape that
// frees the panel — was the one shape the panel could not ask for, and the
// feature ran in a circle until the panel was let out of the chart.
func TestMT5BarShapeChipsStayPressableOnALayout(t *testing.T) {
	for _, layout := range []string{"1", "4", "8"} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.setLayout(layout)
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		if err := tt.Click(lang.T("MT5 账户")); err != nil {
			t.Fatalf("%s charts: the account panel did not open: %v", layout, err)
		}
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		for _, style := range mt5BarStyles {
			name := mt5BarStyleName(style)
			r, ok := tt.Find(name)
			if !ok {
				t.Fatalf("%s charts: no chip for %q: %v", layout, name, tt.Texts())
			}
			if r.W < 20 || r.H < 10 {
				t.Errorf("%s charts: the chip for %q measures %.0f × %.0f: it has no area to press",
					layout, name, r.W, r.H)
			}
		}
		shot(t, tt, "mt5-bar-chips-"+layout)
	}

	// And it can be asked for from a layout where the strip is the shape
	// asked: the press is the change, and the bar leaves the chart.
	a, tt := mt5TestOpenIn(t, 1500, 900)
	a.setLayout("4")
	a.set.MT5Bar = mt5BarStripAsked
	a.publishUI()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if shown, _ := a.mt5BarShown(); shown != mt5BarStrip {
		t.Fatalf("the strip asked for is drawn as %q", shown)
	}
	if err := tt.Click(lang.T("MT5 账户")); err != nil {
		t.Fatalf("the account panel did not open: %v", err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if err := tt.Click(mt5BarStyleName(mt5BarTop)); err != nil {
		t.Fatalf("顶部通栏 could not be pressed: %v", err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if a.set.MT5Bar != mt5BarTop {
		t.Fatalf("the chip wrote %q", a.set.MT5Bar)
	}
	if shown, _ := a.mt5BarShown(); shown != mt5BarTop {
		t.Fatalf("the bar is drawn as %q after the band was asked for", shown)
	}
	band, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("the band was not drawn: %v", tt.Texts())
	}
	if band.W < a.plotW*1.5 {
		t.Fatalf("the band is %.0f across and one chart's plot %.0f: it stands in a chart", band.W, a.plotW)
	}
}

// The chip is a setting and not a window's: what is pressed is written, and
// the next run reads it back. This machine's file held no MT5Bar key at all,
// which is how the band came back as the strip — the shape never left the
// process the pointer pressed it in.
func TestMT5BarShapeSurvivesARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	a, tt := mt5TestOpenIn(t, 1500, 900)
	a.file = file
	a.setLayout("4")
	a.set.MT5Bar = mt5BarStripAsked
	a.publishUI()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if err := tt.Click(lang.T("MT5 账户")); err != nil {
		t.Fatalf("the account panel did not open: %v", err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if err := tt.Click(mt5BarStyleName(mt5BarTop)); err != nil {
		t.Fatalf("顶部通栏 could not be pressed: %v", err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if got := loadSettings(file).MT5Bar; got != mt5BarTop {
		t.Fatalf("the file holds %q after the press, want %q", got, mt5BarTop)
	}
	// A restart is the file read again: the band, on a layout of four and on
	// a chart of one alike, since it was asked for by name.
	restart := func() *application {
		b := testAppFrom(loadSettings(file))
		b.setLayout("4")
		return b
	}
	if b := restart(); b.mt5BarStyle() != mt5BarTop {
		t.Fatalf("the restarted app draws the bar as %q, want the band", b.mt5BarStyle())
	}

	// The strip is written as itself rather than as nothing: a file with no
	// key is the band on a layout, so a strip that wrote "" would come back
	// as the very shape the trader had just turned off.
	if err := tt.Click(mt5BarStyleName(mt5BarStrip)); err != nil {
		t.Fatalf("横条 could not be pressed: %v", err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if got := loadSettings(file).MT5Bar; got != mt5BarStripAsked {
		t.Fatalf("the file holds %q after the strip was asked for, want %q", got, mt5BarStripAsked)
	}
	if b := restart(); b.mt5BarStyle() != mt5BarStrip {
		t.Fatalf("the restarted app draws the strip asked for as %q", b.mt5BarStyle())
	}
}

// a row — three where the pin makes five — rather than a fixed row each: the
// eye that ended the rail on a row of its own read as a handle left over. The
// field stands the rail's whole width, as the blocks under it do: a 50-point
// box among 62-point ones is a box that lost its right edge.
func TestMT5RailPacksItsHandlesAndFillsItsField(t *testing.T) {
	for _, layout := range []string{"1", "4"} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.setLayout(layout)
		a.set.MT5Bar = mt5BarRail
		a.publishUI()
		tt.Frame()
		tt.Frame()
		if shown, _ := a.mt5BarShown(); shown != mt5BarRail {
			t.Fatalf("%s charts: the rail is drawn as %q", layout, shown)
		}
		panel, _ := tt.Find(lang.T("MT5 下单工具栏"))
		rowOf := func(name string) (ui.Rect, bool) { return tt.Find(lang.T(name)) }
		eye, ok := rowOf("隐藏工具条")
		if !ok {
			t.Fatalf("%s charts: no eye: %v", layout, tt.Texts())
		}
		sameRow := false
		for _, beside := range []string{"MT5 画线", "钉住下单栏", "画线下单", "画线挂单"} {
			r, ok := rowOf(beside)
			if !ok {
				continue
			}
			if r.Y < eye.Y+eye.H && eye.Y < r.Y+r.H {
				sameRow = true
			}
		}
		if !sameRow {
			t.Errorf("%s charts: the eye at %.0f..%.0f stands on a row of its own", layout, eye.Y, eye.Y+eye.H)
		}
		// The pin makes five handles for a row of 62 points: the three that
		// share the row give their width up, and a handle squeezed past its
		// icon is a press that misses.
		for _, name := range []string{"画线下单", "画线挂单", "MT5 画线", "钉住下单栏", "隐藏工具条"} {
			r, ok := rowOf(name)
			if !ok {
				continue
			}
			if r.X+r.W > panel.X+panel.W-5 {
				t.Errorf("%s charts: %q runs out of the rail: %.0f > %.0f", layout, name, r.X+r.W, panel.X+panel.W-5)
			}
			if r.W < 18 {
				t.Errorf("%s charts: %q is squeezed to %.0f across", layout, name, r.W)
			}
		}
		field, ok := tt.Find(lang.T("MT5 下单手数"))
		if !ok {
			t.Fatalf("%s charts: no size field: %v", layout, tt.Texts())
		}
		buy, _ := tt.Find(lang.T("MT5 买入"))
		if field.W < buy.W-0.5 {
			t.Errorf("%s charts: the field is %.0f points across and the 买入 block %.0f", layout, field.W, buy.W)
		}
		shot(t, tt, "mt5-bar-rail-handles-"+layout)
	}
}

// 底部通栏 is 顶部通栏 at the page's other edge: the same controls, the same
// words in the same widths, the same height — one function draws both, and
// this holds them to it. The words are the point: the in-plot dock this
// replaces was 60 points of button with 55 points of 卖出 in it, and 持仓管理 a
// 25-point sliver beside them.
func TestMT5BottomBandIsTheTopBandAtTheOtherEdge(t *testing.T) {
	top, topTT := mt5TestOpenIn(t, 1500, 900)
	top.set.MT5Bar = mt5BarTop
	top.publishUI()
	topTT.Frame()
	topTT.Frame()
	topBar, ok := topTT.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("no top band: %v", topTT.Texts())
	}

	a, tt := mt5TestOpenIn(t, 1500, 900)
	a.set.MT5Bar = mt5BarBottom
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if shown, _ := a.mt5BarShown(); shown != mt5BarBottom {
		t.Fatalf("底部通栏 is drawn as %q", shown)
	}
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatalf("no bottom band: %v", tt.Texts())
	}
	if bar.H < topBar.H-0.5 || bar.W < topBar.W-0.5 {
		t.Errorf("the bottom band is %.0f × %.0f and the top band %.0f × %.0f",
			bar.W, bar.H, topBar.W, topBar.H)
	}
	// The page's other edge: it begins under the chart it spans rather than
	// over it, which is what keeps the candles' own bottom row pressable.
	if plot := a.cells[a.active].bounds; bar.Y < plot.Y+a.plotH-0.5 {
		t.Errorf("the bottom band begins at %.0f, inside the plot that ends at %.0f", bar.Y, plot.Y+a.plotH)
	}
	// And the row is the page's: the charts give it up rather than have it
	// laid over them, so the same window without the band leaves every chart
	// a band's height taller.
	off, offTT := mt5TestOpenIn(t, 1500, 900)
	offTT.Frame()
	offTT.Frame()
	if plain := off.cells[off.active].bounds; a.cells[a.active].bounds.H > plain.H-bar.H+0.5 {
		t.Errorf("a chart is %.0f high with the band and %.0f without it: the band of %.0f did not take its row",
			a.cells[a.active].bounds.H, plain.H, bar.H)
	}
	for _, name := range mt5BarControls {
		r, ok := tt.Find(lang.T(name))
		if !ok {
			t.Fatalf("the bottom band lost %q: %v", name, tt.Texts())
		}
		want, ok := topTT.Find(lang.T(name))
		if !ok {
			t.Fatalf("the top band lost %q: %v", name, topTT.Texts())
		}
		if r.W < want.W-0.5 || r.H < want.H-0.5 {
			t.Errorf("%q is %.0f × %.0f on the bottom band and %.0f × %.0f on the top one",
				name, r.W, r.H, want.W, want.H)
		}
		if r.X < bar.X-0.5 || r.X+r.W > bar.X+bar.W+0.5 ||
			r.Y < bar.Y-0.5 || r.Y+r.H > bar.Y+bar.H+0.5 {
			t.Errorf("%q stands outside the bottom band: control %.0f..%.0f × %.0f..%.0f, band %.0f..%.0f × %.0f..%.0f",
				name, r.X, r.X+r.W, r.Y, r.Y+r.H, bar.X, bar.X+bar.W, bar.Y, bar.Y+bar.H)
		}
	}
	if pos, ok := tt.Find(lang.T("打开持仓管理")); !ok {
		t.Fatalf("no 持仓管理 on the bottom band: %v", tt.Texts())
	} else if pos.W < 60 || pos.H < 28 {
		t.Errorf("持仓管理 stands %.0f × %.0f on a row of %d", pos.W, pos.H, mt5BarRowH)
	}
	shot(t, tt, "mt5-bar-bottom-band")
}

// The bottom band takes the rows its controls need at every width the window
// runs at, as the top band does. It is drawn after the charts, so a band a row
// short is a band cut by the page's own edge rather than by a plot — and the
// row that goes is the one with 买入 and 卖出 in it.
func TestMT5BottomBandTakesTheRowsItsControlsNeed(t *testing.T) {
	const h = 700
	for _, w := range []int{960, 1100, 1500} {
		a, tt := mt5TestOpenIn(t, w, h)
		a.set.MT5Bar = mt5BarBottom
		a.publishUI()
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
		if !ok {
			t.Fatalf("%d points: no bottom band: %v", w, tt.Texts())
		}
		if bar.H < float32(mt5BarRowH)-0.5 {
			t.Errorf("%d points: the band is %.0f high and its row %d", w, bar.H, mt5BarRowH)
		}
		for _, name := range mt5BarControls {
			r, ok := tt.Find(lang.T(name))
			if !ok {
				t.Fatalf("%d points: the band lost %q: %v", w, name, tt.Texts())
			}
			if r.X < bar.X-0.5 || r.X+r.W > bar.X+bar.W+0.5 ||
				r.Y < bar.Y-0.5 || r.Y+r.H > bar.Y+bar.H+0.5 {
				t.Errorf("%d points: %q stands outside the band: control %.0f..%.0f × %.0f..%.0f, band %.0f..%.0f × %.0f..%.0f",
					w, name, r.X, r.X+r.W, r.Y, r.Y+r.H, bar.X, bar.X+bar.W, bar.Y, bar.Y+bar.H)
			}
		}
		if bar.Y+bar.H > float32(h)+0.5 {
			t.Errorf("%d points: the band ends at %.0f, past the page's own %d", w, bar.Y+bar.H, h)
		}
		shot(t, tt, "mt5-bottom-band-"+strconv.Itoa(w))
	}
}

// The pin is the bar's own mark on a chart of several: a shape that leaves it
// out is a shape that cannot be held to one chart while the others are read.
func TestMT5BarShapesKeepThePin(t *testing.T) {
	kept := 0
	for _, key := range []string{mt5BarRail, mt5BarCard} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.setLayout("4")
		a.set.MT5Bar = key
		a.publishUI()
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		if shown, _ := a.mt5BarShown(); shown != key {
			continue // no room here, and the strip keeps it
		}
		kept++
		if _, ok := tt.Find(lang.T("钉住下单栏")); !ok {
			t.Fatalf("%q has no pin: %v", key, tt.Texts())
		}
	}
	// Nothing checked is nothing proved: both shapes are drawn at a quarter of
	// this window, and a layout change that hid them would leave this test
	// passing without a single press measured.
	if kept == 0 {
		t.Fatal("neither shape was drawn on four charts: no pin was looked for")
	}
}

// The two bands are the shapes the pin is left off, and on purpose: a band
// spans every chart already, so pinning it could only change which market 买入
// sends to rather than where the bar stays, and the chart being worked in says
// that on its own. It read as a control that did nothing.
func TestMT5BandsHaveNoPin(t *testing.T) {
	for _, key := range []string{mt5BarTop, mt5BarBottom} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.setLayout("4")
		a.set.MT5Bar = key
		a.publishUI()
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		if shown, _ := a.mt5BarShown(); shown != key {
			t.Fatalf("%q is drawn as %q on four charts", key, shown)
		}
		// Only the pin went: the eye that hides the bar is still there, so a
		// band that lost its whole right-hand cluster is not mistaken for
		// this rule being met.
		if _, ok := tt.Find(lang.T("隐藏工具条")); !ok {
			t.Fatalf("%q lost its eye along with the pin: %v", key, tt.Texts())
		}
		if r, ok := tt.Find(lang.T("钉住下单栏")); ok {
			t.Errorf("%q still offers the pin, at %v", key, r)
		}
	}
}

// The pane's bottom already holds rows of its own: the live bar and the paper
// bar float there by default. A shape that stood in those rows would be a 买入
// under a live bar — drawn, and not pressable — so the shapes that float in a
// plot stack clear of them, and the bottom band is not in the plot to begin
// with.
func TestMT5BarShapesKeepClearOfTheBarsBeneathThem(t *testing.T) {
	over := func(a, b ui.Rect) bool {
		return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
	}
	for _, live := range []bool{false, true} {
		for _, style := range []string{mt5BarStrip, mt5BarTop, mt5BarBottom, mt5BarRail, mt5BarCard, mt5BarCapsule} {
			a, tt := mt5TestOpenIn(t, 1500, 900)
			a.set.MT5Bar = style
			a.publishUI()
			a.realTrade.On = live
			tt.Frame()
			a.togglePaper() // the paper bar, at the bottom centre as it opens
			tt.Frame()
			tt.Frame()
			tt.Frame()
			bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
			if !ok {
				t.Fatalf("%q: the bar was not drawn", style)
			}
			paper, ok := tt.Find(lang.T("模拟交易"))
			if !ok {
				t.Fatalf("%q: the paper bar was not drawn on %v", style, a.set.Paper.On)
			}
			if over(bar, paper) {
				t.Errorf("%q with live %v: the bar at %v covers the paper bar at %v", style, live, bar, paper)
			}
			// The bands are not in the plot at all: one takes a row of the
			// page above the charts and the other a row below them, so each
			// is clear of the bars that float in a plot by construction.
			// What neither may do is reach into a plot.
			if style == mt5BarTop || style == mt5BarBottom {
				plot := a.cells[a.active].bounds
				if style == mt5BarTop && bar.Y+bar.H > plot.Y+0.5 {
					t.Errorf("the top band ends at %.0f, past the plot's top at %.0f", bar.Y+bar.H, plot.Y)
				}
				if style == mt5BarBottom && bar.Y < plot.Y+a.plotH-0.5 {
					t.Errorf("the bottom band begins at %.0f, inside the plot that ends at %.0f",
						bar.Y, plot.Y+a.plotH)
				}
				continue
			}
			if !live {
				continue
			}
			liveBar, ok := tt.Find(lang.T("真实交易工具栏"))
			if !ok {
				t.Fatalf("%q: the live bar was not drawn", style)
			}
			if over(bar, liveBar) {
				t.Errorf("%q: the bar at %v covers the live bar at %v", style, bar, liveBar)
			}
			if over(paper, liveBar) {
				t.Errorf("%q: the paper bar at %v covers the live bar at %v", style, paper, liveBar)
			}
			cell := a.cells[a.active].bounds
			if bar.Y < cell.Y-0.5 || bar.Y+bar.H > cell.Y+a.plotH+0.5 {
				t.Errorf("%q: lifted clear of the bars, the shape stands outside the plot: %v", style, bar)
			}
		}
	}
}

// The band is a row of the page, not a shape over a plot: it is not drawn by
// mt5BarDrag and takes no drag, so it has to be registered with the pointer on
// its own. Unregistered, the hand on 手数怎么定 or on the size is a hand on
// nothing, and every read the terminal makes builds the whole page's bar again
// underneath it — the buttons jump and the field being typed in is replaced by
// another one.
func TestMT5TheBandsBarWaitsForTheHand(t *testing.T) {
	for _, style := range []struct{ key, name string }{
		{mt5BarTop, "the top band"},
		{mt5BarBottom, "the bottom band"},
	} {
		a, tt := mt5TestOpenIn(t, 1500, 900)
		a.set.MT5Bar = style.key
		a.publishUI()
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		if shown, _ := a.mt5BarShown(); shown != style.key {
			t.Fatalf("%s: drawn as %q at %.0f × %.0f", style.name, shown, a.plotW, a.plotH)
		}
		// The button and the field are two children of the same band: the
		// engine hands a hover to the element and to all of its ancestors,
		// so both are the band's, and both have to hold it.
		for _, name := range []string{"手数怎么定", "MT5 下单手数"} {
			r, ok := tt.Find(lang.T(name))
			if !ok {
				t.Fatalf("%s: %q is not on the bar at all: %v", style.name, name, tt.Texts())
			}
			tt.MoveTo(testPoint(r.X+r.W/2, r.Y+r.H/2))
			for i := 0; i < 3; i++ {
				tt.Frame()
			}
			if a.mt5BumpPosted || a.mt5BumpPending != 0 || a.mt5BumpHeld != 0 {
				t.Fatalf("%s: the pointer on %q asked for the panel: posted=%v pending=%d held=%d",
					style.name, name, a.mt5BumpPosted, a.mt5BumpPending, a.mt5BumpHeld)
			}
			// Five seconds of it, as the follow and the watch post it.
			for i := 0; i < 20; i++ {
				a.post(func() {})
				tt.Frame()
				if a.mt5BumpPosted || a.mt5BumpPending != 0 {
					t.Fatalf("%s: frame %d built the bar under the hand on %q: posted=%v pending=%d",
						style.name, i, name, a.mt5BumpPosted, a.mt5BumpPending)
				}
				if a.mt5BumpHeld == 0 {
					t.Fatalf("%s: frame %d published nothing for the hand on %q to hold: the read is not landing",
						style.name, i, name)
				}
			}
			if !tt.HasText(lang.T(name)) {
				t.Fatalf("%s: %q went away while the reads were held", style.name, name)
			}
			tt.MoveTo(testPoint(chartLeft(a)+a.plotW/2, a.bounds.Y+a.plotH/2))
			tt.Frame()
			if a.mt5BumpHeld != 0 {
				t.Fatalf("%s: the hand left %q and the bar is still held: held=%d", style.name, name, a.mt5BumpHeld)
			}
		}
	}
}
