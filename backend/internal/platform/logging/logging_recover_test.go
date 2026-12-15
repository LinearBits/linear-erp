package logging

import (
	"context"
	"testing"
)

func TestLogPanicReportsToConfiguredTracker(t *testing.T) {
	var gotPanic any
	var gotAttrs map[string]string
	restore := ConfigurePanicReporter(func(_ context.Context, value any, attrs map[string]string) {
		gotPanic = value
		gotAttrs = attrs
	})
	t.Cleanup(restore)

	LogPanic(context.Background(), "test.worker", "boom")

	if gotPanic != "boom" {
		t.Fatalf("reported panic = %v, want boom", gotPanic)
	}
	if gotAttrs["goroutine"] != "test.worker" || gotAttrs["event_id"] == "" {
		t.Fatalf("unexpected reporter attrs: %#v", gotAttrs)
	}
}
