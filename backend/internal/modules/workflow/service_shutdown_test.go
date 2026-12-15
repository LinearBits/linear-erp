package workflow

import (
	"context"
	"strings"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// TestService_Shutdown_DrainsAsyncExecutions asserts the pluginkit.Shutdowner
// contract for workflow: Shutdown must block until in-flight async workflow
// executions (tracked via asyncWg) finish before returning, so the DB pool
// does not close underneath a still-running execution.
func TestService_Shutdown_DrainsAsyncExecutions(t *testing.T) {
	s := newUnitService()
	s.asyncWg.Add(1)
	finished := make(chan struct{})
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(finished)
		s.asyncWg.Done()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := s.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}

	select {
	case <-finished:
	default:
		t.Fatal("Shutdown returned before the in-flight async execution finished")
	}
}

// TestService_Shutdown_DoesNotBlockPastCallerDeadline asserts Shutdown honors
// the caller's context deadline instead of blocking indefinitely when an
// async execution never drains (e.g. a stuck node) — the shutdown sequence
// must still proceed to the next module rather than hanging the process.
func TestService_Shutdown_DoesNotBlockPastCallerDeadline(t *testing.T) {
	s := newUnitService()
	s.asyncWg.Add(1) // deliberately never Done — simulates a stuck execution.
	defer s.asyncWg.Done()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	start := time.Now()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown must not propagate the async-drain timeout as an error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Shutdown should return promptly once the caller deadline expires, took %v", elapsed)
	}
}

// TestService_Shutdown_NilServiceIsNoop guards the documented nil-receiver
// safety of Shutdown (composition root may call it on a service constructed
// via a code path that leaves it nil in tests/degraded boot).
func TestService_Shutdown_NilServiceIsNoop(t *testing.T) {
	var s *Service
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatalf("nil *Service.Shutdown should be a no-op, got: %v", err)
	}
}

// A run that is still going when the shutdown budget is nearly spent is told
// to stop (and so records itself as interrupted) instead of being abandoned
// in "executing"; Shutdown returns as soon as it has.
func TestService_Shutdown_InterruptsRunsThatOutliveTheBudget(t *testing.T) {
	s := newUnitService()
	runCtx, stopRun := context.WithCancel(context.Background())
	defer stopRun()
	s.cancels.Store("exec-1", stopRun)
	s.asyncWg.Add(1)
	go func() {
		<-runCtx.Done() // a run that only ends when it is cancelled
		s.asyncWg.Done()
	}()

	const budget = time.Second
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	start := time.Now()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}
	if runCtx.Err() == nil {
		t.Fatal("Shutdown returned without interrupting the in-flight run")
	}
	if elapsed := time.Since(start); elapsed >= budget {
		t.Fatalf("Shutdown used its whole budget (%v) although the run stopped when interrupted", elapsed)
	}
}

func TestPreviewSchedule(t *testing.T) {
	s := newUnitService()
	ctx := context.Background()

	preview, err := s.PreviewSchedule(ctx, wftypes.SchedulePreviewRequest{ScheduleExpression: " 0 9 * * MON-FRI ", Timezone: "Asia/Riyadh", Count: 3})
	if err != nil {
		t.Fatalf("PreviewSchedule: %v", err)
	}
	if preview.ScheduleExpression != "0 9 * * MON-FRI" || preview.Timezone != "Asia/Riyadh" || len(preview.NextRuns) != 3 {
		t.Fatalf("preview = %+v, want 3 runs in Asia/Riyadh", preview)
	}
	for i, run := range preview.NextRuns {
		local := run.In(preview.NextRuns[0].Location())
		if local.Hour() != 9 || local.Minute() != 0 || local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
			t.Fatalf("run %d = %v, want a weekday at 09:00 Riyadh time", i, local)
		}
		if i > 0 && !run.After(preview.NextRuns[i-1]) {
			t.Fatalf("runs are not ascending: %v", preview.NextRuns)
		}
	}

	invalid := []struct {
		name string
		req  wftypes.SchedulePreviewRequest
		want string
	}{
		{"empty expression", wftypes.SchedulePreviewRequest{Timezone: "UTC"}, "scheduleExpression"},
		{"out of range", wftypes.SchedulePreviewRequest{ScheduleExpression: "61 * * * *", Timezone: "UTC"}, "minute"},
		{"never runs", wftypes.SchedulePreviewRequest{ScheduleExpression: "0 0 31 2 *", Timezone: "UTC"}, "never runs"},
		{"unknown timezone", wftypes.SchedulePreviewRequest{ScheduleExpression: "0 9 * * *", Timezone: "Riyadh"}, "Riyadh"},
	}
	for _, tc := range invalid {
		_, err := s.PreviewSchedule(ctx, tc.req)
		if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want a 422 mentioning %q", tc.name, err, tc.want)
		}
	}
}
