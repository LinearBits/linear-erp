package outbox

// GAP-118: outbox partial batch delivery — after a poller cycle that delivers
// some events and fails others, only the successfully delivered events should
// be marked as delivered; failed events must remain pending for the next cycle.

import (
	"testing"
)

// simulatePartialBatch mimics a poller processing n events where deliverFn
// determines success/failure per index. It returns the count of successfully
// marked-delivered events.
func simulatePartialBatch(total int, deliverFn func(i int) bool) int {
	delivered := 0
	for i := 0; i < total; i++ {
		if deliverFn(i) {
			simulatePollDeliverIteration(
				func() {}, // no-op publish: success path
				func() { delivered++ },
			)
		} else {
			simulatePollDeliverIteration(
				func() { panic("delivery failure") }, // failure path
				func() { delivered++ },
			)
		}
	}
	return delivered
}

// TestPartialBatch_OnlySuccessfulEventsMarked asserts that in a batch of 5
// events where events 0, 2, 4 succeed and 1, 3 fail, exactly 3 are marked.
func TestPartialBatch_OnlySuccessfulEventsMarked(t *testing.T) {
	succeedOn := map[int]bool{0: true, 2: true, 4: true}
	marked := simulatePartialBatch(5, func(i int) bool { return succeedOn[i] })
	if marked != 3 {
		t.Fatalf("expected 3 delivered events, got %d", marked)
	}
}

// TestPartialBatch_AllFail_NoneMarked verifies that when every event in a
// batch fails, none are marked as delivered.
func TestPartialBatch_AllFail_NoneMarked(t *testing.T) {
	marked := simulatePartialBatch(3, func(_ int) bool { return false })
	if marked != 0 {
		t.Fatalf("expected 0 delivered (all failed), got %d", marked)
	}
}

// TestPartialBatch_AllSucceed_AllMarked verifies that when every event succeeds
// all are marked as delivered.
func TestPartialBatch_AllSucceed_AllMarked(t *testing.T) {
	marked := simulatePartialBatch(4, func(_ int) bool { return true })
	if marked != 4 {
		t.Fatalf("expected 4 delivered (all success), got %d", marked)
	}
}
