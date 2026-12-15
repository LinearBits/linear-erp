package observability

import (
	"context"
	"net/http"
	"testing"

	"github.com/getsentry/sentry-go"
)

// The request method is client input. An invented verb used to become its own
// transaction name ("FROBNICATE unmatched") in Sentry.
func TestSentryTransactionNameUsesAKnownMethod(t *testing.T) {
	for method, want := range map[string]string{
		http.MethodPost: "POST /api/v1/entities/{entityName}",
		"FROBNICATE":    "other /api/v1/entities/{entityName}",
	} {
		tx := sentry.StartTransaction(context.Background(), "pending")
		UpdateSentryHTTPTransaction(context.Background(), tx, method, "/api/v1/entities/{entityName}")
		if tx.Name != want {
			t.Errorf("method %q: transaction name = %q, want %q", method, tx.Name, want)
		}
	}
}
