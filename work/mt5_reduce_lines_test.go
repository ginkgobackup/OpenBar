package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// 减仓线 / 全平线: the lines that close a position when the price gets there.

// mt5TestLines gives the panel one position of the chart's market, with the
// quote where the chart can show it, and keeps the lines out of this
// machine's own file.
func mt5TestLines(t *testing.T) (*application, *ui.Tester, mt5trade.Position) {
	t.Helper()
	mt5ReduceLinesPathOf = func() string { return "" }
	t.Cleanup(func() { mt5ReduceLinesPathOf = mt5ReduceLinesPath })
	a, tt, own, _ := mt5TestReduce(t)
	s := a.mt5View()
	own.SL, own.TP = 0, 0
	s.Positions = []mt5trade.Position{own}
	s.Reduce.Lines = nil
	s.Reduce.Carry = nil
	// The panel sits over the chart and takes the pointer that is on it, so
	// it is shut here: these are the lines' own tests, and a press on the
	// chart must reach the chart.
	a.mt5ReduceOpen(false)
	tt.Frame()
	tt.Frame()
	return a, tt, own
}

// A line is drawn from the panel, follows the pointer, and is stood on the
// chart by the next press: nothing is watched until it is put down.
func TestMT5ReduceLineIsDrawnAndStoodOnTheChart(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	if s.Reduce.Carry == nil {
		t.Fatal("the press on the panel did not put a line in the pointer's hand")
	}
	if len(s.Reduce.Lines) != 0 {
		t.Fatal("a line was watched before it was put down")
	}
	first := s.Reduce.Carry.Price
	tt.Move(100, 200)
	if s.Reduce.Carry.Price == first {
		t.Fatal("the line in hand did not follow the pointer")
	}
	tt.Press(100, 200)
	tt.Release(100, 200)
	tt.Frame()
	if len(s.Reduce.Lines) != 1 {
		t.Fatalf("%d lines are watched, want the one that was put down", len(s.Reduce.Lines))
	}
	l := s.Reduce.Lines[0]
	if l.Ticket != p.Ticket || l.Price <= 0 || l.IsStop {
		t.Fatalf("the line put down is %+v", l)
	}
	// A line that has left the panel's hand is not in it.
	if s.Reduce.Carry != nil {
		t.Fatal("the line stayed in the pointer's hand after being put down")
	}
}

// A line already on the chart is taken by a press near it and put down again
// by the next press, wherever that press is.
func TestMT5ReduceLineIsCarriedByAPress(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Press(100, 220)
	tt.Release(100, 220)
	tt.Frame()
	tt.Frame()
	l := s.Reduce.Lines[0]
	m := a.mapper()
	// The tester presses where the window is, and the chart's own top is
	// a.bounds.Y down the window.
	y := m.y(l.Price) + a.bounds.Y
	tt.Press(100, y)
	if s.Reduce.Carry == nil || s.Reduce.Carry.Key != l.Key {
		t.Fatal("a press on the line did not take it")
	}
	tt.Release(100, y)
	tt.Move(100, y-60)
	if math.Abs(s.Reduce.Carry.Price-l.Price) < 1e-9 {
		t.Fatal("the line did not follow the pointer once taken")
	}
	tt.Press(100, y-60)
	if s.Reduce.Carry != nil {
		t.Fatal("the next press did not put the line down")
	}
	if len(s.Reduce.Lines) != 1 || s.Reduce.Lines[0].Price == l.Price {
		t.Fatal("the line was not moved")
	}
}

// A line closes on the bid the chart draws: one under the price when the bid
// comes down to it, one over it when the bid comes up to it.
func TestMT5ReduceLineClosesOnTheBid(t *testing.T) {
	a, _, p := mt5TestLines(t)
	under := mt5ReduceLine{Ticket: p.Ticket, Price: 100, Above: false}
	over := mt5ReduceLine{Ticket: p.Ticket, Price: 200, Above: true}
	if a.mt5ReduceReached(&under, 101, nil) {
		t.Fatal("a line under the price fired while the bid was above it")
	}
	if !a.mt5ReduceReached(&under, 100, nil) {
		t.Fatal("a line under the price did not fire when the bid came down to it")
	}
	if a.mt5ReduceReached(&over, 199, nil) {
		t.Fatal("a line over the price fired while the bid was under it")
	}
	if !a.mt5ReduceReached(&over, 200, nil) {
		t.Fatal("a line over the price did not fire when the bid came up to it")
	}
	// No quote, no fire: a line must not close on a bid nobody has.
	if a.mt5ReduceReached(&under, 0, nil) {
		t.Fatal("a line fired without a quote")
	}
}

// A line that waits for a bar to close is not closed on the first tick past
// it: a bar closing beyond the line arms it, and it fires when the price
// touches that bar's extreme — at once where the close itself was the
// extreme. The bar before the one being formed is the last closed one.
func TestMT5ReduceLineWaitsForAClose(t *testing.T) {
	a, _, p := mt5TestLines(t)
	l := mt5ReduceLine{Ticket: p.Ticket, Price: 100, Above: false, OnClose: true}
	// The last closed bar closed at 105, over a line that stands at 100.
	bars := []market.Bar{
		{T: 1, O: 120, H: 130, L: 110, C: 115},
		{T: 2, O: 115, H: 120, L: 100, C: 105},
		{T: 3, O: 105, H: 106, L: 100, C: 104},
	}
	if a.mt5ReduceReached(&l, 99, bars) {
		t.Fatal("the line fired on the first tick past it")
	}
	if l.Armed {
		t.Fatal("the line armed without a bar closing beyond it")
	}
	// The next bar closes at 95, under the line, and its low is lower still:
	// the line is armed, and waits for that low to be touched.
	bars = []market.Bar{
		{T: 2, O: 115, H: 120, L: 100, C: 105},
		{T: 3, O: 105, H: 106, L: 90, C: 95},
		{T: 4, O: 95, H: 96, L: 94, C: 95},
	}
	if a.mt5ReduceReached(&l, 96, bars) {
		t.Fatal("the line fired as soon as a bar closed beyond it")
	}
	if !l.Armed || l.Extreme != 90 {
		t.Fatalf("the line is armed=%v at %v, want it waiting for the bar's low, 90", l.Armed, l.Extreme)
	}
	// The same bar again changes nothing.
	if a.mt5ReduceReached(&l, 96, bars) {
		t.Fatal("the line fired on a bar it had already read")
	}
	if !a.mt5ReduceReached(&l, 90, bars) {
		t.Fatal("the armed line did not fire when the price touched the extreme")
	}

	// Where the close itself was the extreme there is nothing to wait for.
	m := mt5ReduceLine{Ticket: p.Ticket, Price: 100, Above: true, OnClose: true}
	up := []market.Bar{
		{T: 1, O: 90, H: 95, L: 89, C: 92},
		{T: 2, O: 92, H: 110, L: 91, C: 110},
		{T: 3, O: 110, H: 111, L: 109, C: 110},
	}
	if !a.mt5ReduceReached(&m, 105, up) {
		t.Fatal("a bar closing at its own high did not fire the line at once")
	}
}

// A full-close line stands for the protective price its side asks for, and a
// short's carries the spread, since the server closes a short at the ask.
func TestMT5ReduceStopSideAndSpread(t *testing.T) {
	sp := mt5trade.Spec{Digits: 2, Point: 0.01, Bid: 2000.00, Ask: 2000.30}
	long := mt5trade.Position{Side: mt5trade.Buy}
	short := mt5trade.Position{Side: mt5trade.Sell}
	if mt5ReduceStopWhich(long, true) != mt5LineSideTP || mt5ReduceStopWhich(long, false) != mt5LineSideSL {
		t.Fatal("a long's line over the price is not its target, or under it not its stop")
	}
	if mt5ReduceStopWhich(short, true) != mt5LineSideSL || mt5ReduceStopWhich(short, false) != mt5LineSideTP {
		t.Fatal("a short's line over the price is not its stop, or under it not its target")
	}
	if got := mt5ServerPrice(sp, long, 2010); got != 2010 {
		t.Fatalf("a long's line was sent as %v, want the price the chart draws", got)
	}
	if got := mt5ServerPrice(sp, short, 2010); got != 2010.30 {
		t.Fatalf("a short's line was sent as %v, want it a spread up, 2010.30", got)
	}
}

// Cancelling takes the line off the chart and stops watching it.
func TestMT5ReduceLineCancelTakesItOff(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceLineStart(p.Ticket, false)
	tt.Press(100, 220)
	tt.Release(100, 220)
	tt.Frame()
	if len(s.Reduce.Lines) != 1 {
		t.Fatal("the line was not put down")
	}
	key := s.Reduce.Lines[0].Key
	a.mt5ReduceLineCancel(key)
	if len(s.Reduce.Lines) != 0 {
		t.Fatal("the line was still watched after being cancelled")
	}
	if s.Message == "" {
		t.Fatal("cancelling said nothing")
	}
}

// A full-close line that handed the server a stop puts back what the server
// held before it when it is cancelled — and says so plainly when it cannot,
// since a stop left behind is a stop nobody drew.
func TestMT5ReduceStopLineCancelPutsTheServerBack(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	p.SL, p.TP = 1990, 2010
	s.Positions = []mt5trade.Position{p}
	a.mt5ReduceLineStart(p.Ticket, true)
	tt.Press(100, 220)
	tt.Release(100, 220)
	tt.Frame()
	if len(s.Reduce.Lines) != 1 || !s.Reduce.Lines[0].IsStop {
		t.Fatalf("the full-close line was not put down: %+v", s.Reduce.Lines)
	}
	l := s.Reduce.Lines[0]
	if l.PrevSL != 1990 || l.PrevTP != 2010 {
		t.Fatalf("the line remembers %v/%v as what the server held, want 1990/2010", l.PrevSL, l.PrevTP)
	}
	// The send is out, so nothing may be sent again while it is; the line is
	// still there to be cancelled, and cancelling it says the server still
	// holds its stops.
	s.Writing = true
	a.mt5ReduceLineCancel(l.Key)
	if len(s.Reduce.Lines) != 0 {
		t.Fatal("the line was not taken off the chart")
	}
	if s.Message == "" {
		t.Fatal("cancelling a line whose server stops could not be put back said nothing")
	}
}

// The watch drops the lines whose position is gone: a line has nothing to
// close once its position is closed.
func TestMT5ReduceTickDropsLinesWhosePositionIsGone(t *testing.T) {
	a, _, p := mt5TestLines(t)
	s := a.mt5View()
	s.Reduce.Lines = []mt5ReduceLine{
		{Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 1, Above: false},
		{Key: "b", Ticket: 999, Symbol: p.Symbol, Price: 1, Above: false},
	}
	s.Writing = true // nothing is sent from a test
	a.mt5ReduceTick()
	if len(s.Reduce.Lines) != 1 || s.Reduce.Lines[0].Key != "a" {
		t.Fatalf("the lines are %+v, want only the one whose position is open", s.Reduce.Lines)
	}
}

// A stop changed on the server was not drawn here: the line stops claiming it
// and goes on watching locally.
func TestMT5ReduceTickUnlinksAStopChangedOnTheServer(t *testing.T) {
	a, _, p := mt5TestLines(t)
	s := a.mt5View()
	p.SL, p.TP = 1990, 2010
	s.Positions = []mt5trade.Position{p}
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 2000, Above: false,
		IsStop: true, Sent: true, SentWhich: mt5LineSideSL, SentSL: 1995, SentTP: 2010,
	}}
	s.Writing = true
	a.mt5ReduceTick()
	if s.Reduce.Lines[0].Sent {
		t.Fatal("the line still claims a stop the server no longer holds")
	}
	if s.Message == "" {
		t.Fatal("the change on the server was not said")
	}
}

// What is left of a close that only partly filled gets a line of its own, in
// lots — and nothing at all where the market takes no less.
func TestMT5ReduceRemainder(t *testing.T) {
	sp := mt5trade.Spec{VolumeStep: 0.01, MinVolume: 0.01}
	if rest := mt5ReduceVolumeRest(sp, 0.20, 0.12); math.Abs(rest-0.08) > 1e-9 {
		t.Fatalf("the remainder is %v, want 0.08", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.20, 0.195); rest != 0 {
		t.Fatalf("a remainder of %v was left, want none under the market's minimum", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.20, 0.20); rest != 0 {
		t.Fatal("a close that filled has a remainder")
	}
}

// A remainder is cut at the market's own step, like every other size: on a
// market that trades in quarters, half a lot closed out of one leaves a
// quarter, not 0.5 rounded into something the server refuses.
func TestMT5ReduceRemainderKeepsAnOddStep(t *testing.T) {
	sp := mt5trade.Spec{VolumeStep: 0.25, MinVolume: 0.25}
	if rest := mt5ReduceVolumeRest(sp, 1.0, 0.6); rest != 0.25 {
		t.Fatalf("the remainder is %v, want 0.25", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.75, 0.25); rest != 0.5 {
		t.Fatalf("the remainder is %v, want 0.5", rest)
	}
	if rest := mt5ReduceVolumeRest(sp, 0.5, 0.5); rest != 0 {
		t.Fatal("a close that filled has a remainder")
	}
}

// The lines are kept between runs: a line drawn and left running is still a
// line when the app is opened again.
func TestMT5ReduceLinesAreKeptBetweenRuns(t *testing.T) {
	a, _, p := mt5TestLines(t)
	s := a.mt5View()
	file := filepath.Join(t.TempDir(), "lines.json")
	mt5ReduceLinesPathOf = func() string { return file }
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 2000.55, Above: false,
		Volume: 50, IsPercent: true, OnClose: true,
	}}
	a.mt5ReduceLinesSave()
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the lines were not written: %v", err)
	}
	s.Reduce.Lines, s.Reduce.loadedLines = nil, false
	a.mt5ReduceLinesLoad()
	if len(s.Reduce.Lines) != 1 {
		t.Fatalf("%d lines came back, want the one that was saved", len(s.Reduce.Lines))
	}
	got := s.Reduce.Lines[0]
	if got.Key != "a" || got.Price != 2000.55 || !got.OnClose || got.Volume != 50 {
		t.Fatalf("the line came back as %+v", got)
	}
}

// The panel offers the lines, and a line of a position is listed under its
// row with the two things that can be done to it.
func TestMT5ReducePanelOffersTheLines(t *testing.T) {
	a, tt, p := mt5TestLines(t)
	s := a.mt5View()
	a.mt5ReduceOpen(true)
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "a", Ticket: p.Ticket, Symbol: p.Symbol, Price: 2000.55, Above: false,
		Volume: 50, IsPercent: true,
	}}
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-reduce-lines")
	for _, want := range []string{
		lang.T("减仓"), lang.T("全平"), lang.T("清空线"),
		lang.F("%s %s @ %s", lang.T("减仓"), mt5Num2(50)+"%", mt5PriceText(2000.55, s.Spec.Digits)),
	} {
		if !tt.HasText(want) {
			t.Fatalf("the panel does not say %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText(lang.T("减仓线：下一阶段开放")) {
		t.Fatal("the panel still says the lines come with the next stage")
	}
}
