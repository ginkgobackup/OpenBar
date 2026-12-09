package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The last switch on the bar puts away everything a position draws — where it
// was opened, the stops it holds at the server, the tags that move them and
// the pill that names it — and the same switch is what brings them back. It
// hides nothing from the account: the stops are still held, still checked by
// the terminal.

func TestMT5PosLinesSwitchClearsTheChart(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	if len(s.Levels) == 0 || len(s.StopLevels) == 0 {
		t.Fatalf("nothing to put away: %d entries, %d stops", len(s.Levels), len(s.StopLevels))
	}
	pill, ok := tt.Find(mt5Protection(p))
	if !ok {
		t.Fatalf("no pill to put away: %v", tt.Texts())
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
		t.Fatal("the switch did not clear the chart")
	}
	if len(s.StopLevels) != 0 {
		t.Fatalf("a stop is still drawn: %+v", s.StopLevels)
	}
	// The pill went with the lines: it is part of what the position draws,
	// and a chart cleared of a position is cleared of all of it.
	if len(s.TagYs) != 0 {
		t.Fatalf("a pill is still laid out: %v", s.TagYs)
	}
	if _, still := tt.Find(mt5Protection(p)); still {
		t.Fatalf("the pill is still on the chart: %v", tt.Texts())
	}
	// And it left no handle behind: a press where it stood is a press on the
	// candles, not on a row nobody can see.
	tt.Press(pill.X+pill.W/2, pill.Y+pill.H/2)
	tt.Release(pill.X+pill.W/2, pill.Y+pill.H/2)
	tt.Frame()
	tt.Frame()
	if s.StopCarry != nil || !s.HideLines {
		t.Fatalf("a hidden pill answered: carry %+v, hidden %v", s.StopCarry, s.HideLines)
	}
	shot(t, tt, "mt5-poslines-hidden")

	click()
	if s.HideLines || len(s.StopLevels) == 0 {
		t.Fatalf("the switch did not bring the chart back: hidden %v, %d stops", s.HideLines, len(s.StopLevels))
	}
	if _, back := tt.Find(mt5Protection(p)); !back {
		t.Fatalf("the pill did not come back: %v", tt.Texts())
	}
	shot(t, tt, "mt5-poslines-shown")
}

// A line placed on a cleared chart brings the chart back: a line the pointer
// carries over nothing at all would be put down unseen. The switch is the way
// in, so this is the guard under it rather than a route a trader can take.
func TestMT5DrawingALineBringsTheLinesBack(t *testing.T) {
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	bare := p
	bare.SL, bare.TP = 0, 0
	s.Positions = []mt5trade.Position{bare}
	s.HideLines = true
	tt.Frame()
	tt.Frame()
	a.mt5StopPlace(bare)
	tt.Frame()
	tt.Frame()
	if s.HideLines {
		t.Fatal("a line was drawn on a chart cleared of the position")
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
		t.Fatal("the key did not clear the chart")
	}
	tt.Key(ui.Cmd, ui.KeyH)
	tt.Frame()
	tt.Frame()
	if s.HideLines {
		t.Fatal("the key did not bring the chart back")
	}
}
