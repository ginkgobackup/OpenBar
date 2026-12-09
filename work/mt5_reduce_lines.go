package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"time"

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
// A full-close line does more: it hands the server a stop at the same price,
// so the position is closed even while this app is not running, and the local
// watch is only the backstop for the gap between the two. That is why such a
// line can be cancelled and must put the server back as it was — a line
// taken away that left its stop behind would be a stop nobody drew.
//
// A line is one-shot: it closes what it was drawn for and is gone. A close
// that only partly filled leaves a line for what is left, in lots.

// Which protective price a full-close line stands for on the server.
const (
	mt5LineSideNone = iota
	mt5LineSideSL
	mt5LineSideTP
)

// mt5ReduceRetryWait is how long a line that failed to fire is left alone.
// A close that was refused is usually refused for a reason that does not
// change within a second, and asking again every second would bury the panel
// in the same message.
const mt5ReduceRetryWait = 5 * time.Second

// mt5ReduceLinesPath is where the lines are kept between runs, beside the
// settings. A line outlives the window: a stop drawn and left running is
// still a stop when the app is opened again.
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
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var lines []mt5ReduceLine
	if json.Unmarshal(data, &lines) != nil {
		// A file that does not parse is one a crash cut in half before the
		// write that replaced it was put in place: the copy beside it is the
		// last whole one, and losing the lines loses the stops they carry.
		if bak, err := os.ReadFile(file + ".bak"); err == nil && json.Unmarshal(bak, &lines) == nil {
			r.Lines = lines
			a.mt5ReduceLinesSave() // and put the whole one back in place
		}
		return
	}
	r.Lines = lines
}

// mt5ReduceLinesSave writes the lines where a crash cannot leave half a file:
// the whole of it goes beside them first and is put in place in one step, and
// what it replaces is kept as a copy. A file cut off mid-write loads as no
// lines at all — and the stops those lines sent are still held by the server,
// so a trader whose file is gone has lost the way to take them back.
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

// mt5ReduceClientOf is the client for the terminal a line belongs to, which
// is the one it was drawn on rather than whatever the panel is bound to now.
func (a *application) mt5ReduceClientOf(l mt5ReduceLine) *mt5trade.Client {
	term, login := a.mt5ReduceTermOf(l)
	return mt5trade.ForLogin(term, login)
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
// closes the whole position and hands the server a stop at the same price.
func (a *application) mt5ReduceLineStart(ticket int64, isStop bool) {
	s := a.mt5View()
	r := &s.Reduce
	a.mt5ReduceLinesLoad()
	if !a.mt5ChartVisible() || !a.mapReady() {
		s.Message = lang.T("MT5 下单只能在 MetaTrader 5 的品种图上")
		return
	}
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		s.Message = blocked
		return
	}
	p, held := a.mt5ReducePosition(ticket)
	if !held {
		s.Message = lang.T("这个持仓已经不在了")
		return
	}
	if s.StopCarry != nil || (s.Line != nil && (s.Line.Placing || s.Line.Drag != mt5LineDragNone)) {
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
	a.mt5ReduceTouch()
	s.Message = ""
}

// mt5ReduceLineDropCarry lets the line in hand go and does nothing: the
// pointer has it at a price that is not meant, and nothing is watched.
func (a *application) mt5ReduceLineDropCarry() { a.mt5View().Reduce.Carry = nil }

// mt5ReduceStopWhich is which protective price a full-close line stands for:
// a long's stop is under the price and its target over it, a short's the
// other way about.
func mt5ReduceStopWhich(p mt5trade.Position, above bool) int {
	if (p.Side == mt5trade.Buy) == above {
		return mt5LineSideTP
	}
	return mt5LineSideSL
}

// mt5ServerPrice is the price the server must be given for a line drawn
// at price on the chart: a long is closed at the bid the chart draws, a short
// at the ask, so a short's line carries the spread.

// mt5ReduceStopRefusal says why the server would not take this line as a stop,
// "" where it would. sp is the market's own rules, which for a line of a
// market the chart is not showing are not the panel's.
func (a *application) mt5ReduceStopRefusal(sp mt5trade.Spec, p mt5trade.Position, which int, serverPrice float64) string {
	sl, tp := p.SL, p.TP
	if which == mt5LineSideSL {
		sl = serverPrice
	} else {
		tp = serverPrice
	}
	ref := sp.Bid
	if p.Side == mt5trade.Sell {
		ref = sp.Ask
	}
	if ref <= 0 {
		ref = p.PriceNow
	}
	if err := mt5StopsSide(p.Side, ref, sl, tp); err != nil {
		return mt5ErrorText(err)
	}
	if err := mt5CheckPositionStops(sp, p, sl, tp); err != nil {
		return mt5ErrorText(err)
	}
	return ""
}

// mt5ReduceLineCommit puts the line in hand down: a new one is drawn and
// watched, one already on the chart is moved. A full-close line hands the
// server its stop as it lands, and a line put back where it was sends
// nothing.
func (a *application) mt5ReduceLineCommit() {
	s := a.mt5View()
	r := &s.Reduce
	c := r.Carry
	if c == nil {
		return
	}
	r.Carry = nil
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
			if l.IsStop {
				a.mt5ReduceSyncStop(l, p)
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
	if l.IsStop {
		// A full-close line takes the side it stands on: another line of the
		// same position on that side is taken over rather than fought with,
		// and what the server held before either of them is what cancelling
		// the new one puts back.
		which := mt5ReduceStopWhich(p, above)
		keep := r.Lines[:0]
		for _, old := range r.Lines {
			if old.Ticket == l.Ticket && old.IsStop && old.Sent && old.SentWhich == which {
				continue
			}
			keep = append(keep, old)
		}
		r.Lines = keep
		l.PrevSL, l.PrevTP = p.SL, p.TP
		for _, old := range r.Lines {
			if old.Ticket == l.Ticket && old.IsStop && old.Sent {
				// An older line on the other side is still the server's:
				// its own side is left alone, and this line's cancel puts
				// back only what it took.
				if old.SentWhich == mt5LineSideSL {
					l.PrevSL = old.SentSL
				} else {
					l.PrevTP = old.SentTP
				}
			}
		}
	}
	r.Lines = append(r.Lines, l)
	if l.IsStop {
		a.mt5ReduceSyncStop(&r.Lines[len(r.Lines)-1], p)
	}
	a.mt5ReduceLinesSave()
}

// mt5ReduceStopName is what the protective price a full-close line stands for
// is called.
func mt5ReduceStopName(which int) string {
	if which == mt5LineSideSL {
		return mt5StopName(mt5StopSL)
	}
	return mt5StopName(mt5StopTP)
}

// mt5ReduceSyncStop hands the server the stop a full-close line stands for.
// The side the line has left goes back to what it was before this line took
// it. A send that fails leaves the line watching locally, and says plainly
// that whatever the server holds is still in force.
func (a *application) mt5ReduceSyncStop(l *mt5ReduceLine, p mt5trade.Position) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		// The line still watches locally; what the server holds is whatever
		// it held before, and the panel says the hand-over did not happen.
		s.Message = lang.F("这条线先在本地监控：%s", blocked)
		return
	}
	which := mt5ReduceStopWhich(p, l.Above)
	sp := a.mt5ReduceSpecOf(l.Symbol)
	serverPrice := mt5ServerPrice(sp, p, l.Price)
	if why := a.mt5ReduceStopRefusal(sp, p, which, serverPrice); why != "" {
		s.Message = why
		return
	}
	sl, tp := p.SL, p.TP
	if l.Sent && l.SentWhich != which {
		// The line has crossed to the other side: the price it left is put
		// back as it was before this line took it.
		if l.SentWhich == mt5LineSideSL {
			sl = l.PrevSL
		} else {
			tp = l.PrevTP
		}
	}
	if which == mt5LineSideSL {
		sl = serverPrice
	} else {
		tp = serverPrice
	}
	if !l.Sent {
		l.PrevSL, l.PrevTP = p.SL, p.TP
	}
	key, ticket := l.Key, p.Ticket
	target := p
	s.Writing = true
	s.Message = lang.F("正在把 #%d 的%s线交给服务器…", p.Ticket, mt5ReduceStopName(which))
	client := a.mt5ReduceClientOf(*l)
	a.spawn(func() {
		defer func() {
			if rec := recover(); rec != nil {
				logCrash("mt5 reduce line", rec)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("设置止损止盈时出错，详见 crash.log")
					mt5.mu.Unlock()
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer client.Disconnect()
		_, err := client.SetStops(ctx, target, sl, tp)
		a.post(func() {
			mt5.mu.Lock()
			s.Writing = false
			r := &s.Reduce
			line := mt5ReduceLineByKey(r, key)
			switch {
			case err != nil:
				held := line != nil && line.Sent
				if line != nil {
					line.Sent = false
				}
				s.Message = mt5ErrorText(err)
				if held {
					s.Message += lang.T("；服务器上原有的止损止盈仍然生效")
				}
			case line == nil:
				s.Message = lang.T("这条线已经取消了")
			default:
				line.Sent, line.SentWhich, line.SentSL, line.SentTP = true, which, sl, tp
				s.Message = lang.F("已把 #%d 的%s线交给服务器：%s", ticket, mt5ReduceStopName(which),
					mt5PriceText(serverPrice, sp.Digits))
			}
			mt5.mu.Unlock()
			a.mt5ReduceLinesSave()
		})
		a.mt5RefreshPanel()
	})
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

// mt5ReduceLineCancel takes a line off the chart and stops watching it. A
// full-close line that handed the server a stop puts back what the server
// held before it — and says so plainly when that cannot be done, since a stop
// left behind is a stop nobody drew.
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
	a.mt5ReduceTouch()
	a.mt5ReduceLinesSave()
	if !line.Sent {
		s.Message = lang.F("已取消 #%d 的%s线", line.Ticket, mt5ReduceLineName(line))
		return
	}
	p, held := a.mt5ReducePosition(line.Ticket)
	if !held {
		return // the position is gone, and so is whatever the server held for it
	}
	a.mt5ReduceRestoreStops(line, p)
}

// mt5ReducePutBack keeps a line that could not be taken down. The position
// still carries the stop the line sent, and the prices it held before are only
// written on the line: dropped on a failed restore, the server is left with a
// stop that nothing in the app knows how to take back.
func (a *application) mt5ReducePutBack(line mt5ReduceLine, why string) {
	r := &a.mt5View().Reduce
	if mt5ReduceLineByKey(r, line.Key) != nil {
		return
	}
	line.Dead, line.Fired, line.FailedAt = why, true, time.Now().UnixMilli()
	r.Lines = append(r.Lines, line)
	a.mt5ReduceLinesSave()
}

// mt5ReduceRestoreStops puts the server back as it was before a full-close
// line took it over.
func (a *application) mt5ReduceRestoreStops(line mt5ReduceLine, p mt5trade.Position) {
	s := a.mt5View()
	if blocked := a.mt5WriteBlocked(); blocked != "" {
		a.mt5ReducePutBack(line, blocked)
		s.Message = lang.F("#%d 的%s线没能取消（%s），服务器上的止损止盈还在", line.Ticket,
			mt5ReduceLineName(line), blocked)
		return
	}
	target := p
	s.Writing = true
	s.Message = lang.F("正在撤掉 #%d 的%s线…", p.Ticket, mt5ReduceLineName(line))
	client := a.mt5ReduceClientOf(line)
	a.spawn(func() {
		defer func() {
			if rec := recover(); rec != nil {
				logCrash("mt5 reduce line", rec)
				a.post(func() {
					mt5.mu.Lock()
					s.Writing = false
					s.Message = lang.T("设置止损止盈时出错，详见 crash.log")
					mt5.mu.Unlock()
					a.mt5ReducePutBack(line, lang.T("撤掉止损止盈时出错，详见 crash.log"))
				})
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		defer client.Disconnect()
		_, err := client.SetStops(ctx, target, line.PrevSL, line.PrevTP)
		a.post(func() {
			mt5.mu.Lock()
			defer mt5.mu.Unlock()
			s.Writing = false
			if err != nil {
				s.Message = lang.F("线已取消，但 #%d 在服务器上的止损止盈没有撤掉（%s），仍然生效",
					target.Ticket, mt5ErrorText(err))
				return
			}
			s.Message = lang.F("已取消 #%d 的%s线，服务器上的止损止盈已恢复原值", target.Ticket,
				mt5ReduceLineName(line))
		})
		if err != nil {
			// After the message, and outside that lock: putting the line back
			// reads the panel again.
			a.post(func() { a.mt5ReducePutBack(line, mt5ErrorText(err)) })
		}
		a.mt5RefreshPanel()
	})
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

// mt5ReduceLineSize is what a line would close, as text: the whole position,
// a share of it, or so many lots.
func mt5ReduceLineSize(l mt5ReduceLine) string {
	switch {
	case l.IsStop && !l.Remainder:
		return lang.T("全部")
	case l.IsPercent:
		return mt5Num2(l.Volume) + "%"
	}
	return mt5Num(l.Volume) + lang.T("手")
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
		if l.Sent {
			// A stop changed on the server was not drawn here: the line
			// stops claiming it and goes on watching locally.
			if math.Abs(p.SL-l.SentSL) > rd.Spec.Point*0.5 || math.Abs(p.TP-l.SentTP) > rd.Spec.Point*0.5 {
				l.Sent = false
				changed = true
				s.Message = lang.F("#%d 的止损止盈在服务器上被改动了：这条线改为只在本地监控", l.Ticket)
			}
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
	if blocked := mt5ReduceWatchBlocked(acct, term); blocked != "" {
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
	client := mt5trade.ForLogin(term, login)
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
			res, err = client.Close(ctx, target, 50)
		} else {
			res, err = client.ClosePart(ctx, target, vol, 50)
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
				s.Message = lang.F("已平掉 #%d %s 手，成交价 %s", ticket, mt5Num(res.Volume),
					mt5PriceText(res.Price, sp.Digits))
			case res.Volume+1e-9 < vol:
				// Only part of it filled — a full close included, since the
				// server can take a size in pieces. What is left gets a line of
				// its own, in lots, at the same price: the position is still
				// there, smaller, and the line that spoke for it is spent.
				rest := mt5ReduceVolumeRest(sp, vol, res.Volume)
				if rest <= 0 {
					mt5ReduceDrop(r, key)
					s.Message = lang.F("已平掉 #%d %s 手，成交价 %s", ticket, mt5Num(res.Volume),
						mt5PriceText(res.Price, sp.Digits))
					break
				}
				line.Volume, line.IsPercent, line.Remainder = rest, false, true
				line.Fired = false
				line.Armed, line.Extreme, line.BarT = false, 0, 0
				s.Message = lang.F("#%d 只成交了 %s 手：剩下 %s 手留了一条余量线", ticket,
					mt5Num(res.Volume), mt5Num(rest))
			default:
				mt5ReduceDrop(r, key)
				s.Message = lang.F("%s线触发：已平掉 #%d %s 手，成交价 %s", mt5ReduceLineName(l), ticket,
					mt5Num(res.Volume), mt5PriceText(res.Price, sp.Digits))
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
	a.refreshMT5(true)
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

// mt5ReduceLineInput takes the pointer for the lines, before the drawings and
// before the chart pans: a press within reach of a line takes it, and from
// then on it follows the pointer with no button held until the next press puts
// it down. It reports whether it took the event.
func (a *application) mt5ReduceLineInput(ev ui.InputEvent, inPlot bool) bool {
	s := a.mt5View()
	r := &s.Reduce
	if !a.mt5ChartVisible() || !a.mapReady() {
		return false
	}
	c := r.Carry
	if c == nil && ev.Kind != ui.InputPointerDown {
		return false
	}
	// One line in one hand: a position's own stop or the pair drawn for the
	// next order is not taken while this one is carried, and this one is not
	// taken while either of those is.
	if s.StopCarry != nil || (s.Line != nil && (s.Line.Placing || s.Line.Drag != mt5LineDragNone)) {
		return false
	}
	m := a.mapper()
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 || !inPlot {
			return false
		}
		if c != nil {
			a.mt5ReduceLineCommit()
			return true
		}
		code, _ := mt5SymbolOf(a.symbol)
		for i := range r.Lines {
			l := &r.Lines[i]
			if l.Symbol != code {
				continue
			}
			// A line whose price has left the pane is drawn pinned to the
			// edge it left by, and it is taken where it is drawn.
			yy := max(float32(0), min(m.y(l.Price), a.plotH))
			if math.Abs(float64(yy-ev.Y)) <= hitTolerance {
				r.Carry = &mt5ReduceCarry{
					Key: l.Key, Ticket: l.Ticket, Symbol: l.Symbol, Price: l.Price,
					From: l.Price, IsStop: l.IsStop, Volume: l.Volume, IsPercent: l.IsPercent,
				}
				a.mt5ReduceTouch()
				return true
			}
		}
		return false
	case ui.InputPointerMove:
		if c == nil {
			return false
		}
		yy := max(float32(0), min(ev.Y, a.plotH))
		if price := mt5LinePrice(s.Spec, m.sc.at(yy, m.ax)); price > 0 {
			c.Price = price
		}
		return true
	case ui.InputPointerUp:
		// The press that took the line is over; the line stays with the
		// pointer until the next press puts it down.
		return c != nil
	}
	return false
}

// drawMT5ReduceLines paints the lines across the plot, in the frame and with
// the price->pixel map the candles are drawn with, so zooming or panning can
// never pull a line off its price. A line whose price has left the pane is
// pinned to the edge it left by, so that it can still be found and carried
// back.
func (a *application) drawMT5ReduceLines(p *ui.Painter, plot ui.Rect, y func(float64) float32, k palette) {
	s := a.mt5View()
	r := &s.Reduce
	if !a.mt5ChartVisible() {
		return
	}
	code, _ := mt5SymbolOf(a.symbol)
	above, below := 0, 0
	paint := func(price float64, col ui.Color, carried bool, yy *float32, off *int) {
		v := y(price)
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return
		}
		pattern := "dashed"
		if carried {
			pattern = "solid" // the line in hand is not one of the lines at rest
		}
		switch {
		case v < plot.Y:
			*off = -1
			edge := plot.Y + 2 + float32(above)*4
			above++
			dash(p, plot.X, edge, plot.X+plot.W, edge, 1, col, pattern)
			mt5EdgeTag(p, plot, edge, mt5PriceText(price, s.Spec.Digits), col, k)
			v = edge
		case v > plot.Y+plot.H:
			*off = 1
			edge := plot.Y + plot.H - 2 - float32(below)*4
			below++
			dash(p, plot.X, edge, plot.X+plot.W, edge, 1, col, pattern)
			mt5EdgeTag(p, plot, edge, mt5PriceText(price, s.Spec.Digits), col, k)
			v = edge
		default:
			*off = 0
			dash(p, plot.X, v, plot.X+plot.W, v, 1, col, pattern)
		}
		*yy = max(float32(48), min(v-a.bounds.Y-11, a.plotH-230))
	}
	for i := range r.Lines {
		l := &r.Lines[i]
		if l.Symbol != code {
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
	}
}

// mt5ReduceLinesOverlay is what each line says and what can be done with it:
// which position it closes, how much of it, at what price — and the two
// things a line can be given, to cancel it and to make it wait for a bar to
// close. The text lets the pointer through, so that a press on it is a press
// on the line under it; the buttons sit under the text, clear of the line, so
// that they never stand between the pointer and the line it wants.
func (a *application) mt5ReduceLinesOverlay(c *ui.Context, t *ui.Theme, k palette) {
	if !a.mt5ChartVisible() {
		return
	}
	s := a.mt5View()
	r := &s.Reduce
	code, _ := mt5SymbolOf(a.symbol)
	used := append([]float32{}, s.TagYs...)
	place := func(y float32) float32 {
		for _, previous := range used {
			if math.Abs(float64(y-previous)) < 25 {
				y = previous + 26
			}
		}
		used = append(used, y)
		return y
	}
	tag := func(key string, y float32, col ui.Color, tip string, texts ...string) {
		ui.Row(c.Key(key)).Absolute().Right(axisW+8).Top(place(y)).Gap(6).AlignItems(ui.Center).
			Padding(3, 6).Radius(4).Background(k.field).Border(1, col.Alpha(0.7)).
			IgnoreInput(true).Label(tip).Children(func() {
			for i, text := range texts {
				if text == "" {
					continue
				}
				ink := t.Text
				if i > 0 {
					ink = col
				}
				fixedText(c, ui.Span{Text: text, Size: 11, Weight: 400, Color: ink, Features: "tnum"})
			}
		})
	}
	row := func(key string, y float32, col ui.Color, l mt5ReduceLine, carried bool, hint string) {
		ui.Row(c.Key(key + "-btns")).Absolute().Right(axisW + 8).Top(place(y)).Gap(4).AlignItems(ui.Center).
			Children(func() {
				if carried {
					fixedText(c, ui.Span{Text: hint, Size: 11, Weight: 600, Color: col})
					no := ui.ButtonBase(c.Key(key+"-drop")).Height(20).PaddingX(6).Shrink(0).Center().Radius(4).
						Cursor(ui.CursorPointer).Label(lang.T("取消画线")).Border(1, k.line)
					if no.Hovered() {
						no.Background(k.hover)
					}
					if no.Children(func() {
						fixedText(c, ui.Span{Text: lang.T("取消画线"), Size: 10.5, Weight: 600, Color: t.Text})
					}).Clicked() {
						a.afterBuild(a.mt5ReduceLineDropCarry)
					}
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
				w := ui.ButtonBase(c.Key(key+"-close")).Height(20).PaddingX(6).Shrink(0).Center().Radius(4).
					Cursor(ui.CursorPointer).Label(lang.T("收盘后平")).Border(1, waitCol.Alpha(0.45)).
					Tooltip(lang.T("收盘后平仓：K 线收盘越过这条线才确认，之后触及该 K 线的极值即平；关掉则触线即平"))
				if w.Hovered() {
					w.Background(k.hover)
				}
				if w.Children(func() {
					fixedText(c, ui.Span{Text: lang.T("收盘后平"), Size: 10.5, Weight: 600, Color: waitCol})
					ui.Icon(c, icon).Size(10.5, 10.5).TextColor(waitCol)
				}).Clicked() {
					picked := l.Key
					a.afterBuild(func() { a.mt5ReduceLineToggleClose(picked) })
				}
				no := ui.ButtonBase(c.Key(key+"-cancel")).Height(20).PaddingX(6).Shrink(0).Center().Radius(4).
					Cursor(ui.CursorPointer).Label(lang.T("取消这条线")).Border(1, k.line).
					Tooltip(lang.T("取消这条线：不再监控；全平线还会把服务器上的止损止盈恢复原值"))
				if no.Hovered() {
					no.Background(k.hover)
				}
				if no.Children(func() {
					fixedText(c, ui.Span{Text: lang.T("取消"), Size: 10.5, Weight: 600, Color: t.Text})
				}).Clicked() {
					picked := l.Key
					a.afterBuild(func() { a.mt5ReduceLineCancel(picked) })
				}
			})
	}
	for i := range r.Lines {
		l := r.Lines[i]
		if l.Symbol != code {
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
		text := lang.F("%s #%d %s", mt5ReduceLineName(l), l.Ticket, mt5PriceText(price, s.Spec.Digits))
		extra := mt5ReduceLineSize(l)
		if l.Dead != "" {
			extra = lang.T("不会触发")
		} else if l.Armed {
			extra = lang.F("已确认，等 %s", mt5PriceText(l.Extreme, s.Spec.Digits))
		}
		tip := lang.T("点一下跟随鼠标，再点一下放下")
		hint := ""
		if carried {
			hint = lang.T("再点一下放下")
		}
		tag(l.Key, l.Y, col, tip, text, extra)
		row(l.Key, l.Y+24, col, l, carried, hint)
	}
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
			size = lang.T("全部")
		}
		tag("mt5-reduce-carry", r.CarryY, col, lang.T("点一下图表，把这条线放下"),
			lang.F("%s #%d %s", name, c.Ticket, mt5PriceText(c.Price, s.Spec.Digits)), size)
		row("mt5-reduce-carry", r.CarryY+24, col, mt5ReduceLine{Key: "mt5-reduce-carry"}, true,
			lang.T("再点一下放下"))
	}
}
