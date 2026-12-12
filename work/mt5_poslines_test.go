package main

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// mt5TestShown reports whether the last frame has a text, or an element, whose
// name starts with prefix: how a drawing of the module is found, by the name it
// is laid out under.
func mt5TestShown(tt *ui.Tester, prefix string) bool {
	for _, e := range tt.AccessAll() {
		if strings.HasPrefix(e.Name, prefix) {
			return true
		}
	}
	return false
}

// The last switch on the bar puts away everything the MT5 module draws — where
// a position was opened, the stops it holds at the server, the tags that move
// them, the pill that names it, the orders it is waiting for, the lines that
// close it, and the two drafts an order is drawn with — and the same switch is
// what brings them back. It hides nothing from the account: the stops are still
// held, and the lines that close a position are still watched, still checked by
// the watch in the background.

// mt5TestPosLinesSwitch presses the bar's last switch.
func mt5TestPosLinesSwitch(t *testing.T, tt *ui.Tester) {
	t.Helper()
	b, ok := tt.Find(lang.T("MT5 画线"))
	if !ok {
		t.Fatalf("no switch on the bar: %v", tt.Texts())
	}
	tt.MoveTo(testPoint(b.X+b.W/2, b.Y+b.H/2))
	tt.Frame()
	tt.ClickAt(testPoint(b.X+b.W/2, b.Y+b.H/2))
	tt.Frame()
	tt.Frame()
}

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

	mt5TestPosLinesSwitch(t, tt)
	if !s.HideLines {
		t.Fatal("the switch did not clear the chart")
	}
	if len(s.StopLevels) != 0 {
		t.Fatalf("a stop is still drawn: %+v", s.StopLevels)
	}
	// The pill went with the lines: it is part of what the position draws,
	// and a chart cleared of a position is cleared of all of it.
	if _, laid := mt5TestPillY(a, p.Ticket); laid {
		t.Fatalf("a pill is still laid out: %+v", s.Lines)
	}
	if _, still := tt.Find(mt5Protection(p)); still {
		t.Fatalf("the pill is still on the chart: %v", tt.Texts())
	}
	// And it left no handle behind: a press where it stood is a press on the
	// candles, not on a row nobody can see.
	tt.Press(testPoint(pill.X+pill.W/2, pill.Y+pill.H/2), 0)
	tt.Release(testPoint(pill.X+pill.W/2, pill.Y+pill.H/2))
	tt.Frame()
	tt.Frame()
	if s.StopCarry != nil || !s.HideLines {
		t.Fatalf("a hidden pill answered: carry %+v, hidden %v", s.StopCarry, s.HideLines)
	}
	shot(t, tt, "mt5-poslines-hidden")

	mt5TestPosLinesSwitch(t, tt)
	if s.HideLines || len(s.StopLevels) == 0 {
		t.Fatalf("the switch did not bring the chart back: hidden %v, %d stops", s.HideLines, len(s.StopLevels))
	}
	if _, back := tt.Find(mt5Protection(p)); !back {
		t.Fatalf("the pill did not come back: %v", tt.Texts())
	}
	shot(t, tt, "mt5-poslines-shown")
}

// mt5TestEveryLine gives the chart one of everything the module draws: a
// position with its entry line, its two protective prices and its pill; a
// waiting order; a line that closes part of the position and one that closes
// all of it; the draft a pending order is placed with; and the pair drawn for
// the next order. All of them are inside the pane, so all of them are drawn.
func mt5TestEveryLine(t *testing.T) (*application, *ui.Tester, mt5trade.Position) {
	t.Helper()
	mt5ReduceLinesPathOf = func() string { return "" }
	t.Cleanup(func() { mt5ReduceLinesPathOf = mt5ReduceLinesPath })
	a, tt, p := mt5TestStopLines(t)
	s := a.mt5View()
	// The panel sits over the chart and takes the pointer that is on it: it
	// is shut here so that a press reaches the chart, and so that its own
	// buttons are not what the frame is read for.
	a.mt5ReduceOpen(false)
	mid := (a.shown.lo + a.shown.hi) / 2
	s.Orders = []mt5trade.Order{{
		Ticket: 776300001, Symbol: p.Symbol, Side: mt5trade.Buy, Kind: mt5trade.Limit,
		Volume: 0.20, Price: mid - 3, SL: mid - 5, TP: mid + 4, SetupTime: 1,
	}}
	a.publishUI()
	s.Reduce.Lines = []mt5ReduceLine{
		{Key: "cut", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login,
			Price: mid + 2, Volume: 50, IsPercent: true},
		{Key: "all", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login,
			Price: mid - 1, Volume: 100, IsPercent: true, IsStop: true},
	}
	a.publishUI()
	s.Reduce.Carry = nil
	a.publishUI()
	s.PendLine = &mt5PendLine{Price: mid + 5, SL: mid + 1, TP: mid + 9, Symbol: p.Symbol, Side: mt5trade.Buy}
	a.publishUI()
	s.Line = &mt5LineOrder{SL: mid - 4, TP: mid + 8, Symbol: p.Symbol}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	return a, tt, p
}

// mt5TestEveryTag is how each of those drawings is found in the frame: the
// name it is laid out under. Every one of them is a thing on the chart the
// trader can read, so every one of them goes when the chart is cleared.
func mt5TestEveryTag(p mt5trade.Position) map[string]string {
	return map[string]string{
		"the pill":          mt5Protection(p),
		"the waiting order": "#776300001",
		"a cut line":        lang.T("取消这条线"),
		"the draft":         lang.F("按这个方向挂单：%s", mt5SideText(mt5trade.Buy)),
		"the drawn pair":    lang.T("按画线下单"),
	}
}

// One switch, every line: a chart cleared of the MT5 module is cleared of all
// of it. Nothing of it keeps a place on the chart either, since a tag laid out
// over a line nobody can see is a button nobody can find.
func TestMT5PosLinesSwitchPutsAwayEveryLineOfTheModule(t *testing.T) {
	a, tt, p := mt5TestEveryLine(t)
	s := a.mt5View()
	if len(s.Levels) == 0 || len(s.StopLevels) == 0 || len(s.OrderLevels) == 0 || len(s.Reduce.Lines) != 2 {
		t.Fatalf("not everything was drawn to put away: %d entries, %d stops, %d orders, %d lines",
			len(s.Levels), len(s.StopLevels), len(s.OrderLevels), len(s.Reduce.Lines))
	}
	for what, name := range mt5TestEveryTag(p) {
		if !mt5TestShown(tt, name) {
			t.Fatalf("%s is not on the chart to be put away: %v", what, tt.Texts())
		}
	}

	// Where the frame put each line. A painter that runs writes these every
	// frame, so a value that survives a frame is a painter that did not run.
	const sentinel float32 = 12345
	s.Reduce.Lines[0].Y, s.Reduce.Lines[1].Y = sentinel, sentinel
	a.publishUI()
	s.PendLine.Y = sentinel
	a.publishUI()
	s.Line.SLY, s.Line.TPY, s.Line.EY = sentinel, sentinel, sentinel
	a.publishUI()

	mt5TestPosLinesSwitch(t, tt)
	if !s.HideLines {
		t.Fatal("the switch did not clear the chart")
	}
	// The switch's own frame was drawn before the lines were put away. From
	// the next one on, nothing of the module is drawn at all.
	s.Reduce.Lines[0].Y, s.Reduce.Lines[1].Y = sentinel, sentinel
	a.publishUI()
	s.PendLine.Y = sentinel
	a.publishUI()
	s.Line.SLY, s.Line.TPY, s.Line.EY = sentinel, sentinel, sentinel
	a.publishUI()
	tt.Frame()
	tt.Frame()
	for _, l := range s.Reduce.Lines {
		if l.Y != sentinel {
			t.Fatalf("%s is still painted at %v", mt5ReduceLineName(l), l.Y)
		}
	}
	if s.PendLine.Y != sentinel {
		t.Fatalf("the draft is still painted at %v", s.PendLine.Y)
	}
	if s.Line.SLY != sentinel || s.Line.TPY != sentinel || s.Line.EY != sentinel {
		t.Fatalf("the pair is still painted at %v/%v/%v", s.Line.SLY, s.Line.TPY, s.Line.EY)
	}
	// No tag of any kind is laid out: the column is one frame's, and a frame
	// with the module's lines put away has no column at all.
	for _, l := range s.Lines {
		if l.TagY >= 0 {
			t.Fatalf("%s is still laid out at %v: %+v", l.Key, l.TagY, s.Lines)
		}
	}
	for what, name := range mt5TestEveryTag(p) {
		if mt5TestShown(tt, name) {
			t.Fatalf("%s is still on the chart: %v", what, tt.Texts())
		}
	}
	shot(t, tt, "mt5-every-line-hidden")

	mt5TestPosLinesSwitch(t, tt)
	if s.HideLines {
		t.Fatal("the switch did not bring the chart back")
	}
	for what, name := range mt5TestEveryTag(p) {
		if !mt5TestShown(tt, name) {
			t.Fatalf("%s did not come back: %v", what, tt.Texts())
		}
	}
	shot(t, tt, "mt5-every-line-shown")
}

// A chart cleared of its lines takes no press on them: what is under the
// pointer there is the candles. A line that answered would be a line in the
// trader's hand with nothing on the chart to put it down on.
func TestMT5AClearedChartTakesNoLine(t *testing.T) {
	a, tt, _ := mt5TestEveryLine(t)
	s := a.mt5View()
	s.HideLines = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	m := a.mapper()
	// The tester presses where the window is, and the chart's own top is
	// a.bounds.Y down the window.
	at := func(price float64) float32 { return m.y(price) + a.bounds.Y }
	for _, price := range []float64{s.Reduce.Lines[0].Price, s.PendLine.Price, s.Line.SL} {
		y := at(price)
		tt.Press(testPoint(120, y), 0)
		tt.Release(testPoint(120, y))
		tt.Frame()
		tt.Frame()
		if s.Reduce.Carry != nil || s.PendLine.holding() || s.Line.carried() {
			t.Fatalf("a hidden line took the press at %v: cut %+v, draft %+v, pair %+v",
				y, s.Reduce.Carry, s.PendLine, s.Line)
		}
		if !s.HideLines {
			t.Fatal("a press on a cleared chart brought the lines back")
		}
	}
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
	a.publishUI()
	s.HideLines = true
	a.publishUI()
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

// The other three ways of drawing a line on the chart are the same: a draft, a
// cut line and the pair drawn for the next order are all lines the pointer
// takes hold of, and one drawn out of sight is a line nobody can put down.
func TestMT5DrawingAnyLineBringsTheLinesBack(t *testing.T) {
	for _, tc := range []struct {
		name string
		draw func(a *application, p mt5trade.Position)
	}{
		{"a cut line", func(a *application, p mt5trade.Position) { a.mt5ReduceLineStart(p.Ticket, true) }},
		{"a draft", func(a *application, p mt5trade.Position) { a.toggleMT5PendLine() }},
		{"the pair for the next order", func(a *application, p mt5trade.Position) { a.toggleMT5LineOrder() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, p := mt5TestEveryLine(t)
			s := a.mt5View()
			s.PendLine, s.Line = nil, nil
			a.publishUI()
			s.Reduce.Carry, s.Reduce.Lines = nil, nil
			a.publishUI()
			s.HideLines = true
			a.publishUI()
			tt.Frame()
			tt.Frame()
			tc.draw(a, p)
			tt.Frame()
			if s.HideLines {
				t.Fatalf("%s was drawn on a chart cleared of the lines: %q", tc.name, s.Message)
			}
		})
	}
}

// The lines that close a position are hidden, not switched off: the watch
// reads the terminal itself and fires whether or not the line is drawn. A
// switch that stopped the watch would leave a trader's cut line standing in a
// panel while the price went through it.
func TestMT5AHiddenLineStillClosesThePosition(t *testing.T) {
	a, p := mt5TestWatch(t)
	s := a.mt5View()
	s.HideLines = true
	a.publishUI()
	s.Reduce.Lines = []mt5ReduceLine{{
		Key: "cut", Ticket: p.Ticket, Symbol: p.Symbol, Terminal: s.Terminal, Login: s.Login,
		Price: p.PriceNow + 1, Above: true, Volume: 50, IsPercent: true,
	}}
	a.publishUI()
	fired := false
	a.spawn = func(func()) { fired = true }
	a.mt5ReduceApplyReads([]mt5LineRead{{
		Term: s.Terminal, Login: s.Login, Symbol: p.Symbol,
		Spec: mt5trade.Spec{Symbol: p.Symbol, Digits: 2, Point: 0.01, TickSize: 0.01, TickValue: 1,
			VolumeStep: 0.01, MinVolume: 0.01, MaxVolume: 80,
			Bid: p.PriceNow + 2, Ask: p.PriceNow + 2.3},
		Account:   mt5trade.Account{Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true, Trading: true, Expert: true},
		Positions: []mt5trade.Position{p},
	}})
	if !fired {
		t.Fatalf("a hidden line did not fire: %q", s.Message)
	}
	if !s.Reduce.Lines[0].Fired {
		t.Fatalf("the line the watch fired is %+v", s.Reduce.Lines[0])
	}
	if !s.HideLines {
		t.Fatal("firing a line brought the lines back")
	}
}

// A line in the pointer's hand is let go when the chart is cleared: a line
// hidden under the pointer that was carrying it would be put down by the next
// press — and for a position's stop that press is what sends it.
func TestMT5ClearingTheChartLetsGoOfTheLinesInHand(t *testing.T) {
	a, _, p := mt5TestEveryLine(t)
	s := a.mt5View()
	mid := (a.shown.lo + a.shown.hi) / 2

	// A line being drawn for a position: it was never watched, so letting go
	// of it leaves nothing behind.
	s.Reduce.Carry = &mt5ReduceCarry{
		Ticket: p.Ticket, Symbol: p.Symbol, Price: mid, Volume: 50, IsPercent: true,
	}
	a.publishUI()
	a.togglePosLines()
	if !s.HideLines || s.Reduce.Carry != nil {
		t.Fatalf("a cut line was left in the pointer's hand: %+v", s.Reduce.Carry)
	}
	a.togglePosLines()

	// A position's stop, and the draft a pending order is placed with.
	s.StopCarry = &mt5StopCarry{Ticket: p.Ticket, Which: mt5StopSL, Price: mid - 1, Symbol: p.Symbol}
	a.publishUI()
	s.PendLine.Held = true
	a.publishUI()
	a.togglePosLines()
	if s.StopCarry != nil || s.PendLine.holding() {
		t.Fatalf("a line in hand survived the switch: stop %+v, draft %+v", s.StopCarry, s.PendLine)
	}
	a.togglePosLines()

	// The pair drawn for the next order goes back where it was taken from:
	// clearing the chart is not a price to send.
	sl, tp := s.Line.SL, s.Line.TP
	s.Line.Drag, s.Line.DragSL, s.Line.DragTP = mt5LineDragSL, sl, tp
	a.publishUI()
	s.Line.SL = mid - 6
	a.publishUI()
	a.togglePosLines()
	if s.Line.carried() || s.Line.SL != sl {
		t.Fatalf("the pair stayed in hand at %v, want the %v it was taken from", s.Line.SL, sl)
	}
	a.togglePosLines()

	// And a pair still following the pointer is stood where it is, rather
	// than left to jump back under the pointer when the lines come back.
	s.Line.Placing = true
	a.publishUI()
	a.togglePosLines()
	if s.Line.Placing {
		t.Fatal("the pair went back to following the pointer")
	}
}

// What is cleared is the chart, not the lines: the panel still lists them, so
// a trader who cannot see a line can still read it, change it and cancel it.
func TestMT5AClearedChartStillListsItsLines(t *testing.T) {
	a, tt, _ := mt5TestEveryLine(t)
	s := a.mt5View()
	s.HideLines = true
	a.publishUI()
	a.mt5ReduceOpen(true)
	tt.Frame()
	tt.Frame()
	if len(s.Reduce.Lines) != 2 {
		t.Fatalf("the panel lost the lines the chart put away: %+v", s.Reduce.Lines)
	}
	if !mt5TestShown(tt, lang.T("减仓")) {
		t.Fatalf("the panel does not list a line the chart put away: %v", tt.Texts())
	}
}

// The switch is the button's alone: it has no key, so Ctrl+H leaves the chart
// as it stands.
func TestPosLinesKeyLeavesTheChartAlone(t *testing.T) {
	a, tt, _ := mt5TestStopLines(t)
	s := a.mt5View()
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyH)
	tt.Frame()
	tt.Frame()
	if s.HideLines {
		t.Fatal("Ctrl+H cleared the chart, and the switch has no key")
	}
}

// A tag of the pair drawn for an order stands in the frame's one column, with
// the tags of every other line the module draws: a stop tag printed over a
// position's pill is a handle nobody can read, and a press that lands on it is
// a press on the wrong line. The pill is where it was; the pair steps aside.
func TestMT5PairTagsJoinTheColumn(t *testing.T) {
	a, tt, p := mt5TestEveryLine(t)
	s := a.mt5View()
	pill, ok := s.mt5LineOf(mt5LineEntry, fmt.Sprintf("mt5-pill-%d", p.Ticket))
	if !ok || pill.TagY < 0 {
		t.Fatalf("no pill was laid out: %+v", s.Lines)
	}
	// A pair drawn exactly on the pill: its stop at the position's own price,
	// its target a point away, so the three tags would print on top of each
	// other if each kind laid its own out.
	s.Line = &mt5LineOrder{SL: p.PriceOpen, TP: p.PriceOpen + 1, Symbol: p.Symbol}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	pill, ok = s.mt5LineOf(mt5LineEntry, fmt.Sprintf("mt5-pill-%d", p.Ticket))
	if !ok || pill.TagY < 0 {
		t.Fatalf("the pill was put away by the pair: %+v", s.Lines)
	}
	placed := []float32{pill.TagY}
	for _, key := range []string{"mt5-line-sl", "mt5-line-tp", "mt5-line-order"} {
		l, laid := s.mt5LineOf(mt5LinePend, key)
		if !laid || l.TagY < 0 {
			t.Fatalf("%s was not laid out: %+v", key, s.Lines)
		}
		for _, at := range placed {
			// A row and its gap are twenty-five points: two tags that
			// stand no nearer than that do not print over each other,
			// whatever their lines are — each steps aside from its own
			// line, so the column is anchored to where the tags belong
			// rather than to a grid.
			if math.Abs(float64(l.TagY-at)) < mt5TagStep-1 {
				t.Fatalf("%s prints over the tag at %v: %+v", key, at, s.Lines)
			}
		}
		placed = append(placed, l.TagY)
	}
	shot(t, tt, "mt5-pair-tags-in-the-column")
}

// A tag that cannot stand on its line steps to the nearest free row, not to
// the next one down. Stepping only downwards put the tag of a stop above the
// entry under the pill — on the far side of the line it names — and hung six
// tags on one price in a column a hundred points long.
func TestMT5ATagStepsAsideToTheNearerRow(t *testing.T) {
	lines := []mt5Line{
		{Kind: mt5LineEntry, Key: "pill", Y: 300, Tag: true},
		{Kind: mt5LineStop, Key: "above", Y: 296, Tag: true},
		{Kind: mt5LineStop, Key: "below", Y: 304, Tag: true},
	}
	mt5LinePass(lines, 600)
	if got := lines[0].TagY; got != 300 {
		t.Fatalf("the tag the column is built around was moved off its line: %v", got)
	}
	if got := lines[1].TagY; got >= 300 {
		t.Fatalf("the tag of a line above the pill was printed under it: %v", got)
	}
	if got := lines[2].TagY; got <= 300 {
		t.Fatalf("the tag of a line below the pill was printed over it: %v", got)
	}
	for i := range lines {
		for j := i + 1; j < len(lines); j++ {
			if math.Abs(float64(lines[i].TagY-lines[j].TagY)) < mt5TagStep {
				t.Fatalf("two tags print over each other: %v and %v", lines[i].TagY, lines[j].TagY)
			}
		}
	}
}

// The column stays inside the pane: a tag for a line at the very edge is moved
// in, rather than printed over the chart's header or under its time axis.
func TestMT5ATagStaysInsideThePane(t *testing.T) {
	lines := []mt5Line{
		{Kind: mt5LineEntry, Key: "pill", Y: 590, Tag: true},
		{Kind: mt5LineStop, Key: "stop", Y: 595, Tag: true},
		{Kind: mt5LineReduce, Key: "reduce", Y: 2, Tag: true, Span: 2},
	}
	const pane = 600
	mt5LinePass(lines, pane)
	for _, l := range lines {
		if l.TagY < 0 {
			t.Fatalf("%s was laid out nowhere", l.Key)
		}
		span := max(l.Span, 1)
		if l.TagY+float32(mt5TagStep*span) > pane+1 {
			t.Fatalf("%s runs out of the pane: %v of %v", l.Key, l.TagY, pane)
		}
	}
	if lines[0].TagY >= 590 {
		t.Fatalf("the pill at the pane's edge was not moved in: %v", lines[0].TagY)
	}
}
