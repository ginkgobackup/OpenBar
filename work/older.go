package main

import "math"

// The older-bars fill: how much is asked for, and how many bars the plot is
// still short of. It lives here rather than in app.go so that a new upstream
// release touches the few lines of its own paging there, not a block of ours
// among them.

// olderPage is the bars loadOlder asks for at least, and olderEdge how near
// the first bar the view comes before asking for them. A page comes short
// when the market is shut through part of it, so it is read as the end of
// the history only where it is well short: the feed answers the page before
// the last of the bars.
const (
	olderPage = 1000
	olderMax  = 40_000 // the longest run of older bars one request asks for
	olderRuns = 8      // the requests one fill asks for, however short of it it stays
	olderEdge = 200
)

// askOlder has want bars fetched from before the first one, and put in
// front of it when they come.
func (a *application) askOlder(want int) {
	a.older, a.olderWant = true, want
	c, ctx, gen, sym, iv, end, feed := a.cell, a.ctx, a.gen, a.symbol, a.interval, a.bars[0].T-1, a.barFeed(a.symbol)
	a.spawn(func() {
		got, err := feed.Klines(ctx, sym, iv, end, want)
		a.post(func() {
			if gen != c.gen {
				return
			}
			a.on(c, func() { a.olderCame(got, err) })
		})
	})
}

// plotShortBy is how many bars the plot is short of holding, none when it
// holds every bar loaded.
func (a *application) plotShortBy() int {
	if a.plotW <= 0 {
		return 0
	}
	bars, _ := a.displayBars()
	return max(int(math.Ceil(float64(a.plotW/a.view.spacing)))-len(bars), 0)
}
