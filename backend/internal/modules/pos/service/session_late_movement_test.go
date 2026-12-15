package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
)

// The summary splits cash at the close by COALESCE(timestamp, created_at),
// as the expected-cash SQL does.
func TestMovementAfterCloseUsesTimestamp(t *testing.T) {
	closedAt := time.Date(2026, 9, 1, 18, 0, 0, 0, time.UTC)
	before, after := closedAt.Add(-time.Hour), closedAt.Add(time.Hour)
	mv := func(created time.Time, ts *time.Time) types.CashMovement {
		m := types.CashMovement{Timestamp: ts}
		m.CreatedAt = created
		return m
	}
	cases := map[string]struct {
		m    types.CashMovement
		want bool
	}{
		"recorded after, moved before":  {mv(after, &before), false},
		"recorded before, moved after":  {mv(before, &after), true},
		"no timestamp, recorded after":  {mv(after, nil), true},
		"no timestamp, recorded before": {mv(before, nil), false},
	}
	for name, c := range cases {
		if got := movementAfterClose(c.m, closedAt); got != c.want {
			t.Errorf("%s: after close = %v, want %v", name, got, c.want)
		}
	}
	if movementAfterClose(mv(after, &after), time.Time{}) {
		t.Error("an open session has no after-close movements")
	}
}
