//go:build windows && amd64

package mt5trade

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	gomt5 "github.com/mukbeast4/go-mt5"
)

// Silence is not a failure. The pipe has no read deadline, so a send can end
// three ways that all leave the same question — was it taken? — and every one
// of them must say so: the answer is the panel's "check the positions, do not
// send again", not "it failed", which is a trader pressing the button twice.
func TestSendFailureTreatsSilenceAsUnknown(t *testing.T) {
	for _, err := range []error{
		errNoAnswer,
		context.DeadlineExceeded,
		fmt.Errorf("recv cmd 4: read payload length: %w", io.EOF),
		fmt.Errorf("send cmd 4: write pipe: %w", io.ErrClosedPipe),
	} {
		if got := codeOf(t, sendFailure(err)); got != CodeSendUnknown {
			t.Errorf("%v is reported as %s, want %s", err, got, CodeSendUnknown)
		}
	}
}

// An answer is an answer: the terminal read the request and refused it, so
// nothing was taken and asking again is the same order asked again. A client
// with no connection wrote nothing at all.
func TestSendFailureKeepsTheTerminalsAnswerAsAFailure(t *testing.T) {
	for _, err := range []error{
		&gomt5.MT5Error{Code: gomt5.ResEInternalFailTimeout, Message: "timeout"},
		&gomt5.MT5Error{Code: gomt5.ResEAutoTradingDisabled, Message: "auto trading disabled"},
		gomt5.ErrNotConnected,
	} {
		if got := codeOf(t, sendFailure(err)); got != CodeSend {
			t.Errorf("%v is reported as %s, want %s", err, got, CodeSend)
		}
	}
}

// The cause is kept: the log says what the pipe said, not only that it said
// nothing.
func TestSendFailureKeepsTheCause(t *testing.T) {
	err := sendFailure(fmt.Errorf("recv cmd 4: %w", io.EOF))
	if !errors.Is(err, io.EOF) {
		t.Fatalf("the cause is gone: %v", err)
	}
}
