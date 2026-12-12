package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// A dialog that has to be scrolled is a dialog whose last row is not read: the
// rows have to fit the box the panel opens, above the bar rather than over it.
// The dialog is placed from the bar up for this reason — a height guessed at
// the plot's middle grows downwards, and a row added later ends up under the
// toolbar.
func TestMT5TheConfirmDialogFitsItsBox(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Pending = &mt5Pending{
		Request: mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Sell, Kind: mt5trade.Market, Volume: 0.44},
		Account: s.Account, Spec: s.Spec,
	}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	dlg, ok := tt.Find(lang.T("确认 MT5 下单"))
	if !ok {
		t.Fatal("the dialog was not drawn")
	}
	bar, ok := tt.Find(lang.T("MT5 下单工具栏"))
	if !ok {
		t.Fatal("the bar was not drawn")
	}
	t.Logf("dialog y %.1f..%.1f, bar y %.1f..%.1f", dlg.Y, dlg.Y+dlg.H, bar.Y, bar.Y+bar.H)
	if dlg.Y+dlg.H > bar.Y {
		t.Fatalf("the dialog covers the bar: it ends at %.1f, the bar starts at %.1f", dlg.Y+dlg.H, bar.Y)
	}
	if dlg.Y < 0 {
		t.Fatalf("the dialog runs off the top of the window: it starts at %.1f", dlg.Y)
	}
	shot(t, tt, "mt5-confirm")
}

// A dialog answered and asked again is asked at the button that sent the
// order, not where the pointer dragged it the time before: the question comes
// back with the press that made it, and a dialog left over the candles it was
// answered against is one the trader has to move again.
func TestMT5TheConfirmDialogOpensAtItsButtonAgain(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatalf("no dialog to ask again: %s", s.Message)
	}
	tt.Frame()
	tt.Frame()
	first, ok := widestCopy(tt, "确认 MT5 下单")
	if !ok {
		t.Fatalf("the dialog was not drawn: %v", tt.Texts())
	}
	// The title is the dialog's own caption: a press on it is the panel's.
	title, ok := tt.Find(lang.T("确认 MT5 下单"))
	if !ok {
		t.Fatalf("no title to take the dialog by: %v", tt.Texts())
	}
	x, y := title.X+title.W/2, title.Y+title.H/2
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(x-60, y+30))
	tt.Frame()
	tt.Frame()
	tt.Release(testPoint(x-60, y+30))
	tt.Frame()
	tt.Frame()
	if moved, _ := widestCopy(tt, "确认 MT5 下单"); moved == first {
		t.Fatalf("the dialog did not move for the pointer: %+v", moved)
	}
	// Answered, and the same order asked again: the question stands where it
	// was first put.
	s.Pending = nil
	a.publishUI()
	tt.Frame()
	tt.Frame()
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatalf("the same order was not asked about again: %s", s.Message)
	}
	tt.Frame()
	tt.Frame()
	again, ok := widestCopy(tt, "确认 MT5 下单")
	if !ok {
		t.Fatalf("the question did not come back: %v", tt.Texts())
	}
	if again != first {
		t.Fatalf("the dialog opened again at %.0f,%.0f; the button's place is %.0f,%.0f",
			again.X, again.Y, first.X, first.Y)
	}
	if at := s.ConfirmAt; at != (ui.Point{}) {
		t.Fatalf("the dialog kept the drag it was answered with: %+v", at)
	}
}

// The confirmation is drawn over the chart, and it is a dialog the trader

// reads against the candles behind it: the pointer moves it out of the way,
// as it moves the 持仓管理 panel, and it stays where it is put.
func TestMT5TheConfirmDialogIsDragged(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	a.reviewMT5Entry(mt5trade.Buy)
	if s.Pending == nil {
		t.Fatalf("no dialog to drag: %s", s.Message)
	}
	tt.Frame()
	tt.Frame()
	before, ok := tt.Find(lang.T("确认 MT5 下单"))
	if !ok {
		t.Fatalf("the dialog was not drawn: %v", tt.Texts())
	}
	x, y := before.X+before.W/2, before.Y+before.H/2
	const dx, dy = 36.0, 44.0
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Press(testPoint(x, y), 0)
	tt.Frame()
	tt.MoveTo(testPoint(x+dx, y+dy))
	tt.Frame()
	tt.Frame()
	held, ok := tt.Find(lang.T("确认 MT5 下单"))
	if !ok {
		t.Fatalf("the dialog went while it was dragged: %v", tt.Texts())
	}
	if gx, gy := float64(held.X-before.X), float64(held.Y-before.Y); math.Abs(gx-dx) > 2 || math.Abs(gy-dy) > 2 {
		t.Fatalf("the dialog moved (%.1f, %.1f) for a drag of (%.0f, %.0f)", gx, gy, dx, dy)
	}
	tt.Release(testPoint(x+dx, y+dy))
	tt.Frame()
	if at := s.ConfirmAt; at.X == 0 && at.Y == 0 {
		t.Fatal("the dialog did not keep where the pointer put it")
	}
	// However far it is taken, it stays where it can be caught again: it
	// stops at the corner of the plot, and past that the pointer moves
	// nothing. The steps are kept inside the window, since a move outside it
	// is a move the window never hears of.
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
	caught, ok := tt.Find(lang.T("确认 MT5 下单"))
	if !ok {
		t.Fatalf("the dialog went while it was dragged: %v", tt.Texts())
	}
	hold(caught.X+caught.W/2, caught.Y+caught.H/2)
	at := s.ConfirmAt
	drawn, ok := tt.Find(lang.T("确认 MT5 下单"))
	if !ok {
		t.Fatalf("the dialog was taken away: %v", tt.Texts())
	}
	if drawn.X < 0 || drawn.Y < 0 {
		t.Fatalf("the dialog was taken off the window: %+v (at %+v)", drawn, at)
	}
	// Another throw of the same length at the same corner moves nothing.
	hold(drawn.X+drawn.W/2, drawn.Y+drawn.H/2)
	if again := s.ConfirmAt; again != at {
		t.Fatalf("the dialog was still moving at the corner: %+v, then %+v", at, again)
	}
	shot(t, tt, "mt5-confirm-dragged")
	// Its buttons went with it: a cancel found where the dialog now stands is
	// a cancel that works. A panel moved by a transform would leave the boxes
	// its buttons were laid out in behind, and the press would land on the
	// chart.
	click(t, tt, lang.T("取消"))
	if s.Pending != nil {
		t.Fatal("取消 did not close the dialog where it had been dragged to")
	}
}
