package workflowsvc

import (
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A claimed approval wait that ended without a decision stops the run: its
// request was cancelled (the message says by whom), or nobody decided it
// within the engine's limit. A decided wait and a timer resume as before.
func TestAbandonedWaitTellsWhyARunStops(t *testing.T) {
	cases := []struct {
		name string
		wait wftypes.RunWait
		want string
	}{
		{"cancelled request", wftypes.RunWait{ApprovalID: "apr-1", Result: map[string]any{runWaitAbandonedKey: "Approval request was cancelled by Mai."}}, "Approval request was cancelled by Mai."},
		{"nobody decided", wftypes.RunWait{ApprovalID: "apr-1"}, runWaitExpiredMessage},
		{"decided", wftypes.RunWait{ApprovalID: "apr-1", Result: map[string]any{"decision": "approved", "approved": true}}, ""},
		{"timer", wftypes.RunWait{ParkedAt: time.Now()}, ""},
	}
	for _, c := range cases {
		got, abandoned := abandonedWait(c.wait)
		if got != c.want || abandoned != (c.want != "") {
			t.Errorf("%s: abandonedWait = %q, %v", c.name, got, abandoned)
		}
	}
	if runWaitExpiredMessage != "Nobody decided the approval request within 30 days, so the run stopped." {
		t.Fatalf("expiry message = %q", runWaitExpiredMessage)
	}
}

// The sweeper never blocks on the worker semaphore: it takes the slots that
// are free, no more, and gives back what it does not use.
func TestReserveRunSlotsNeverWaits(t *testing.T) {
	s := &Service{cfg: Config{AsyncSem: make(chan struct{}, 3)}}
	s.cfg.AsyncSem <- struct{}{} // one run is busy
	done := make(chan int, 1)
	go func() { done <- s.reserveRunSlots(runWaitSweepBatch) }()
	select {
	case got := <-done:
		if got != 2 || len(s.cfg.AsyncSem) != 3 {
			t.Fatalf("reserved %d slots (semaphore %d/3), want the 2 free ones", got, len(s.cfg.AsyncSem))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reserveRunSlots blocked on a full semaphore")
	}
	s.releaseRunSlots(2)
	if len(s.cfg.AsyncSem) != 1 {
		t.Fatalf("semaphore holds %d after release, want the busy run only", len(s.cfg.AsyncSem))
	}
	if got := s.reserveRunSlots(0); got != 0 {
		t.Fatalf("reserving nothing took %d", got)
	}
}
