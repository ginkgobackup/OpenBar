package main

import (
	"context"
	"time"
)

// askMT5 asks the MT5 terminal for the markets its broker lists, which the
// known ones do not cover: its Hong Kong stocks, its gold in grams. The
// list is a few hundred markets in one request, asked once a minute and
// when the terminal is not there yet.
//
// It lives here rather than in app.go: a new upstream release rewrites that
// file, and every line of ours inside it is a conflict to resolve by hand.
func (a *application) askMT5() {
	if a.mt5Asking || time.Since(a.mt5Asked) < time.Minute {
		return
	}
	a.mt5Asking, a.mt5Asked = true, time.Now()
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		got, err := a.mt5.All(ctx)
		a.post(func() {
			a.mt5Asking = false
			if err != nil {
				return // the terminal may come later: asked again a minute on
			}
			a.mt5Listed = got
			a.searchGen++
		})
	})
}
