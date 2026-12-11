package mt5trade

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A call that comes back is answered with no wait added: the watchdog is for
// the terminal that has stopped talking, not for every send.
func TestAnswerOrTimeoutReturnsTheAnswer(t *testing.T) {
	closed := false
	v, err := answerOrTimeout(context.Background(), func() { closed = true },
		func() (int, error) { return 7, nil })
	if err != nil || v != 7 {
		t.Fatalf("got (%v, %v), want (7, nil)", v, err)
	}
	if closed {
		t.Fatal("the connection was closed under a call that had already answered")
	}
}

// A call that never comes back is ended by the deadline, and ended by closing
// the connection under it — not by waiting, which is what the pipe would do
// for as long as the terminal stayed wedged.
func TestAnswerOrTimeoutClosesAWedgedConnection(t *testing.T) {
	stop := make(chan struct{})
	var shut atomic.Int32
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := answerOrTimeout(ctx, func() {
		shut.Add(1)
		close(stop) // what CloseHandle does to a blocked read
	}, func() (int, error) {
		<-stop
		return 0, errors.New("read pipe: broken")
	})
	if !errors.Is(err, errNoAnswer) {
		t.Fatalf("err = %v, want errNoAnswer", err)
	}
	if shut.Load() != 1 {
		t.Fatalf("the connection was closed %d times, want 1", shut.Load())
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("a wedged call took %v to end, want it ended by the close", took)
	}
}

// The deadline is what ends it: a context that never expires waits for the
// answer, however long the terminal takes.
func TestAnswerOrTimeoutWaitsWhileTheContextLives(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	_, err := answerOrTimeout[int](ctx, func() {}, func() (int, error) {
		time.Sleep(300 * time.Millisecond)
		return 1, nil
	})
	if !errors.Is(err, errNoAnswer) {
		t.Fatalf("err = %v, want errNoAnswer once the context ended", err)
	}
}

// A context already spent does not run the call at all: nothing is asked of a
// terminal this caller has already given up on.
func TestAnswerOrTimeoutRunsNothingForASpentContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ran := false
	_, err := answerOrTimeout(ctx, func() {}, func() (int, error) {
		ran = true
		return 1, nil
	})
	if !errors.Is(err, errNoAnswer) {
		t.Fatalf("err = %v, want errNoAnswer", err)
	}
	if ran {
		t.Fatal("the call was made with no time left to wait for it")
	}
}
