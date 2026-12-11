package main

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"candle/market"
)

// askedFeed records the pages it is asked for and answers none of them: a
// page that failed is asked for again, so a request shows itself without
// leaving bars behind.
type askedFeed struct {
	mu   sync.Mutex
	asks []int
}

func (f *askedFeed) Klines(_ context.Context, _, _ string, _ int64, limit int) ([]market.Bar, error) {
	f.mu.Lock()
	f.asks = append(f.asks, limit)
	f.mu.Unlock()
	return nil, errors.New("asked, not answered")
}

func (f *askedFeed) Stream(context.Context, string, string, func(market.Bar, bool, int64)) error {
	return errors.New("asked, not answered")
}

func (f *askedFeed) Symbols(context.Context, ...string) ([]market.Symbol, error) {
	return nil, errors.New("asked, not answered")
}

func (f *askedFeed) Watch(context.Context, []string, func(market.Ticker)) error {
	return errors.New("asked, not answered")
}

func (f *askedFeed) Tickers(context.Context) ([]market.Ticker, error) {
	return nil, errors.New("asked, not answered")
}

func (f *askedFeed) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asks)
}

// pageFeed answers from a long run of hourly bars a page at a time, as a
// feed with more history than one answer holds does, and holds the stream
// open until the chart stops it.
type pageFeed struct {
	mu   sync.Mutex
	asks []int
	bars []market.Bar
	max  int // the most one answer holds
}

func (f *pageFeed) Klines(_ context.Context, _, _ string, end int64, limit int) ([]market.Bar, error) {
	f.mu.Lock()
	f.asks = append(f.asks, limit)
	f.mu.Unlock()
	all := f.bars
	if end > 0 {
		n := 0
		for n < len(all) && all[n].T <= end {
			n++
		}
		all = all[:n]
	}
	limit = min(limit, f.max, len(all))
	return all[len(all)-limit:], nil
}

func (f *pageFeed) Stream(ctx context.Context, _, _ string, _ func(market.Bar, bool, int64)) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *pageFeed) Symbols(context.Context, ...string) ([]market.Symbol, error) { return nil, nil }

func (f *pageFeed) Watch(context.Context, []string, func(market.Ticker)) error { return nil }

func (f *pageFeed) Tickers(context.Context) ([]market.Ticker, error) { return nil, nil }

func (f *pageFeed) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asks)
}

// olderBars are n hourly bars with a history behind them. The fixture the rest
// of the tests draw their candles from ends a fortnight past the epoch, which
// is enough for a plot's worth of bars and not for six thousand hours of them:
// an hour of that history is before 1970, and a page asked for before the first
// bar then reaches back past the epoch — a timestamp the feed reads as no end
// at all, and answers with the newest page rather than an older one.
func olderBars(n int) []market.Bar {
	bars := fakeBars(n, 3_600_000)
	const shift = int64(20 * 365 * 24 * 3_600_000) // twenty years, past 1990
	for i := range bars {
		bars[i].T += shift
	}
	return bars
}

// pagedApp is testApp showing n hourly bars with none of the history before
// them, fed by f in place of Binance's, whose exchanges' table a test may
// put a feed in; the pages asked for off the main thread come back on posts.
func pagedApp(t *testing.T, f *pageFeed, n int) (*application, chan func()) {
	t.Helper()
	spot := market.Exchanges[0].Spot
	market.Exchanges[0].Spot = func(*http.Client) market.Crypto { return f }
	t.Cleanup(func() { market.Exchanges[0].Spot = spot })
	a := testApp()
	a.bars, a.atStart, a.loading = olderBars(n), false, false
	a.plotW = 900
	posts := make(chan func(), 16)
	a.spawn = func(fn func()) { go fn() }
	a.post = func(fn func()) { posts <- fn }
	return a, posts
}

// A plot zoomed out wider than the bars loaded is short of them wherever it
// is scrolled: at the first bar, or out at the newest one with six bars of
// margin past it. Asked for only at the first bar, panning right showed a
// plot of empty second half that nothing filled.
func TestOlderAskedWhereverThePlotIs(t *testing.T) {
	const n = 600
	for _, tc := range []struct {
		name string
		at   float32 // how far past the right edge the newest bar sits, in bars
	}{
		{"at the first bar", -float32(n)},
		{"at the newest", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &pageFeed{bars: olderBars(n), max: 1000}
			a, posts := pagedApp(t, f, n)
			a.plotW = 3000 // at the smallest spacing, room for 12000 bars
			a.view = view{spacing: minSpacing, offset: tc.at}
			a.clampView(&a.view, a.plotW, n)
			a.loadOlder()
			if !a.older {
				t.Fatalf("no page asked for with the view at %v", a.view.offset)
			}
			select {
			case fn := <-posts:
				fn()
			case <-time.After(2 * time.Second):
				t.Fatal("the page asked for never came back")
			}
			if f.count() != 1 {
				t.Fatalf("%d pages asked for, want 1", f.count())
			}
		})
	}
}

// A plot zoomed out to the smallest spacing holds some 3600 bars, three
// times the page the chart opens with: the fill goes on asking until the
// plot is full, each answer a page, and stops there rather than asking
// forever.
func TestOlderFillsAPlotWiderThanAPage(t *testing.T) {
	const n = 6000
	f := &pageFeed{bars: olderBars(n), max: 1000}
	a, posts := pagedApp(t, f, 1000)
	a.view.spacing = minSpacing // the plot holds 3600 bars

	for i := 0; i < olderRuns; i++ {
		a.loadOlder()
		if !a.older {
			break
		}
		select {
		case fn := <-posts:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatal("the page asked for never came back")
		}
	}
	if a.atStart {
		t.Fatalf("the fill stopped at the market's first bar after %d asks", f.count())
	}
	// a page short is fine: a request for less than one is not worth it
	if short := a.plotShortBy(); short > olderPage {
		t.Fatalf("the plot is still short by %d bars after %d asks", short, f.count())
	}
	if f.count() < 2 {
		t.Fatalf("%d asks to fill a plot three pages wide: the fill stopped after one", f.count())
	}
}

// A page asked for as a page and answered short is the market's first, and
// so the end of the history: the fill stops instead of asking on for bars
// that are not there.
func TestOlderStopsAtTheFirstBar(t *testing.T) {
	f := &pageFeed{bars: olderBars(400), max: 1000}
	a, posts := pagedApp(t, f, 400) // the whole of it, already loaded
	a.bars, a.atStart = olderBars(400), false
	a.view.spacing = minSpacing
	a.view.offset = -float32(399)

	a.olderWant = olderPage
	a.olderCame(nil, nil)
	if !a.atStart {
		t.Fatal("an empty page read as more history to come")
	}
	a.atStart = false
	a.olderCame(fakeBars(10, 3_600_000), nil)
	if !a.atStart {
		t.Fatal("a page of ten for the thousand asked read as more history to come")
	}
	a.atStart = false
	a.olderCame(fakeBars(950, 3_600_000), nil)
	if a.atStart {
		t.Fatal("a page of 950 for the thousand asked read as the first bar")
	}
	_ = posts
}
