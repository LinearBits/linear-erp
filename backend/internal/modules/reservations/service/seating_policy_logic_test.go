package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubSeatingRunner struct{ out map[string]any }

func (s *stubSeatingRunner) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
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
