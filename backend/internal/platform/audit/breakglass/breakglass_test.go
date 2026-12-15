package breakglass

import (
	"context"
	"log/slog"
	"testing"
)

func TestActiveNeedsAReason(t *testing.T) {
	if Active(WithContext(context.Background(), true, "  ")) {
		t.Fatal("an override without a reason must not be active")
	}
	if !Active(WithContext(context.Background(), true, "incident 42")) {
		t.Fatal("an override with a reason must be active")
	}
	if Active(WithContext(context.Background(), false, "incident 42")) {
		t.Fatal("a reason alone is no override")
	}
}

func TestLogRecordsDurablyWithTheReason(t *testing.T) {
	var gotEvent, gotReason, gotEntity string
	SetRecorder(func(_ context.Context, event string, attrs []slog.Attr) {
		gotEvent = event
		for _, a := range attrs {
			switch a.Key {
			case "break_glass_reason":
				gotReason = a.Value.String()
			case "entity":
				gotEntity = a.Value.String()
			}
		}
	})
	t.Cleanup(func() { SetRecorder(nil) })

	ctx := WithContext(context.Background(), true, "incident 42")
	Log(ctx, "admin.unscoped_read", slog.String("entity", "Customer"))
	if gotEvent != "admin.unscoped_read" || gotReason != "incident 42" || gotEntity != "Customer" {
		t.Fatalf("recorded %q reason=%q entity=%q", gotEvent, gotReason, gotEntity)
	}
}
