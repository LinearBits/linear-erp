package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The return window of an offline return runs to when its terminal queued
// it, but only a queued time the session it is rung on accepted, inside that
// session's open hours, is believed, and never more than maxQueuedReturnAge
// back: a session left open for days does not let a queued_at reach back.
func TestReturnWindowAsOf(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	opened := now.Add(-10 * time.Hour)
	queued := now.Add(-2 * time.Hour)
	beforeOpen, future := opened.Add(-time.Minute), now.Add(time.Minute)
	longOpen := now.Add(-30 * 24 * time.Hour)
	backdated := now.Add(-20 * 24 * time.Hour)
	floor := now.Add(-maxQueuedReturnAge)
	lateFloor := now.Add(-maxLateQueuedReturnAge)
	longAgo, pastMost := now.Add(-40*24*time.Hour), now.Add(-35*24*time.Hour)
	at := func(q *time.Time, s plugincaps.SaleSession) plugincaps.SaleSession { s.QueuedAt = q; return s }
	open := plugincaps.SaleSession{ID: "s1", OpenedAt: opened}
	for name, tc := range map[string]struct {
		session plugincaps.SaleSession
		want    *time.Time
	}{
		"queued on the open session":                 {at(&queued, open), &queued},
		"late, on a force-closed session":            {at(&queued, plugincaps.SaleSession{ID: "s1", OpenedAt: opened, Late: true}), &queued},
		"late, before the session opened":            {at(&beforeOpen, plugincaps.SaleSession{ID: "s1", OpenedAt: opened, Late: true}), nil},
		"late, with no opening time":                 {at(&queued, plugincaps.SaleSession{ID: "s1", Late: true}), nil},
		"online":                                     {open, nil},
		"no session":                                 {at(&queued, plugincaps.SaleSession{}), nil},
		"before the session opened":                  {at(&beforeOpen, open), nil},
		"in the future":                              {at(&future, open), nil},
		"open session with no opening time":          {at(&queued, plugincaps.SaleSession{ID: "s1"}), nil},
		"session open for weeks: capped at the most": {at(&backdated, plugincaps.SaleSession{ID: "s1", OpenedAt: longOpen}), &floor},
		"late, weeks after the close":                {at(&backdated, plugincaps.SaleSession{ID: "s1", OpenedAt: longOpen, Late: true}), &backdated},
		"late, past the most":                        {at(&pastMost, plugincaps.SaleSession{ID: "s1", OpenedAt: longAgo, Late: true}), &lateFloor},
	} {
		got := returnWindowAsOf(tc.session, now)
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
