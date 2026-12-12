package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// 持仓管理（减仓）面板, as the old toolbar's CMod_LineReduce had it: every
// position of the chart's market in one list, each with what can be done to
// it — a partial close by hand, a reversal, and (with the lines, which the
// next stage brings) a line that closes it when the price gets there.
//
// Two things are the panel's own, and are kept here rather than in the
// terminal:
//
//   - the size it closes by: lots or a percentage, one number for every row;
//   - the two-step confirmation of the manual buttons: the first press arms,
//     the second sends, and moving off the button disarms.
//
// Every position of the market may be acted on. The old toolbar was an EA
// sharing a terminal with other experts, so it had a takeover scope and a
// list of sources to keep out of it; this app is the only thing talking to
// the terminal, so there is nothing to keep out. The source column is still
// shown, because a trader wants to know who opened a position — it is a
// note, not a switch.

// Who opened a position.
const (
	mt5OwnerOwn = iota
	mt5OwnerManual
	mt5OwnerForeign
)

const (
	// mt5ReduceRowsPerPage is how many positions one page holds.
	mt5ReduceRowsPerPage = 5
	// mt5ReduceIdle is how long the panel stays open with nothing done to
	// it. It sits over the chart, so it goes when it is no longer being used.
	mt5ReduceIdle = 10 * time.Minute
	// mt5ReduceArmed is how long an armed button stays armed.
	mt5ReduceArmedFor = 4 * time.Second
)

// mt5ReduceLine is a line that closes a position when the price reaches it.
// The engine that watches it and the chart that draws it are in
// mt5_reduce_lines.go; this is what one line is.
//
// A line's price is the chart's own: the bid. Both kinds — a cut of part of
// the position and a close of all of it — are watched here and close at
// market; neither is a stop on the server. A server stop would close on the
// first tick through the line, so a line that waits for a bar to close could
// never fire, and it would be a protective price nobody drew.
type mt5ReduceLine struct {
	Key       string  `json:"key"`
	Ticket    int64   `json:"ticket"`
	Symbol    string  `json:"symbol"`
	Price     float64 `json:"price"`
	Volume    float64 `json:"volume"` // lots, or a percentage of the position
	IsPercent bool    `json:"isPercent"`
	IsStop    bool    `json:"isStop"`  // a full close of the position
	OnClose   bool    `json:"onClose"` // waits for a bar to close beyond it

	// Terminal and Login are the terminal the line was drawn on, so that the
	// watch reads the account the line belongs to whatever the panel is bound
	// to now. Interval is the bar size a line that waits for a close is read
	// on: the chart's, which the watch has no other way of knowing.
	Terminal string `json:"terminal"`
	Login    int64  `json:"login"`
	Interval string `json:"interval"`

	// Above is the side the line stands on: reached when the bid comes up to
	// it, where it is under the price when the bid comes down to it.
	Above bool `json:"above"`

	// Armed is a bar having closed beyond a line that waits for one: from
	// then on it fires when the price touches that bar's extreme, which is
	// what the old toolbar did rather than closing on the first tick past.
	Armed   bool    `json:"armed"`
	Extreme float64 `json:"extreme"`
	BarT    int64   `json:"barT"`

	// Fired is a close sent and not yet answered, FailedAt when one failed:
	// a line that failed is left alone for a while rather than asked again
	// every second. Dead is why a line will not fire again at all.
	Fired     bool   `json:"-"`
	FailedAt  int64  `json:"failedAt"`
	Dead      string `json:"dead"`
	Remainder bool   `json:"remainder"` // what is left of a close that only partly filled

	Y   float32 `json:"-"`
	Off int     `json:"-"`
}

// mt5ReduceCarry is the line the pointer has taken: a new one being drawn,
// which is stood by a press, or one already on the chart being moved, which is
// the pointer's only while the drag that took it holds it. Nothing is watched
// and nothing is sent until it is put down.
type mt5ReduceCarry struct {
	Key       string // "" while the line is new
	Ticket    int64
	Symbol    string
	Price     float64
	From      float64
	IsStop    bool
	Volume    float64
	IsPercent bool

	// PressY is where the pane was pressed to take the line, and Moved is
	// that press become a drag. A line already on the chart is not the
	// pointer's until the button has been held and travelled grabSlop: a
	// click on the line, or on the tag that names it, is how the price is
	// read, and it must leave the line exactly where it stands.
	PressY float32
	Moved  bool
}

// mt5ReduceState is the panel's own state. It is part of the MT5 panel's
// state so that it shares its lock and its lifetime: one panel, one state.
type mt5ReduceState struct {
	Open bool
	Page int

	// The size every manual close goes out with. Lots and a percentage are
	// kept apart, so switching mode does not turn 50% into 50 lots.
	IsPercent bool
	Lots      float64
	Pct       float64
	Input     string // what is typed in the box, "" for what the mode holds

	// Armed is the manual button waiting for its second press: "reduce",
	// "reverse", "half" or "close", "" for none.
	Armed       string
	ArmedTicket int64
	ArmedAt     time.Time
	// ArmedFrom is where the arm was given: a pill on the chart goes when
	// the pointer leaves it, a button of this panel when the pointer leaves
	// that button. Each surface drops only its own, so that arming 平仓 in
	// the panel is not undone by a pill the pointer is nowhere near.
	ArmedFrom mt5ArmFrom

	Lines []mt5ReduceLine

	// The lines' own watch (mt5_reduce_watch.go): it reads every market a
	// line stands in, whether or not the panel is open and whatever the
	// chart shows. watchStop ends it, watchGen drops a read that outlived
	// it, watching is a read in flight, and watchErr is why the last read of
	// some market failed. watchFeeds are the chart's own bar sources, one per
	// terminal, kept for as long as the watch runs.
	//
	// watchSpec and watchPos are what the watch last read: the rules of each
	// market and the positions open in it. They are what the panel's own
	// figures cannot be for a line of a market the chart is not showing.
	watchStop  context.CancelFunc
	watchGen   int
	watching   bool
	watchErr   string
	watchFeeds map[string]*market.MT5
	watchSpec  map[string]mt5trade.Spec
	watchPos   map[int64]mt5trade.Position

	// Carry is the line in the pointer's hand, CarryY where the last frame
	// drew it — which is what its tag is laid out over.
	Carry    *mt5ReduceCarry
	CarryY   float32
	CarryOff int

	// Lock is the one line whose padlock is open, as its tag was last read:
	// a line at rest is not the pointer's until it has been unlocked, since
	// a press near a line is how the chart is panned. It is per line, by the
	// line's own key, since one position may carry several reduce lines and
	// its close-all line besides — each a price of its own, and moving one
	// by accident costs the same as moving any other.
	Lock mt5ReduceLock

	// Pad is where the last frame drew that padlock and whose it was. The
	// padlock is pressed by the module's own input, by where it was drawn,
	// rather than by the button it is drawn as: the tag is laid over the
	// chart and over the panel, and a button under something else — a panel
	// the tag reaches into, a tooltip over the pointer — reads the pointer
	// and never the press, which is a lock that looks pressable and is not.
	//
	// One per line, one slot each time: a position carries several lines, and
	// a line whose lock is already open draws its padlock whatever the pointer
	// is doing — with one slot that lock would overwrite the record of the one
	// the pointer is actually on, and every press would open the wrong line.
	Pads []mt5Pad

	// TagRects is where the last frame laid out each line's tag, by the
	// line's own key. The tag is a handle as well as a label: a tag stepped
	// aside from a pill — or from another line's tag — stands a tag's height
	// away from its line, and a press on it that the line's own six pixels
	// cannot reach is a tag that names a price and answers nothing. The
	// stops have had the same second handle from the start; this is it for
	// the lines that close a position.
	TagRects map[string]ui.Rect

	// Activity is when the panel was last used, Had whether it has seen a
	// position since it opened — a panel that had positions and has none is
	// closed, rather than left showing an empty list over the chart.
	Activity time.Time
	Had      bool

	// PanelAt is where the pointer has dragged the panel to, from the place
	// it sits in the layout: it sits over the chart, so it has to be moved
	// out of the way of what is being watched.
	PanelAt ui.Point

	loadedLines bool

	// legacyStops is how many lines the file says had a stop left on the
	// server by the version before this one. Those stops are still held
	// there — a line is watched here now and sends nothing — and the panel
	// says so once, with a count, because a stop nobody knows about fires
	// on a price a line has since been moved away from.
	legacyStops int
}

// mt5ReduceNew is the panel as it starts: a percentage, as the old toolbar's
// did, since a share of the position is what a trader reaches for first.
func mt5ReduceNew() mt5ReduceState {
	return mt5ReduceState{IsPercent: true, Lots: 0.01, Pct: 50}
}

// fix gives a panel that was never opened its starting size. A state read
// from a file, or made by a test, carries noughts where a number is meant,
// and a close of nought lots is refused rather than sent.
func (r *mt5ReduceState) fix() {
	if r.Pct <= 0 && r.Lots <= 0 {
		r.IsPercent, r.Lots, r.Pct = true, 0.01, 50
	}
}

// mt5OwnerOf is who opened a position: this app, a person, or another
// program.
func mt5OwnerOf(magic int64) int {
	switch magic {
	case mt5Magic:
		return mt5OwnerOwn
	case 0:
		return mt5OwnerManual
	}
	return mt5OwnerForeign
}

// mt5SourceText is a position's source. It says who opened the position and
// nothing more: every position may be acted on whatever opened it.
func mt5SourceText(magic int64) string {
	switch mt5OwnerOf(magic) {
	case mt5OwnerManual:
		return lang.T("手动")
	case mt5OwnerForeign:
		return "#" + strconv.FormatInt(magic, 10)
	}
	return lang.T("本工具")
}

// mt5ReduceValue is the size the panel would close by: what the mode holds,
// or what is typed in the box where that says something.
func (r *mt5ReduceState) mt5ReduceValue() (float64, bool, bool) {
	r.fix()
	if r.Input != "" {
		return mt5ReduceParse(r.Input, r.IsPercent)
	}
	if r.IsPercent {
		return r.Pct, true, true
	}
	return r.Lots, false, true
}

// mt5ReduceParse reads what is typed: a bare number is taken in the mode the
// panel is in, and "%" or "手"/"lot" after it switches the mode — so a
// trader who types 50 meaning lots cannot silently close half the position.
func mt5ReduceParse(text string, isPercent bool) (float64, bool, bool) {
	low := strings.ToLower(strings.TrimSpace(text))
	percent := strings.Contains(low, "%")
	lots := strings.Contains(low, "手") || strings.Contains(low, "lot")
	// Only the unit is taken off. A filter that kept every digit would read
	// "1e3" as 13 and a typed minus as the number after it, and a size the
	// panel then clamps to the smallest is a size nobody asked for.
	cleaned := low
	for _, unit := range []string{"lots", "lot", "手", "%"} {
		cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, unit))
	}
	v, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, isPercent, false
	}
	// A unit written into the text is what the trader meant, whatever the
	// field is set to; with none written, the field's own mode is the answer.
	switch {
	case percent:
		return min(max(v, 1), 100), true, true
	case lots:
		return max(v, 0.01), false, true
	case isPercent:
		return min(max(v, 1), 100), true, true
	}
	return max(v, 0.01), false, true
}

// mt5ReduceStep is one press of − or +: five points of a percentage, or one
// step of a lot. A lot never steps below the smallest one the market takes.
func mt5ReduceStep(cur float64, isPercent, up bool, sp mt5trade.Spec) float64 {
	if isPercent {
		if up {
			return min(cur+5, 100)
		}
		return max(cur-5, 5)
	}
	step := sp.VolumeStep
	if step <= 0 {
		step = 0.01
	}
	least := sp.MinVolume
	if least <= 0 {
		least = step
	}
	if up {
		return cur + step
	}
	return max(cur-step, least)
}

// mt5ReduceVolume is how many lots of a position of held lots a close of val
// takes, and whether that is the whole position. The rules are the old
// toolbar's, since a trader who used it knows them: 100% is the whole
// position; anything else is cut down to the market's step; a size under the
// market's minimum is raised to it rather than refused, because the trader
// asked for a close and the broker's minimum is the smallest one there is;
// and a size that comes to the whole position is a full close.
//
// A val of nought is no close at all, and is refused.
func mt5ReduceVolume(sp mt5trade.Spec, held, val float64, isPercent bool) (float64, bool, error) {
	if held <= 0 {
		return 0, false, errors.New(lang.T("这个持仓已经不在了"))
	}
	if val <= 0 || math.IsNaN(val) {
		return 0, false, errors.New(lang.T("减仓手数要是大于 0 的数"))
	}
	if isPercent && val >= 100 {
		return held, true, nil
	}
	target := val
	if isPercent {
		target = held * val / 100
	}
	vol := target
	if sp.VolumeStep > 0 {
		// The step is cut by the same function the order itself is cut by:
		// a close of 0.3 lots on a market whose step is 0.25 is a close the
		// server refuses, however it was worked out here.
		vol = mt5trade.FloorVolume(target, sp.VolumeStep)
	}
	if sp.MinVolume > 0 && vol < sp.MinVolume {
		vol = sp.MinVolume
	}
	if vol >= held {
		return held, true, nil
	}
	return vol, false, nil
}

// mt5SpreadPoints is the spread in points, from the quote itself: the
// terminal's own integer lags on some markets and is nought on others.
func mt5SpreadPoints(sp mt5trade.Spec) float64 {
	if sp.Point <= 0 || sp.Ask <= 0 || sp.Bid <= 0 || sp.Ask <= sp.Bid {
		return 0
	}
	return (sp.Ask - sp.Bid) / sp.Point
}

// mt5SpreadCostPerLot is what the spread costs on one lot, in the account's
// own money. The panel has no single "current size" — every position has its
// own — so the figure is per lot and the trader multiplies by the row's.
func mt5SpreadCostPerLot(sp mt5trade.Spec) float64 {
	if sp.Ask <= 0 || sp.Bid <= 0 || sp.Ask <= sp.Bid || sp.TickSize <= 0 || sp.TickValue <= 0 {
		return 0
	}
	return (sp.Ask - sp.Bid) * sp.TickValue / sp.TickSize
}

// mt5ReducePositions is every position of the chart's market, oldest first:
// the order they were opened in is the order a trader remembers them in.
func (a *application) mt5ReducePositions() []mt5trade.Position {
	code, ok := mt5SymbolOf(a.symbol)
	if !ok {
		return nil
	}
	out := []mt5trade.Position{}
	for _, p := range a.mt5Positions() {
		if p.Symbol == code {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].OpenTime != out[j].OpenTime {
			return out[i].OpenTime < out[j].OpenTime
		}
		return out[i].Ticket < out[j].Ticket
	})
	return out
}

// mt5ReduceTouch marks the panel as used, so that it stays open while it is
// being worked at.
func (a *application) mt5ReduceTouch() {
	s := a.mt5View()
	s.Reduce.Activity = time.Now()
	if s.Reduce.Armed != "" && time.Since(s.Reduce.ArmedAt) > mt5ReduceArmedFor {
		s.Reduce.Armed, s.Reduce.ArmedTicket = "", 0
	}
}

// mt5ReduceOpen shows the panel, or shuts it.
func (a *application) mt5ReduceOpen(open bool) {
	s := a.mt5View()
	r := &s.Reduce
	if open {
		r.fix()
		r.Page = 0
		r.Armed, r.ArmedTicket, r.ArmedFrom = "", 0, armFromPanel
		r.Activity = time.Now()
		r.Had = len(a.mt5ReducePositions()) > 0
	}
	r.Open = open
}

// mt5ArmFrom is the surface that gave an arm: the pills drawn over the chart,
// or the buttons of the list. Each drops only its own when the pointer leaves
// it, so that arming 平仓 in the list is not undone by a pill the pointer is
// nowhere near, and arming on a pill is not undone by the list.
type mt5ArmFrom uint8

const (
	armFromPanel mt5ArmFrom = iota
	armFromPill
)

// armed is whether this kind of press, on this position, is waiting for its
// second press from the surface that gave it. A button shows 确认? only for
// the arm it gave itself, so that arming one place never lights up another.
func (r *mt5ReduceState) armed(kind string, ticket int64, from mt5ArmFrom) bool {
	return r.Armed == kind && r.ArmedTicket == ticket && r.ArmedFrom == from
}

// mt5ReduceArm is the first press of a manual button: it arms, and the second
// sends. Every position of the market may be armed — this app is the only
// thing talking to the terminal, so there is no position here that belongs to
// someone else.
func (a *application) mt5ReduceArm(kind string, p mt5trade.Position, from mt5ArmFrom) {
	// The button reads the arm as it is built, so arming has to ask for the
	// frame that builds it: an armed button nobody is shown is one that never
	// says 确认?
	defer a.publishUIPressed()
	s := a.mt5View()
	r := &s.Reduce
	a.mt5ReduceTouch()
	// Only the surface that armed it fires it: a press here is the second
	// press of a press made here. A pill armed on the chart and the same
	// position's row in the list are two different places to press, and
	// the pill sits on the candles where one press is easy to make by
	// accident — it must not be spent by a press made in the list.
	if r.Armed == kind && r.ArmedTicket == p.Ticket && r.ArmedFrom == from {
		r.Armed, r.ArmedTicket, r.ArmedFrom = "", 0, armFromPanel
		switch kind {
		case "close":
			a.mt5CloseWhole(p)
		case "reverse":
			a.mt5ReversePosition(p)
		case "half":
			a.mt5HalvePosition(p)
		default:
			a.mt5ReduceManual(p)
		}
		return
	}
	r.Armed, r.ArmedTicket, r.ArmedAt, r.ArmedFrom = kind, p.Ticket, time.Now(), from
	if kind == "reverse" && mt5OwnerOf(p.Magic) == mt5OwnerForeign {
		s.Message = lang.F("注意：#%d 来自外部（magic=%d），反手会用本工具的 magic 反向新开一仓。再点一次执行",
			p.Ticket, p.Magic)
	}
}

// mt5ReduceDisarm puts an armed button back, when the pointer has left it.
func (a *application) mt5ReduceDisarm() {
	s := a.mt5View()
	if s.Reduce.Armed == "" {
		return
	}
	// Putting the button back is a change the button is built from: the frame
	// that takes the 确认? away has to be asked for as well.
	defer a.publishUI()
	s.Reduce.Armed, s.Reduce.ArmedTicket, s.Reduce.ArmedFrom = "", 0, armFromPanel
}

// mt5FifoBlock says why p cannot be closed on its own, "" when it can. An
// account that closes the oldest position first goes by the oldest whatever
// ticket it is handed, so naming another one would either shut a trade the
// trader did not name or be refused after the panel had promised it done.
// Written once, it guards the pill, the panel, a reverse and a line alike.
func mt5FifoBlock(s *mt5TradeState, p mt5trade.Position) string {
	if !s.Account.FIFO {
		return ""
	}
	return mt5FifoHolds(s.Positions, p)
}

// mt5FifoHolds is mt5FifoBlock over a list of positions from anywhere: the
// panel's last read, or the one that reached a line. FIFO holds within a
// market, so another market's positions are not in the way of this one.
func mt5FifoHolds(positions []mt5trade.Position, p mt5trade.Position) string {
	oldest := mt5OldestOf(positions, p.Symbol)
	if oldest.Ticket == 0 || oldest.Ticket == p.Ticket {
		return ""
	}
	return lang.F("这个账户按最老的持仓先平：只能先平 #%d", oldest.Ticket)
}

// mt5ReverseFlat says whether nothing of p is left on the book: the close that
// opens a reverse went through, and no position of this symbol still carries
// the ticket. False where the terminal did not answer — silence is not a flat
// account, and telling a trader they hold nothing when nobody said so is worse
// than saying nothing at all.
func mt5ReverseFlat(ctx context.Context, c *mt5trade.Client, p mt5trade.Position) (bool, error) {
	held, err := c.Positions(ctx, p.Symbol)
	if err != nil {
		return false, err
	}
	for _, q := range held {
		if q.Ticket == p.Ticket {
			return false, nil
		}
	}
	return true, nil
}

// mt5OldestOf is the position of symbol an account that closes the oldest
// first would close: earliest opening time, and the lower ticket where two
// were opened in the same millisecond.
func mt5OldestOf(positions []mt5trade.Position, symbol string) mt5trade.Position {
	var oldest mt5trade.Position
	for _, q := range positions {
		if symbol != "" && q.Symbol != symbol {
			continue
		}
		if oldest.Ticket == 0 || q.OpenTime < oldest.OpenTime ||
			(q.OpenTime == oldest.OpenTime && q.Ticket < oldest.Ticket) {
			oldest = q
		}
	}
	return oldest
}

// mt5HalvePosition takes half of p off at market. The panel's own manual close
// goes out with a size typed there; half is half whatever is typed, which is
// what a tag on the chart can promise without opening the panel.
func (a *application) mt5HalvePosition(p mt5trade.Position) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	vol, full, err := mt5ReduceVolume(s.Spec, p.Volume, 50, true)
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	if full {
		a.closeMT5Position(p)
		return
	}
	if s.Account.FIFO {
		// The server closes the oldest position first whatever ticket is
		// named, so a partial close of a chosen one would shut another.
		s.Message = lang.T("这个账户按最老的持仓先平：不能指定某一笔部分平仓，只能全平")
		return
	}
	a.closeMT5Part(p, vol)
}

// mt5CloseWhole shuts p and nothing less: the pill's own ✕, whose second press
// has just been read. The bar's switch is not consulted — that switch is about
// the orders the bar sends, and the pill asks in its own way, on the chart
// where the press was made.
func (a *application) mt5CloseWhole(p mt5trade.Position) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	if p.Ticket == 0 {
		s.Message = lang.T("没有持仓的 ticket，无法平仓")
		return
	}
	a.closeMT5Position(p)
}

// mt5ReduceManual closes the panel's size of p at once: the whole position
// where the size comes to all of it, part of it otherwise.
func (a *application) mt5ReduceManual(p mt5trade.Position) {
	s := a.mt5View()
	r := &s.Reduce
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	val, isPercent, ok := r.mt5ReduceValue()
	if !ok {
		s.Message = lang.T("减仓手数不是有效的数字")
		return
	}
	vol, full, err := mt5ReduceVolume(s.Spec, p.Volume, val, isPercent)
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	if !full && s.Account.FIFO {
		// The server closes the oldest position first whatever ticket is
		// named, so a partial close of a chosen one would shut another.
		s.Message = lang.T("这个账户按最老的持仓先平：不能指定某一笔部分平仓，只能全平")
		return
	}
	if full {
		a.closeMT5Position(p)
		return
	}
	a.closeMT5Part(p, vol)
}

// closeMT5Part shuts vol lots of p and leaves the rest open. It runs on its
// own connection, as every write here does, and says what came of it in the
// panel's message.
func (a *application) closeMT5Part(p mt5trade.Position, vol float64) {
	s := a.mt5View()
	s.Writing = true
	s.Message = lang.F("正在减仓 #%d %s 手…", p.Ticket, mt5Num(vol))
	a.repaint()
	c := a.mt5Client()
	target := p
	// The digits are the panel's, read where the main thread writes them.
	digits := s.Spec.Digits
	a.spawn(func() {
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 reduce", r)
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
		defer c.Disconnect()
		res, err := c.ClosePart(ctx, target, vol, 0)
		var msg string
		got, part := res.Filled(vol)
		switch {
		case err != nil:
			msg = mt5ErrorText(err)
		case part:
			// The size asked for and the size the server took: a cut that
			// took half the lots leaves the rest of them open, and saying
			// only "closed" over it hides a position still on the book.
			msg = lang.F("减仓 #%d 只成交了 %s 手，成交价 %s，剩下的还在持仓里",
				target.Ticket, mt5Num(got), mt5PriceText(res.Price, digits))
		default:
			msg = lang.F("已减仓 #%d %s 手，成交价 %s", target.Ticket, mt5Num(got),
				mt5PriceText(res.Price, digits))
		}
		a.post(func() {
			mt5.mu.Lock()
			s.Writing = false
			s.Message = msg
			mt5.mu.Unlock()
		})
		a.refreshMT5()
	})
}

// mt5ReversePosition shuts p and opens the same size the other way, at
// market, under this app's magic. The two are sent one after the other on
// one connection: a reversal that closed and did not open would leave the
// trader flat with no position, and the message says which of the two failed.
func (a *application) mt5ReversePosition(p mt5trade.Position) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	if p.Ticket == 0 {
		s.Message = lang.T("没有持仓的 ticket，无法反手")
		return
	}
	// A reverse closes first: on an account that closes the oldest first that
	// close would be another trade, and the position opened after it would be
	// sized against a book the trader did not expect.
	if why := mt5FifoBlock(s, p); why != "" {
		s.Message = why
		return
	}
	side := mt5trade.Sell
	if p.Side == mt5trade.Sell {
		side = mt5trade.Buy
	}
	req := mt5trade.Request{
		Symbol: p.Symbol, Side: side, Kind: mt5trade.Market,
		Volume: p.Volume, Comment: "openbar-reverse", Magic: mt5Magic,
	}
	if err := mt5LineMarketRefused(s.Spec, side); err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	s.Writing = true
	s.Message = lang.F("正在反手 #%d…", p.Ticket)
	a.repaint()
	c := a.mt5Client()
	target, open := p, req
	digits := s.Spec.Digits
	// A reverse closes first, and on an account that closes the oldest first
	// that close is the server's choice of position, not this ticket. The
	// check below is made against the list the server holds at the moment of
	// the write.
	fifo := s.Account.FIFO
	a.spawn(func() {
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 reverse", r)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("反手时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		defer c.Disconnect()
		if fifo {
			held, perr := c.Positions(ctx, p.Symbol)
			if perr != nil {
				a.mt5WriteSaid(s, mt5ErrorText(perr))
				return
			}
			if why := mt5FifoHolds(held, p); why != "" {
				a.mt5WriteSaid(s, why)
				return
			}
		}
		var msg string
		closed, err := c.Close(ctx, target, 0)
		got, _ := closed.Filled(target.Volume)
		switch {
		case err != nil:
			msg = lang.F("反手失败：#%d 没有平掉（%s），没有反向开仓", target.Ticket, mt5ErrorText(err))
		case got <= 0:
			msg = lang.F("反手没有执行：#%d 一手都没平掉，没有反向开仓", target.Ticket)
		default:
			// The reverse is opened for what actually closed: on a part fill
			// the whole size would leave the account short twice over, once
			// by the position that did not close and once by the new one.
			open.Volume = math.Min(got, target.Volume)
			if res, err := c.Send(ctx, open); err != nil {
				// The close went through and the open did not: the account is
				// flat with nothing protecting it, and the sentence has to say
				// so. A trader who reads only "the open failed" still believes
				// the old position is there.
				msg = lang.F("已平掉 #%d %s 手，但反向开仓失败：%s", target.Ticket,
					mt5Num(got), mt5ErrorText(err))
				if flat, ferr := mt5ReverseFlat(ctx, c, target); ferr == nil && flat {
					msg = lang.F("已平掉 #%d %s 手，但反向开仓失败：%s；这个品种现在没有持仓", target.Ticket,
						mt5Num(got), mt5ErrorText(err))
				}
			} else {
				msg = lang.F("已反手：平掉 #%d %s 手，反向 %s %s 手，成交价 %s", target.Ticket,
					mt5Num(got), mt5SideText(open.Side), mt5Num(res.Volume),
					mt5PriceText(res.Price, digits))
			}
		}
		a.mt5WriteSaid(s, msg)
		a.refreshMT5()
	})
}

// mt5ReduceLineKey names a line, for the panel's chips and the chart's tags.
// The stamp keeps two lines drawn in the same second apart.
func mt5ReduceLineKey(ticket int64, stamp int64) string {
	return fmt.Sprintf("mt5-reduce-line-%d-%d", ticket, stamp)
}
