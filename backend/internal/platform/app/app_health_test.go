package app

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/testutil/openapicontract"
)

func TestOperatorRoutesByRuntimeMode(t *testing.T) {
	const opsToken = "operator-test-token"
	standalone, embedded := chi.NewRouter(), chi.NewRouter()
	registerHealthChecksWithMode(standalone, nil, nil, nil, &audit.WorkerPool{}, nil, nil, nil, &atomic.Bool{}, opsToken, false)
	registerHealthChecksWithMode(embedded, nil, nil, nil, &audit.WorkerPool{}, nil, nil, nil, &atomic.Bool{}, opsToken, true)

	for _, tc := range []struct {
		name       string
		handler    http.Handler
		path       string
		remoteAddr string
		auth       string
		want       int
	}{
		{"standalone version on loopback", standalone, "/version", "127.0.0.1:49152", "", http.StatusOK},
		{"standalone workers on loopback", standalone, "/workerz", "127.0.0.1:49152", "", http.StatusOK},
		{"embedded workers on loopback", embedded, "/workerz", "127.0.0.1:49152", "", http.StatusOK},
		{"embedded metrics on loopback", embedded, "/metrics", "127.0.0.1:49152", "", http.StatusOK},
		{"embedded version absent", embedded, "/version", "127.0.0.1:49152", "", http.StatusNotFound},
		{"remote workers with user token", embedded, "/workerz", "", "user-token", http.StatusNotFound},
		{"remote metrics without token", embedded, "/metrics", "", "", http.StatusNotFound},
		{"remote metrics with user token", embedded, "/metrics", "", "user-token", http.StatusNotFound},
		{"remote version without token", standalone, "/version", "", "", http.StatusNotFound},
		{"remote workers with ops token", embedded, "/workerz", "", opsToken, http.StatusOK},
		{"remote metrics with ops token", embedded, "/metrics", "", opsToken, http.StatusOK},
		{"remote version with ops token", standalone, "/version", "", opsToken, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := &openapicontract.HandlerTransport{Handler: tc.handler, RemoteAddr: tc.remoteAddr}
			if tc.auth != "" {
				transport.SetAuthorization(tc.auth)
			}
			status, body, err := transport.Execute(http.MethodGet, tc.path, nil)
			if err != nil || status != tc.want {
				t.Fatalf("GET %s: status=%d error=%v, want=%d; body=%s", tc.path, status, err, tc.want, body)
			}
			if status == http.StatusOK && tc.path != "/metrics" && !json.Valid(body) {
				t.Fatalf("GET %s returned invalid JSON: %s", tc.path, body)
			}
			if status == http.StatusOK && tc.path == "/metrics" && len(body) == 0 {
				t.Fatalf("GET %s returned empty metrics payload", tc.path)
			}
		})
	}
}
