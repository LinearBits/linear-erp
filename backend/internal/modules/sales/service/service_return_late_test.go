package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The return window of an offline return runs to when its terminal queued
// it, but only a queued time inside the open hours of the session it is rung
// on is believed.
func TestReturnWindowAsOf(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	opened := now.Add(-10 * time.Hour)
	queued := now.Add(-2 * time.Hour)
	beforeOpen, future := opened.Add(-time.Minute), now.Add(time.Minute)
	open := plugincaps.SaleSession{ID: "s1", OpenedAt: opened}
	for name, tc := range map[string]struct {
		queuedAt *time.Time
		session  plugincaps.SaleSession
		want     *time.Time
	}{
		"queued on the open session":        {&queued, open, &queued},
		"late, on a force-closed session":   {&queued, plugincaps.SaleSession{ID: "s1", OpenedAt: opened, Late: true}, &queued},
		"late, before the session opened":   {&beforeOpen, plugincaps.SaleSession{ID: "s1", OpenedAt: opened, Late: true}, nil},
		"late, with no opening time":        {&queued, plugincaps.SaleSession{ID: "s1", Late: true}, nil},
		"online":                            {nil, open, nil},
		"no session":                        {&queued, plugincaps.SaleSession{}, nil},
		"before the session opened":         {&beforeOpen, open, nil},
		"in the future":                     {&future, open, nil},
		"open session with no opening time": {&queued, plugincaps.SaleSession{ID: "s1"}, nil},
	} {
		got := returnWindowAsOf(tc.queuedAt, tc.session, now)
		if (got == nil) != (tc.want == nil) || (got != nil && !got.Equal(*tc.want)) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

// A replay of a queued return with its queued time is the same return as
// one without it: the idempotency hash leaves queued_at out.
func TestProcessReturnRequestHashIgnoresQueuedAt(t *testing.T) {
	queued := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	req := ProcessReturnRequest{SaleID: "sale-1", IdempotencyKey: "k", Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}}}
	plain, err := processReturnRequestHash(req)
	if err != nil {
		t.Fatal(err)
	}
	req.QueuedAt = &queued
	withQueued, err := processReturnRequestHash(req)
	if err != nil || withQueued != plain {
		t.Fatalf("hash with queued_at = %s, without = %s, err = %v", withQueued, plain, err)
	}
}
