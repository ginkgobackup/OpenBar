//go:build windows && amd64

package market

import (
	"testing"
	"time"

	gomt5 "github.com/mukbeast4/go-mt5"
)

func TestMT5BarsAreUTC(t *testing.T) {
	// The terminal stamps a bar in its server's clock, two hours ahead.
	open := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	rates := []gomt5.Rate{{
		Time: open.Add(2 * time.Hour).Unix(), Open: 2000, High: 2010, Low: 1990, Close: 2005, TickVolume: 12,
	}}
	bars := mt5Bars(rates, 2*time.Hour)
	if len(bars) != 1 {
		t.Fatalf("bars %d", len(bars))
	}
	if want := open.UnixMilli(); bars[0].T != want {
		t.Errorf("open %v, want %v", time.UnixMilli(bars[0].T).UTC(), time.UnixMilli(want).UTC())
	}
	if bars[0].V != 12 {
		t.Errorf("volume %v, want the tick count 12: forex has no real volume", bars[0].V)
	}
}

// TestMT5AsksForAPlot fills a plot of a month's minutes. The terminal answers
// five thousand at most in one request, so a page as long as the plot takes
// several: capped at exactly that, the days before them never come.
func TestMT5AsksForAPlot(t *testing.T) {
	const plot = 5280
	if got := clampMT5Limit(plot); got != plot {
		t.Fatalf("a plot's %d bars are asked for as %d", plot, got)
	}
	// A month of a day's minutes: 1440 of them a day, the market open five.
	if want := 1440 * 26; clampMT5Limit(want) != want {
		t.Fatalf("a month's %d bars are asked for as %d", want, clampMT5Limit(want))
	}
	for _, ask := range []struct{ in, want int }{
		{0, 1}, {-5, 1}, {mt5Most, mt5Most}, {mt5Most + 1, mt5Most},
	} {
		if got := clampMT5Limit(ask.in); got != ask.want {
			t.Errorf("%d bars asked for as %d, want %d", ask.in, got, ask.want)
		}
	}
}

// TestMT5StepsBackOneSpanFromABreak is what a page that came back empty
// steps back to ask from: a market shut through a span is a weekend, and
// the bars before it are one span back. Stepping a month back, as the
// paging once did, left a month of bars out of every page that met a
// break: five breaks in a chart of XAUUSD, five months missing.
func TestMT5StepsBackOneSpanFromABreak(t *testing.T) {
	const (
		size = int64(15 * 60 * 1000) // fifteen minutes
		span = 74                    // the span a short page asks for
	)
	at := time.Date(2026, 11, 8, 22, 59, 0, 0, time.UTC).UnixMilli()
	got := emptySpanBefore(at, span, size)
	// a span of 74 bars of fifteen minutes is 18.5 hours: the Saturday
	// before the Sunday the market opens again
	want := at - (span+1)*size
	if got != want {
		t.Fatalf("from %s stepped back to %s, want %s",
			time.UnixMilli(at).UTC().Format("01-02 15:04"),
			time.UnixMilli(got).UTC().Format("01-02 15:04"),
			time.UnixMilli(want).UTC().Format("01-02 15:04"))
	}
	if d := at - got; d > 48*3_600_000 {
		t.Fatalf("a break stepped back %.1f days: a weekend is two", float64(d)/86_400_000)
	}
	// an hour span, for the days and longer made of hours
	if got := emptySpanBefore(at, 12000, 3_600_000); at-got > 12001*3_600_000 {
		t.Fatalf("an hour span stepped back %.1f days, want 500", float64(at-got)/86_400_000)
	}
}

func TestMT5IsMT5(t *testing.T) {
	for _, id := range []string{"MT5:XAUUSD", "MT5:NAS100", "MT5:0005.HKG"} {
		if !IsMT5(id) {
			t.Errorf("%s is not MT5's", id)
		}
		if !IsListed(id) {
			t.Errorf("%s is not listed", id)
		}
	}
	for _, id := range []string{"MT5:", "XAUUSD", "US:AAPL", "CME:NQ", "SHFE:au"} {
		if IsMT5(id) {
			t.Errorf("%s is MT5's", id)
		}
	}
}

func TestMT5MarketOf(t *testing.T) {
	in, ok := mt5MarketOf("XAUUSD")
	if !ok || in.ID != "MT5:XAUUSD" || in.Tick != 0.01 {
		t.Fatalf("XAUUSD: %+v ok=%v", in, ok)
	}
	if in.Name != "黄金/美元" {
		t.Errorf("name %q", in.Name)
	}
	// A broker's own suffix is not known here: the terminal is asked.
	if _, ok := mt5MarketOf("XAUUSD.a"); ok {
		t.Error("XAUUSD.a should be left to the terminal")
	}
	if in, _ := mt5MarketOf("XAUUSD.a"); in.ID != "MT5:XAUUSD.a" {
		t.Errorf("id %q", in.ID)
	}
}

func TestMT5SearchFindsByCodeAndName(t *testing.T) {
	found := MT5Search("黄金")
	if len(found) == 0 || found[0].ID != "MT5:XAUUSD" {
		t.Fatalf("黄金: %+v", found)
	}
	found = MT5Search("eurusd")
	if len(found) == 0 || found[0].ID != "MT5:EURUSD" {
		t.Fatalf("eurusd: %+v", found)
	}
	if found := MT5Search(""); found != nil {
		t.Errorf("empty query found %d", len(found))
	}
}

// The MT5 heading of the search's sections finds them all, as its name does,
// and a market is found by what it is in English too: gold, nasdaq, dow.
func TestMT5SearchFindsTheWholeSection(t *testing.T) {
	for _, q := range []string{"mt5", "MT5:", "meta", "metatrader"} {
		if got := MT5Search(q); len(got) != len(MT5Markets) {
			t.Errorf("%q found %d of %d", q, len(got), len(MT5Markets))
		}
	}
	for q, want := range map[string]string{
		"gold": "MT5:XAUUSD", "nasdaq": "MT5:NAS100", "dow": "MT5:US30",
		"bitcoin": "MT5:BTCUSD", "hang seng": "MT5:HK50",
	} {
		got := MT5Search(q)
		if len(got) == 0 || got[0].ID != want {
			t.Errorf("%q found %+v, want %s first", q, got, want)
		}
	}
}

// A title names the account before it names the chart: the tail is whatever
// symbol the terminal is showing, and a binding saved from a title has to
// survive the trader clicking another one.
func TestMT5TitleAccountIsTheAccountNotTheChart(t *testing.T) {
	gold := "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [XAUUSD,H1]"
	euro := "60150934 - TradeMaxGlobal-Demo: 模拟账户 - Hedge - TradeMax Global Limited - [EURUSD,M5]"
	if MT5TitleAccount(gold) != MT5TitleAccount(euro) {
		t.Fatalf("two charts of one account are %q and %q",
			MT5TitleAccount(gold), MT5TitleAccount(euro))
	}
	if got, want := MT5TitleAccount(gold), "60150934 trademaxglobal"; got != want {
		t.Fatalf("account %q, want %q", got, want)
	}
	// Another login at the same broker is another account, and another
	// broker's window with the same shape is another one too.
	other := "50152895 - TradeMaxGlobal-Live: 真实账户 - Hedge - TradeMax Global Limited - [XAUUSD,H1]"
	if MT5TitleAccount(other) == MT5TitleAccount(gold) {
		t.Fatal("another account has this account's title")
	}
	// A window that names no account names nobody: two of them must never be
	// read as one, or an order goes to whichever answered.
	if got := MT5TitleAccount("MetaTrader 5"); got != "" {
		t.Fatalf("an unnamed window is %q, want no account at all", got)
	}
}

func TestMT5PipeForPathIsTheTerminals(t *testing.T) {
	// The pipes C:\MetaTrader 5 and the TMGM install answer on, as they
	// exist on this machine: the terminal names its pipe after a hash of
	// its executable's path, and these are the two names it made.
	if got, want := mt5PipeForPath(`C:\MetaTrader 5\terminal64.exe`),
		`\\.\pipe\MT5.Terminal.3C07C3C1160914DC2FFFE1CBF19B88FA29E8B93854C3CCCDE7A3DE327FDDDC85`; got != want {
		t.Errorf("pipe %s, want %s", got, want)
	}
	if got, want := mt5PipeForPath(`C:\Users\tdgol\AppData\Roaming\TMGM MT5 Terminal\terminal64.exe`),
		`\\.\pipe\MT5.Terminal.611CADE5A1286644917797C06778D30C375C195DEEACF4EBA7025ED54281F12C`; got != want {
		t.Errorf("pipe %s, want %s", got, want)
	}
}

// The markets a broker lists beyond the known ones are found by their codes
// and by what the terminal calls them, after the known ones; "mt5" lists
// the known ones only, not a broker's hundreds.
func TestMT5SearchFindsTheTerminalsOwnMarkets(t *testing.T) {
	listed := []MT5Symbol{
		{Code: "0005.HKG", Desc: "HSBC (HK)", Group: `HK Stock\0005.HKG`},
		{Code: "GAUCNH", Desc: "Gold in Grams vs CNH", Group: `Gold in Gram\GAUCNH`},
		{Code: "600000.SS", Desc: "Pudong Development Bank", Group: `A Stock\600000.SS`},
	}
	if got := MT5Search("0005", listed...); len(got) != 1 || got[0].ID != "MT5:0005.HKG" {
		t.Fatalf("0005: %+v", got)
	}
	if got := MT5Search("hsbc", listed...); len(got) != 1 || got[0].Name != "HSBC (HK)" {
		t.Fatalf("hsbc: %+v", got)
	}
	if got := MT5Search("gram", listed...); len(got) != 1 || got[0].Venue != "贵金属" {
		t.Fatalf("gram: %+v", got)
	}
	// A known market first: the gold search is for gold, not for a broker's
	// gold in grams.
	got := MT5Search("gold", listed...)
	if len(got) < 2 || got[0].ID != "MT5:XAUUSD" {
		t.Fatalf("gold: %+v", got)
	}
	if n := len(MT5Search("mt5", listed...)); n != len(MT5Markets) {
		t.Errorf("the heading found %d, want the %d known ones", n, len(MT5Markets))
	}
	// The terminal's own grouping names what kind of market it is.
	for _, c := range []struct{ path, want string }{
		{`HK Stock\0005.HKG`, "港股"},
		{`Forex Major\EURUSD`, "外汇"},
		{`Forex Minor\EURGBP`, "交叉外汇"},
		{`Index\US30`, "指数"},
		{`Gold in Gram\GAUCNH`, "贵金属"},
		{`Altcoins\ADAUSD`, "加密货币"},
	} {
		if got := mt5Group(c.path); got != c.want {
			t.Errorf("%s in %q, want %q", c.path, got, c.want)
		}
	}
}
