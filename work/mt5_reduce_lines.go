package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// 减仓线 / 全平线: the lines that close a position when the price gets there.
//
// The old toolbar's CMod_LineReduce watched the terminal's ticks itself and
// closed the position when one crossed the line, because an expert advisor
// cannot always leave its stop with the server. This app talks to the terminal
// the same way, so it does the same: a line is watched here, on the bid the
// chart draws, and the close goes out at once when it is reached.
//
// Both kinds are watched here and nothing else. A full-close line is not a
// stop on the server: that would close on the first tick through the line, so
// a line waiting for a bar to close could never fire, and it would leave a
// protective price nobody drew. The two protective prices are set on the
// position itself, in their own way.
//
// A line is one-shot: it closes what it was drawn for and is gone. A close
// that only partly filled leaves a line for what is left, in lots.

// mt5ReduceRetryWait is how long a line that failed to fire is left alone.
// A close that was refused is usually refused for a reason that does not
// change within a second, and asking again every second would bury the panel
// in the same message.
const mt5ReduceRetryWait = 5 * time.Second

// mt5ReduceLinesPath is where the lines are kept between runs, beside the
// settings. A line outlives the window: one drawn and left running is still
// watched when the app is opened again.
func mt5ReduceLinesPath() string {
	p := settingsPath()
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "mt5-reduce-lines.json")
}

// mt5ReduceLinesPathOf is where the lines are read from and written to. A
// test puts its own there: this machine's own file is not a fixture.
var mt5ReduceLinesPathOf = mt5ReduceLinesPath

// mt5ReduceLinesLoad reads the lines once. Lines are kept whatever the chart
// shows: they belong to tickets, not to a chart.
func (a *application) mt5ReduceLinesLoad() {
	r := &a.mt5View().Reduce
	if r.loadedLines {
		return
	}
	r.loadedLines = true
	file := mt5ReduceLinesPathOf()
	if file == "" {
		return
	}
	r.legacyStops = 0
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var lines []mt5ReduceLine
	if json.Unmarshal(data, &lines) != nil {
		// A file that does not parse is one a crash cut in half before the
		// write that replaced it was put in place: the copy beside it is the
		// last whole one, and losing the lines loses the prices somebody set.
		if bak, err := os.ReadFile(file + ".bak"); err == nil && json.Unmarshal(bak, &lines) == nil {
			r.Lines = lines
			r.legacyStops = mt5ReduceLegacyStops(bak)
			a.mt5ReduceLinesSave() // and put the whole one back in place
		}
		return
	}
	r.Lines = lines
	r.legacyStops = mt5ReduceLegacyStops(data)
}

// mt5ReduceLegacyStops counts the lines an older file says had a stop on the
// server. A full-close line used to hand the server a stop at its own price,
// and the file recorded the two prices it replaced; the fields are gone from
// the line this version writes, so they are read out of the raw file rather
// than kept in a struct nothing else uses. A file of this version always
// answers nought.
func mt5ReduceLegacyStops(data []byte) int {
	var rows []struct {
		Sent bool `json:"sent"`
	}
	if json.Unmarshal(data, &rows) != nil {
		return 0
	}
	n := 0
	for _, row := range rows {
		if row.Sent {
			n++
		}
	}
	return n
}

// mt5ReduceLinesSave writes the lines where a crash cannot leave half a file:
// the whole of it goes beside them first and is put in place in one step, and
// what it replaces is kept as a copy. A file cut off mid-write loads as no
// lines at all, so a trader whose file is gone has lost every line they drew
// and the positions are watched by nothing but what stands on the server.
func (a *application) mt5ReduceLinesSave() {
	r := &a.mt5View().Reduce
	file := mt5ReduceLinesPathOf()
	if file == "" {
		return
	}
	data, err := json.MarshalIndent(r.Lines, "", "  ")
	if err != nil {
		return
	}
	if err := mt5WriteWholeFile(file, data); err != nil {
		return
	}
	os.WriteFile(file+".bak", data, 0o600)
}

// mt5WriteWholeFile puts data at path in one step, through a temporary file
// in the same directory: a rename within a directory either happened or it
// did not, and a half-written file is the one thing a lines file must not be.
func mt5WriteWholeFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".mt5-lines-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // a failure below leaves nothing behind
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// mt5ReducePosition is the position a ticket names, as it was last read: the
// panel's own list first, then what the lines' watch read — which is the only
// place a position of a market the chart is not showing is known.
func (a *application) mt5ReducePosition(ticket int64) (mt5trade.Position, bool) {
	for _, p := range a.mt5Positions() {
		if p.Ticket == ticket {
			return p, true
		}
	}
	if p, ok := a.mt5View().Reduce.watchPos[ticket]; ok {
		return p, true
	}
	return mt5trade.Position{}, false
}

// mt5ReduceSpecOf is the rules of a market a line stands in: what the watch
// read, and the panel's own only where the chart is showing that market. A
// line of another market must never be measured with the chart's rules.
func (a *application) mt5ReduceSpecOf(symbol string) mt5trade.Spec {
	r := &a.mt5View().Reduce
	if sp, ok := r.watchSpec[symbol]; ok && sp.Point > 0 {
		return sp
	}
	s := a.mt5View()
	if code, ok := mt5SymbolOf(a.symbol); ok && code == symbol {
		return s.Spec
	}
	return mt5trade.Spec{}
}

// mt5ReduceStartPrice is where a new line is first put: on the side the
// position gains on, a share of what the chart shows away from the quote the
// server would act on, and never nearer than the market's own minimum. The
// pointer takes it from there at once.
func (a *application) mt5ReduceStartPrice(p mt5trade.Position) float64 {
	s := a.mt5View()
	ref := s.Spec.Bid
	if p.Side == mt5trade.Sell {
		ref = s.Spec.Ask
	}
	if ref <= 0 {
		return 0
	}
	dist := a.mt5LineSpan(s.Spec.Bid) * mt5LineStartSpan
	if least := s.Spec.Points(s.Spec.StopsLevel) * 2; least > dist {
		dist = least
	}
	if dist <= 0 {
		return 0
	}
	return mt5LinePrice(s.Spec, ref+direction(p.Side)*dist)
}

// mt5ReduceLineStart puts a line in the pointer's hand for a position: a
// reduce line closes the panel's size when it is reached, a full-close line
// closes the whole position.
//
// No write guard here. Drawing is not sending: a line is watched on this side
// and lands with nothing going to the terminal, so a trader reading the
// account or waiting on the last order can still draw. The guards are where
// the writes are — the stops' own place, and the pass that sends a close.
func (a *application) mt5ReduceLineStart(ticket int64, isStop bool) {
	// The line is painted from this state, and the tag on it is built from
	// what the paint wrote: both have to be asked for, or the line arrives
	// with nothing to read it by. Asked for as a press asks, not as a read
	// does: the hand that pressed 减仓 is still on the panel, and a build
	// held until it leaves is a panel that never says the line is in hand.
	defer a.publishUIPressed()
	s := a.mt5View()
	r := &s.Reduce
	a.mt5ReduceLinesLoad()
	if !a.mt5ChartVisible() || !a.mapReady() {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	p, held := a.mt5ReducePosition(ticket)
	if !held {
		s.Message = lang.T("这个持仓已经不在了")
		return
	}
	if s.StopCarry != nil || (s.Line != nil && s.Line.inHand()) {
		s.Message = lang.T("先点一下图表，把手里的线放下")
		return
	}
	price := a.mt5ReduceStartPrice(p)
	if price <= 0 {
		s.Message = lang.T("还没有行情报价，无法画线")
		return
	}
	vol, isPercent := 100.0, true
	if !isStop {
		v, pct, ok := r.mt5ReduceValue()
		if !ok {
			s.Message = lang.T("减仓手数不是有效的数字")
			return
		}
		vol, isPercent = v, pct
	}
	r.Carry = &mt5ReduceCarry{
		Ticket: ticket, Symbol: p.Symbol, Price: price, IsStop: isStop,
		Volume: vol, IsPercent: isPercent,
	}
	// A line drawn on a chart whose lines are put away would be drawn out of
	// sight, and it is the pointer's from here: drawing one is asking to see
	// it.
	s.HideLines = false
	a.mt5ReduceTouch()
	s.Message = ""
}

// mt5ReduceLineDropCarry lets the line in hand go and does nothing: the
// pointer has it at a price that is not meant, and nothing is watched.
func (a *application) mt5ReduceLineDropCarry() {
	r := &a.mt5View().Reduce
	r.Carry = nil
	// Escape gives the line back, and a line given back is not one the
	// pointer is still on.
	r.Lock.shut()
}

// mt5ReduceLineCommit puts the line in hand down: a new one is drawn and
// watched, one already on the chart is moved. Nothing is sent as it lands: a
// line is watched here, and a line put back where it was does nothing at all.
func (a *application) mt5ReduceLineCommit() {
	s := a.mt5View()
	r := &s.Reduce
	c := r.Carry
	if c == nil {
		return
	}
	r.Carry = nil
	// A line put down is a line the pointer has finished with, and the lock
	// shuts with it.
	r.Lock.shut()
	a.mt5ReduceTouch()
	p, held := a.mt5ReducePosition(c.Ticket)
	if !held {
		s.Message = lang.T("这个持仓已经不在了")
		return
	}
	// A line is put down on the chart it was drawn for: a chart switched
	// meanwhile is showing another market's prices, and a line stood on it
	// would be a line at a price nobody meant.
	if code, ok := mt5SymbolOf(a.symbol); !ok || code != c.Symbol {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	sp := a.mt5ReduceSpecOf(c.Symbol)
	price := mt5LinePrice(sp, c.Price)
	if price <= 0 {
		return
	}
	// A line on the price itself would fire at once, which is not what a
	// line drawn means: it means "when it gets there".
	if sp.Bid > 0 {
		near := math.Abs(price - sp.Bid)
		if least := math.Max(sp.Points(sp.StopsLevel), sp.Point*2); least > 0 && near < least {
			s.Message = lang.T("这条线离现价太近：再远一点，触线即平")
			return
		}
	}
	above := price > sp.Bid
	if c.Key != "" {
		for i := range r.Lines {
			if r.Lines[i].Key != c.Key {
				continue
			}
			l := &r.Lines[i]
			if math.Abs(l.Price-price) <= sp.Point*0.5 {
				return // put back where it was
			}
			l.Price, l.Above = price, above
			l.Armed, l.Extreme, l.BarT = false, 0, 0
			// Put down again on this chart, it is this chart's line: one from
			// a file older than the size was kept with the line learns the
			// size here, and stops standing on every chart.
			if l.Interval == "" {
				l.Interval = a.interval
			}
			a.mt5ReduceLinesSave()
			return
		}
		// The line it stood for is gone — its position closed, or it was
		// cancelled — so what is in hand is a new line.
	}
	l := mt5ReduceLine{
		Key: mt5ReduceLineKey(c.Ticket, time.Now().UnixNano()), Ticket: c.Ticket,
		Symbol: p.Symbol, Price: price, Volume: c.Volume, IsPercent: c.IsPercent,
		IsStop: c.IsStop, Above: above,
		// The terminal and the bar size are kept with the line: the watch
		// reads that account and judges a close on those bars, whatever the
		// panel is bound to and whatever the chart shows from now on.
		Terminal: s.Terminal, Login: s.Login, Interval: a.interval,
	}
	r.Lines = append(r.Lines, l)
	a.mt5ReduceLinesSave()
}

// mt5ReduceLock is the padlock a reduce line's tag carries: which line it is
// open for, when it was last held, and whether the pointer was on that line's
// tag as the last frame laid it out.
//
// A line at rest is not the pointer's. A press within reach of a line is how
// the chart is panned, and a reduce line moved by a hand that meant to pan
// closes part of a position at a price nobody chose. So the line refuses the
// press until its tag's lock is pressed, and the lock shuts itself: by the line
// being put down, by the padlock being pressed again, and by being left alone
// for mt5LineUnlockFor. What it never shuts on is the pointer leaving the tag:
// the lock is opened to drag the line, and the walk from the tag to the line is
// the first half of that drag — a lock that shuts on the way is a drag the
// trader starts over, tag folded back under the hand that just opened it.
type mt5ReduceLock struct {
	Key string
	At  time.Time
	// Hover says the pointer is on one of the tags, and On which: the tags
	// are told of the pointer entering and leaving them by the rows they
	// were drawn in, so a pointer walked from one to the next leaves the
	// first after it has entered the second.
	Hover bool
	On    string
}

// holds reports whether the lock is open for this line: a position may carry
// several reduce lines at once, so the line is the unit, not the position.
func (l mt5ReduceLock) holds(key string) bool {
	return l.Key != "" && l.Key == key
}

// shut closes the lock, whatever line it was open for.
func (l *mt5ReduceLock) shut() { *l = mt5ReduceLock{} }

// mt5ReduceLockShut closes a lock that has stopped being held. What holds one
// is the pointer reading the tag, which refreshes the clock as the frame lays
// the tag out, and the line itself being in hand.
func (r *mt5ReduceState) mt5ReduceLockShut() {
	l := &r.Lock
	if l.Key == "" || l.Hover {
		return
	}
	if c := r.Carry; c != nil && l.holds(c.Key) {
		return
	}
	if time.Since(l.At) > mt5LineUnlockFor {
		l.shut()
	}
}

// mt5ReduceLineToggleLock opens the padlock on one line, or shuts the one that
// is open.
func (a *application) mt5ReduceLineToggleLock(key string) {
	l := &a.mt5View().Reduce.Lock
	if l.holds(key) {
		l.shut()
		return
	}
	*l = mt5ReduceLock{Key: key, At: time.Now()}
}

// mt5ReduceLockTouch winds the clock of a lock the pointer is still within
// reach of: a hand on the line the lock opens is a hand still working on it. It
// does not shut one — the lock outlives the pointer leaving the tag, and what
// shuts it is the clock (mt5ReduceLockShut), the padlock pressed again, and the
// line being put down. y is the window's, as the tags were laid out in it, and
// the line is measured where the chart measures it.
func (a *application) mt5ReduceLockTouch(x, y float32) {
	s := a.mt5View()
	r := &s.Reduce
	l := &r.Lock
	if l.Key == "" || l.Hover {
		return
	}
	i := a.mt5ReduceAt(y - a.bounds.Y)
	if i < 0 {
		i = a.mt5ReduceTagAt(x, y)
	}
	if i >= 0 && l.holds(r.Lines[i].Key) {
		l.At = time.Now()
	}
}

// mt5ReduceAt is the reduce line the pointer at y is meant for, as an index
// into Lines, or -1: the nearest one wins, since a position's several lines are
// often a few points apart.
func (a *application) mt5ReduceAt(y float32) int {
	s := a.mt5View()
	r := &s.Reduce
	m := a.mapper()
	take, gap := -1, float32(hitTolerance)
	for i := range r.Lines {
		l := &r.Lines[i]
		if !a.mt5ReduceShownOn(*l) {
			continue
		}
		// A line the pane does not show is not drawn, and it is not taken
		// either: a handle on the edge would grab a price that is not on
		// the chart.
		yy := m.y(l.Price)
		if yy < 0 || yy > a.plotH {
			continue
		}
		if d := float32(math.Abs(float64(yy - y))); d <= gap {
			take, gap = i, d
		}
	}
	return take
}

// mt5ReduceTagAt is the reduce line whose tag the pointer is on, as an index
// into Lines, or -1. The tag is the second handle, as it is for a stop's line:
// a tag the layout stepped aside from a pill — or from another line's tag —
// does not sit on the price it names, and a press on the number is still a
// press on the line. Both take the topmost tag, since one tag may be laid over
// another; x and y are the window's, as the tags were laid out in them.
func (a *application) mt5ReduceTagAt(x, y float32) int {
	s := a.mt5View()
	r := &s.Reduce
	line, ok := a.mt5TagOfKindAt(mt5LineReduce, x, y)
	if !ok {
		return -1
	}
	for i := range r.Lines {
		if r.Lines[i].Key == line.Key && a.mt5ReduceShownOn(r.Lines[i]) {
			return i
		}
	}
	return -1
}

// mt5ReduceLineByKey is the line a key names, nil where it is gone.
func mt5ReduceLineByKey(r *mt5ReduceState, key string) *mt5ReduceLine {
	for i := range r.Lines {
		if r.Lines[i].Key == key {
			return &r.Lines[i]
		}
	}
	return nil
}

// mt5ReduceLineCancel takes a line off the chart and stops watching it.
// Nothing on the server belongs to a line: both kinds are watched here only.
func (a *application) mt5ReduceLineCancel(key string) {
	s := a.mt5View()
	r := &s.Reduce
	l := mt5ReduceLineByKey(r, key)
	if l == nil {
		return
	}
	line := *l
	keep := r.Lines[:0]
	for _, old := range r.Lines {
		if old.Key != key {
			keep = append(keep, old)
		}
	}
	r.Lines = keep
	if r.Carry != nil && r.Carry.Key == key {
		r.Carry = nil
	}
	// A line that is gone takes its lock with it: a key left behind would
	// open the next line that happened to be given the same one.
	if r.Lock.holds(key) {
		r.Lock.shut()
	}
	a.mt5ReduceTouch()
	a.mt5ReduceLinesSave()
	s.Message = lang.F("已取消 #%d 的%s线", line.Ticket, mt5ReduceLineName(line))
}

// mt5ReduceLinesClear cancels every line at once.
func (a *application) mt5ReduceLinesClear() {
	s := a.mt5View()
	r := &s.Reduce
	if len(r.Lines) == 0 {
		return
	}
	keys := make([]string, 0, len(r.Lines))
	for _, l := range r.Lines {
		keys = append(keys, l.Key)
	}
	for _, key := range keys {
		a.mt5ReduceLineCancel(key)
	}
	s.Message = lang.T("已取消全部减仓线和全平线")
}

// mt5ReduceLineToggleClose switches a line between closing on the first tick
// past it and waiting for a bar to close beyond it.
func (a *application) mt5ReduceLineToggleClose(key string) {
	r := &a.mt5View().Reduce
	if l := mt5ReduceLineByKey(r, key); l != nil {
		l.OnClose = !l.OnClose
		l.Armed, l.Extreme, l.BarT = false, 0, 0
		a.mt5ReduceTouch()
		a.mt5ReduceLinesSave()
	}
}

// mt5ReduceLineName is what a line is called: a full close, a cut of so much,
// or what is left of a close that only partly filled.
func mt5ReduceLineName(l mt5ReduceLine) string {
	switch {
	case l.Remainder:
		return lang.T("余量")
	case l.IsStop:
		return lang.T("全平")
	}
	return lang.T("减仓")
}

// mt5ReduceLineSize is what a line would close, as text: a share of the
// position, or so many lots. A full close says nothing — its own name already
// says all of it, and "全平 全部" was the same word twice.
func mt5ReduceLineSize(l mt5ReduceLine) string {
	switch {
	case l.IsStop && !l.Remainder:
		return ""
	case l.IsPercent:
		return mt5Num2(l.Volume) + "%"
	}
	return mt5Num(l.Volume) + lang.T("手")
}

// mt5ReduceLinePnL is what a line's price is worth to the position it closes:
// the whole position valued there and the part this line takes off there. The
// part is the whole's share of a reduce, not a second estimate.
type mt5ReduceLinePnL struct {
	OK    bool
	Whole float64 // the whole position closed at the line's price
	Part  float64 // the lots this line closes, booked at that price
	Vol   float64 // the lots this line closes
	Full  bool    // the line closes the whole position
}

// mt5ReduceLinePnLOf works out those figures at price, the price the line
// stands at on the chart — which is the bid, and a short is closed at the ask
// a spread above it, so the figures are read at the price the server will act
// on. The price move is the market's own tick worth — the same estimate a
// stop's tag shows — and the position's swap and commission are added, shared
// by size, so that the figures are what closing there would book rather than
// only the chart's move. False where the terminal has not said what a tick is
// worth: a number worked out from a figure nobody gave is worse than no number
// at all.
func mt5ReduceLinePnLOf(sp mt5trade.Spec, p mt5trade.Position, l mt5ReduceLine, price float64) mt5ReduceLinePnL {
	whole, ok := mt5ProfitAtChart(sp, p, price)
	if !ok || p.Volume <= 0 {
		return mt5ReduceLinePnL{}
	}
	vol, full := p.Volume, true
	if !l.IsStop || l.Remainder {
		v, f, err := mt5ReduceVolume(sp, p.Volume, l.Volume, l.IsPercent)
		if err != nil {
			return mt5ReduceLinePnL{}
		}
		vol, full = v, f
	}
	share := vol / p.Volume
	fees := p.Swap + p.Commission
	part := whole*share + fees*share
	return mt5ReduceLinePnL{
		OK: true, Vol: vol, Full: full,
		Whole: whole + fees,
		Part:  part,
	}
}

// The two sums answer different questions. The whole one says what the
// position is worth if the line is where it is put down, which is the question
// a line being dragged is asking; the cut's says what the order behind the
// line will actually bank. Drawn at one size and one weight they read as two
// readings of the same number, and the eye had to keep track of which was
// which. So carried the whole leads — a shade larger, on a tint of its own —
// and the cut's sum steps back to a note beside it. Put down, the lead is left
// to weight: the question is settled then, and the tag has a chart to keep
// clear of.

// mt5ReduceFigure is one of the figures a line's tag adds to it, as it is set
// and as it reads. It is numbers rather than an attribute: an attribute says
// what is drawn and not what it is, and which of the two figures leads the
// other is the whole of the question the two of them answer.
type mt5ReduceFigure struct {
	Text   string
	Size   float32
	Weight int
	Color  mygostyle.Color
	// Tint is the block behind the figure, none when its alpha is 0, and
	// Radius and PadX and PadY the room around it: a tint hugs the glyphs
	// without them.
	Tint   mygostyle.Color
	Radius float32
	PadX   float32
	PadY   float32
}

// attr is the figure as the attribute the tag draws it with.
func (f mt5ReduceFigure) attr() mygostyle.Attr {
	attrs := []mygostyle.Attr{
		mygostyle.FontSize(f.Size), mygostyle.FontWeight(f.Weight),
		mygostyle.TextColor(f.Color), mygostyle.FontFeatures("tnum"),
	}
	if f.Tint.A > 0 {
		attrs = append(attrs, mygostyle.Background(f.Tint), mygostyle.Radius(f.Radius),
			mygostyle.PaddingX(f.PadX), mygostyle.PaddingY(f.PadY))
	}
	return mygostyle.Of(attrs...)
}

// mt5ReduceFigures is the money a line's tag adds: the whole position at the
// head, and, unless the line closes all of it, what the cut itself comes to.
// A line still in the pointer's hand leads with the whole of it — the tag is
// asking where it belongs, and that is a question about the position — by
// size and weight, and stands it on a tint of its own so that the cut's sum
// beside it cannot be taken for the same number told twice.
func mt5ReduceFigures(pnl mt5ReduceLinePnL, currency string, k palette, carried bool) []mt5ReduceFigure {
	if !pnl.OK {
		return nil
	}
	col := k.move(pnl.Whole)
	whole := mt5ReduceFigure{
		Text:   mt5SignedMoney(pnl.Whole, currency),
		Size:   11,
		Weight: 600,
		Color:  col,
	}
	if !pnl.Full {
		// The tag's head says how much of the position the line closes, not
		// what the whole of it is worth, so a cut's figure needs the word.
		whole.Text = lang.F("全部 %s", whole.Text)
	}
	if carried {
		// The padding is what ShapeRichText counts, and fixedText sizes the
		// row by exactly that: a tint drawn wider than the layout left room
		// for would be a tint cut off at the row's edge.
		whole.Size, whole.Weight = 11.5, 700
		whole.Tint, whole.Radius, whole.PadX, whole.PadY = col.Alpha(0.18), 3, 4, 1.5
	}
	if pnl.Full {
		return []mt5ReduceFigure{whole}
	}
	partCol := k.move(pnl.Part)
	part := mt5ReduceFigure{
		Text:   lang.F("平掉 %s 手 %s", mt5Num(pnl.Vol), mt5SignedMoney(pnl.Part, currency)),
		Size:   10.5,
		Weight: 400,
		Color:  partCol,
	}
	if carried {
		part.Size, part.Color = 10, partCol.Alpha(0.8)
	}
	return []mt5ReduceFigure{whole, part}
}

// mt5ReducePnLSpans is those figures as the spans a tag draws.
func mt5ReducePnLSpans(pnl mt5ReduceLinePnL, currency string, k palette, carried bool) []ui.Span {
	figures := mt5ReduceFigures(pnl, currency, k, carried)
	if len(figures) == 0 {
		return nil
	}
	spans := make([]ui.Span, len(figures))
	for i, f := range figures {
		spans[i] = ui.Span{Text: f.Text, Style: f.attr()}
	}
	return spans
}

// mt5ReduceReached says whether a line fires on this bid, and arms a line
// that waits for a bar to close beyond it.
//
// A line that waits is not closed on the first tick past it: a spike through
// the line that comes back within the bar is not a price the trader meant to
// close at. So a bar closing beyond the line arms it, and from then on it
// fires when the price touches that bar's extreme — the high for a line above
// the price, the low for one under it. Where the close itself was the extreme
// there is nothing to wait for, and it fires as it arms.
func (a *application) mt5ReduceReached(l *mt5ReduceLine, bid float64, bars []market.Bar) bool {
	if bid <= 0 {
		return false
	}
	if !l.OnClose {
		return (l.Above && bid >= l.Price) || (!l.Above && bid <= l.Price)
	}
	if l.Armed {
		return (l.Above && bid >= l.Extreme) || (!l.Above && bid <= l.Extreme)
	}
	if len(bars) < 2 {
		return false // the bar before the one being formed is the last closed
	}
	last := bars[len(bars)-2]
	if last.T == l.BarT {
		return false // this bar has already been read
	}
	l.BarT = last.T
	beyond := (l.Above && last.C >= l.Price) || (!l.Above && last.C <= l.Price)
	if !beyond {
		return false
	}
	l.Armed = true
	if l.Above {
		l.Extreme = last.H
	} else {
		l.Extreme = last.L
	}
	return (l.Above && last.C >= l.Extreme) || (!l.Above && last.C <= l.Extreme)
}

// mt5ReduceTick is kept for the reads the panel makes by hand: it watches
// the market the chart shows with the panel's own figures. The lines' real
// watch is mt5ReduceWatchApply, which reads every market a line stands in
// whether or not the panel is open — see mt5_reduce_watch.go. Both go
// through the same decision, so a line is judged the same way whichever of
// them sees it first.
func (a *application) mt5ReduceTick() {
	s := a.mt5View()
	r := &s.Reduce
	a.mt5ReduceLinesLoad()
	if len(r.Lines) == 0 {
		return
	}
	code, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return
	}
	reads := []mt5LineRead{{
		Term: s.Terminal, Login: s.Login, Symbol: code,
		Spec: s.Spec, Account: s.Account, Positions: s.Positions, Bars: a.bars,
		// The chart's bars are only this read's bars: a line drawn on another
		// size waits for the watch, which reads the size it was drawn on.
		Interval: a.interval,
	}}
	a.mt5ReduceApplyReads(reads)
}

// mt5ReduceApplyReads is the one place a read of the terminal is turned into
// what the lines do: it drops the lines whose position is gone, notices a
// stop changed on the server, and fires the lines the price has reached. The
// lines' own watch hands it every market at once; the panel's read hands it
// the market the chart shows.
func (a *application) mt5ReduceApplyReads(reads []mt5LineRead) {
	s := a.mt5View()
	r := &s.Reduce
	// A read answers for one terminal's one market, and for the bar size it
	// asked for. Keying them by the market alone let two terminals running the
	// same symbol answer for each other, and let one market's bars be read as
	// another's close.
	byMarket := map[mt5MarketKey]mt5LineRead{}
	barsBy := map[mt5MarketKey]mt5LineRead{}
	for _, rd := range reads {
		if rd.Err != nil {
			continue
		}
		mk := mt5MarketKey{Term: rd.Term, Login: rd.Login, Symbol: rd.Symbol}
		if _, ok := byMarket[mk]; !ok || (len(byMarket[mk].Bars) == 0 && len(rd.Bars) > 0) {
			byMarket[mk] = rd
		}
		if rd.Interval != "" {
			barsBy[mt5MarketKey{Term: rd.Term, Login: rd.Login, Symbol: rd.Symbol, Bar: rd.Interval}] = rd
		}
	}
	changed := false
	// What a reached line fires is sent once the lines are settled, not
	// while they are being rewritten: a close that is refused puts the line
	// back as one that has not fired, and that answer must land on the line
	// that is kept rather than on a copy made before it.
	type reached struct {
		l  mt5ReduceLine
		p  mt5trade.Position
		rd mt5LineRead
	}
	var fires []reached
	keep := r.Lines[:0]
	for _, l := range r.Lines {
		term, login := a.mt5ReduceTermOf(l)
		rd, read := byMarket[mt5MarketKey{Term: term, Login: login, Symbol: l.Symbol}]
		if !read {
			// Nothing was read for this market: a terminal that did not
			// answer is not a position that is gone.
			keep = append(keep, l)
			continue
		}
		p, open := mt5HeldOf(rd, l.Ticket)
		if !open {
			changed = true // the position is gone: the line has nothing to close
			continue
		}
		if !l.Fired && l.Dead == "" && !s.Writing && mt5ReduceRetryOver(l) {
			// A line that waits for a close is read on its own bar size: the
			// chart's bars are not its bars, and a five-minute line judged on
			// one-minute closes fires four times as often as it was drawn to.
			var bars []market.Bar
			if l.OnClose {
				bars = barsBy[mt5MarketKey{Term: term, Login: login, Symbol: l.Symbol,
					Bar: mt5ReduceIntervalOf(l)}].Bars
			}
			if a.mt5ReduceReached(&l, rd.Spec.Bid, bars) {
				l.Fired = true
				changed = true
				fires = append(fires, reached{l, p, rd})
			}
		}
		keep = append(keep, l)
	}
	r.Lines = keep
	if changed {
		a.mt5ReduceLinesSave()
	}
	for _, f := range fires {
		a.mt5ReduceFireAt(f.l, f.p, f.rd.Spec, f.rd.Account, f.rd.Term, f.rd.Login, f.rd.Positions)
	}
}

// mt5ReduceFireAt sends the close a line stands for, on the terminal and with
// the market's rules the read that reached it came from — not the panel's,
// which may be shut or showing another market. A line is one-shot: what it
// closes it is done with, and a close that only partly filled leaves a line
// for what is left.
func (a *application) mt5ReduceFireAt(l mt5ReduceLine, p mt5trade.Position, sp mt5trade.Spec,
	acct mt5trade.Account, term string, login int64, positions []mt5trade.Position) {
	s := a.mt5View()
	if blocked := mt5ReduceWatchBlocked(acct, term, a.mt5LiveUnlocked(acct)); blocked != "" {
		a.mt5ReduceRelease(l.Key, blocked)
		return
	}
	vol, full := p.Volume, true
	if !l.IsStop || l.Remainder {
		v, all, err := mt5ReduceVolume(sp, p.Volume, l.Volume, l.IsPercent)
		if err != nil {
			a.mt5ReduceKill(l.Key, mt5ErrorText(err))
			return
		}
		vol, full = v, all
	}
	if acct.FIFO {
		if !full {
			// The server closes the oldest position first whatever ticket is
			// named, so a partial close of a chosen one would shut another.
			a.mt5ReduceKill(l.Key, lang.T("这个账户按最老的持仓先平：不能指定某一笔部分平仓，只能全平"))
			return
		}
		// A full close is named by ticket too, and this account ignores the
		// ticket: a line left on a position that is not the oldest would take
		// out one the trader never drew it on. The read that reached this
		// line brought the positions it can be judged against.
		if why := mt5FifoHolds(positions, p); why != "" {
			a.mt5ReduceKill(l.Key, why)
			return
		}
	}
	key, ticket := l.Key, p.Ticket
	target := p
	s.Writing = true
	s.Message = lang.F("%s线触发：正在平掉 #%d %s 手…", mt5ReduceLineName(l), p.Ticket, mt5Num(vol))
	a.repaint()
	client := mt5trade.ForLogin(term, login).AllowLive(a.mt5Live()).WithAudit(mt5LogWrite)
	a.spawn(func() {
		defer func() {
			if rec := recover(); rec != nil {
				logCrash("mt5 reduce line", rec)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("减仓时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer client.Disconnect()
		var res mt5trade.Result
		var err error
		if full {
			res, err = client.Close(ctx, target, 0)
		} else {
			res, err = client.ClosePart(ctx, target, vol, 0)
		}
		// A close that failed because the position is already gone is not a
		// failure: whatever closed it did the line's work, and an error about
		// it would be an error about a trade that is already done — one that
		// would otherwise be retried every few seconds.
		gone := false
		if err != nil {
			ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
			gone = mt5ReduceGone(ctx2, client, target)
			cancel2()
		}
		a.post(func() {
			mt5.mu.Lock()
			s.Writing = false
			r := &s.Reduce
			line := mt5ReduceLineByKey(r, key)
			got, part := res.Filled(vol)
			switch {
			case err != nil && gone:
				mt5ReduceDrop(r, key)
				s.Message = lang.F("#%d 已经不在持仓里了，%s线随之取消", ticket, mt5ReduceLineName(l))
			case err != nil:
				if line != nil {
					line.Fired = false
					line.FailedAt = time.Now().UnixMilli()
				}
				s.Message = lang.F("%s线触发，但 #%d 没有平掉：%s", mt5ReduceLineName(l), ticket, mt5ErrorText(err))
			case line == nil:
				s.Message = lang.F("已平掉 #%d %s 手，成交价 %s", ticket, mt5Num(got),
					mt5PriceText(res.Price, sp.Digits))
			case part:
				// Only part of it filled — a full close included, since the
				// server can take a size in pieces. What is left gets a line of
				// its own, in lots, at the same price: the position is still
				// there, smaller, and the line that spoke for it is spent.
				rest := mt5ReduceVolumeRest(sp, vol, got)
				if rest <= 0 {
					mt5ReduceDrop(r, key)
					s.Message = lang.F("已平掉 #%d %s 手，成交价 %s", ticket, mt5Num(got),
						mt5PriceText(res.Price, sp.Digits))
					break
				}
				line.Volume, line.IsPercent, line.Remainder = rest, false, true
				line.Fired = false
				line.Armed, line.Extreme, line.BarT = false, 0, 0
				s.Message = lang.F("#%d 只成交了 %s 手：剩下 %s 手留了一条余量线", ticket,
					mt5Num(got), mt5Num(rest))
			default:
				mt5ReduceDrop(r, key)
				s.Message = lang.F("%s线触发：已平掉 #%d %s 手，成交价 %s", mt5ReduceLineName(l), ticket,
					mt5Num(got), mt5PriceText(res.Price, sp.Digits))
			}
			mt5.mu.Unlock()
			a.mt5ReduceLinesSave()
		})
		a.mt5RefreshPanel()
	})
}

// mt5RefreshPanel reads the terminal again for the panel, where the panel is
// open on a MetaTrader 5 chart. A line may fire while the panel is shut or
// the chart shows something else, and asking then would put a message on a
// panel nobody is looking at about a market it is not showing.
func (a *application) mt5RefreshPanel() {
	s := a.mt5View()
	if !s.On {
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		return
	}
	a.refreshMT5()
}

// mt5ReduceVolumeRest is what is left of a close that only partly filled,
// cut to the market's step.
func mt5ReduceVolumeRest(sp mt5trade.Spec, asked, filled float64) float64 {
	rest := asked - filled
	if rest <= 0 {
		return 0
	}
	if sp.VolumeStep > 0 {
		rest = mt5trade.FloorVolume(rest, sp.VolumeStep)
	}
	if sp.MinVolume > 0 && rest < sp.MinVolume {
		return 0 // less than the market takes is not a line to leave behind
	}
	return rest
}

// mt5ReduceGone says whether the server no longer holds p: its ticket is not
// in the positions the market lists. False when the terminal did not answer —
// a terminal that says nothing has not said the trade is closed.
func mt5ReduceGone(ctx context.Context, c *mt5trade.Client, p mt5trade.Position) bool {
	pos, err := c.Positions(ctx, p.Symbol)
	if err != nil {
		return false
	}
	for _, q := range pos {
		if q.Ticket == p.Ticket {
			return false
		}
	}
	return true
}

// mt5ReduceDrop takes a line off the list.
func mt5ReduceDrop(r *mt5ReduceState, key string) {
	keep := r.Lines[:0]
	for _, l := range r.Lines {
		if l.Key != key {
			keep = append(keep, l)
		}
	}
	r.Lines = keep
}

// mt5ReduceRelease lets a line that could not fire go back to waiting, and
// says why.
func (a *application) mt5ReduceRelease(key, why string) {
	s := a.mt5View()
	if l := mt5ReduceLineByKey(&s.Reduce, key); l != nil {
		l.Fired = false
		l.FailedAt = time.Now().UnixMilli()
	}
	s.Message = why
}

// mt5ReduceKill marks a line as one that will not fire again, and says why:
// a refusal that will not change is not worth asking about every few seconds.
func (a *application) mt5ReduceKill(key, why string) {
	s := a.mt5View()
	if l := mt5ReduceLineByKey(&s.Reduce, key); l != nil {
		l.Fired = false
		l.Dead = why
	}
	s.Message = why
	a.mt5ReduceLinesSave()
}

// mt5ReduceShownOn says whether a line belongs on the chart being drawn: the
// chart's market, and the bar size the line was put down on. A line of
// another size is not drawn, not tagged and not taken here. The size is what
// the line means — a line that waits for a close is judged on its own bars,
// so read against the bars of another size it would say the wrong thing, and
// taken by a press on another size's scale it would land at a price nobody
// meant. A line that carries no size comes from a file older than the size
// was kept with the line, and stands on every size, which is how it was
// drawn until it is drawn again. The panel lists a position's lines whatever
// the chart shows, and that is where a line of another size is read, moved
// and cancelled.
func (a *application) mt5ReduceShownOn(l mt5ReduceLine) bool {
	code, ok := mt5SymbolOf(a.symbol)
	if !ok || l.Symbol != code {
		return false
	}
	return l.Interval == "" || l.Interval == a.interval
}

// mt5ReduceLineInput takes the pointer for the lines, before the drawings and
// before the chart pans. A line at rest is the pointer's only for the drag that
// takes it: the button goes down within reach of the line, the pointer travels
// grabSlop, and from there the line follows until the button comes up — which
// is what puts it down. A press that never moves takes nothing, so reading a
// line and pressing on it cannot cost a price. A line being drawn follows the
// pointer without a button and is stood by a press. It reports whether it took
// the event.
func (a *application) mt5ReduceLineInput(ev ui.PointerEvent, inPlot bool) bool {
	s := a.mt5View()
	r := &s.Reduce
	if !a.mt5ChartVisible() || !a.mapReady() {
		return false
	}
	c := r.Carry
	wx, wy := ev.X+a.bounds.X, ev.Y+a.bounds.Y
	// The padlock is pressed by where it was drawn, before any line is
	// taken: the tag lies over the chart and over the panel, and the button
	// it is drawn as is not always the thing the pointer's press reaches —
	// a lock that fills under the pointer and answers nothing. A press on it
	// is the lock's, not the line's, whatever else is in hand.
	if ev.Kind == ui.PointerPress && ev.Button == 0 {
		for _, pad := range r.Pads {
			if pad.hits(wx, wy) {
				a.mt5ReduceLineToggleLock(pad.Key)
				a.repaint()
				return true
			}
		}
	}
	// A lock is wound by a pointer within reach of the line it names, and it
	// outlives the pointer leaving the tag: what shuts it is the clock, so that
	// the walk from the tag to the line is not a lock shut under the hand.
	if c == nil && ev.Kind == ui.PointerMove {
		a.mt5ReduceLockTouch(wx, wy)
	}
	if c == nil && ev.Kind != ui.PointerPress {
		return false
	}
	// One line in one hand: a position's own stop or the pair drawn for the
	// next order is not taken while this one is carried, and this one is not
	// taken while either of those is.
	if s.StopCarry != nil || (s.Line != nil && s.Line.inHand()) {
		return false
	}
	m := a.mapper()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || !inPlot {
			return false
		}
		if c != nil {
			// The press that stands a line still following the pointer; a
			// line already on the chart is armed again instead, so that a
			// drag whose release never arrived can still be let go of.
			if c.Key == "" {
				a.mt5ReduceLineCommit()
			} else {
				c.Moved = false
				c.PressY = ev.Y
			}
			return true
		}
		// The line is the handle, and the nearest one is the one meant.
		//
		// A shut line is not the pointer's: the press that finds it is the
		// press that pans the chart, which is what keeps a line from being
		// moved by a hand that meant to pan. The padlock on its tag is what
		// opens it, and only for that one line.
		r.mt5ReduceLockShut()
		take := a.mt5ReduceAt(ev.Y)
		if take < 0 {
			// The tag is the second handle: one the layout stepped aside
			// from a pill stands clear of the price it names, and a press
			// on the number it prints is a press on the line.
			take = a.mt5ReduceTagAt(wx, wy)
		}
		if take < 0 {
			return false
		}
		l := &r.Lines[take]
		if !r.Lock.holds(l.Key) {
			return false
		}
		r.Carry = &mt5ReduceCarry{
			Key: l.Key, Ticket: l.Ticket, Symbol: l.Symbol, Price: l.Price,
			From: l.Price, IsStop: l.IsStop, Volume: l.Volume, IsPercent: l.IsPercent,
			PressY: ev.Y,
		}
		a.mt5ReduceTouch()
		return true
	case ui.PointerMove:
		if c == nil {
			return false
		}
		// A line being drawn follows the pointer with no button held: that
		// is the drawing, and it is stood by a press. A line at rest is the
		// pointer's only after the button has been held and has travelled.
		if c.Key != "" && !c.Moved {
			if math.Abs(float64(ev.Y-c.PressY)) <= grabSlop {
				return true
			}
			c.Moved = true
		}
		yy := max(float32(0), min(ev.Y, a.plotH))
		if price := mt5LinePrice(s.Spec, m.sc.at(yy, m.ax)); price > 0 && price != c.Price {
			c.Price = price
			a.mt5LineMoved()
		}
		return true
	case ui.PointerRelease:
		if c == nil || c.Key == "" {
			// A line still being drawn waits for its press: the release of
			// the button that started it is not a press on the chart.
			return c != nil
		}
		// Letting go of a dragged line puts it down where it was left. A
		// line let go of where it was taken from is dropped instead: it is
		// not a move, and nothing is written for a click.
		if c.Price != c.From {
			a.mt5ReduceLineCommit()
		} else {
			r.Carry = nil
			// A line let go of where it was taken from is a line put back,
			// and a line put back is not one the pointer is still on.
			r.Lock.shut()
		}
		return true
	}
	return false
}

// drawMT5ReduceLines paints the lines across the plot, in the frame and with
// the price->pixel map the candles are drawn with, so zooming or panning can
// never pull a line off its price. A line whose price has left the pane is not
// drawn: the line is the price, and one pinned to the edge would stand for a
// price the chart is not showing. The panel still lists it, which is where it
// is read and cancelled.
func (a *application) drawMT5ReduceLines(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	r := &s.Reduce
	// The switch put them away. The lines are still watched — the watch reads
	// the terminal, not this frame — but nothing of them is drawn, and where
	// each one sits is not worked out either: a place left behind is a place
	// a tag could be laid out over.
	if s.HideLines || !a.mt5ChartVisible() {
		return
	}
	code, _ := mt5SymbolOf(a.symbol)
	paint := func(price float64, col mygostyle.Color, carried bool, yy *float32, off *int) {
		v := y(price)
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return
		}
		// A price the pane does not show is not drawn at all: the line is the
		// price, and one held at the edge would stand for a price that is
		// nowhere on the chart. `off` still says which edge it left by, so
		// nothing else draws it and nothing on the edge can take it.
		switch {
		case v < plot.Y:
			*off = -1
		case v > plot.Y+plot.H:
			*off = 1
		default:
			*off = 0
			pattern := "dashed"
			if carried {
				pattern = "solid" // the line in hand is not one of the lines at rest
			}
			dash(p, plot.X, v, plot.X+plot.W, v, 1, col, pattern)
		}
		*yy = a.mt5TagTop(v - a.baseY - 11)
	}
	for i := range r.Lines {
		l := &r.Lines[i]
		if !a.mt5ReduceShownOn(*l) {
			continue
		}
		col := k.amber
		if l.IsStop {
			col = k.accent
		}
		carried := r.Carry != nil && r.Carry.Key == l.Key
		price := l.Price
		if carried {
			price = r.Carry.Price
		}
		paint(price, col, carried, &l.Y, &l.Off)
		// The line joins the frame's one list, where every tag is laid out
		// together: a close at a price steps aside from the pills and the
		// stops as well as from the closes drawn before it. Its tag takes two
		// rows — the readings, and the buttons under them.
		//
		// A line the pane does not show has no tag, unless it is the one in
		// hand: that one is drawn wherever the pointer has taken it, held
		// inside the pane (paint clamps it), and it is the only line whose tag
		// is drawn at a price the pane is not showing. Being in hand, its tag
		// stands on it rather than stepping aside from the tags drawn before
		// it, which would walk it a row at a time as the hand moved.
		s.Lines = append(s.Lines, mt5Line{
			Kind: mt5LineReduce, Key: l.Key,
			Y: l.Y, Off: int8(l.Off),
			Line: l.Off == 0,
			Tag:  l.Off == 0 || carried,
			Span: 2,
			Hold: carried,
		})
	}
	if c := r.Carry; c != nil && c.Key == "" && c.Symbol == code {
		col := k.amber
		if c.IsStop {
			col = k.accent
		}
		var yy float32
		off := 0
		paint(c.Price, col, true, &yy, &off)
		r.CarryY, r.CarryOff = yy, off
		// The line being drawn is a line of the frame's too: it stands in the
		// column where every other tag does, and it is the pointer's, so it is
		// never stepped aside from the line it is being drawn on.
		s.Lines = append(s.Lines, mt5Line{
			Kind: mt5LineReduce, Key: "mt5-reduce-carry",
			Y: yy, Off: int8(off),
			Line: true, Tag: true, Span: 2, Hold: true,
		})
	}
}

// mt5LinesHidden is whether the lines are off the whole app rather than off
// this one chart of it. The overlay is built once per cell and the tags are
// laid out only by the cell the MT5 bar stands on, so "this cell shows none"
// and "the app shows none" are two different things, and only the second one
// takes the boxes away.
func (a *application) mt5LinesHidden() bool {
	s := a.mt5View()
	return s.HideLines || !s.On || a.replay.active || a.replay.picking
}

// mt5ReduceLinesOverlay is what each line says and what can be done with it:
// which position it closes, how much of it, at what price — and the two
// things a line can be given, to cancel it and to make it wait for a bar to
// close. The text lets the pointer through, so that a press on it is a press
// on the line under it; the buttons sit under the text, clear of the line, so
// that they never stand between the pointer and the line it wants.
func (a *application) mt5ReduceLinesOverlay(t *ui.Theme, k palette) {
	s := a.mt5View()
	if a.mt5LinesHidden() {
		// The tags went with the lines, and the lock with the tag that
		// carries it: a line nobody can see is not one to leave open. The
		// boxes go with them too — a box is a handle, and a handle on a line
		// that is not on the chart is a press owed to something that is not
		// there.
		s.Reduce.Lock.shut()
		s.Reduce.Pads = nil
		a.mt5DropPointerBoxes(mt5BoxReduce)
		return
	}
	if !a.mt5ChartVisible() {
		// This cell stands for something other than the market the lines are
		// drawn on, so it lays none of them out — and takes nothing away
		// either: the boxes belong to the frame for the whole app, and the
		// cell that does lay the tags out has already put them down for this
		// build. Taking them away here left that cell's tags painting into a
		// map this build had thrown away, which is a dead frame at best and a
		// panic out of the window procedure at worst. Nothing is read of them
		// from here in any case: a box is a tag of one market and one size,
		// and a read on another chart's is refused by its market
		// (mt5ReduceShownOn).
		return
	}
	r := &s.Reduce
	// The rows are this build's own: a pad is written as it paints, and a pad
	// left from the build before is a lock the pointer would find on a tag
	// that had already moved out from under it.
	r.Pads = r.Pads[:0]
	a.mt5DropPointerBoxes(mt5BoxReduce)
	code, _ := mt5SymbolOf(a.symbol)
	// Where each tag stands is the pass's, not this build's: the column of
	// tags is one column for every kind of line (mt5LinePass), so a tag steps
	// aside from the pills and the stops drawn before it as well as from the
	// lines like itself. The buttons under a tag are laid out with it and
	// follow it by the same pose (mt5FollowLine).
	tag := func(key string, line mt5Line, col mygostyle.Color, tip string, carried bool, spans []ui.Span) {
		// A lock being read is not a lock left alone: the clock runs from
		// the last time the pointer was found on the tag (mt5UpdateHover),
		// so a tag the pointer walked off is one nothing refreshes.
		hover := r.Lock.On == key
		a.mt5TagRow(mt5TagRow{
			Line: line, Y: line.TagY,
			PadY: 3, PadX: 6, Gap: 6,
			Label: tip, Bg: k.field, Border: col.Alpha(0.7),
			// Where the tag is drawn is what the pointer is read against, and
			// what a press on it is read by: it is laid over the market and
			// lets the pointer through to it, so the box is taken as it
			// paints — at the build it has none, and a box read there is none
			// (mt5UpdateHover, mt5TagAt).
			Build: func(dy func() float32) {
				// The padlock is there while the pointer is on the tag or the
				// line is already open, and it leads the row because the tag is
				// taken hold of near the axis, where the price prints and where
				// a press is the press that drags the line.
				if open := r.Lock.holds(key); !carried && (hover || open) {
					mark, said := mt5LineLockIcon, lang.T("解锁：按下这把锁，之后才能拖动这条线")
					if open {
						mark, said = mt5LineOpenIcon, lang.T("已解锁：可以拖动这条线；落线自动上锁，放着不动一会儿也会上锁")
					}
					mt5PillButton(k, key+"-lock", said, mark, col, open, false).PassThrough(true).
						// Where it was drawn is what the press opens it by: the
						// press itself is read by the module's own input, before
						// anything laid over the chart can take it, and the box
						// is taken as it paints — at the build there is none. It
						// is the row's box moved by the pose, since the pad is
						// drawn inside a row the pose has moved: a pad left where
						// the layout put it is a lock nobody can press once the
						// tag has followed the market.
						DrawOver(func(_ *ui.Painter, box ui.Rect) {
							if box.W > 0 && box.H > 0 {
								box.Y += dy()
								r.Pads = append(r.Pads, mt5Pad{Key: key, R: box})
							}
						})
				}
				// The text lets the pointer through, so that a press on it is a
				// press on the line under it.
				for _, sp := range spans {
					if sp.Text == "" {
						continue
					}
					fixedText(sp).PassThrough(true)
				}
			},
		})
	}
	row := func(key string, line mt5Line, col mygostyle.Color, l mt5ReduceLine, carried bool, hint string) {
		// The buttons are the tag's second row, and they stand one step under
		// it and move with it: laid out where the pass put the tag and posed
		// from there by the same follow, so that the two never come apart.
		laid := line.TagY + mt5TagStep
		follow := a.mt5FollowLine(mt5LineReduce, line.Key, laid, mt5TagStep)
		ui.Row().Key(key+"-btns").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(axisW+8), mygostyle.Top(laid), ui.LivePose(func() mygostyle.Transform { return mygostyle.Transform{Y: follow()} }), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).
			// The buttons under the tag take the pointer themselves, and the
			// tag above them lets it through: the chart hears nothing of a hand
			// once it is on one of them. What does hear it is this row — a
			// hover enters the row and then the button, as it does a row in
			// CSS — and that is what says the hand is on a tag's buttons
			// (mt5TagButtons), so the build they were made in is not thrown
			// away under it.
			OnHover(a.mt5TagButtons).
			Children(func() {
				if carried {
					fixedText(ui.Span{Text: hint, Style: mygostyle.Of(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(col))})
					no := ui.ButtonBase().Key(key+"-drop").Style(mygostyle.Height(20), mygostyle.PaddingX(6), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("取消画线")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line)).
						Style(mygostyle.Hover(mygostyle.Background(k.hover)))
					no.Children(func() {
						fixedText(ui.Span{Text: lang.T("取消画线"), Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))})
					}).OnClick(func() {
						defer a.publishUI()
						a.mt5ReduceLineDropCarry()
					})
					return
				}
				// Waiting for a bar to close is a switch rather than a second
				// kind of line: a line drawn in a hurry can be made to wait
				// afterwards, without drawing it again.
				on := l.OnClose
				waitCol, icon := t.TextMuted, closeIcon
				if on {
					waitCol, icon = col, checkIcon
				}
				w := ui.ButtonBase().Key(key+"-close").Style(mygostyle.Height(20), mygostyle.PaddingX(6), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("收盘后平")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(waitCol.Alpha(0.45))).
					Tooltip(lang.T("收盘后平仓：K 线收盘越过这条线才确认，之后触及该 K 线的极值即平；关掉则触线即平")).
					Style(mygostyle.Hover(mygostyle.Background(k.hover)))
				w.Children(func() {
					fixedText(ui.Span{Text: lang.T("收盘后平"), Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(waitCol))})
					ui.Icon(icon).Style(mygostyle.Width(10.5), mygostyle.Height(10.5), mygostyle.TextColor(waitCol))
				}).OnClick(func() {
					defer a.publishUI()
					picked := l.Key
					a.mt5ReduceLineToggleClose(picked)
				})
				no := ui.ButtonBase().Key(key+"-cancel").Style(mygostyle.Height(20), mygostyle.PaddingX(6), mygostyle.Shrink(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).Label(lang.T("取消这条线")).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(k.line)).
					Tooltip(lang.T("取消这条线：不再监控")).
					Style(mygostyle.Hover(mygostyle.Background(k.hover)))
				no.Children(func() {
					fixedText(ui.Span{Text: lang.T("取消"), Style: mygostyle.Of(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))})
				}).OnClick(func() {
					defer a.publishUI()
					picked := l.Key
					a.mt5ReduceLineCancel(picked)
				})
			})
	}
	for i := range r.Lines {
		l := r.Lines[i]
		if !a.mt5ReduceShownOn(l) {
			continue
		}
		col := k.amber
		if l.IsStop {
			col = k.accent
		}
		carried := r.Carry != nil && r.Carry.Key == l.Key
		// A line the pane does not show has no tag: the row is the line's
		// reading and its buttons, and one held at the edge of the chart would
		// name a price that is nowhere on it. Nothing is drawn or taken at the
		// edge in its place; the panel's list is where such a line is read and
		// cancelled.
		if l.Off != 0 && !carried {
			continue
		}
		price := l.Price
		if carried {
			price = r.Carry.Price
		}
		text := lang.F("%s #%d %s", mt5ReduceLineName(l), l.Ticket, mt5PriceText(price, s.Spec.Digits))
		extra := mt5ReduceLineSize(l)
		if l.Dead != "" {
			extra = lang.T("不会触发")
		} else if l.Armed {
			extra = lang.F("已确认，等 %s", mt5PriceText(l.Extreme, s.Spec.Digits))
		}
		tip := lang.T("按住拖动，松手落定")
		hint := ""
		if carried {
			hint = lang.T("松手落定")
		}
		spans := []ui.Span{
			span(text, 11, t.Text, 400),
			span(extra, 11, col, 400),
		}
		// What the line is worth to the position if the price gets there: the
		// figure changes with every tick of the pointer while the line is
		// carried, and stands still with the line once it is put down. A dead
		// line closes nothing, so it claims no money either.
		if l.Dead == "" {
			if p, held := a.mt5ReducePosition(l.Ticket); held {
				pnl := mt5ReduceLinePnLOf(a.mt5ReduceSpecOf(l.Symbol), p, l, price)
				if money := mt5ReducePnLSpans(pnl, s.Account.Currency, k, carried); len(money) > 0 {
					spans = append(spans, money...)
					tip += "；" + lang.T("盈亏按这条线的价格估算：全部指整笔持仓，平掉指这条线减掉的那部分；含隔夜利息和手续费，按手数摊分")
				}
			}
		}
		// Where the line's tag is: the paint put it there and the pass stepped
		// it aside from the tags before it — the pills, the stops, the other
		// closes. A line the pane does not show has none, and the check above
		// has already dropped it.
		line, laid := s.mt5LineOf(mt5LineReduce, l.Key)
		if !laid || line.TagY < 0 {
			continue
		}
		tag(l.Key, line, col, tip, carried, spans)
		row(l.Key, line, col, l, carried, hint)
	}
	// The tags have said where the pointer is, so this is the frame that can
	// tell a lock still being read from one nobody has touched.
	r.mt5ReduceLockShut()
	if c := r.Carry; c != nil && c.Key == "" && c.Symbol == code {
		col := k.amber
		if c.IsStop {
			col = k.accent
		}
		name := lang.T("减仓")
		if c.IsStop {
			name = lang.T("全平")
		}
		size := mt5Num2(c.Volume) + "%"
		if !c.IsPercent {
			size = mt5Num(c.Volume) + lang.T("手")
		}
		if c.IsStop {
			size = "" // 全平 already says the size: all of it
		}
		tip := lang.T("点一下图表，把这条线放下")
		spans := []ui.Span{
			span(lang.F("%s #%d %s", name, c.Ticket, mt5PriceText(c.Price, s.Spec.Digits)), 11, t.Text, 400),
			span(size, 11, col, 400),
		}
		if p, held := a.mt5ReducePosition(c.Ticket); held {
			l := mt5ReduceLine{Volume: c.Volume, IsPercent: c.IsPercent, IsStop: c.IsStop}
			pnl := mt5ReduceLinePnLOf(a.mt5ReduceSpecOf(c.Symbol), p, l, c.Price)
			if money := mt5ReducePnLSpans(pnl, s.Account.Currency, k, true); len(money) > 0 {
				spans = append(spans, money...)
				tip += "；" + lang.T("盈亏按这条线的价格估算：全部指整笔持仓，平掉指这条线减掉的那部分；含隔夜利息和手续费，按手数摊分")
			}
		}
		// The line in hand is a line of the frame like any other — it was
		// added to the list by the paint — so its tag stands where the pass
		// put it, and both rows are built from that one place.
		line, laid := s.mt5LineOf(mt5LineReduce, "mt5-reduce-carry")
		if !laid || line.TagY < 0 {
			return
		}
		tag("mt5-reduce-carry", line, col, tip, true, spans)
		row("mt5-reduce-carry", line, col, mt5ReduceLine{Key: "mt5-reduce-carry"}, true,
			lang.T("松手落定"))
	}
}
