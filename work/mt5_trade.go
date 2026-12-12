package main

import (
	"context"
	"errors"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// mt5TradeState holds the MetaTrader 5 trading panel: which terminal it trades
// with, the account and position it last read, and the order being typed.
//
// It is kept apart from realTrade on purpose: that one trades crypto over an
// exchange's API with keys, this one trades a broker's markets through this
// computer's terminal. They share no account, no symbol and no error strings,
// so they share no state.
type mt5TradeState struct {
	On       bool // the toolbar is showing
	Open     bool // the account panel is open
	Terminal string
	Login    int64 // the account the toolbar is bound to

	Account   mt5trade.Account
	Spec      mt5trade.Spec
	Positions []mt5trade.Position
	// Orders is what this market has waiting, read with the positions: the
	// chart draws them, so an order placed in the terminal itself is drawn
	// here too.
	Orders []mt5trade.Order

	// What the trader is typing. The kind is not here: the bar sends at the
	// quote, and a waiting order is drawn on the chart and carries the kind
	// its entry's place gives it.
	Side   mt5trade.Side
	Volume string
	SL, TP string

	// How the next order's size is decided, and what it is decided from. An
	// empty Size is the lots typed, as it always was.
	Size     mt5SizeMode
	RiskPct  string // of the balance, when sized by risk
	Leverage string // times the equity, when sized by leverage

	Writing  bool
	Querying bool
	Message  string
	// Notice is a message too long for the bar's one line: a refusal with a
	// figure in it, an outcome nobody knows. It is drawn above the bar, in as
	// many lines as it takes, until the trader puts it away.
	Notice string
	// noticeShown and noticeAt are the words the notice above the bar was
	// last drawn with, and when they went up: a plain answer stands for
	// mt5NoticeFor and then puts itself away, where a warning stands until
	// it is put away. Kept here rather than at each of the places that set
	// a message, so that a message is a message however it was written.
	noticeShown string
	noticeAt    time.Time
	// readErr is the message the last read of the terminal put up, kept so
	// that a read which now finds nothing wrong can take its own words back
	// without taking a write's answer with them: the answer to an order is
	// posted just before the refresh that follows it, and a read that cleared
	// every message left that answer on screen for a few hundred milliseconds.
	readErr string
	Updated time.Time

	// The menus the bar's buttons open.
	Stops bool
	Sizes bool
	// Recall is the menu of numbers the size field has been set to, beside
	// the field: the bar's own memory, open or not.
	Recall bool

	// Pending is the order waiting for its confirmation, if any: a trade
	// that spends money is not sent on a single click by default.
	Pending    *mt5Pending
	Confirm    bool // ask before the bar sends, on by default; the pill asks in its own way
	ReportOpen bool

	// AccountAt and ConfirmAt are where the pointer has dragged the account
	// panel and the confirmation to, from the place the layout gives them.
	// Both stand over the chart: one is set by reading the candles behind it,
	// the other is answered against them, so both have to be moved aside.
	AccountAt ui.Point
	ConfirmAt ui.Point
	// BarAt is the same for the toolbar itself: the strip floats over the chart
	// and may be dragged off the candles it is read against, and this is how
	// far it has been moved from where the bar puts it. A band is not one of
	// these — it is a row of the page, and a page row that could be dragged
	// would be a page row that lost its edge.
	BarAt ui.Point

	// LiveAsk is the account panel asking whether this real account may be
	// traded. Nothing is written to a real account until that question is
	// answered on a button that carries the account's own number: a terminal
	// has two logins one menu click apart, and the wrong one spends money.
	LiveAsk bool

	// Levels is where each open position's line sits on the chart, as the
	// last frame drew it: the tags are laid out over them.
	Levels []mt5Level

	// Lines is every line the chart lays over the market — where a position was
	// opened, the protective prices the server holds, the lines that close at a
	// price, the entry a pending order would go at — as the last paint left
	// them: where each crosses the pane and where its tag stands (mt5LinePass).
	// Written by the paint, and read by the build that lays the tags out and by
	// the pointer that finds them: one list, because the column the tags stand
	// in is one column.
	Lines []mt5Line

	// OrderLevels is the same for the pending orders drawn on this chart.
	OrderLevels []mt5OrderLevel

	// StopLevels is where each position's protective prices sat on the chart
	// as the last frame drew them, and StopCarry is the one the pointer has
	// taken: it follows the pointer for the drag that took it, and the release
	// that puts it down is what sends it.
	StopLevels []mt5PosStop
	StopCarry  *mt5StopCarry

	// StopLock is the one stop line whose padlock is open, as its tag was
	// last read: a stop at rest is not the pointer's until it has been
	// unlocked, since a press near a line is how the chart is panned and a
	// stop moved by a hand that meant to pan is a stop sent by accident.
	StopLock mt5StopLock

	// StopPad is where that padlock was drawn: the press that opens it is
	// found by that box rather than by the button, which is gone with the
	// pointer the press turns into a button held down (see mt5Pad).
	StopPad mt5Pad

	// HideLines puts everything a position draws on the chart away — where it
	// was opened, the stops it carries, the tags that move them, and the pill
	// itself — so that the candles can be read without a position laid over
	// them. Nothing is hidden from the account: the stops are still held and
	// still checked, and the switch on the bar brings the chart back as it
	// was. A line being drawn is never hidden, since a line the pointer is
	// carrying has to be seen to be put down.
	HideLines bool

	// HoverPill is the position whose pill the pointer is on, and HoverStop
	// the one whose protective tag it is on, 0 for neither. Both are written
	// by the pointer as it moves (mt5UpdateHover): the pill and the tags are
	// laid over the market and let the presses through to it, so no hover
	// reaches them, and the panel is built again as its state is written
	// rather than on every frame. HoverStopWhich is which of the two tags it
	// is on, since a position's stop and its target are two tags apart.
	HoverPill      int64
	HoverStop      int64
	HoverStopWhich int

	// HoverTag is whether the pointer is on any of the module's tag boxes at
	// all — a pill, a stop's tag, a pair's, a reduce line's. What it is for is
	// the holder: a tag is a row that lets the pointer through, so the engine
	// never hovers it, and the hover that says a button is the one the press
	// will go to is the engine's, held by the element the pointer is on. A
	// build under that hand makes the buttons new elements once more, and the
	// hand on one of them is a hand on the nothing the frame left — the hover
	// goes, comes back on the frame after, and goes again (mt5PointerOnTags).
	HoverTag bool

	// HoverButtons is whether the engine's hover is on the row of buttons under
	// a tag. The buttons take the pointer themselves, so once the hand is on
	// one of them the chart hears nothing more of it and HoverTag cannot say:
	// the row it is on is the one thing that does hear, since a hover enters a
	// row and then the button in it (mt5TagButtons).
	HoverButtons bool

	// Place is the line being drawn for a stop the pointer is putting on a
	// position, as the last frame drew it: where it stands, and which of the
	// two it would be at that price. Zero while no line is being drawn, and
	// kept apart from StopLevels — a line being drawn is not yet a stop, and
	// the stop it will become is not yet on the server.
	Place mt5PosStop

	// Line is the stop and target drawn on the chart for the next order,
	// nil when there are none. They are not a drawing: they stand for one
	// order, and they go when it is sent.
	Line *mt5LineOrder

	// PendLine is a line a pending order would be placed at: the draft of a
	// real order, not one yet. It is sent to the server as a limit or a stop
	// order at that price, and from then on it is the terminal's, not this
	// panel's: the 挂单 panel lists it and the chart draws it.
	PendLine *mt5PendLine

	// Reduce is the 持仓管理 panel's own state: the size its manual closes
	// go out with, which positions it may act on, and the lines it holds.
	Reduce mt5ReduceState

	// OrderCarry is a waiting order's protective price in the pointer's hand,
	// and OrderArm the order whose ✕ is waiting for its second press.
	// OrderTagOn is the order whose tag the pointer is on: the ✕ is armed
	// there and gives the arm up when the pointer leaves, so what counts as
	// leaving has to be the tag as it was drawn.
	OrderCarry *mt5OrderStopCarry
	OrderArm   int64
	OrderArmAt time.Time
	OrderTagOn int64
	// The follow is the panel reading the terminal on its own, so that a gain
	// moves as the market does rather than when a button is pressed. It is
	// kept apart from Querying on purpose: a read nobody asked for must not
	// disable the buy and sell buttons the way an asked-for one does.
	followStop  context.CancelFunc
	follow      mt5Reader
	followTerm  string
	followLogin int64
	followGen   int // bumped by every stop, so a read outliving it is dropped
	polling     bool
	// followErr is why the panel's own reading last failed, "" for a read
	// that found everything.
	followErr    string
	seq, applied int64 // reads are numbered, so an older one never lands last

	// bindTried is whether the bar has looked for a terminal to bind since it
	// was opened: the walk over the machine's windows is done once, not on
	// every frame that draws a bar with no terminal in it.
	bindTried bool

	// closedOn is the market the trader shut the bar on, "" for none. Coming
	// back to that chart does not open it again: a bar closed on purpose is
	// not one to keep putting back, and the button is still there.
	closedOn string

	// BarHidden puts the bar away behind a handle in the chart's corner. It
	// is not the bar's off switch: the terminal stays bound, the positions
	// stay read, and the order keeps what was typed in it. It is not a
	// setting either, so it is not written down — a bar opens again with the
	// app, and a handle nobody was told about is a bar nobody can find.
	BarHidden bool

	// Drawn counts the writes to this state, and is what the chart compares to
	// know whether the lines and the tags it painted of the trade are still
	// the trade's. The chart keeps its canvas between frames, so a state that
	// changed without the canvas being told is a line at a price that is no
	// longer held.
	Drawn int64
	// Painted is the write the last frame drew. A frame builds its tags before
	// it paints its lines, so a frame that paints a read the tags were not
	// built from is a frame whose tags are laid out over a chart that had none
	// — and it is the paint that knows, since it is the paint that sees both.
	Painted int64
	// PaintedAt is what the last frame painted, folded into one figure: the
	// prices its tags were laid out at, and which line each of them names. A
	// read of the terminal is not the only thing the tags are built from —
	// where the pointer has carried a line, and where the prices it draws
	// have moved to, are written by the paint itself — so the tags are built
	// again when what the paint wrote is not what the last build read.
	PaintedAt uint64
	// PaintedShape is which tags the last frame laid out, folded apart from
	// where they stood: a tag that appeared or left is one nothing can follow
	// — there is no row to follow it with — while one that merely moved is
	// followed by its pose. A change of this figure is a column built anew
	// even with a hand on the panel, since a tag that was not there a moment
	// ago is not the element that hand is pressing.
	PaintedShape uint64
}

// mt5Pending is an order as the confirmation dialog shows it: everything the
// server will be told, and nothing it will not.
type mt5Pending struct {
	Request mt5trade.Request
	Account mt5trade.Account
	Spec    mt5trade.Spec

	// Note is what the confirmation adds to the order's own rows: how what
	// was drawn or typed became the prices the server is told. "" for an
	// order whose rows say everything.
	Note string
}

var mt5 = struct {
	mu   sync.Mutex
	view mt5TradeState
}{}

// mt5Positions is every open position of the chart's market, oldest ticket
// first. The terminal's own order is not a contract, so the one asked of it
// is sorted here: a list that reorders itself between two refreshes is not
// one a trader can pick from.
func (a *application) mt5Positions() []mt5trade.Position {
	s := a.mt5View()
	out := make([]mt5trade.Position, len(s.Positions))
	copy(out, s.Positions)
	sort.Slice(out, func(i, j int) bool { return out[i].Ticket < out[j].Ticket })
	return out
}

// mt5View is the panel's state. The lock is taken to read the pointer and not
// held after it: every field behind it is written on the main thread — by the
// frame that draws the panel, or by a post that puts a goroutine's answer back
// on it — so a caller must already be there. What this is not is a snapshot:
// handing the pointer to a goroutine hands it a race.
func (a *application) mt5View() *mt5TradeState {
	mt5.mu.Lock()
	defer mt5.mu.Unlock()
	return &mt5.view
}

// repaint asks for a frame. State written off the frame that drew it is not
// on screen until the next one, and on a chart with no ticks coming that can
// be a second away — long enough to look like a button that did nothing.
//
// Every write sets its message and then hands the work over, and the answer
// arrives in a post of its own, which is what asks for the frame it is seen
// on. What the post cannot ask for is the frame before it: "正在平仓…", and
// the buttons that go dead with it, would wait for the server's answer or the
// next tick. That is the one frame this is for.
func (a *application) repaint() { a.post(func() {}) }

// What a box read by the pointer is, when it is a thing laid over the
// market that lets the pointer through to it.
const (
	mt5BoxLine   = iota + 1 // a drawn line's tag
	mt5BoxReduce            // a reduce line's tag
	mt5BoxStop              // a position's stop or target
	mt5BoxPill              // a position's pill
)

// mt5PointerBox is where one of those was laid out, and what it is: the
// pointer is read against these, since an element that lets the pointer
// through is an element the engine never hovers.
type mt5PointerBox struct {
	R      ui.Rect
	Kind   int
	Key    string
	Ticket int64
	Which  int
	// Seq is when it was painted, against the other boxes: two tags of one
	// position step aside from each other by their own reckoning and can
	// still come to stand over one another, and the one the pointer is on is
	// the one drawn last, as it is the one read where they cross.
	Seq int
	// Gen is the build of the overlay that last laid it out: a box the
	// overlay no longer draws keeps the generation it was painted with, and
	// goes at the second build after it.
	Gen int64
}

// ptrInChart says whether the pointer last heard of is inside the chart's own
// box. What is laid over the chart and takes the pointer of its own — a tag's
// ✕, a padlock, a panel's button — is inside it, and the pointer stopped
// being reported to the chart the moment it reached one: the place it is
// still remembered at is the place to judge it by.
func (a *application) ptrInChart() bool {
	return a.ptrX >= 0 && a.ptrY >= 0 && a.ptrX < a.bounds.W && a.ptrY < a.bounds.H
}

// ptrPoint is the pointer in the painter's own coordinates: a painter draws in
// the window's, and the pointer is read in the chart's.
func (a *application) ptrPoint(plot ui.Rect) ui.Point {
	return ui.Point{X: plot.X + a.ptrX, Y: plot.Y + a.ptrY}
}

// mt5PointerIn says whether the pointer the chart last heard from is in b.
// The box is a DIPs box in the window and the pointer is read in the chart,
// so the chart's own place in the window is added to it.
func (a *application) mt5PointerIn(b ui.Rect) bool {
	if !a.ptrIn || b.W <= 0 || b.H <= 0 {
		return false
	}
	x, y := a.ptrX+a.bounds.X, a.ptrY+a.bounds.Y
	return x >= b.X && y >= b.Y && x < b.X+b.W && y < b.Y+b.H
}

// mt5PointerOnBox is mt5PointerIn without the chart's own say on whether the
// pointer is still being reported to it: a pill's buttons take the pointer
// themselves, and the chart stops hearing it the moment the hand is on one.
// A box is judged with a pixel of grace either side, since a hand aims and
// does not measure.
func (a *application) mt5PointerOnBox(b ui.Rect) bool {
	if b.W <= 0 || b.H <= 0 || a.ptrX < 0 || a.ptrY < 0 {
		return false
	}
	x, y := a.ptrX+a.bounds.X, a.ptrY+a.bounds.Y
	return x >= b.X-1 && y >= b.Y-1 && x <= b.X+b.W+1 && y <= b.Y+b.H+1
}

// mt5PillBox is the box the last paint drew for a position's pill.
func (a *application) mt5PillBox(ticket int64) (ui.Rect, bool) {
	for _, b := range a.mt5Boxes {
		if b.Kind == mt5BoxPill && b.Ticket == ticket {
			return b.R, true
		}
	}
	return ui.Rect{}, false
}

// mt5PillLeft is whether the pointer has provably left a position's pill: it
// stands outside the box the last paint drew for it. A pill with no box in the
// column at all answers false — a read that found nothing is a read made
// against a frame that has not painted this pill yet, not a hand that has gone
// (mt5UpdateHover).
func (a *application) mt5PillLeft(ticket int64) bool {
	b, ok := a.mt5PillBox(ticket)
	if !ok {
		return false
	}
	return !a.mt5PointerOnBox(b)
}

// mt5KeepPointerBox records a box as it paints, for the pointer to be read
// against: an element built this frame has no box until the tree is laid
// out, so the box a thing is found by is the one it painted in.
//
// dy is how far the paint's pose moves the element from where the layout put
// it, or nil for one that is not posed. What the engine hands a draw is the
// box as it was laid out, before the pose: a row moved at paint time to follow
// its line paints somewhere its box does not say, and a box recorded as laid
// out would be one the pointer finds at a place the row is not.
func (a *application) mt5KeepPointerBox(bx mt5PointerBox, dy func() float32) func(*ui.Painter, ui.Rect) {
	return func(_ *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		if dy != nil {
			r.Y += dy()
		}
		if a.mt5Boxes == nil {
			a.mt5Boxes = make(map[string]mt5PointerBox, 8)
		}
		bx.R = r
		a.mt5BoxSeq++
		bx.Seq = a.mt5BoxSeq
		bx.Gen = a.mt5BoxGen[bx.Kind]
		a.mt5Boxes[bx.Key] = bx
	}
}

// mt5DropPointerBoxes forgets the boxes of one kind the overlay that lays them
// out no longer paints: the ones it does not lay out this time are ones that
// are gone, and a box left behind is a tag the pointer finds after it has been
// taken off the chart.
//
// Gone is counted in builds, and the count is the one after this. The boxes
// the last build painted are what is on the screen until this one is painted
// over them, and a pointer that moved in between would be one reading a
// picture that is still showing as nothing at all — the tag it is on gone for
// the length of the frame, the hover cleared, the panel built again to clear
// it, and the tag back in the paint it was never missing from.
func (a *application) mt5DropPointerBoxes(kind int) {
	if a.mt5BoxGen == nil {
		a.mt5BoxGen = make(map[int]int64, 4)
	}
	for k, b := range a.mt5Boxes {
		if b.Kind == kind && b.Gen < a.mt5BoxGen[kind] {
			delete(a.mt5Boxes, k)
		}
	}
	a.mt5BoxGen[kind]++
}

// mt5UpdateHover reads the pointer against the boxes painted last, and
// writes what it is over into the trade's state. It runs from the pointer
// itself rather than from a build: the things it reads are laid over the
// market and let the pointer through to it, so the engine never hovers one,
// and the panel is built again as its state is written, not on every frame.
func (a *application) mt5UpdateHover() {
	s := a.mt5View()
	// The pointer moved, so it is a hand reading again rather than one that
	// has just made something: what a press wrote is built, and from here the
	// panel waits for the hand to leave (ptrPanelTouched).
	a.ptrPanelTouched = false
	var line, reduce string
	var pill, stop int64
	var stopWhich int
	onTag := false
	if a.mt5ChartVisible() {
		seen := map[int]int{} // the last one painted of each kind
		for _, b := range a.mt5Boxes {
			if !a.mt5PointerIn(b.R) {
				continue
			}
			onTag = true
			if b.Seq < seen[b.Kind] {
				continue
			}
			seen[b.Kind] = b.Seq
			switch b.Kind {
			case mt5BoxLine:
				line = b.Key
			case mt5BoxReduce:
				reduce = b.Key
			case mt5BoxStop:
				stop, stopWhich = b.Ticket, b.Which
			case mt5BoxPill:
				pill = b.Ticket
			}
		}
	}
	changed := false
	now := time.Now()
	if onTag != s.HoverTag {
		s.HoverTag = onTag
		changed = true
	}
	if s.Line != nil {
		if line != "" {
			if s.Line.TagOn != line || !s.Line.TagHover {
				s.Line.TagOn, s.Line.TagHover = line, true
				changed = true
			}
			s.Line.UnlockAt = now
		} else if s.Line.TagOn != "" {
			s.Line.TagOn, s.Line.TagHover = "", false
			changed = true
		}
		// A lock is not shut by the pointer leaving the tag: unlocking is the
		// first half of a drag, and the walk from the tag down to the line is
		// the second. What shuts it is the clock, and what winds the clock is
		// the pointer still being with the pair — the tag winded just above,
		// a line the pointer is within reach of here (mt5LineLockTouch).
		a.mt5LineLockTouch(s.Line, a.ptrY)
		a.mt5LineLockShut(s.Line)
	}
	if reduce != "" {
		if s.Reduce.Lock.On != reduce || !s.Reduce.Lock.Hover {
			s.Reduce.Lock.On, s.Reduce.Lock.Hover = reduce, true
			changed = true
		}
		if s.Reduce.Lock.holds(reduce) {
			s.Reduce.Lock.At = now
		}
	} else if s.Reduce.Lock.On != "" {
		s.Reduce.Lock.On, s.Reduce.Lock.Hover = "", false
		changed = true
	}
	if stop != s.HoverStop || stopWhich != s.HoverStopWhich {
		s.HoverStop, s.HoverStopWhich = stop, stopWhich
		changed = true
	}
	if stop != 0 && s.StopLock.holds(stop, stopWhich) {
		s.StopLock.Hover = true
		s.StopLock.At = now
	}
	if pill != s.HoverPill {
		// A read that found no pill under the pointer is not the pointer
		// walking off one. The column a read is made against is the last
		// paint's, and the pill it is on may have been laid out again since
		// (mt5DropPointerBoxes) — the read is then a frame behind the hand,
		// not ahead of it. The position is named from here on until the
		// pointer stands outside the box the paint drew for it, or the chart
		// stops hearing the pointer at all: a pill built collapsed under a
		// hand that is on it is one that has to be hunted for again, and one
		// rebuilt open under a hand that has left is one that cannot be
		// clicked away.
		//
		// The column is asked for either way. What the read found nothing of
		// is a box the next paint owes — the hand is held where it is, and
		// the tag it is on is drawn again before the next read is made.
		if pill != 0 || s.HoverPill == 0 || !a.ptrIn || a.mt5PillLeft(s.HoverPill) {
			s.HoverPill = pill
		}
		changed = true
	}
	if changed {
		a.mt5RefreshHover()
	}
	// The pointer has walked off everything the panel is: what it owes has
	// been waiting for the hand to leave, and this is where it leaves.
	if a.mt5BumpHeld != 0 && !a.mt5PointerOnPanel() && !a.mt5PointerOnTags() {
		a.mt5PanelLetGo()
	}
}

// mt5RefreshHover builds the tags again for a change the pointer made. What
// the pointer is on is what the tags say — a pill shows its buttons because
// the pointer is on its row, a lock is drawn open because the pointer is on
// it — and none of it is built into the bar, so the bar is left as it stands:
// a bar built again on every tag the pointer crosses is a bar whose own
// buttons a hand cannot press.
//
// The build is let through where a build asked for by the market is held: what
// is being built is the answer to where the pointer is, and a bump held for
// the pointer being there would hold it for ever.
func (a *application) mt5RefreshHover() {
	a.postBumpMT5Forced(mt5BumpTags)
	if cl := a.mt5BarCell(); cl != nil && cl.chartEl.Valid() {
		cl.chartEl.Repaint()
	}
}

// mt5Client is the client for the terminal the panel is bound to. A client is
// made per call: it holds a connection, and the calls are few, so a shared one
// would only need closing on every terminal change.
//
// The real accounts it may write to are the ones somebody unlocked by name.
// A client made for a demo login is handed the same set and ignores it: only
// an account the server does not call a demo one is ever asked about.
func (a *application) mt5Client() *mt5trade.Client {
	s := a.mt5View()
	return mt5trade.ForLogin(s.Terminal, s.Login).AllowLive(a.mt5Live()).WithAudit(mt5LogWrite)
}

// mt5Live is the unlocked real accounts as the client wants them: keyed by
// mt5trade.AccountKey, so that a login number another broker also hands out
// is a different account here.
func (a *application) mt5Live() map[string]bool {
	if len(a.set.MT5LiveAccounts) == 0 {
		return nil
	}
	out := make(map[string]bool, len(a.set.MT5LiveAccounts))
	for _, key := range a.set.MT5LiveAccounts {
		out[key] = true
	}
	return out
}

// mt5LiveUnlocked is whether this real account was unlocked by name. A demo
// account is never asked: it does not spend anything, and the panel trades it
// without a question.
func (a *application) mt5LiveUnlocked(acct mt5trade.Account) bool {
	if acct.Demo {
		return true
	}
	return a.mt5Live()[mt5trade.AccountKey(acct.Login, acct.Server)]
}

// mt5UnlockLive writes down that a real account may be traded. The account's
// own key is what is written, so the same number on another broker stays
// locked however this one is answered.
func (a *application) mt5UnlockLive(acct mt5trade.Account) {
	key := mt5trade.AccountKey(acct.Login, acct.Server)
	for _, k := range a.set.MT5LiveAccounts {
		if k == key {
			return
		}
	}
	a.set.MT5LiveAccounts = append(a.set.MT5LiveAccounts, key)
	a.save()
}

// mt5LockLive takes the answer back.
func (a *application) mt5LockLive(acct mt5trade.Account) {
	key := mt5trade.AccountKey(acct.Login, acct.Server)
	out := a.set.MT5LiveAccounts[:0]
	for _, k := range a.set.MT5LiveAccounts {
		if k != key {
			out = append(out, k)
		}
	}
	a.set.MT5LiveAccounts = out
	a.save()
}

// mt5AskBeforeSend is whether an order of the bar waits for its confirmation.
// The panel's switch may skip it on a demo account; on a real one it may not:
// that switch is about a panel somebody is learning, and a real order is not
// the place to learn it.
func (a *application) mt5AskBeforeSend() bool {
	s := a.mt5View()
	return s.Confirm || mt5AccountIsReal(s.Account)
}

// mt5TerminalsOf is where the panel's list of terminals comes from. A test
// puts its own there: this machine's terminals are not a fixture, and a test
// that reads them passes or fails with whatever the user happens to have open.
var mt5TerminalsOf = market.MT5Terminals

// mt5Terminals lists this computer's terminals, the demo ones first: a demo
// login trades without a question, and one that is not is picked by hand.
func (a *application) mt5Terminals() []market.MT5Terminal {
	terms := mt5TerminalsOf()
	demo := make([]market.MT5Terminal, 0, len(terms))
	live := make([]market.MT5Terminal, 0, len(terms))
	for _, t := range terms {
		if mt5IsDemoTitle(t.Title) {
			demo = append(demo, t)
		} else {
			live = append(live, t)
		}
	}
	return append(demo, live...)
}

// mt5LoginOf is the account a terminal's title starts with, 0 where it names
// none.
func mt5LoginOf(title string) int64 {
	end := strings.IndexByte(title, ' ')
	if end <= 0 {
		return 0
	}
	n, err := strconv.ParseInt(title[:end], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// mt5IsDemoTitle is whether a terminal's title says it is a demo one.
func mt5IsDemoTitle(title string) bool {
	l := strings.ToLower(title)
	return strings.Contains(l, "demo") || strings.Contains(title, "模拟")
}

// mt5SameTerminal is whether two titles name the same terminal serving the
// same account. The chart the window is showing is not part of that: it moves
// with every symbol clicked in the terminal, and a binding that compared the
// whole title stopped naming its own terminal the first time one was changed.
//
// A window that names no account names no terminal either: two of them would
// otherwise be one account, and the order would go to whichever answered.
func mt5SameTerminal(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	id := market.MT5TitleAccount(a)
	return id != "" && id == market.MT5TitleAccount(b)
}

// mt5FindTerminal is the running terminal a title names, if it is one of the
// running ones: by the whole title where a window has not been touched, and
// by the account otherwise.
func mt5FindTerminal(terms []market.MT5Terminal, title string) (market.MT5Terminal, bool) {
	if title == "" {
		return market.MT5Terminal{}, false
	}
	for _, t := range terms {
		if t.Title == title {
			return t, true
		}
	}
	for _, t := range terms {
		if mt5SameTerminal(t.Title, title) {
			return t, true
		}
	}
	return market.MT5Terminal{}, false
}

// mt5TerminalServing is the running terminal that says it serves acct: the
// login in its title, and the server beside it where two terminals carry the
// same number. "" where no window says it — a title is a caption, and a
// caption is not always written.
func mt5TerminalServing(terms []market.MT5Terminal, acct mt5trade.Account) string {
	found := ""
	server := strings.ToLower(acct.Server)
	for _, t := range terms {
		if acct.Login == 0 || mt5LoginOf(t.Title) != acct.Login {
			continue
		}
		if server != "" && strings.Contains(strings.ToLower(t.Title), server) {
			return t.Title
		}
		if found == "" {
			found = t.Title
		}
	}
	return found
}

// mt5SymbolOf is the terminal's name for the chart's market: "MT5:XAUUSD" is
// "XAUUSD". A chart that is not an MT5 one has no MT5 order to place.
func mt5SymbolOf(chart string) (string, bool) {
	if !market.IsMT5(chart) {
		return "", false
	}
	code := strings.TrimPrefix(chart, market.MT5Prefix)
	if code == "" {
		return "", false
	}
	return code, true
}

// mt5BarCell is the chart the bar stands on: the one it was pinned to, or the
// active one. A pin the layout no longer shows, or one on a chart that is not
// the terminal's market, is no pin: the bar goes where the charts are, since
// a bar nowhere is an order that cannot be placed. A maximized chart hides
// every other, its own pin included.
func (a *application) mt5BarCell() *cell {
	if a.maxed >= 0 {
		return a.activeCell()
	}
	if p := a.mt5Pin; p != nil && slices.Contains(a.cells[:a.shownCells()], p) {
		if _, ok := mt5SymbolOf(p.symbol); ok {
			return p
		}
	}
	return a.activeCell()
}

// mt5BarSymbol is the market of the chart the bar stands on: the one its read,
// its sizing and its order are of. Pinned, that is not the chart being read.
func (a *application) mt5BarSymbol() string { return a.mt5BarCell().symbol }

// mt5PinToggle pins the bar to the chart it is drawn on, or lets it follow the
// active chart again. It runs after the frame, on that chart's cell.
func (a *application) mt5PinToggle() {
	if a.mt5Pin == a.cell {
		a.mt5Pin = nil
		return
	}
	a.mt5Pin = a.cell
}

// toggleMT5Trade shows or hides the panel. It is the one way in and out that
// is not a control of the bar's own — 工具 › MT5 下单 — so it says what it
// changed rather than leaving that to the control, which is drawn elsewhere.
func (a *application) toggleMT5Trade() {
	defer a.publishUI()
	s := a.mt5View()
	if s.On {
		s.On = false
		s.BarHidden = false
		s.Pending = nil
		s.Recall = false
		s.closedOn = a.symbol
		// A bar that is off holds no chart: the pin is what the bar does
		// while it is drawn, and coming back is a fresh start on the chart
		// that is showing.
		a.mt5Pin = nil
		a.stopMT5Follow()
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		a.notify(s.Message, "")
		return
	}
	a.mt5Show()
}

// mt5HideBar puts the bar away behind its handle, which is where it is brought
// back. The order it was typing goes with it as it stands: this is a bar put
// out of sight, not a bar undone. Its menus are shut, since a popover opened
// from a bar that is no longer drawn would hang over nothing.
func (a *application) mt5HideBar() {
	s := a.mt5View()
	s.BarHidden = true
	s.Sizes, s.Stops, s.Recall = false, false, false
}

// mt5UnhideBar brings the bar back as it was left: the handle is the one
// thing that can be done to a hidden bar, and this is what it does.
func (a *application) mt5UnhideBar() { a.mt5View().BarHidden = false }

// mt5Show brings the bar up on the chart that is showing. What it is set to is
// what it was last set to, not what it starts with: the switch, the sizes and
// the terminal are the trader's choices, and opening a bar again does not
// unmake them.
//
// A terminal is bound by the frame that draws the bar rather than here:
// finding one walks the machine's windows, which is not a thing to do in the
// middle of a symbol switch.
func (a *application) mt5Show() {
	s := a.mt5View()
	s.On = true
	s.BarHidden = false
	s.closedOn = ""
	s.Side = mt5trade.Buy
	// The fields start at the numbers last used in them: the bar remembers
	// what it was set to, so a size sent yesterday is the size it opens with.
	for _, p := range mt5Presets {
		if f := p.field(s); *f == "" {
			*f = mt5PresetText(a.mt5Remembered(p)[0])
		}
	}
	s.Confirm = !a.set.MT5SkipConfirm
	// Whether the bar trades where the charts read is settled by the frame
	// that draws it, even where it opens already bound: the terminal may have
	// been chosen in the settings while the bar was shut.
	s.bindTried = false
	if s.Terminal != "" {
		a.refreshMT5()
		a.startMT5Follow()
	}
}

// mt5SwapMarket drops what was read for the chart that has just been left,
// when the chart has moved to another market. A market's rules, its quote and
// the order waiting on a confirmation all belong to that market: carried into
// the next chart they would size and price one trade with another's figures.
// The read that follows puts this market's in place, and mt5WriteBlocked holds
// every send until it lands.
func (a *application) mt5SwapMarket(changed bool) {
	if !changed {
		return
	}
	s := a.mt5View()
	s.Spec = mt5trade.Spec{}
	s.Pending = nil
	s.Orders = nil
	// The panel names a market's book: another market has another one.
	if s.On && s.Terminal != "" {
		a.refreshMT5()
	}
}

// mt5Arrive brings the bar up on a chart opened on a market the terminal
// trades. A trader who opens gold means to trade gold; making them find the
// button for it first is a step that only exists because the bar starts shut.
// Closing the bar leaves it closed for that chart — an arrival is a symbol,
// not every frame.
func (a *application) mt5Arrive() {
	s := a.mt5View()
	if s.On || s.closedOn == a.symbol {
		return
	}
	if _, ok := mt5SymbolOf(a.symbol); !ok {
		return
	}
	a.mt5Show()
}

// mt5BindAuto binds a terminal to a bar that has none: the one the charts are
// read from, or the first demo login. It runs once per opening, so a machine
// with no terminal running is walked over once and not every frame.
//
// An open panel bound elsewhere follows the charts first: the terminal may
// have been chosen in the settings while the panel was shut, and the bar
// prices what the candles show.
func (a *application) mt5BindAuto() {
	s := a.mt5View()
	if !s.On || s.bindTried {
		return
	}
	s.bindTried = true
	if t, ok := mt5FindTerminal(a.mt5Terminals(), a.set.MT5Terminal); ok {
		if !mt5SameTerminal(t.Title, s.Terminal) {
			a.mt5PickTerminal(t.Title, false)
		}
		return
	}
	// The charts name no terminal they can read: one already bound keeps it,
	// even where it has gone away — a choice is not replaced by a bound one
	// nobody made.
	if s.Terminal != "" {
		return
	}
	if title := autoMT5Terminal(a); title != "" {
		// Nobody chose this one, so it is not the choice: the terminal that
		// was picked by hand is still the one to bind when it comes back.
		a.mt5PickTerminal(title, false)
		// A chart on "whichever terminal answers" would read a terminal the
		// panel does not trade with, and the two are one account only while
		// they are one terminal: pinning it to the one just bound is what
		// makes them the same. A chart already naming a terminal is left
		// alone — that is a choice, and one closed for the afternoon is not
		// one to overwrite.
		if a.set.MT5Terminal == "" {
			a.mt5UseTerminal(title)
		}
	}
}

// autoMT5Terminal is the terminal to bind by itself: the one the charts are
// read from, then the one orders last went to where it is still running and
// still a demo login, and the first demo login otherwise.
//
// The chart's comes first because the panel trades where the candles come
// from: a bar priced from one account and sent to another is a trade nobody
// made. A real login is not refused here — it is bound like any other, and
// every write to it still waits for the answer that unlocks it by name. The
// remembered one comes next because two demo terminals on one machine are two
// brokers' accounts: binding whichever is listed first would send an order to
// an account the trader did not choose.
func autoMT5Terminal(a *application) string {
	terms := a.mt5Terminals()
	if t, ok := mt5FindTerminal(terms, a.set.MT5Terminal); ok {
		return t.Title
	}
	if want := a.set.MT5TradeTerminal; want != "" && mt5IsDemoTitle(want) {
		if t, ok := mt5FindTerminal(terms, want); ok {
			return t.Title
		}
	}
	for _, t := range terms {
		if mt5IsDemoTitle(t.Title) {
			return t.Title
		}
	}
	return ""
}

// mt5RememberTerminal keeps the terminal the panel was bound to by hand, so
// that the next run binds the same account. It is written only for a choice
// somebody made: an automatic bind must leave the preference alone, or
// closing a terminal for the afternoon would forget it.
func (a *application) mt5RememberTerminal(title string) {
	if title == "" || mt5SameTerminal(a.set.MT5TradeTerminal, title) {
		return
	}
	a.set.MT5TradeTerminal = title
	a.save()
}

// mt5UseTerminal makes title the terminal both the charts and the panel read
// and trade with: one binding, so that the candles on screen and the account
// the order goes to are the same one.
//
// Only a change of account is acted on. A title whose tail moved is the same
// terminal showing another symbol, and reloading every chart because the
// trader clicked one in MetaTrader would throw away what was read for nothing.
func (a *application) mt5UseTerminal(title string) {
	if title == "" || a.set.MT5Terminal == title {
		return
	}
	same := mt5SameTerminal(a.set.MT5Terminal, title)
	a.set.MT5Terminal = title
	a.save()
	if same {
		return
	}
	// The feed drops what it has: the next request opens the terminal named
	// here, and every chart is read again from it.
	a.mt5.SetTerminal(title)
	if a.reopenMT5 != nil {
		a.reopenMT5()
	}
}

// reopenMT5Charts opens every MT5 chart again, on the terminal the feed is
// bound to now: what was read from another account is not what this one
// quotes, and history already on screen belongs to the terminal that is gone.
func (a *application) reopenMT5Charts() {
	for _, cl := range a.cells {
		if market.IsMT5(cl.symbol) {
			a.on(cl, func() { a.open(cl.symbol, cl.interval) })
		}
	}
}

// mt5FollowChartTerminal binds an open panel to the terminal the charts were
// just pointed at: the panel trades where they read. "" is "whichever
// terminal answers", which is no title to bind — the panel keeps the one it
// has.
func (a *application) mt5FollowChartTerminal() {
	s := a.mt5View()
	if !s.On {
		return
	}
	t, ok := mt5FindTerminal(a.mt5Terminals(), a.set.MT5Terminal)
	if !ok || mt5SameTerminal(t.Title, s.Terminal) {
		return
	}
	a.mt5PickTerminal(t.Title, false)
}

// mt5PickTerminal binds the panel to another terminal. Its login comes from
// the title, and the client refuses any other account: a terminal logged into
// a live account is turned away by the client, not only by this panel.
//
// byHand is whether somebody picked this one. Only then is it remembered: an
// automatic bind that wrote the preference would forget a choice made by hand
// the first afternoon the chosen terminal was closed. Picking one by hand is
// also picking the terminal the charts read from: they are one binding, so
// that the bar cannot price an order from an account it is not sending to.
//
// This is the only way the terminal changes, which is why what was read for
// the last one and the order waiting on a confirmation are dropped here: an
// order made for one account would otherwise be sent to the next.
func (a *application) mt5PickTerminal(title string, byHand bool) {
	s := a.mt5View()
	s.Terminal, s.Login = title, mt5LoginOf(title)
	s.Account, s.Positions, s.Spec = mt5trade.Account{}, nil, mt5trade.Spec{}
	s.Orders = nil
	s.Pending = nil
	s.Message, s.readErr = "", ""
	// The account panel was showing the account that is no longer bound.
	s.Open = false
	if byHand {
		a.mt5RememberTerminal(title)
		a.mt5UseTerminal(title)
	}
	a.stopMT5Follow()
	if title != "" {
		a.refreshMT5()
		a.startMT5Follow()
	}
}

// refreshMT5 reads the account, the market's rules and what is open. It runs
// off the main thread: a terminal that has gone away takes seconds to notice.
//
// It is the read somebody asked for — a button, or a write that has just
// been answered. The panel's own following is startMT5Follow, which reads
// through the same path and is told apart from this one by quiet.
func (a *application) refreshMT5() {
	s := a.mt5View()
	if s.Querying || s.Terminal == "" {
		return
	}
	symbol, ok := mt5SymbolOf(a.mt5BarSymbol())
	if !ok {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	c := a.mt5Client()
	symbolCopy, term := symbol, s.Terminal
	s.Querying = true
	s.seq++
	seq := s.seq
	a.spawn(func() {
		// Querying gates every later refresh, so a panic that left it set
		// would freeze the panel's figures as surely as a hang.
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 refresh", r)
				a.post(func() {
					mt5.mu.Lock()
					s.Querying = false
					s.Message = lang.T("读取 MT5 时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		defer c.Disconnect()

		rd := readMT5(ctx, c, symbolCopy)
		a.post(func() {
			if a.mt5ApplyRead(term, 0, seq, false, rd) {
				a.mt5Relinked()
			}
			a.mt5ReduceTick()
		})
	})
}

// mt5WriteBlocked says why an order may not be sent right now, "" when it
// may. A button that cannot be pressed has to say why, so the reason is kept
// and mt5CanWrite only asks it.
func (a *application) mt5WriteBlocked() string {
	s := a.mt5View()
	switch {
	case s.Writing:
		return lang.T("上一笔交易还没回来")
	case s.Querying:
		return lang.T("正在读取账户")
	case s.Terminal == "":
		return lang.T("未选择终端")
	case !s.Account.Trading || !s.Account.Expert:
		return lang.T("终端不允许交易")
	case !a.mt5LiveUnlocked(s.Account):
		// A real account is let through one at a time, by the answer the
		// account panel asks for. Until then the panel reads it and writes
		// nothing: the numbers are real, and so is being wrong about them.
		return lang.T("实盘账户还没解锁：在「MT5 账户」面板里确认用这个账户交易")
	}
	symbol, ok := mt5SymbolOf(a.mt5BarSymbol())
	if !ok {
		return lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
	}
	if s.Spec.VolumeStep <= 0 {
		return lang.T("还没有读到品种的规则")
	}
	// The rules belong to a market, and a chart that has just opened onto
	// another one still holds the last market's for a moment: a size worked
	// out on the wrong step, spread and stops level is a different trade
	// from the one on screen. Nothing is sent until this market's are read.
	if s.Spec.Symbol != "" && s.Spec.Symbol != symbol {
		return lang.T("正在读这个品种的规则")
	}
	return ""
}

// mt5CanWrite is whether an order may be sent right now.
func (a *application) mt5CanWrite() bool { return a.mt5WriteBlocked() == "" }

// mt5NettingBlock says why an order of side is not the new trade the panel
// shows a size and a risk for, and "" when it is. A netting account holds a
// market one way at a time: a sell while a long stands shrinks it, and one
// bigger than the position turns it round. The stop, the target and the price
// a line was drawn at all describe a new trade, and the position that would
// be shrunk instead is not the one they were worked out for — so the order is
// refused here and sent from the position's own row, where it is a reversal.
func (a *application) mt5NettingBlock(side mt5trade.Side) string {
	s := a.mt5View()
	if s.Account.Hedge {
		return ""
	}
	symbol, ok := mt5SymbolOf(a.mt5BarSymbol())
	if !ok {
		return ""
	}
	for _, p := range s.Positions {
		if p.Symbol != symbol || p.Side == side {
			continue
		}
		return lang.F("净额账户上这笔单会先平掉现有的 %s %s 手（#%d），不是新开仓；要反手请用持仓条的「反手」",
			mt5SideText(p.Side), mt5Num(p.Volume), p.Ticket)
	}
	return ""
}

// mt5Request is the order the bar has typed, as the terminal will be told it.
// It is a market order: the price is the quote's, and the stops are 0 where
// they are left empty. An order that waits is drawn on the chart, which has
// its entry to take the kind and the price from. The size follows the panel's
// mode: the lots typed, what the stop may lose, or the leverage the position
// would run at.
func (a *application) mt5Request(side mt5trade.Side) (mt5trade.Request, error) {
	s := a.mt5View()
	symbol, ok := mt5SymbolOf(a.mt5BarSymbol())
	if !ok {
		return mt5trade.Request{}, errors.New(lang.T("MT5 下单只能在 MetaTrader 5 的品种图上"))
	}
	req := mt5trade.Request{
		Symbol: symbol, Side: side, Kind: mt5trade.Market,
		Comment: "openbar", Magic: mt5Magic,
	}
	sl, err := mt5PriceField(s.SL)
	if err != nil {
		return mt5trade.Request{}, errors.New(lang.T("止损价格无效"))
	}
	tp, err := mt5PriceField(s.TP)
	if err != nil {
		return mt5trade.Request{}, errors.New(lang.T("止盈价格无效"))
	}
	req.SL, req.TP = sl, tp
	vol, err := a.mt5SizeFor(side, req.Price, sl)
	if err != nil {
		return mt5trade.Request{}, err
	}
	req.Volume = vol
	if err := mt5StopsSide(side, mt5OrderRef(s.Spec, side, req.Price), sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	if err := mt5CheckStops(s.Spec, side, req.Price, sl, tp); err != nil {
		return mt5trade.Request{}, err
	}
	return req, nil
}

// mt5VolumeOf reads a typed size in lots and cuts it to the market's step,
// which the server would refuse rather than round. The size it hands back is
// the one the terminal will be given: a panel that writes "0.015 手" on its
// button and sends 0.01 is a panel that lies about the trade it is making.
func mt5VolumeOf(text string, sp mt5trade.Spec, symbol string) (float64, error) {
	vol, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || vol <= 0 {
		return 0, errors.New(lang.T("请填写有效的手数"))
	}
	if sp.VolumeStep <= 0 {
		return vol, nil
	}
	// 0.001 lots on gold is under the minimum the terminal would refuse, and
	// the step is taken off here rather than after the round trip, so that
	// the number the trader is shown is the number that is bought.
	vol, ok := mt5trade.RoundVolume(vol, sp.VolumeStep, sp.MinVolume, sp.MaxVolume)
	if !ok {
		return 0, errors.New(lang.F("手数 %s 不在 %s 的 %s~%s 之内（步长 %s）",
			strings.TrimSpace(text), symbol,
			mt5trade.Num(sp.MinVolume), mt5trade.Num(sp.MaxVolume), mt5trade.Num(sp.VolumeStep)))
	}
	return vol, nil
}

// mt5NameSentSize writes the size that is about to be sent back into the box:
// the market's step may have cut what was typed, and the panel has to name the
// size it is buying rather than the one that was asked for.
func (a *application) mt5NameSentSize(req mt5trade.Request) {
	s := a.mt5View()
	if s.Size != mt5FixedLots {
		return
	}
	if typed, err := strconv.ParseFloat(strings.TrimSpace(s.Volume), 64); err == nil && typed == req.Volume {
		return
	}
	s.Volume = mt5Num(req.Volume)
}

// mt5SizeFor is the lots the next order takes, by the panel's mode: the lots
// typed, what the stop may lose of the balance, or the leverage the position
// would run at. price is a pending order's own price, 0 for a market one,
// which is then measured at the quote it fills at. sl is the stop the order
// carries, which is what a risk is measured against.
func (a *application) mt5SizeFor(side mt5trade.Side, price, sl float64) (float64, error) {
	s := a.mt5View()
	symbol, _ := mt5SymbolOf(a.mt5BarSymbol())
	if s.Size != mt5ByRisk && s.Size != mt5ByLev {
		return mt5VolumeOf(s.Volume, s.Spec, symbol)
	}
	entry := price
	if entry <= 0 {
		entry = s.Spec.Ask
		if side == mt5trade.Sell {
			entry = s.Spec.Bid
		}
	}
	if entry <= 0 {
		return 0, errors.New(lang.T("还没有行情报价，无法计算手数"))
	}
	if s.Size == mt5ByLev {
		lev := mt5SizeNumber(s.Leverage)
		if lev <= 0 {
			return 0, errors.New(lang.T("请填写有效的杠杆倍数"))
		}
		// A market order is measured at the dearer of the two quotes, so that
		// the fill cannot run at more leverage than was asked for.
		at := entry
		if price <= 0 && s.Spec.Ask > at {
			at = s.Spec.Ask
		}
		lots, ok := mt5LeverageLots(s.Spec, s.Account.Equity, lev, at)
		if !ok {
			return 0, errors.New(lang.F("按 %s 倍杠杆算不出 %s 的手数：不足最小手数 %s，或还没读到品种的规则",
				mt5Num(lev), symbol, mt5trade.Num(s.Spec.MinVolume)))
		}
		return lots, nil
	}
	// By risk the stop is what the risk is measured against, so an order
	// without one cannot be sized — and is refused rather than sent bare.
	if sl <= 0 {
		return 0, errors.New(lang.T("风控模式必须先设止损：没有止损就不知道这一单能亏多少"))
	}
	pct := mt5SizeNumber(s.RiskPct)
	if pct <= 0 || pct > 100 {
		return 0, errors.New(lang.T("请填写 0 到 100 之间的风险比例"))
	}
	lots, ok := mt5RiskLots(s.Spec, s.Account.Balance, pct, entry, sl)
	if !ok {
		return 0, errors.New(lang.F("按 %s%% 风险算不出 %s 的手数：不足最小手数 %s，或还没读到品种的规则",
			mt5Num(pct), symbol, mt5trade.Num(s.Spec.MinVolume)))
	}
	return lots, nil
}

// mt5Magic tags this app's orders in the terminal, so the panel can find the
// ones it placed among a broker's others.
const mt5Magic int64 = 20261208

// mt5PriceField reads an optional price: empty is 0, a number is itself.
func mt5PriceField(text string) (float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || v < 0 {
		return 0, errors.New("invalid price")
	}
	return v, nil
}

// mt5OrderRef is the price an order's stops are measured from: its own for a
// pending order, the quote it fills at for a market one.
func mt5OrderRef(sp mt5trade.Spec, side mt5trade.Side, price float64) float64 {
	if price > 0 {
		return price
	}
	if side == mt5trade.Buy {
		return sp.Ask
	}
	return sp.Bid
}

// mt5StopsSide is whether the stops sit on the sides a position of side
// needs, whatever the market's minimum distance is: the target beyond the
// price it is measured from, the stop short of it. A market that asks for no
// minimum distance still refuses a stop on the wrong side, and one at the
// price itself is no stop at all.
func mt5StopsSide(side mt5trade.Side, ref, sl, tp float64) error {
	if ref <= 0 {
		return nil
	}
	dir := direction(side)
	if sl > 0 && (ref-sl)*dir <= 0 {
		return errors.New(lang.T("止损在现价的错误一侧：多单的止损要低于现价，空单的止损要高于现价"))
	}
	if tp > 0 && (tp-ref)*dir <= 0 {
		return errors.New(lang.T("止盈在现价的错误一侧：多单的止盈要高于现价，空单的止盈要低于现价"))
	}
	return nil
}

// mt5CheckStops is the server's minimum distance from the quote to a stop,
// checked here so a trader is told before the server tells them. An order is
// priced on the quote it fills at: the ask for a buy, the bid for a sell.
func mt5CheckStops(sp mt5trade.Spec, side mt5trade.Side, price, sl, tp float64) error {
	if sp.StopsLevel <= 0 {
		return nil
	}
	ref := price
	if ref <= 0 {
		if side == mt5trade.Buy {
			ref = sp.Ask
		} else {
			ref = sp.Bid
		}
	}
	return mt5StopsClearOf(sp, ref, side, sl, tp)
}

// mt5CheckPositionStops is the same distance for a position already held,
// which is marked at the quote it would be closed at: the bid for a long one,
// the ask for a short. A long's stop is reached by the bid falling, so a stop
// measured from the ask would pass here and be refused by the server.
func mt5CheckPositionStops(sp mt5trade.Spec, p mt5trade.Position, sl, tp float64) error {
	if sp.StopsLevel <= 0 {
		return nil
	}
	ref := sp.Bid
	if p.Side == mt5trade.Sell {
		ref = sp.Ask
	}
	if ref <= 0 {
		ref = p.PriceNow
	}
	return mt5StopsClearOf(sp, ref, p.Side, sl, tp)
}

// mt5StopsClearOf is whether sl and tp sit a stops level away from ref, on
// the sides a position of side needs: the target beyond it, the stop short of
// it.
func mt5StopsClearOf(sp mt5trade.Spec, ref float64, side mt5trade.Side, sl, tp float64) error {
	if ref <= 0 {
		// Without a quote there is nothing to measure a stop against, and an
		// order carrying one would reach the server unchecked. Saying so is
		// better than letting it through as if it had been looked at.
		if sl > 0 || tp > 0 {
			return errors.New(lang.T("还没有行情报价，无法判断止损止盈离现价多远"))
		}
		return nil
	}
	// A quote that drifts between this check and the round trip moves the
	// distance the server measures, so the distance asked for here is a shade
	// wider than the market's own: a stop let through at exactly the level is
	// a stop the server may refuse, and the trader has already been told it
	// was fine.
	gap := sp.Points(sp.StopsLevel) * 1.05
	near := func(p float64, name string) error {
		if p <= 0 || sp.Point <= 0 {
			return nil
		}
		d := (p - ref) * direction(side)
		if !(d >= gap) {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", name, sp.StopsLevel))
		}
		return nil
	}
	switch side {
	case mt5trade.Buy:
		if err := near(tp, lang.T("止盈")); err != nil {
			return err
		}
		if sl > 0 && (ref-sl) < gap {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", lang.T("止损"), sp.StopsLevel))
		}
	case mt5trade.Sell:
		if sl > 0 && (sl-ref) < gap {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", lang.T("止损"), sp.StopsLevel))
		}
		if tp > 0 && (ref-tp) < gap {
			return errors.New(lang.F("%s 离现价不足 %d 点，本品种要求至少这么远", lang.T("止盈"), sp.StopsLevel))
		}
	}
	return nil
}

// direction is which way a stop lies from the quote for a side.
func direction(side mt5trade.Side) float64 {
	if side == mt5trade.Buy {
		return 1
	}
	return -1
}

// reviewMT5Entry opens the confirmation for a buy or a sell. With Confirm off
// it goes straight to send, through the same checks. Confirm is the bar's:
// what the bar sends is asked about, and what the pill does is asked about by
// the pill itself (mt5ReduceArm).
func (a *application) reviewMT5Entry(side mt5trade.Side) {
	// The dialog is a window the panel builds: it shows when the panel is
	// built again from this state.
	defer a.publishUI()
	s := a.mt5View()
	if !a.mt5CanWrite() {
		return
	}
	req, err := a.mt5Request(side)
	if err != nil {
		s.Message = mt5ErrorText(err)
		return
	}
	// The figure that made this order is the figure to offer next: the bar
	// writes it down now, while it is known to be the one used.
	a.mt5NameSentSize(req)
	a.mt5RememberSize()
	if why := a.mt5NettingBlock(req.Side); why != "" {
		s.Message = why
		return
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	if !a.mt5AskBeforeSend() {
		a.confirmMT5Trade()
	}
}

// confirmMT5Trade sends the pending order.
func (a *application) confirmMT5Trade() {
	s := a.mt5View()
	if s.Pending == nil {
		return
	}
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		// A confirmation that cannot go out says why and closes: left open
		// over a chart that no longer trades, or an account that has changed
		// under it, it is a dialog nobody can answer and the panel looks
		// stuck. The order it asked about is dropped with it.
		s.Pending, s.Message = nil, blocked
		return
	}
	pend := *s.Pending
	// A dialog outlives the account and the chart it was opened on. The
	// guards below ask whether this order may go out at all; this asks
	// whether it is still the order the dialog is about.
	if why := a.mt5PendingAboutThisMarket(pend); why != "" {
		s.Pending, s.Message = nil, why
		return
	}
	// The order is checked again as it stands now, not as it stood when the
	// dialog opened: what was right for the quote of a minute ago may not be.
	if why := a.mt5PendingStillFits(pend.Request); why != "" {
		s.Pending, s.Message = nil, why
		return
	}
	// A dialog can outlive a position: one closed while it stood open turns
	// this order from a new trade into the thing that shrinks what is left.
	if why := a.mt5NettingBlock(pend.Request.Side); why != "" {
		s.Pending, s.Message = nil, why
		return
	}
	s.Pending = nil
	s.Writing = true
	s.Message = lang.T("正在提交订单…")
	a.repaint()
	a.sendMT5(pend.Request)
}

// mt5PendingAboutThisMarket says why the order a dialog is about no longer
// belongs to what is on screen — another account, another market — and ""
// when it does. A dialog can stand open across a terminal change made in the
// account panel: the order would be sent to the account that is now bound,
// with the figures of the one it was worked out on.
func (a *application) mt5PendingAboutThisMarket(pend mt5Pending) string {
	s := a.mt5View()
	// 0 is an account that had not been read when the order was made: there
	// is nothing to compare, and the write guards below still stand.
	if pend.Account.Login != 0 && s.Account.Login != 0 && pend.Account.Login != s.Account.Login {
		return lang.T("账户已经换了，这张单不再发，请重新下单")
	}
	if symbol, ok := mt5SymbolOf(a.mt5BarSymbol()); !ok || symbol != pend.Request.Symbol {
		return lang.T("图表已经换了品种，这张单不再发")
	}
	return ""
}

// mt5PendingStillFits says why the order a dialog is about no longer holds,
// "" when it does. A dialog can stand open for as long as the trader takes to
// read it, so two things are asked again as they stand now: that the size is
// still on the market's step and inside its limits, and that the stops are
// still the right way round and far enough from the price.
//
// What is not asked again is the money behind it: a size worked out from the
// balance is not recomputed, because the balance moving is not a reason to
// change the order the trader confirmed. The money is the server's to answer
// for, and it answers when the order arrives: a request it will not margin
// comes back refused, and that refusal is what the trader reads.
func (a *application) mt5PendingStillFits(req mt5trade.Request) string {
	s := a.mt5View()
	if req.Volume <= 0 {
		return lang.T("请填写有效的手数")
	}
	if s.Spec.VolumeStep > 0 {
		if _, ok := mt5trade.RoundVolume(req.Volume, s.Spec.VolumeStep, s.Spec.MinVolume, s.Spec.MaxVolume); !ok {
			return lang.F("手数 %s 已经不在 %s 现在允许的范围里，请重新定手数",
				mt5trade.Num(req.Volume), req.Symbol)
		}
	}
	// A pending order stands on its price, and the market moves under it: a
	// buy limit that the price has fallen through is a market order now, and
	// the server refuses it with a code the trader has to decode. The kind
	// the order was drawn as is the thing that has to still hold.
	if req.Kind != mt5trade.Market && req.Price > 0 {
		kind, ok := mt5PendLineKind(s.Spec, req.Side, req.Price)
		if !ok || kind != req.Kind {
			return lang.T("挂单价已经不在现价之外了：这张单不再成立，请重新画线")
		}
		ref := s.Spec.Ask
		if req.Side == mt5trade.Sell {
			ref = s.Spec.Bid
		}
		if gap := s.Spec.Points(s.Spec.StopsLevel); gap > 0 && ref > 0 && math.Abs(req.Price-ref) < gap {
			return lang.F("挂单价离现价太近：本品种要求至少 %d 点", s.Spec.StopsLevel)
		}
	}
	if req.SL <= 0 && req.TP <= 0 {
		return ""
	}
	// Measured from the price the order would fill at, not from the quote:
	// a limit order drawn away from the market carries stops around its own
	// price, and a target below today's bid is not on the wrong side of it.
	ref := req.Price
	if ref <= 0 {
		ref = s.Spec.Bid
		if req.Side == mt5trade.Buy {
			ref = s.Spec.Ask
		}
	}
	if err := mt5StopsSide(req.Side, ref, req.SL, req.TP); err != nil {
		return mt5ErrorText(err)
	}
	if err := mt5CheckStops(s.Spec, req.Side, req.Price, req.SL, req.TP); err != nil {
		return mt5ErrorText(err)
	}
	return ""
}

// sendMT5 places req and, once it is answered, reads the positions back: a
// trade's real proof is the position, not the retcode that says it was taken.
func (a *application) sendMT5(req mt5trade.Request) {
	c := a.mt5Client()
	s := a.mt5View()
	// Read here rather than in the goroutine: the digits belong to the panel's
	// state, and reading it where the main thread is writing it is a race the
	// race detector reports and nobody can debug from a crash log.
	digits := s.Spec.Digits
	// Whatever the last refusal said is about the order that was refused:
	// this is another one, and it answers for itself.
	s.Notice = ""
	a.spawn(func() {
		// The client is this goroutine's alone, and closing it covers the
		// send and the read-back below.
		defer c.Disconnect()
		// A panic here would take the window down with it and leave no
		// trace: the order's outcome is unknown, so say that, and put the
		// panel back in a state that can be used.
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 send", r)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("下单时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res, err := c.Send(ctx, req)
		msg := ""
		unknown := false
		if err != nil {
			msg = mt5ErrorText(err)
			var e *mt5trade.Error
			unknown = errors.As(err, &e) && e.Code == mt5trade.CodeSendUnknown
		} else {
			msg = mt5FillText(req, res, digits)
		}
		a.post(func() {
			mt5.mu.Lock()
			s.Writing = false
			// An outcome nobody knows is the one message that must not be
			// read as a fragment: "下单结果未知（…" cut off at the bracket
			// is a trader who presses the button again, which is the second
			// order beside the first.
			if unknown {
				s.Message, s.Notice = lang.T("结果未知…"), msg
			} else {
				s.Message = msg
			}
			// The lines stood for this one order: once it is filled they are
			// spent, and leaving them would offer to send it a second time.
			// A part fill counts here too: what did not fill is not resting
			// anywhere, so a line left behind would send the whole size again.
			if err == nil {
				s.Line = nil
				s.PendLine = nil
			}
			mt5.mu.Unlock()
		})
		a.refreshMT5()
	})
}

// mt5FillText is what the panel says about an order the server answered: the
// whole of it, or the part it took and the part it did not. A part fill said
// as a plain fill leaves a trader holding a size they did not ask for and
// believing they hold the one they did.
func mt5FillText(req mt5trade.Request, res mt5trade.Result, digits int) string {
	// An order that waits is placed, not filled: the retcode is the same one
	// a market order answers with, and the price the server echoes is nought,
	// since no deal was made. Saying "filled at 0.00" over it is two lies in
	// one sentence.
	if req.Kind != mt5trade.Market {
		return lang.F("已挂单：%s %s %s 手，委托价 %s",
			mt5SideText(req.Side), req.Symbol, mt5Num(req.Volume), mt5PriceText(req.Price, digits))
	}
	if got, part := res.Filled(req.Volume); part {
		return lang.F("部分成交：%s %s %s 手，成交价 %s，还有 %s 手没成交",
			mt5SideText(req.Side), req.Symbol, mt5Num(got),
			mt5PriceText(res.Price, digits), mt5Num(req.Volume-got))
	}
	return lang.F("已成交：%s %s %s 手，成交价 %s",
		mt5SideText(req.Side), req.Symbol, mt5Num(req.Volume), mt5PriceText(res.Price, digits))
}

// mt5WriteSaid puts a write's answer on the panel and lets the next write
// through, on the main thread. Every write path ends here: a message left
// unset, or Writing left set, is a panel that never trades again.
func (a *application) mt5WriteSaid(s *mt5TradeState, msg string) {
	a.post(func() {
		mt5.mu.Lock()
		s.Writing = false
		s.Message = msg
		mt5.mu.Unlock()
	})
}

// closeMT5Position shuts one position at market, the one named by its ticket:
// the server closes the position the request names and no other, so which
// position it is must be settled before the request is made, not by whichever
// the terminal happened to list first.
func (a *application) closeMT5Position(p mt5trade.Position) {
	// Not mt5CanWrite: the caller has just checked it and set Writing, and
	// that check reads Writing as a request in flight. Asking it again here
	// saw its own caller as busy and returned, so the close never went out
	// and Writing was never put back: the panel sat on "closing…" for good.
	if p.Ticket == 0 {
		return
	}
	c := a.mt5Client()
	s := a.mt5View()
	// An account that closes the oldest first would shut another trade for
	// this one, so it is refused here rather than at the server.
	if why := mt5FifoBlock(s, p); why != "" {
		s.Message = why
		return
	}
	digits := s.Spec.Digits
	// The panel's list is the last refresh; an account that closes the oldest
	// first acts on the server's, and a position opened elsewhere since that
	// refresh would be the one it shuts. Read for this write, not for the
	// panel — on a hedging account the panel's list is all there is to go by,
	// and a round trip nobody needs is a round trip that can hang.
	fifo := s.Account.FIFO
	s.Writing = true
	s.Message = lang.T("正在平仓…")
	a.repaint()
	a.spawn(func() {
		// As in sendMT5: a panic must not be the end of the window, and
		// Writing must come back or the panel sits on "closing…" for good.
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 close", r)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("平仓时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer c.Disconnect()
		if fifo {
			// The server shuts its oldest position whatever ticket is named,
			// so the ticket has to be the oldest of its own market as the
			// server lists it now. A read that fails is not a close that may
			// go ahead: it would name a ticket this write cannot vouch for.
			pos, err := c.Positions(ctx, p.Symbol)
			if err != nil {
				a.mt5WriteSaid(s, mt5ErrorText(err))
				return
			}
			if why := mt5FifoHolds(pos, p); why != "" {
				a.mt5WriteSaid(s, why)
				return
			}
		}
		res, err := c.Close(ctx, p, 0)
		var msg string
		got, part := res.Filled(p.Volume)
		switch {
		case err != nil:
			msg = mt5ErrorText(err)
		case part:
			// Said with the size that went: "closed" over half a position
			// is the sentence that makes a trader stop looking at it.
			msg = lang.F("#%d 只平掉了 %s 手，还剩 %s 手", p.Ticket,
				mt5Num(got), mt5Num(p.Volume-got))
		default:
			msg = lang.F("已平仓 #%d，成交价 %s", p.Ticket, mt5PriceText(res.Price, digits))
		}
		a.mt5WriteSaid(s, msg)
		a.refreshMT5()
	})
}

// mt5CancelOrder takes a pending order off the book. Nothing is closed and no
// money moves: an order that has not filled is a request, and this withdraws
// it. One that filled meanwhile comes back as a refusal, which is the answer
// the trader then reads — and the next read puts the position it became on the
// chart.
func (a *application) mt5CancelOrder(o mt5trade.Order) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	if o.Ticket == 0 {
		return
	}
	c := a.mt5Client()
	target := o
	s.Writing = true
	s.Message = lang.F("正在撤单 #%d…", o.Ticket)
	a.repaint()
	a.spawn(func() {
		// As in sendMT5: a panic must not be the end of the window, and
		// Writing must come back or the panel stays shut for good.
		defer func() {
			if r := recover(); r != nil {
				logCrash("mt5 cancel", r)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("撤单时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer c.Disconnect()
		_, err := c.DeleteOrder(ctx, target)
		msg := lang.F("已撤单 #%d", target.Ticket)
		if err != nil {
			msg = mt5ErrorText(err)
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

// mt5SideText is a side in Chinese.
func mt5SideText(side mt5trade.Side) string {
	if side == mt5trade.Sell {
		return lang.T("MT5 卖出")
	}
	return lang.T("MT5 买入")
}

// mt5KindText is an order kind in Chinese.
func mt5KindText(kind mt5trade.Kind) string {
	switch kind {
	case mt5trade.Limit:
		return lang.T("限价")
	case mt5trade.Stop:
		return lang.T("止损单")
	case mt5trade.StopLim:
		return lang.T("止损限价")
	}
	return lang.T("市价")
}

// mt5Num is a volume with its own decimals and no trailing noughts. A size
// that came out of arithmetic can carry the tail a float multiply leaves —
// 7.2700000000000005 — which no broker would take and no trader can read, so
// it is cut at the eighth decimal, far finer than any lot step.
func mt5Num(v float64) string {
	return strconv.FormatFloat(math.Round(v*1e8)/1e8, 'f', -1, 64)
}

// mt5SymbolText is a market as the panel names it: its code, then what it
// is. English takes the name the market's own code is listed under, since a
// broker's descriptions are in one language only.
func mt5SymbolText(code string) string {
	if lang.English() {
		if name := market.MT5Name(code); name != "" && !strings.EqualFold(name, code) {
			return code + " " + name
		}
		return code
	}
	if in, ok := market.InstrumentOf("MT5:" + code); ok && in.Name != "" {
		return code + " " + lang.T(in.Name)
	}
	return code
}

// mt5PriceText is a price at the market's own digits.
func mt5PriceText(v float64, digits int) string {
	if digits < 0 {
		digits = 0
	}
	return strconv.FormatFloat(v, 'f', digits, 64)
}

// mt5Money is an amount in the account's currency.
func mt5Money(v float64, currency string) string {
	return mt5Num2(v) + " " + currency
}

// mt5SignedMoney is a gain or a loss in the account's own currency. The "$"
// the replay bar writes is that account's, not this one's: a broker's account
// is in whatever it is in, and a figure labelled with the wrong unit is worse
// than none.
func mt5SignedMoney(v float64, currency string) string {
	sign := "+"
	if v < 0 {
		sign = "-"
	}
	return sign + mt5Money(math.Abs(v), currency)
}

// mt5Num2 is a money amount with two decimals.
func mt5Num2(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// mt5ErrorText is why a call to the terminal failed, in the panel's language.
// Package mt5trade answers in codes, since it is asked by a panel that speaks
// two languages: this is where a code becomes a sentence.
func mt5ErrorText(err error) string {
	if err == nil {
		return ""
	}
	var rej *mt5trade.ErrRejected
	if errors.As(err, &rej) {
		why := mt5RetcodeText(rej.Retcode)
		if rej.Comment != "" {
			return lang.F("%s（服务器：%s）", why, rej.Comment)
		}
		return why
	}
	var e *mt5trade.Error
	if !errors.As(err, &e) {
		return err.Error() // the terminal's or the pipe's own words
	}
	a := e.Args
	switch e.Code {
	case mt5trade.CodeUnsupported:
		return lang.T("MT5 下单只在 Windows 上可用")
	case mt5trade.CodeNoTerminal:
		return lang.T("MT5 终端没有应答：先在电脑上打开并登录 MetaTrader 5")
	case mt5trade.CodeNoSymbol:
		return lang.T("没有指定交易品种")
	case mt5trade.CodeNoTicket:
		return lang.T("没有持仓的 ticket，无法平仓")
	case mt5trade.CodeNoStopsTicket:
		return lang.T("没有持仓的 ticket，无法设置止损止盈")
	case mt5trade.CodeNoOrderTicket:
		return lang.T("没有挂单的 ticket，无法撤单")
	case mt5trade.CodeWatch:
		return lang.F("%s 无法加入终端的市场报价：%v", argAt(a, 0), e.Cause)
	case mt5trade.CodeSpec:
		return lang.F("%s 的规格读取失败：%v", argAt(a, 0), e.Cause)
	case mt5trade.CodeAccount:
		return lang.F("账户信息读取失败：%v", e.Cause)
	case mt5trade.CodePositions:
		return lang.F("持仓读取失败：%v", e.Cause)
	case mt5trade.CodeOrders:
		return lang.F("挂单读取失败：%v", e.Cause)
	case mt5trade.CodeSend:
		return lang.F("下单请求失败：%v", e.Cause)
	case mt5trade.CodeSendUnknown:
		// Not "failed": the order may be resting on the server already, and a
		// trader told it failed presses the button again, which is the second
		// order beside the first. The positions are where this is answered.
		return lang.F("下单结果未知（%v）：服务器可能已经收到，先看持仓和挂单，不要直接重发", e.Cause)
	case mt5trade.CodeBadSide:
		return lang.F("方向无效：%s", argAt(a, 0))
	case mt5trade.CodeBadKind:
		return lang.F("订单类型无效：%s", argAt(a, 0))
	case mt5trade.CodeBadVolume:
		return lang.F("手数 %s 无效：%s 的最小手数 %s、步长 %s、最大 %s", argAt(a, 0), argAt(a, 1), argAt(a, 2), argAt(a, 3), argAt(a, 4))
	case mt5trade.CodeBadCloseVolume:
		return lang.F("平仓手数无效：%s", argAt(a, 0))
	case mt5trade.CodeLoginMismatch:
		return lang.F("终端现在登录的是账户 %s（%s），不是 %s：拒绝发单", argAt(a, 0), argAt(a, 1), argAt(a, 2))
	case mt5trade.CodeLiveAccount:
		// Not "a live account": a contest one is refused by the same rule,
		// and telling a trader their demo is a live account is the sort of
		// mistake that gets the wrong terminal closed.
		return lang.F("终端登录的实盘账户 %s（%s）还没解锁：先在「MT5 账户」面板确认这个账户", argAt(a, 0), argAt(a, 1))
	case mt5trade.CodeTradeDisabled:
		return lang.F("%s 的服务器禁止交易", argAt(a, 0))
	case mt5trade.CodeBuyOnly:
		return lang.F("%s 只允许买入（服务器限制）", argAt(a, 0))
	case mt5trade.CodeSellOnly:
		return lang.F("%s 只允许卖出（服务器限制）", argAt(a, 0))
	case mt5trade.CodeCloseOnly:
		return lang.F("%s 只允许平仓（服务器限制）", argAt(a, 0))
	case mt5trade.CodeNoQuote:
		return lang.F("%s 没有报价：市场可能已关闭", argAt(a, 0))
	case mt5trade.CodeFrozen:
		// Args: the market's freeze distance, then the distance found.
		return lang.F("价格离现价只有 %s 点，本品种在 %s 点内冻结一切改单和撤单：往远处放",
			argAt(a, 1), argAt(a, 0))
	}
	return err.Error()
}

// argAt is args[i], "" where a code carried fewer than that: a wording must
// never be the reason a panel panics.
func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// mt5RetcodeText is what the trade server's code means, in the words the
// terminal itself would use.
func mt5RetcodeText(code uint32) string {
	switch code {
	case 10004:
		return lang.T("价格已变动（requote），需按新价重报")
	case 10006:
		return lang.T("请求被服务器拒绝")
	case 10007:
		return lang.T("订单已取消")
	case 10008:
		return lang.T("订单已成交")
	case 10009:
		return lang.T("请求已完成")
	case 10010:
		return lang.T("仅部分成交")
	case 10011:
		return lang.T("订单处理出错")
	case 10012:
		return lang.T("请求超时")
	case 10013:
		return lang.T("请求无效")
	case 10014:
		return lang.T("手数无效：不在最小手数与步长之内")
	case 10015:
		return lang.T("请求中的价格无效")
	case 10016:
		return lang.T("止损或止盈价格无效")
	case 10017:
		return lang.T("不允许交易（账户或品种被禁止）")
	case 10018:
		return lang.T("市场已关闭")
	case 10019:
		return lang.T("资金不足")
	case 10020:
		return lang.T("价格已变动")
	case 10021:
		return lang.T("没有可用的报价")
	case 10024:
		return lang.T("下单过多，请稍后")
	case 10025:
		return lang.T("本品种不允许自动交易")
	case 10026:
		return lang.T("服务器已禁用自动交易")
	case 10027:
		return lang.T("终端已禁用自动交易：打开 MetaTrader 5 的「自动交易」按钮")
	case 10028:
		return lang.T("这笔请求正被服务器处理：等几秒再看持仓，不要重复提交")
	case 10029:
		// The freeze distance: the order or the position is inside the band
		// around the price where the market takes no changes at all.
		return lang.T("订单或持仓被冻结：价格离现价太近，本品种在这个距离内不接受改单")
	case 10030:
		return lang.T("不支持的成交方式（filling）：终端与服务器不一致")
	case 10031:
		return lang.T("与服务器没有连接：检查终端是否在线")
	case 10032:
		return lang.T("这个账户只允许实盘操作：模拟账户被服务器拒绝")
	case 10035:
		return lang.T("订单类型或价格无效：服务器不接受这笔单")
	case 10036:
		return lang.T("这笔持仓已经平掉了：刷新后再看")
	case 10038:
		return lang.T("平仓手数无效：与这笔持仓允许的数量不符")
	case 10044:
		return lang.T("这个账户只允许平仓，不允许开新仓")
	case 10045:
		return lang.T("这个账户按最老的持仓先平（FIFO），不能指定这一笔")
	case 10046:
		return lang.T("这个账户不允许对冲：反方向的单会先平掉现有持仓")
	}
	return lang.T("服务器返回未知错误")
}
