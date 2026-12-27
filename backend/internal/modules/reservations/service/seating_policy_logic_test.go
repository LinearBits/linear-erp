package service

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubSeatingRunner struct {
	out   map[string]any
	asked map[string]any
}

func (s *stubSeatingRunner) Execute(_ context.Context, _ string, in map[string]any, _ string) (*runner.Result, error) {
	s.asked = in
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company"}}, nil
}
func (*stubSeatingRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubSeatingRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateReservationSeatingPolicy(t *testing.T) {
	runner.Register(&stubSeatingRunner{out: map[string]any{
		"turn_time_minutes":     150.0,
		"no_show_grace_minutes": 15.0,
		"require_deposit":       true,
		"deposit_per_guest":     15.0,
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := evaluateReservationSeatingPolicy(context.Background(), 10, time.Date(2026, 12, 18, 19, 0, 0, 0, time.UTC), "main")
	if !got.usedLogic || got.turnTime != 150*time.Minute || got.noShowGrace != 15*time.Minute || !got.requireDep || got.depPerGuest != 15 {
		t.Fatalf("unexpected seating policy result: %+v", got)
	}
}

// The rule reads the table's area as the company wrote it and in lower case,
// and the day and hour of the visit on the company's own clock.
func TestSeatingRuleReadsTheTableAndTheCompanysClock(t *testing.T) {
	stub := &stubSeatingRunner{out: map[string]any{"turn_time_minutes": 45.0}}
	runner.Register(stub)
	t.Cleanup(func() { runner.Register(nil) })
	deps, repo := depstest.Stored(t, "Reservation")
	repo.Seed("Company", map[string]any{"id": "co-1", "timezone": "Asia/Tokyo"})
	repo.Seed("TableLayout", map[string]any{"id": "t-1", "area": " Garden Terrace "})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "te-1", CompanyID: "co-1"})

	for name, c := range map[string]struct {
		row, want map[string]any
	}{
		"a table of the terrace": {
			map[string]any{"party_size": 4, "table_layout_id": "t-1", "reservation_time": "2026-12-17T16:30:00Z"},
			map[string]any{"party_size": 4.0, "is_weekend": true, "weekday": "friday", "hour": 1, "area": "garden terrace", "area_name": "Garden Terrace"},
		},
		"no table and no time yet": {
			map[string]any{"party_size": 2},
			map[string]any{"party_size": 2.0, "is_weekend": false, "area": "", "area_name": ""},
		},
	} {
		if _, err := New(deps).seating(ctx, c.row); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !maps.Equal(stub.asked, c.want) {
			t.Errorf("%s: asked %+v, want %+v", name, stub.asked, c.want)
		}
	}
}
