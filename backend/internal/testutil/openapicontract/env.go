package openapicontract

import (
	"os"
	"strings"
	"testing"
)

// ConfigureInProcessSweepEnv pins process environment for the in-process OpenAPI
// contract sweep: development rate-limit headroom for ~20k ops/min, and a
// throwaway Stripe webhook secret so signature probes return 400 instead of 500.
// Call before constructing the HTTP handler so config.Load picks up the values.
func ConfigureInProcessSweepEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("RATE_LIMIT_PER_MIN", "100000")
	if strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET")) == "" {
		t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_openapi_contract_probe")
	}
}
