package main

import (
	"errors"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/mt5trade"
)

// mt5TestFollowedByAFrame runs move and fails unless it asked the chart for a
// frame. A line is painted into the chart's own canvas, which is kept between
// frames: a move that writes the price and asks for nothing leaves the line
// where the terminal's last read put it, so it steps down the chart once a
// second instead of following the hand.
func mt5TestFollowedByAFrame(t *testing.T, a *application, tt *ui.Tester, what string, move func()) {
	t.Helper()
	state := a.renderState()
	if !state.active {
		t.Fatal("the chart has no canvas to count")
	}
	// The press that took the line asked for a frame of its own, and it may
	// still be on its way: it is drawn first, so that what is counted is the
	// move and nothing else.
	tt.Frame()
	before := state.paints
	move()
	tt.Frame()
	if state.paints == before {
		t.Fatalf("%s: the move asked for no frame (paints stayed at %d)", what, before)
	}
}

// mt5TestOpen shows a chart of an MT5 market with the panel on, without
// reaching a terminal: it is the frame the tests lay out, not a trade.
func mt5TestOpen(t *testing.T) (*application, *ui.Tester) {
	t.Helper()
	return mt5TestOpenIn(t, 1320, 820)
}

// mt5TestOpenIn is the same panel in a window of the size given: the bar is
// read at the room it has, so a test of how it holds its controls needs the
// window that leaves it that much.
func mt5TestOpenIn(t *testing.T, w, h int) (*application, *ui.Tester) {
	t.Helper()
	a := testApp()
	a.open("MT5:XAUUSD", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	tt := newTesterSize(a, w, h, false)
	s := a.mt5View()
	// The panel is one state for the whole process, so what a test left in
	// it reaches the next: a message written under one language is still
	// there under the other, and a pending close is still pending.
	*s = mt5TradeState{Confirm: true}
	s.On = true
	a.publishUI()
	s.Terminal = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	a.publishUI()
	s.Login = 60150934
	a.publishUI()
	s.Account = mt5trade.Account{
		Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true,
		Currency: "USD", Balance: 15156.27, Equity: 15156.27, FreeMargin: 15000,
		Leverage: 500, Trading: true, Expert: true, Hedge: true,
	}
	a.publishUI()
	s.Spec = mt5trade.Spec{
		Symbol: "XAUUSD", Digits: 2, Point: 0.01, MinVolume: 0.01, VolumeStep: 0.01,
		MaxVolume: 80, Bid: 3782.55, Ask: 3782.86, FillingMode: 2, TradeMode: 4,
		// A gold contract is an hundred ounces: a dollar of gold is a
		// hundred dollars to a lot, and a stop's price is worth money.
		TickSize: 0.01, TickValue: 1,
	}
	a.publishUI()
	s.Side, s.Volume, s.Confirm = mt5trade.Buy, "0.01", true
	a.publishUI()
	// This machine's terminals are not a fixture: a test that reads them
	// passes or fails with whatever the user happens to have open, and a
	// panel that binds one would pin the chart to their account. The panel is
	// bound to its own terminal, as a frame that read one would be.
	withMT5Terminals(t, []market.MT5Terminal{{Title: s.Terminal}})
	tt.Frame()
	tt.Frame()
	// The bar reads its account off this machine, and a test spawns no
	// goroutine to answer: the read it started would be one never answered,
	// and every send after it held at "正在读取账户". The figures it would
	// have read are set by hand above, so the read is over as it starts, and
	// the bar has looked for its terminal once already.
	s.Querying = false
	return a, tt
}

// The panel shows on an MT5 chart and its two buttons are there to press.
// mt5TestPositions gives the panel two open positions of the chart's market,
// as a hedging account holds.
func mt5TestPositions(a *application) {
	s := a.mt5View()
	s.Positions = []mt5trade.Position{
		{Ticket: 776215821, Symbol: "XAUUSD", Side: mt5trade.Buy, Volume: 0.44,
			PriceOpen: 54211.65, PriceNow: 47060.10, Profit: 3146.68},
		{Ticket: 765468805, Symbol: "XAUUSD", Side: mt5trade.Sell, Volume: 0.49,
			PriceOpen: 51082.60, PriceNow: 47060.10, Profit: 1971.03},
	}
	a.publishUI()
}

// The bar acts on no position at all: a close and a pair of stops are the
// chart tag's, where the ticket is named and the line is drawn. It used to
// close whichever the terminal listed first.
func TestMT5BarActsOnNoPosition(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestPositions(a)
	tt.Frame()
	tt.Frame()
	for _, gone := range []string{lang.T("MT5 平仓"), lang.T("止损止盈")} {
		if tt.HasText(gone) {
			t.Fatalf("the toolbar still offers %q: a position is acted on from its own tag", gone)
		}
	}
	// What is open is still known from here, on the button that opens the
	// panel which looks after it.
	if !tt.HasText(lang.T("持仓管理")) || !tt.HasText(" 2") {
		t.Fatalf("the toolbar does not say how many are open: %v", tt.Texts())
	}
}

// The bar opens at the quote and nowhere else. No box asks for a kind or a
// price: an order that waits is drawn on the chart, where its entry is the
// price and the side of the quote it stands on is the kind — and a dropdown
// asking for both said less than the entry does, while on a chart of eight its
// price box squeezed the lots to nothing.
func TestMT5BarSendsAtTheQuoteOnly(t *testing.T) {
	a, tt := mt5TestOpen(t)
	tt.Frame()
	tt.Frame()
	for _, gone := range []string{lang.T("订单类型"), lang.T("MT5 委托价格")} {
		if tt.HasText(gone) {
			t.Fatalf("the bar still asks for %q: %v", gone, tt.Texts())
		}
	}
	// And what it sends is a market order: the quote's price, nothing typed.
	if err := tt.Click(lang.T("MT5 买入")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	s := a.mt5View()
	if s.Pending == nil {
		t.Fatalf("the buy did not reach the confirmation: %v", s.Message)
	}
	if p := s.Pending.Request; p.Kind != mt5trade.Market || p.Price != 0 {
		t.Fatalf("the bar sent a %s order at %v, want a market one at the quote", p.Kind, p.Price)
	}
	// The confirmation says what will be filled and at what price, not what
	// kind of order it is: the kind is the bar's alone, and it is always the
	// same one.
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.F("市价（约 %s）", mt5PriceText(a.mt5View().Spec.Ask, a.mt5View().Spec.Digits))) {
		t.Fatalf("the confirmation does not say where the order fills: %v", tt.Texts())
	}
	s.Pending = nil
	a.publishUI()
}

// The account panel is the account and its settings: positions are not
// listed there — they are what the 持仓管理 panel is for, opened from the
// toolbar — so a trader who looks there for a position finds the account
// instead of a second list of the same rows.
func TestMT5AccountPanelShowsNoPositions(t *testing.T) {
	a, tt := mt5TestOpen(t)
	mt5TestPositions(a)
	s := a.mt5View()
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	for _, p := range s.Positions {
		side := lang.T("多")
		if p.Side == mt5trade.Sell {
			side = lang.T("空")
		}
		if tt.HasText(lang.F("#%d %s %s", p.Ticket, p.Symbol, side)) {
			t.Fatalf("the account panel still lists position #%d: %v", p.Ticket, tt.Texts())
		}
	}
	for _, want := range []string{lang.T("终端"), lang.T("下单前二次确认"), lang.F("余额 %s", mt5Money(s.Account.Balance, s.Account.Currency))} {
		if !tt.HasText(want) {
			t.Fatalf("the account panel does not say %q: %v", want, tt.Texts())
		}
	}
}

// Armed looks the same on all three: the ring is the pill's own field, so it
// is one colour rather than the icon's ink — which read as white on two and
// as a black frame on the amber, and made one state look like two.
func TestMT5PillArmedRingIsTheSameColourOnEveryAction(t *testing.T) {
	a, tt, picked := mt5TestStopLines(t)
	hoverPill(t, tt, a)
	tips := map[string]string{
		"close":   lang.F("平仓 #%d", picked.Ticket),
		"reverse": lang.F("反手 #%d：平掉这一仓，反向开同样多", picked.Ticket),
		"half":    lang.F("减半 #%d：平掉一半", picked.Ticket),
	}
	rings := map[string]color.RGBA{}
	for _, kind := range []string{"close", "reverse", "half"} {
		b, ok := tt.Find(tips[kind])
		if !ok {
			t.Fatalf("no %s on the pill: %v", kind, tt.Texts())
		}
		a.mt5ReduceArm(kind, picked, armFromPill)
		tt.Frame()
		tt.Frame()
		// A pixel just inside the edge is the ring: two pixels of it.
		rings[kind] = mt5Pixel(tt, b.X+1, b.Y+b.H/2)
		a.mt5ReduceDisarm()
		tt.Frame()
	}
	close, rev := rings["close"], rings["reverse"]
	half := rings["half"]
	for _, pair := range [][2]color.RGBA{{close, rev}, {close, half}} {
		if x, y := pair[0], pair[1]; x != y {
			t.Fatalf("the armed ring is %v on one action and %v on another", x, y)
		}
	}
}

// The pill's actions stand on a candle, where a tint of the pill's own field
// is a shade too near the candle to read as a target: under the pointer each
// one is the colour itself.
func TestMT5PillActionFillsUnderThePointer(t *testing.T) {
	a, tt, picked := mt5TestStopLines(t)
	_ = a
	hoverPill(t, tt, a)
	half, ok := tt.Find(lang.F("减半 #%d：平掉一半", picked.Ticket))
	if !ok {
		t.Fatalf("the pill offers no half: %v", tt.Texts())
	}
	x, y := half.X+half.W/2, half.Y+half.H-3
	rest := mt5Spread(mt5Pixel(tt, x, y))
	tt.MoveTo(testPoint(x, y))
	tt.Frame()
	tt.Frame()
	hot := mt5Spread(mt5Pixel(tt, x, y))
	if rest > 40 {
		t.Fatalf("at rest the button already reads %d channels apart, not a tint", rest)
	}
	if hot < 90 {
		t.Fatalf("under the pointer the button reads %d channels apart against %d at rest", hot, rest)
	}
	shot(t, tt, "mt5-pill-hover")
	// The same for the ✕, whose mark is drawn white on the red it fills with.
	cl, ok := tt.Find(lang.F("平仓 #%d", picked.Ticket))
	if !ok {
		t.Fatalf("the pill offers no close: %v", tt.Texts())
	}
	cx, cy := cl.X+cl.W/2, cl.Y+cl.H-3
	tt.MoveTo(testPoint(cx, cy))
	tt.Frame()
	tt.Frame()
	if got := mt5Spread(mt5Pixel(tt, cx, cy)); got < 90 {
		t.Fatalf("the close under the pointer reads %d channels apart", got)
	}
	shot(t, tt, "mt5-pill-hover-close")
}

// TestMT5PillActionTurnsItsMarkWithItsFill is the same rule for the pill's
// three actions, whose faces are marks rather than words: a mark takes the
// colour of the text it sits in, so the colour has to be the button's. Drawn
// as the mark's own, with the pointer let through to the button — which is
// how the mark keeps a dead spot out of the middle of a button this small —
// the ✕ kept the red it was drawn in and went red on red the moment the
// button filled.
func TestMT5PillActionTurnsItsMarkWithItsFill(t *testing.T) {
	a, tt, picked := mt5TestStopLines(t)
	hoverPill(t, tt, a)
	cl, ok := tt.Find(lang.F("平仓 #%d", picked.Ticket))
	if !ok {
		t.Fatalf("the pill offers no close: %v", tt.Texts())
	}
	// The pointer on the pill but off the button: the mark is the red of the
	// close on a tint of it, and nothing in the button is white.
	if n := mt5Whites(tt, cl, 5); n > 0 {
		t.Fatalf("%d white pixels in the close with the pointer off it", n)
	}
	// Two points in from the button's edge, off the mark in the middle: the
	// button fills, and the mark has to turn with it.
	tt.MoveTo(testPoint(cl.X+2, cl.Y+cl.H/2))
	tt.Frame()
	tt.Frame()
	if n := mt5Whites(tt, cl, 5); n == 0 {
		t.Fatalf("the close filled under the pointer but its mark did not turn: nothing white in %v", cl)
	}
}

// A pill stands on a line, and where the line fell is the paint's: it is built
// where the last paint left it, and a pill held back is a pill left where its
// line no longer is — the pointer that comes to it lands on a box of the old
// place, and the build that mends it is the build that takes the pill out from
// under the hand. So the tags are not held: what is held is the press, and the
// reads that land under one must leave it alone (ptrDown).
func TestMT5ThePillKeepsItsPressUnderTheReads(t *testing.T) {
	a, tt, picked := mt5TestStopLines(t)
	hoverPill(t, tt, a)
	name := lang.F("平仓 #%d", picked.Ticket)
	if !tt.HasText(name) {
		t.Fatalf("the pill offers no close: %v", tt.Texts())
	}
	// Five seconds of the terminal's own read with the pointer on the pill:
	// the pill stands where the paint put it, and its actions stand with it.
	for i := 0; i < 20; i++ {
		a.post(func() {})
		tt.Frame()
		if !tt.HasText(name) {
			t.Fatalf("frame %d took the pill's close out from under the hand: %v", i, tt.Texts())
		}
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("frame %d lost the pill: %v", i, tt.Texts())
		}
		mid := r.Y + r.H/2
		pill, laid := mt5TestPillY(a, picked.Ticket)
		if !laid {
			t.Fatalf("frame %d has no pill laid out: %+v", i, a.mt5View().Lines)
		}
		if want := a.bounds.Y + pill + 11; math.Abs(float64(mid-want)) > 2 {
			t.Fatalf("frame %d left the pill at %v, and its line is at %v", i, mid, want)
		}
	}
	// And the press still lands on what it aims at.
	click(t, tt, name)
	if got := a.mt5View().Reduce.Armed; got != "close" {
		t.Fatalf("the press on the pill's close landed on nothing: armed %q", got)
	}
}

func TestMT5PillCloseAsksTwice(t *testing.T) {
	a, tt, picked := mt5TestStopLines(t)
	s := a.mt5View()
	s.Confirm = true
	a.publishUI()
	hoverPill(t, tt, a)
	btn, ok := tt.Find(lang.F("平仓 #%d", picked.Ticket))
	if !ok {
		t.Fatalf("the pill offers no close: %v", tt.Texts())
	}
	clickAt(tt, btn)
	if s.Reduce.Armed != "close" || s.Reduce.ArmedTicket != picked.Ticket {
		t.Fatalf("the first press left the close as %q on #%d", s.Reduce.Armed, s.Reduce.ArmedTicket)
	}
	if s.Pending != nil {
		t.Fatal("the close opened the bar's confirmation instead of waiting for a second press")
	}
	if !tt.HasText(lang.F("再点一次：#%d 平仓", picked.Ticket)) {
		t.Fatalf("the armed close does not say what the second press does: %v", tt.Texts())
	}
	shot(t, tt, "mt5-close-armed")
	// The second press sends it down the close path; a write already in
	// flight stops it at the guard, which is enough to see where it went.
	s.Writing = true
	a.publishUI()
	a.mt5ReduceArm("close", picked, armFromPill)
	if s.Reduce.Armed != "" {
		t.Fatal("the second press left the close armed")
	}
	if s.Message != lang.T("上一笔交易还没回来") {
		t.Fatalf("the second press went to %q", s.Message)
	}
}

// The positions are asked of the terminal in whatever order it answers, and
// the list must not reorder itself between two reads.
func TestMT5PositionsAreSortedByTicket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	mt5TestPositions(a)
	got := a.mt5Positions()
	if len(got) != 2 || got[0].Ticket != 765468805 || got[1].Ticket != 776215821 {
		t.Fatalf("positions came back %v, want the lower ticket first", got)
	}
	// The list is a copy: a refresh must not reach into what was handed out.
	got[0].Ticket = 1
	if a.mt5View().Positions[0].Ticket == 1 {
		t.Fatal("the list handed out is the panel's own slice")
	}
}

// A position with no ticket cannot be closed: the server would be told to
// close nothing, or to close one it chose.
func TestMT5CloseRefusesNoTicket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	a.mt5CloseWhole(mt5trade.Position{Symbol: "XAUUSD", Volume: 0.01})
	if s.Writing {
		t.Fatal("a close went ahead without a ticket")
	}
	if s.Message != lang.T("没有持仓的 ticket，无法平仓") {
		t.Fatalf("a close without a ticket said %q", s.Message)
	}
}

// Every failure the terminal can report is worded in both languages: a code
// with no English is an English panel showing Chinese. mt5trade's own test
// keeps the codes free of sentences, this one keeps the wording complete.
func TestMT5EveryFailureSpeaksEnglish(t *testing.T) {
	for _, err := range mt5EveryError() {
		if mt5ErrorText(err) == "" {
			t.Fatalf("%v is worded as nothing", err)
		}
	}
	was := lang.English()
	lang.Set("en")
	defer lang.Set(map[bool]string{true: "en", false: ""}[was])
	for _, err := range mt5EveryError() {
		text := mt5ErrorText(err)
		for _, r := range text {
			if r >= '\u4e00' && r <= '\u9fff' {
				t.Fatalf("an English panel shows Chinese for %v: %q", err, text)
			}
		}
	}
}

// mt5EveryError is one error of every code the terminal answers with.
func mt5EveryError() []error {
	cause := errors.New("pipe closed")
	mk := func(c mt5trade.Code, args ...string) error { return mt5trade.Errf(c, cause, args...) }
	return []error{
		mk(mt5trade.CodeUnsupported),
		mk(mt5trade.CodeNoTerminal),
		mk(mt5trade.CodeNoSymbol),
		mk(mt5trade.CodeNoTicket),
		mk(mt5trade.CodeWatch, "XAUUSD"),
		mk(mt5trade.CodeSpec, "XAUUSD"),
		mk(mt5trade.CodeAccount),
		mk(mt5trade.CodePositions),
		mk(mt5trade.CodeOrders),
		mk(mt5trade.CodeSend),
		mk(mt5trade.CodeBadSide, "hold"),
		mk(mt5trade.CodeBadKind, "straddle"),
		mk(mt5trade.CodeBadVolume, "0.001", "XAUUSD", "0.01", "0.01", "80"),
		mk(mt5trade.CodeBadCloseVolume, "0"),
		mk(mt5trade.CodeLoginMismatch, "60150934", "TradeMaxGlobal-Demo", "50152895"),
		mk(mt5trade.CodeLiveAccount, "50152895", "TradeMaxGlobal-Live"),
		mk(mt5trade.CodeTradeDisabled, "XAUUSD"),
		mk(mt5trade.CodeSellOnly, "XAUUSD"),
		mk(mt5trade.CodeCloseOnly, "XAUUSD"),
		mk(mt5trade.CodeNoQuote, "XAUUSD"),
		&mt5trade.ErrRejected{Retcode: 10019, Comment: "No money"},
		&mt5trade.ErrRejected{Retcode: 10004},
	}
}

func TestMT5BarShowsOnMT5ChartOnly(t *testing.T) {
	a, tt := mt5TestOpen(t)
	if !tt.HasText(lang.T("MT5 买入")) || !tt.HasText(lang.T("MT5 卖出")) {
		t.Fatalf("the MT5 bar's buttons are missing: %v", tt.Texts())
	}
	// An exchange's chart has no MT5 terminal and no MT5 lot size: the bar
	// goes away rather than offering a button that can only fail.
	a.open("BTCUSDT", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	tt.Frame()
	tt.Frame()
	if tt.HasText(lang.T("MT5 买入")) {
		t.Fatal("the MT5 bar stayed on a crypto chart")
	}
}

// A live account is not tradeable here: the buttons are disabled, and the
// panel says why instead of offering a button the client would refuse.
func TestMT5BarRefusesLiveAccount(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Account.Demo = false
	a.publishUI()
	s.Account.Server = "TradeMaxGlobal-Live"
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if a.mt5CanWrite() {
		t.Fatal("a live account was writable")
	}
}

// The confirmation dialog shows what the server will be told, and cancelling
// it sends nothing.
func TestMT5ConfirmShowsTheOrder(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	req, err := a.mt5Request(mt5trade.Buy)
	if err != nil {
		t.Fatal(err)
	}
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(lang.T("确认 MT5 下单")) {
		t.Fatalf("the confirmation did not open: %v", tt.Texts())
	}
	if !tt.HasText("XAUUSD") || !tt.HasText("0.01") {
		t.Fatalf("the confirmation hides the symbol or the lot size: %v", tt.Texts())
	}
	click(t, tt, lang.T("取消"))
	if a.mt5View().Pending != nil {
		t.Fatal("cancelling left the order pending")
	}
}

// The panel speaks English with no Chinese left in it.
func TestMT5BarSpeaksEnglish(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	a := testApp()
	a.open("MT5:XAUUSD", "1h")
	a.loading, a.bars, a.atStart, a.stream = false, fakeBars(300, 3_600_000), true, live
	s := a.mt5View()
	s.On = true
	a.publishUI()
	s.Terminal = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	a.publishUI()
	s.Login = 60150934
	a.publishUI()
	s.Account = mt5trade.Account{Login: 60150934, Server: "TradeMaxGlobal-Demo", Demo: true, Currency: "USD", Balance: 1, Equity: 1, Leverage: 500, Trading: true, Expert: true, Hedge: true}
	a.publishUI()
	s.Spec = mt5trade.Spec{Symbol: "XAUUSD", Digits: 2, Point: 0.01, MinVolume: 0.01, VolumeStep: 0.01, Bid: 1, Ask: 1.01, TradeMode: 4}
	a.publishUI()
	s.Volume = "0.01"
	a.publishUI()
	s.Open = true
	a.publishUI()
	tt := newTester(a, false)
	tt.Frame()
	tt.Frame()
	for _, text := range tt.Texts() {
		if han(text) {
			t.Errorf("English MT5 panel showed Chinese: %q", text)
		}
	}
	// The panel's inputs hold the frame's focus; a later test's click would
	// land in them. Closing the panel and laying the frame out again lets
	// the focus go, as a trader's closing it does.
	s.Open = false
	a.publishUI()
	tt.Frame()
	tt.Frame()
}

// A lot size under the market's minimum, or off its step, is refused here
// rather than by the server after the round trip.
func TestMT5LotSizeFollowsTheMarket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	for _, tc := range []struct {
		volume string
		ok     bool
	}{
		{"0.01", true},
		{"0.10", true},
		{"0.001", false}, // under the minimum
		{"-1", false},
		{"abc", false},
		{"", false},
	} {
		s.Volume = tc.volume
		a.publishUI()
		_, err := a.mt5Request(mt5trade.Buy)
		if got := err == nil; got != tc.ok {
			t.Errorf("volume %q: accepted=%v, want %v (%v)", tc.volume, got, tc.ok, err)
		}
	}
}

// A stop closer than the server allows is caught before sending.
func TestMT5StopsRespectServerDistance(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 100 // 1.00 on gold
	a.publishUI()
	s.Volume = "0.01"
	a.publishUI()
	s.SL = "3782.40" // 0.46 below the ask, inside 1.00
	a.publishUI()
	if _, err := a.mt5Request(mt5trade.Buy); err == nil {
		t.Fatal("a stop inside the server's distance was accepted")
	}
	s.SL = "3770.00" // far enough
	a.publishUI()
	if _, err := a.mt5Request(mt5trade.Buy); err != nil {
		t.Fatalf("a stop at a legal distance was refused: %v", err)
	}
}

// A terminal's title names its account and whether it is a demo one: the
// panel reads both from it, and never trades a live one.
func TestMT5TerminalTitle(t *testing.T) {
	const demo = "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,M5]"
	const live = "50152895 - TradeMaxGlobal-Live - Hedge - TradeMax Global Limited - [BTCUSD,M2]"
	if got := mt5LoginOf(demo); got != 60150934 {
		t.Errorf("demo login = %d", got)
	}
	if got := mt5LoginOf(live); got != 50152895 {
		t.Errorf("live login = %d", got)
	}
	if !mt5IsDemoTitle(demo) {
		t.Error("the demo terminal was not read as a demo one")
	}
	if mt5IsDemoTitle(live) {
		t.Error("the live terminal was read as a demo one")
	}
}

// Only an MT5 chart names an MT5 market.
func TestMT5SymbolOf(t *testing.T) {
	if got, ok := mt5SymbolOf("MT5:XAUUSD"); !ok || got != "XAUUSD" {
		t.Errorf("MT5:XAUUSD -> %q, %v", got, ok)
	}
	for _, chart := range []string{"BTCUSDT", "CME:ES", "HK:0700", "MT5:"} {
		if _, ok := mt5SymbolOf(chart); ok {
			t.Errorf("%s was read as an MT5 market", chart)
		}
	}
}

// TestMT5Shots saves what the panel looks like, for a person to look at,
// when CANDLE_SHOTS names a folder: the bar on a demo account, and the
// confirmation of the order it would send.
func TestMT5Shots(t *testing.T) {
	if os.Getenv("CANDLE_SHOTS") == "" {
		t.Skip("CANDLE_SHOTS names no folder")
	}
	a, tt := mt5TestOpen(t)
	shot(t, tt, "mt5-bar")
	req, err := a.mt5Request(mt5trade.Buy)
	if err != nil {
		t.Fatal(err)
	}
	s := a.mt5View()
	s.Pending = &mt5Pending{Request: req, Account: s.Account, Spec: s.Spec}
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-confirm")
	s.Pending = nil
	a.publishUI()
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-account")

	// Two positions of one market: the toolbar offers no blind close, and the
	// panel lists each by its ticket.
	mt5TestPositions(a)
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-two-bar")
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-two-account")

	// The stops of a position already held: the chart's tags say what each
	// carries, and each has the buttons that draw its own stops.
	s.Pending = nil
	a.publishUI()
	mt5TestStops(a)
	s.Open = true
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-stops-list")

	// The positions on the chart: a line at each entry price, in the colour
	// of its gain, and a tag of its own on each.
	s.Pending, s.Open = nil, false
	a.publishUI()
	mt5TestLevels(a)
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-levels")

	// One of them opened far above the chart: its line is pinned to the edge,
	// and its pill goes with the line — off the chart, so not drawn.
	s.Positions[0].PriceOpen = 95000
	a.publishUI()
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-levels-off")

	// A long box drawn on the chart, with the panel sizing by risk: the box's
	// bar offers the order it stands for, in the lots the risk works out.
	s.Positions = nil
	a.publishUI()
	s.Spec = mt5TestSized()
	a.publishUI()
	s.Account.Balance, s.Account.Equity, s.Account.Leverage = 10000, 10000, 500
	a.publishUI()
	s.Size, s.RiskPct, s.SL, s.Volume = mt5ByRisk, "1", "1990", "0.10"
	a.publishUI()
	a.add(mt5TestBox("long", 1999.00, 2005.00, 1995.00))
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-line-bar")
	a.reviewMT5Line(cloneDrawing(mt5TestBox("long", 1999.00, 2005.00, 1995.00)))
	tt.Frame()
	tt.Frame()
	shot(t, tt, "mt5-line-confirm")
}

// A chart that moves to another market has to forget the last one's rules:
// the panel used to size an order on the market it had left, for as long as
// the read of the new one took, and a size worked out on the wrong step,
// spread and stops level is a different trade from the one on screen.
func TestMT5BoardForgetsTheMarketItLeft(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.On = false // no terminal to go asking while the test runs
	a.publishUI()
	s.Pending = &mt5Pending{Request: mt5trade.Request{Symbol: "XAUUSD"}}
	a.publishUI()
	a.mt5SwapMarket(true)
	if s.Pending != nil {
		t.Fatalf("the order waiting on the market just left is still waiting: %+v", s.Pending)
	}
	if s.Spec.VolumeStep != 0 || s.Spec.Symbol != "" {
		t.Fatalf("the last market's rules were kept: %+v", s.Spec)
	}
	if why := a.mt5WriteBlocked(); why != lang.T("还没有读到品种的规则") {
		t.Fatalf("a send was let through with no rules read: %q", why)
	}
	// A chart reopened on the same market keeps what was read for it.
	s.Spec = mt5trade.Spec{Symbol: "XAUUSD", Point: 0.01, Digits: 2, VolumeStep: 0.01,
		MinVolume: 0.01, MaxVolume: 80}
	a.publishUI()
	a.mt5SwapMarket(false)
	if s.Spec.VolumeStep != 0.01 {
		t.Fatal("reopening the same market dropped its rules")
	}
}

// The answer to a write is the only word of what happened, and the read that
// follows a write used to clear it: "已成交… 成交价 x" was on screen for a few
// hundred milliseconds. A read now speaks only about itself.
func TestMT5AnswerSurvivesTheReadThatFollowsIt(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Message = lang.T("正在平仓…")
	a.publishUI()
	good := mt5Read{Account: s.Account, Spec: s.Spec, Positions: s.Positions}
	a.mt5ApplyRead(s.Terminal, 0, s.applied+1, false, good)
	if s.Message != lang.T("正在平仓…") {
		t.Fatalf("a read that found nothing wrong cleared the answer to a write: %q", s.Message)
	}
	// The read's own complaint still shows, and is taken back when it clears.
	bad := good
	bad.PositionsErr = mt5trade.Errf(mt5trade.CodeNoTerminal, nil)
	a.mt5ApplyRead(s.Terminal, 0, s.applied+1, false, bad)
	if s.Message == lang.T("正在平仓…") || s.Message == "" {
		t.Fatalf("a read that failed said %q", s.Message)
	}
	a.mt5ApplyRead(s.Terminal, 0, s.applied+1, false, good)
	if s.Message != "" {
		t.Fatalf("a read that works now left its own complaint up: %q", s.Message)
	}
}

// A dialog can stand open for as long as the trader takes to read it, and the
// quote moves under it: the order is checked as it stands when it is
// confirmed, not as it stood when it was drawn.
func TestMT5ConfirmationChecksTheOrderItIsAbout(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Spec.StopsLevel = 100
	a.publishUI()
	s.Spec.Bid, s.Spec.Ask = 2000.00, 2000.30
	a.publishUI()
	order := func(sl float64) mt5trade.Request {
		return mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Buy, Kind: mt5trade.Market,
			Volume: 0.01, SL: sl}
	}
	// The price came up under the stop, which is now nearer than the market
	// allows: confirming it would only be refused by the server.
	s.Pending = &mt5Pending{Request: order(1999.80)}
	a.publishUI()
	a.confirmMT5Trade()
	if s.Pending != nil {
		t.Fatal("an order whose stop the market now refuses was sent")
	}
	if s.Writing {
		t.Fatal("a refused confirmation still marked the panel busy")
	}
	if s.Message == "" {
		t.Fatal("the dialog closed without saying why")
	}
	// One that still clears the price is what the terminal is given.
	if why := a.mt5PendingStillFits(order(1998.50)); why != "" {
		t.Fatalf("an order that still fits was refused: %s", why)
	}
}

// A confirmation belongs to the market it was opened on: when the chart moves
// off it, the dialog closes with the reason rather than sitting there
// answering clicks with nothing.
func TestMT5ConfirmationClosesWithTheMarket(t *testing.T) {
	a, _ := mt5TestOpen(t)
	s := a.mt5View()
	s.Pending = &mt5Pending{Request: mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Buy}}
	a.publishUI()
	a.symbol = "BTCUSDT"
	a.confirmMT5Trade()
	if s.Pending != nil {
		t.Fatal("the dialog outlived the market it was opened on")
	}
	if s.Message != lang.T("MT5 下单只能在 MetaTrader 5 的品种图上") {
		t.Fatalf("the dialog closed without saying why: %q", s.Message)
	}
	if s.Writing {
		t.Fatal("a close that could not be sent still marked the panel busy")
	}
}

// The nearest a stop may sit to the quote: the panel asks for a shade more
// than the market's own level, because a quote that drifts between the check
// and the round trip moves the distance the server measures, and a stop let
// through at exactly the level is one the server may refuse.
func TestMT5StopsClearOfAsksForTheMarketDistance(t *testing.T) {
	sp := mt5trade.Spec{Point: 0.01, Digits: 2, StopsLevel: 100, Bid: 2000.00, Ask: 2000.30}
	if err := mt5StopsClearOf(sp, 2000.00, mt5trade.Buy, 1999.00, 0); err == nil {
		t.Fatal("a stop exactly a stops level away was let through")
	}
	if err := mt5StopsClearOf(sp, 2000.00, mt5trade.Buy, 1998.90, 0); err != nil {
		t.Fatalf("a stop clear of the market's level was refused: %v", err)
	}
	if err := mt5StopsClearOf(sp, 2000.00, mt5trade.Sell, 2001.00, 0); err == nil {
		t.Fatal("a short's stop exactly a stops level away was let through")
	}
	if err := mt5StopsClearOf(sp, 2000.00, mt5trade.Sell, 2001.10, 0); err != nil {
		t.Fatalf("a short's stop clear of the market's level was refused: %v", err)
	}
}

// A part fill is said as one, with both sizes: what the server took and what
// it left. Said as a plain fill it reads as the size that was asked for, and
// a trader holding less than they believe they hold is a trader who does not
// know what they are exposed to.
func TestMT5APartFillSaysBothSizes(t *testing.T) {
	part := mt5trade.Result{Retcode: mt5trade.RetcodePartial, Volume: 0.6, Price: 3400}
	said := mt5FillText(mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Buy, Kind: mt5trade.Market, Volume: 1.0}, part, 2)
	if !strings.Contains(said, "部分成交") {
		t.Fatalf("a part fill was said as %q", said)
	}
	if !strings.Contains(said, "0.6") || !strings.Contains(said, "0.4") {
		t.Fatalf("the fill and what it left are not both named: %q", said)
	}
	whole := mt5trade.Result{Retcode: mt5trade.RetcodeDone, Volume: 1.0, Price: 3400}
	if got := mt5FillText(mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Buy, Kind: mt5trade.Market, Volume: 1.0}, whole, 2); strings.Contains(got, "部分") ||
		!strings.Contains(got, "已成交") {
		t.Fatalf("a whole fill was said as %q", got)
	}
}

// A fill that took the whole size leaves nothing behind, so nothing is said
// about a remainder: a part fill reported for a whole one would be the same
// lie from the other side.
func TestMT5AFillThatFilledSaysNoRemainder(t *testing.T) {
	full := mt5trade.Result{Retcode: mt5trade.RetcodePartial, Volume: 1.0, Price: 3400}
	said := mt5FillText(mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Sell, Kind: mt5trade.Market, Volume: 1.0}, full, 2)
	if strings.Contains(said, "还有 0 手") {
		t.Fatalf("a filled size was said to have a remainder: %q", said)
	}
}

// An order that waits is placed, not filled, and the price it carries is the
// one it was drawn at: the server echoes no deal price for it.
func TestMT5APendingOrderSaysPlacedNotFilled(t *testing.T) {
	res := mt5trade.Result{Retcode: mt5trade.RetcodePlaced, Price: 0}
	said := mt5FillText(mt5trade.Request{Symbol: "XAUUSD", Side: mt5trade.Buy, Kind: mt5trade.Limit,
		Volume: 0.2, Price: 3770.00}, res, 2)
	if !strings.Contains(said, "已挂单") || strings.Contains(said, "已成交") {
		t.Fatalf("a pending order was said as %q", said)
	}
	if !strings.Contains(said, "3770.00") || strings.Contains(said, "0.00 ") || strings.Contains(said, "价 0.00") {
		t.Fatalf("a pending order was said at %q", said)
	}
}

// The toolbar has no keys of its own: a key must not put an order on the
// chart, or a line, or a send that no press asked for. Escape is the one key
// the module still hears, and it lets a line go rather than putting one down.
func TestMT5AnswersToNoKey(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	for _, k := range []ui.Key{ui.KeyB, ui.KeyS, ui.KeyL, ui.KeyP, ui.KeyEnter} {
		press(tt, ui.Cmd, k)
		tt.Frame()
		tt.Frame()
		if s.Pending != nil {
			t.Fatalf("Ctrl+%v asked about an order: %+v", k, s.Pending)
		}
		if s.Line != nil || s.PendLine != nil {
			t.Fatalf("Ctrl+%v drew a line: %+v / %+v", k, s.Line, s.PendLine)
		}
		if s.Writing || s.Message != "" {
			t.Fatalf("Ctrl+%v wrote to the panel: writing %v, %q", k, s.Writing, s.Message)
		}
	}
}
