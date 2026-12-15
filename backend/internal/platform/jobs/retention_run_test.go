package jobs

import (
	"errors"
	"log/slog"
	"reflect"
	"testing"
)

func TestExecuteRetentionSubjobs_AggregatesFailuresAndContinues(t *testing.T) {
	firstErr := errors.New("audit failed")
	laterErr := errors.New("push failed")
	var executed []string

	result := executeRetentionSubjobs([]retentionSubjob{
		{name: "audit", run: func() error {
			executed = append(executed, "audit")
			return firstErr
		}},
		{name: "files", run: func() error {
			executed = append(executed, "files")
			return nil
		}},
		{name: "push", run: func() error {
			executed = append(executed, "push")
			return laterErr
		}},
	})

	if !errors.Is(result.err, firstErr) || !errors.Is(result.err, laterErr) {
		t.Fatalf("aggregate error = %v, want both subjob failures", result.err)
	}
	if want := []string{"audit", "files", "push"}; !reflect.DeepEqual(executed, want) {
		t.Fatalf("executed = %v, want %v", executed, want)
	}
	if want := []string{"audit", "push"}; !reflect.DeepEqual(result.failedSubjobNames, want) {
		t.Fatalf("failed subjobs = %v, want %v", result.failedSubjobNames, want)
	}
	if status, level := result.completion(); status != "failed" || level != slog.LevelError {
		t.Fatalf("completion = (%q, %v), want (failed, error)", status, level)
	}
}

func TestExecuteRetentionSubjobs_Success(t *testing.T) {
	result := executeRetentionSubjobs([]retentionSubjob{
		{name: "audit", run: func() error { return nil }},
		{name: "files", run: func() error { return nil }},
	})

	if result.err != nil || len(result.failedSubjobNames) != 0 {
		t.Fatalf("result = %#v, want successful completion", result)
	}
	if status, level := result.completion(); status != "ok" || level != slog.LevelInfo {
		t.Fatalf("completion = (%q, %v), want (ok, info)", status, level)
	}
}

func TestAddRetentionFailure_ReportsLockFailure(t *testing.T) {
	lockErr := errors.New("connection unavailable")
	result := addRetentionFailure(retentionRunResult{}, "lock", lockErr)

	if !errors.Is(result.err, lockErr) {
		t.Fatalf("aggregate error = %v, want lock failure", result.err)
	}
	if want := []string{"lock"}; !reflect.DeepEqual(result.failedSubjobNames, want) {
		t.Fatalf("failed subjobs = %v, want %v", result.failedSubjobNames, want)
	}
	if status, level := result.completion(); status != "failed" || level != slog.LevelError {
		t.Fatalf("completion = (%q, %v), want (failed, error)", status, level)
	}
}
