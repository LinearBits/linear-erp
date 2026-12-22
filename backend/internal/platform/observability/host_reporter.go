package observability

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// HostReporter is the error reporter of the program that embeds the ERP. The
// ERP does not start its own tracker there, so without it an internal error or
// a panic would only be a line in the log.
type HostReporter struct {
	Error func(err error, tags map[string]string)
	Panic func(value any, tags map[string]string)
}

var hostReporter atomic.Pointer[HostReporter]

// UseHostReporter sends ReportError and ReportPanic to the host until the
// returned function runs.
func UseHostReporter(reporter HostReporter) (restore func()) {
	previous := hostReporter.Swap(&reporter)
	restorePanics := logging.ConfigurePanicReporter(ReportPanic)
	return func() {
		restorePanics()
		hostReporter.Store(previous)
	}
}

// redactedError is an error as the host may see it: its text without personal
// data, and nothing to unwrap to the original.
type redactedError struct{ kind, text string }

func (e redactedError) Error() string { return e.kind + ": " + e.text }

func reportErrorToHost(ctx context.Context, err error, attrs map[string]string) {
	if h := hostReporter.Load(); h != nil && h.Error != nil {
		h.Error(redactedError{kind: "erp", text: privacySafeSentryString(err.Error())}, hostTags(ctx, attrs))
	}
}

func reportPanicToHost(ctx context.Context, value any, attrs map[string]string) {
	if h := hostReporter.Load(); h != nil && h.Panic != nil {
		h.Panic(privacySafeSentryString(fmt.Sprint(value)), hostTags(ctx, attrs))
	}
}

func hostTags(ctx context.Context, attrs map[string]string) map[string]string {
	tags := map[string]string{"service": "erp"}
	for key, value := range attrs {
		if value != "" && !unsafeSentryField(key) {
			tags[key] = privacySafeSentryString(value)
		}
	}
	for key, value := range map[string]string{
		"request_id": logging.RequestIDFromContext(ctx),
		"module":     logging.ModuleFromContext(ctx),
		"operation":  logging.OperationFromContext(ctx),
		"tenant_id":  logging.TenantIDFromContext(ctx),
		"company_id": logging.CompanyIDFromContext(ctx),
	} {
		if value = strings.TrimSpace(value); value != "" {
			tags[key] = value
		}
	}
	return tags
}
