package service

import (
	"context"
	"errors"
	"testing"
)

func TestWithTelemetry_LogsAndReturns(t *testing.T) {
	fn := withTelemetry("testFn", func(_ context.Context, req int) (string, error) {
		if req < 0 {
			return "", errTestTelemetry
		}
		return "ok", nil
	})
	got, err := fn(context.Background(), 1)
	if err != nil || got != "ok" {
		t.Fatalf("got %q err=%v", got, err)
	}
	if _, err = fn(context.Background(), -1); !errors.Is(err, errTestTelemetry) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
}

var errTestTelemetry = errTestTelemetryType("boom")

type errTestTelemetryType string

func (e errTestTelemetryType) Error() string { return string(e) }
