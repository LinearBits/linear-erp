package logic

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"
)

// ErrDecisionTimeout is returned when a decision does not finish within
// zenEvaluateTimeout, or cannot start because runaway decisions hold every
// evaluation slot until then.
var ErrDecisionTimeout = errors.New("decision evaluation took too long")

// zenEvaluateTimeout bounds how long a caller waits for one decision. The
// engine runs in native code and cannot be interrupted: past the deadline the
// caller gets ErrDecisionTimeout while the evaluation runs to its end, still
// holding its slot in zenSlots, so runaway decisions occupy at most that many
// cores.
var zenEvaluateTimeout = 5 * time.Second

var zenSlots = make(chan struct{}, zenConcurrency())

func zenConcurrency() int {
	return max(2, runtime.GOMAXPROCS(0)/2)
}

type zenOutcome struct {
	out map[string]any
	err error
}

// ErrDecisionBusy is returned when an author's document cannot be evaluated
// because another one still is (see authorSlots).
var ErrDecisionBusy = errors.New("another decision is still being tried out; try again in a moment")

// authorSlots admits documents an author is trying out (unsaved or draft
// rules) to the engine. They take an evaluation slot only while they hold one
// of these, and there are fewer of these than evaluation slots, so however
// heavy they are they never hold every slot production decisions need.
var authorSlots = make(chan struct{}, max(1, zenConcurrency()/2))

// withZenDeadline runs eval in an evaluation slot and returns its outcome,
// or ErrDecisionTimeout once zenEvaluateTimeout has passed.
func withZenDeadline(eval func() (map[string]any, error)) (map[string]any, error) {
	return withGatedZenDeadline(nil, nil, eval)
}

// withZenDeadlineCleanup is withZenDeadline with a cleanup callback that runs
// exactly once: after eval finishes (even past timeout or panic), or before
// returning when no evaluation slot could be acquired.
func withZenDeadlineCleanup(onDone func(), eval func() (map[string]any, error)) (map[string]any, error) {
	return withGatedZenDeadline(nil, onDone, eval)
}

// withAuthorDeadline is withZenDeadline for an author's document: it first
// takes an author slot, or fails with ErrDecisionBusy without waiting.
func withAuthorDeadline(eval func() (map[string]any, error)) (map[string]any, error) {
	return withGatedZenDeadline(authorSlots, nil, eval)
}

// withAuthorDeadlineCleanup is withAuthorDeadline with a cleanup callback.
func withAuthorDeadlineCleanup(onDone func(), eval func() (map[string]any, error)) (map[string]any, error) {
	return withGatedZenDeadline(authorSlots, onDone, eval)
}

// withGatedZenDeadline runs eval holding a slot of gate (when not nil) and an
// evaluation slot, both given back when eval returns, even after the caller
// stopped waiting for it. When non-nil, onDone is called exactly once after
// eval exits (or immediately if eval never starts).
func withGatedZenDeadline(gate chan struct{}, onDone func(), eval func() (map[string]any, error)) (map[string]any, error) {
	finish := func() {
		if onDone != nil {
			onDone()
		}
	}
	if gate != nil {
		select {
		case gate <- struct{}{}:
		default:
			finish()
			return nil, ErrDecisionBusy
		}
	}
	release := func() {
		if gate != nil {
			<-gate
		}
	}
	timer := time.NewTimer(zenEvaluateTimeout)
	defer timer.Stop()
	select {
	case zenSlots <- struct{}{}:
	case <-timer.C:
		release()
		finish()
		return nil, ErrDecisionTimeout
	}
	done := make(chan zenOutcome, 1)
	safe.GoFunc("logic.zen.evaluate", func() {
		defer finish()
		defer release()
		defer func() { <-zenSlots }()
		defer func() {
			if r := recover(); r != nil {
				done <- zenOutcome{err: fmt.Errorf("decision engine failed: %v", r)}
			}
		}()
		out, err := eval()
		done <- zenOutcome{out: out, err: err}
	})
	select {
	case res := <-done:
		return res.out, res.err
	case <-timer.C:
		return nil, ErrDecisionTimeout
	}
}
