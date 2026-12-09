package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The last switch on the bar puts away every line a position carries — where
// it was opened and the stops it holds at the server — and leaves the pill,
// which is how they come back. It hides nothing from the account: the stops
// are still held, still checked by the terminal.

func TestMT5PosLinesSwitchPutsTheLinesAway(t *testing.T) {
	a, tt, _ := mt5TestStopLines(t)
	s := a.mt5View()
	if len(s.Levels) == 0 || len(s.StopLevels) == 0 {
		t.Fatalf("nothing to put away: %d entries, %d stops", len(s.Levels), len(s.StopLevels))
	}
	b, ok := tt.Find(lang.T("持仓线"))
	if !ok {
		t.Fatalf("no switch on the bar: %v", tt.Texts())
	}
	click := func() {
		tt.Move(b.X+b.W/2, b.Y+b.H/2)
		tt.Frame()
		tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		tt.Frame()
		tt.Frame()
	}

	click()
	if !s.HideLines {
		t.Fatal("the switch did not put the lines away")
	}
	if len(s.StopLevels) != 0 {
		t.Fatalf("a stop is still drawn: %+v", s.StopLevels)
	}
	// The pill is not a line and does not go: it is how the lines come back,
	// and how the position is acted on while they are gone.
	if len(s.Levels) == 0 || len(s.TagYs) == 0 {
		t.Fatal("the pill went with the lines")
	}
	shot(t, tt, "mt5-poslines-hidden")

	click()
	if s.HideLines || len(s.StopLevels) == 0 {
		t.Fatalf("the switch did not bring the lines back: hidden %v, %d stops", s.HideLines, len(s.StopLevels))
	}
	shot(t, tt, "mt5-poslines-shown")
}

// Drawing a line on a chart whose lines are away brings them back: a line the
// pointer carries but nobody can see is a line put down blind.
func TestMT5DrawingALineBringsTheLinesBack(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	bare := p
	bare.SL, bare.TP = 0, 0
	s.Positions = []mt5trade.Position{bare}
	s.HideLines = true
	tt.Frame()
	tt.Frame()
	mark, ok := tt.Find(mt5Protection(bare))
	if !ok {
		t.Fatalf("the pill is gone with the lines: %v", tt.Texts())
	}
	tt.Press(mark.X+mark.W/2, mark.Y+mark.H/2)
	tt.Release(mark.X+mark.W/2, mark.Y+mark.H/2)
	tt.Frame()
	tt.Frame()
	if s.HideLines {
		t.Fatal("a line was drawn while the lines were away")
	}
	if s.Place.Price <= 0 {
		t.Fatal("no line came with the pointer")
	}
}

// The key is the switch, on an MT5 chart.
func TestPosLinesKeyTogglesTheSameThing(t *testing.T) {
	a, tt, _ := mt5TestStopLines(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyH)
	tt.Frame()
	tt.Frame()
	if !s.HideLines {
		t.Fatal("the key did not put the lines away")
	}
	tt.Key(ui.Cmd, ui.KeyH)
	tt.Frame()
	tt.Frame()
	if s.HideLines {
		t.Fatal("the key did not bring the lines back")
	}
}
