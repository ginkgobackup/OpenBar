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
