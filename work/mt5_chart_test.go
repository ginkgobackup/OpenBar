package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestLevels gives the chart two positions of its own market, at prices
// the fake bars actually show, and one of another market.
func mt5TestLevels(a *application) {
	s := a.mt5View()
	s.Positions = []mt5trade.Position{
		{Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
			PriceOpen: 80120.00, PriceNow: 80000.00, Profit: 3146.68},
		{Ticket: 765468805, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.49,
			PriceOpen: 79640.00, PriceNow: 80000.00, Profit: -1971.03},
		{Ticket: 700000001, Symbol: "EURUSD", Side: mt5trade.Buy, Volume: 1,
			PriceOpen: 1.0850, PriceNow: 1.0852, Profit: 20},
	}
}

// mt5PillLabel is a pill's name for a reader: the ticket, the side and the
// size — what the pill says at rest, and what a test looks it up by.
func mt5PillLabel(p mt5trade.Position) string {
	side := lang.T("多")
	if p.Side == mt5trade.Sell {
		side = lang.T("空")
	}
	return lang.F("#%d %s %s", p.Ticket, side, mt5Num(p.Volume))
}

// Every open position of the chart's market gets a line at the price it was
// opened at, and one of another market gets none: the panel reads positions
// for the market it was last refreshed for, and a chart must not draw
// another's.
func TestMT5ChartDrawsEachPositionAtItsOpen(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	tt.Frame()
	tt.Frame()
	s := a.mt5View()
	if len(s.Levels) != 2 {
		t.Fatalf("levels %d, want the two of this market: %+v", len(s.Levels), s.Levels)
	}
	for _, lv := range s.Levels {
		if lv.Price != lv.Pos.PriceOpen {
			t.Fatalf("#%d is drawn at %v, not where it opened (%v)", lv.Ticket, lv.Price, lv.Pos.PriceOpen)
		}
		if lv.Revision != s.Updated.UnixNano() {
			t.Fatalf("#%d is drawn for an older read of the positions", lv.Ticket)
		}
	}
	if s.Levels[0].Ticket != 765468805 || s.Levels[1].Ticket != 776215821 {
		t.Fatalf("levels are not oldest ticket first: %d then %d", s.Levels[0].Ticket, s.Levels[1].Ticket)
	}
}

// The tags sit on the lines: each names its own ticket, and each has a close
// of its own, so what is shut is read before it is shut.
func TestMT5ChartTagsEachPositionByTicket(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	tt.Frame()
	tt.Frame()
	for _, p := range a.mt5View().Positions {
		if p.Symbol != "XAUUSD" {
			continue
		}
		if !tt.HasText(mt5PillLabel(p)) {
			t.Fatalf("position #%d has no tag of its own on the chart: %v", p.Ticket, tt.Texts())
		}
	}
	if tt.HasText(mt5PillLabel(mt5trade.Position{Ticket: 700000001, Side: mt5trade.Buy, Volume: 1})) {
		t.Fatal("a position of another market is tagged on this chart")
	}
}

// An exchange's chart has no MT5 positions, so nothing is drawn there even
// while the panel is on.
func TestMT5ChartDrawsNothingOffAnMT5Chart(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	tt.Frame()
	tt.Frame()
	if lv := a.mt5View().Levels; len(lv) != 0 {
		t.Fatalf("levels drawn off an MT5 chart: %+v", lv)
	}
}

// A position opened far from the price on screen has no line to draw, and its
// tag must say so: which way its entry price lies, and at what price. A tag
// with nothing under it is otherwise a mystery, and two positions of one
// market would look like one of them had lost its line.
func TestMT5ChartSaysWhereAnOffscreenPositionLies(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Positions = []mt5trade.Position{
		{Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.49,
			PriceOpen: 80120.00, PriceNow: 80000.00, Profit: 1709},
		{Ticket: 765468805, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.43,
			PriceOpen: 95000.00, PriceNow: 80000.00, Profit: -171},
	}
	tt.Frame()
	tt.Frame()
	levels := a.mt5View().Levels
	if len(levels) != 2 {
		t.Fatalf("levels %d, want both positions: %+v", len(levels), levels)
	}
	// Levels are oldest ticket first, which is not the order they were given.
	off := map[int64]int{}
	for _, lv := range levels {
		off[lv.Ticket] = lv.Off
	}
	if off[776215821] != 0 {
		t.Fatalf("#776215821 is on the chart but marked off it (%d)", off[776215821])
	}
	if off[765468805] != -1 {
		t.Fatalf("#765468805 opened above the chart is marked %d, want -1", off[765468805])
	}
	if !tt.HasText(lang.T("开仓价在图表上方")) {
		t.Fatalf("the pill does not say the entry price lies above: %v", tt.Texts())
	}
	// And the one on the chart says nothing of the kind.
	if tt.HasText(lang.T("开仓价在图表下方")) {
		t.Fatal("a position drawn on the chart is marked as lying below it")
	}
}

// The panel reads the terminal by itself every second, and that read lands on
// the main thread between two frames. The tags are laid out from the lines as
// the last frame drew them, so a read must not cost them a frame: a tag that
// blinks out and back once a second is a tag that cannot be read, let alone
// clicked.
func TestMT5ChartTagsSurviveAReadLandingBetweenFrames(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	tt.Frame()
	tt.Frame()
	s := a.mt5View()
	for _, p := range s.Positions {
		if p.Symbol != "XAUUSD" {
			continue
		}
		if !tt.HasText(mt5PillLabel(p)) {
			t.Fatalf("#%d has no tag before the read: %v", p.Ticket, tt.Texts())
		}
	}
	// What the follow does once a second: the positions are the same, the
	// time they were read is not.
	s.Updated = time.Now()
	tt.Frame()
	for _, p := range s.Positions {
		if p.Symbol != "XAUUSD" {
			continue
		}
		if !tt.HasText(mt5PillLabel(p)) {
			t.Fatalf("a read landing between frames blanked #%d's tag: %v", p.Ticket, tt.Texts())
		}
	}
}

// A gain moves with every tick, and it moves between widths: -9.99 and
// -1000.00 are not the same number of digits. The tag is anchored to the price
// axis, so a tag that grows and shrinks with its gain drags its whole row
// sideways — the ticket, the side and the buttons all slide under a pointer
// that is trying to click one of them.
func TestMT5ChartTagDoesNotSlideWithItsGain(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	ticket := mt5PillLabel(mt5trade.Position{Ticket: 776215821, Side: mt5trade.Buy, Volume: 0.44})
	before, ok := tt.Find(ticket)
	if !ok {
		t.Fatalf("no tag for %s: %v", ticket, tt.Texts())
	}
	// The same position, a gain that needs three more digits.
	for i := range s.Positions {
		if s.Positions[i].Ticket == 776215821 {
			s.Positions[i].Profit = -1000.00
		}
	}
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find(ticket)
	if !ok {
		t.Fatalf("no tag for %s after the gain changed: %v", ticket, tt.Texts())
	}
	if math.Abs(float64(after.X-before.X)) > 0.5 || math.Abs(float64(after.Y-before.Y)) > 0.5 {
		t.Fatalf("the tag moved from (%v, %v) to (%v, %v) when its gain changed width",
			before.X, before.Y, after.X, after.Y)
	}
}

// A gain that gains a digit widens the box every tag's gain is given, since
// they share one width. That is one step, not the sliding of every tick, and
// it is worth knowing how big it is: a tag whose whole row jumps when a
// position crosses from -999 to -1000 is still a row that moves under the
// pointer.
func TestMT5ChartTagStepsOnceWhenAGainGrowsADigit(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	ticket := mt5PillLabel(mt5trade.Position{Ticket: 776215821, Side: mt5trade.Buy, Volume: 0.44})
	before, ok := tt.Find(ticket)
	if !ok {
		t.Fatalf("no tag for %s: %v", ticket, tt.Texts())
	}
	for i := range s.Positions {
		if s.Positions[i].Ticket == 776215821 {
			s.Positions[i].Profit = -100000.00
		}
	}
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find(ticket)
	if !ok {
		t.Fatalf("no tag for %s after the gain grew: %v", ticket, tt.Texts())
	}
	// The other tag shares the width, so it moved too: this is the step.
	step := math.Abs(float64(after.X - before.X))
	if step > 40 {
		t.Fatalf("the row jumped %.1fpx when one gain grew a digit", step)
	}
	t.Logf("a gain growing a digit moves the row by %.1fpx", step)
}

// A position's line leaves the pane when the chart is panned or zoomed, and
// its tag then says which way the entry price lies. That arrow is a width the
// row did not have a moment ago, so the row must already have room for it:
// panning a chart must not move the tags it carries.
func TestMT5ChartTagDoesNotSlideWhenItsLineLeavesThePane(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Positions = []mt5trade.Position{
		{Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
			PriceOpen: 80120.00, PriceNow: 80000.00, Profit: 3146.68},
	}
	tt.Frame()
	tt.Frame()
	ticket := mt5PillLabel(mt5trade.Position{Ticket: 776215821, Side: mt5trade.Buy, Volume: 0.44})
	before, ok := tt.Find(ticket)
	if !ok {
		t.Fatalf("no tag for %s: %v", ticket, tt.Texts())
	}
	// The entry price goes far above anything the chart shows.
	s.Positions[0].PriceOpen = 95000.00
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find(ticket)
	if !ok {
		t.Fatalf("no tag for %s once its line left the pane: %v", ticket, tt.Texts())
	}
	// Only the width is at stake here: the tag rightly moves up to the pane's
	// edge with its line, so it is the sideways slide that must not happen.
	if math.Abs(float64(after.X-before.X)) > 0.5 {
		t.Fatalf("the tag slid from x=%v to x=%v when its line left the pane", before.X, after.X)
	}
	if !tt.HasText(lang.T("开仓价在图表上方")) {
		t.Fatalf("the tag does not say the entry price now lies above: %v", tt.Texts())
	}
}

// The gain is written in the account's own currency. The "$" the replay bar
// writes belongs to that account, not to a broker's: a figure labelled with
// the wrong unit is worse than none, and the panel's balance already says
// which one it is.
func TestMT5ChartMoneyIsTheAccountsOwnCurrency(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestLevels(a)
	s := a.mt5View()
	s.Account.Currency = "CNY"
	tt.Frame()
	tt.Frame()
	want := mt5SignedMoney(3146.68, "CNY")
	if !tt.HasText(want) {
		t.Fatalf("the gain is not written in CNY (%q): %v", want, tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "$") && strings.Contains(text, "3,146") {
			t.Fatalf("a gain is still written in dollars: %q", text)
		}
	}
}
