package mt5trade

import (
	"context"
	"errors"
	"time"
)

// errNoAnswer is a round trip the terminal did not answer in time. It is not a
// failure: the request was on the pipe when the wait ended, and whether the
// trade server took it is the thing nobody knows.
var errNoAnswer = errors.New("mt5: no answer")

// graceAfterClose is how long a call is given to come back once its connection
// is closed under it. The close is what ends a read that has no deadline of
// its own; this only bounds the wait for the read to notice.
const graceAfterClose = 2 * time.Second

// answerOrTimeout is one round trip that does not outlive ctx.
//
// The terminal's pipe has no read deadline: a synchronous ReadFile on a
// terminal that has stopped answering never returns, and ctx stops nothing.
// Closing the connection under the read does — the pending read comes back
// with a broken pipe and the call returns. Without it a wedged terminal held
// the caller's goroutine forever, and the panel's own "sending…" flag with it:
// the one moment a trader needs the panel to answer is the one it never did.
//
// A call that ignores the close is not waited on forever, only for
// graceAfterClose. Its goroutine is left to end on its own, which is the
// lesser harm beside a panel no answer ever reaches.
func answerOrTimeout[T any](ctx context.Context, shutdown func(), call func() (T, error)) (T, error) {
	// Nothing is asked of a terminal this caller has already given up on.
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, errNoAnswer
	}
	type answer struct {
		v   T
		err error
	}
	// Buffered: the call must not block on a reader that has stopped waiting.
	done := make(chan answer, 1)
	go func() {
		v, err := call()
		done <- answer{v, err}
	}()
	select {
	case a := <-done:
		return a.v, a.err
	case <-ctx.Done():
		shutdown()
		select {
		case <-done:
		case <-time.After(graceAfterClose):
		}
		var zero T
		return zero, errNoAnswer
	}
}
