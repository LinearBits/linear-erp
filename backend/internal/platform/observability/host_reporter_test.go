package observability

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestHostReporterGetsErrorsAndPanicsRedacted(t *testing.T) {
	var gotErr error
	var gotPanic any
	var tags map[string]string
	restore := UseHostReporter(HostReporter{
		Error: func(err error, t map[string]string) { gotErr, tags = err, t },
		Panic: func(value any, t map[string]string) { gotPanic, tags = value, t },
	})
	cause := errors.New("insert failed for maya@example.test")
	ReportError(context.Background(), cause, map[string]string{"route": "/api/v1/x", "request_body": "secret"})
	if gotErr == nil || strings.Contains(gotErr.Error(), "maya@example.test") || errors.Is(gotErr, cause) {
		t.Fatalf("host got %v, want redacted text and no way to the original", gotErr)
	}
	if tags["service"] != "erp" || tags["route"] != "/api/v1/x" || tags["request_body"] != "" {
		t.Fatalf("tags = %v", tags)
	}

	func() {
		defer logging.Recover(context.Background(), "worker")
		panic("nil map")
	}()
	if gotPanic != "nil map" || tags["goroutine"] != "worker" {
		t.Fatalf("panic = %v, tags = %v", gotPanic, tags)
	}

	restore()
	gotErr = nil
	ReportError(context.Background(), cause, nil)
	if gotErr != nil {
		t.Fatal("the host still gets errors after the ERP closed")
	}
}
