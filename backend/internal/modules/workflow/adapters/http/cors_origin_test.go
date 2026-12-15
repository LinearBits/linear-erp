package workflowhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestIsAllowedOrigin(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	h := NewRoutes(nil, []string{"https://app.example.com", "https://*.preview.example.com", "http://localhost:5174"})
	cases := []struct {
		origin string
		want   bool
	}{
		{"", false},
		{"https://app.example.com", true},
		{"https://app.example.com/", true},
		{"https://acme.preview.example.com", true},
		{"https://evil.example", false},
		{"https://app.example.com.evil.example", false},
		{"https://evil.example/?https://app.example.com", false},
		// Loopback hosts stand in for each other only on a listed scheme and port.
		{"http://127.0.0.1:5174", true},
		{"http://localhost:9999", true},
		{"https://localhost.attacker.example", false},
		{"http://localhost.attacker.example:5174", false},
	}
	for _, tc := range cases {
		if got := h.IsAllowedOrigin(tc.origin); got != tc.want {
			t.Errorf("IsAllowedOrigin(%q) = %v, want %v", tc.origin, got, tc.want)
		}
	}
}

func TestIsAllowedOrigin_NoConfiguredOriginAllowsNone(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := NewRoutes(nil, nil)
	for _, origin := range []string{"https://app.example.com", "http://localhost:5174", "null"} {
		if h.IsAllowedOrigin(origin) {
			t.Errorf("IsAllowedOrigin(%q) = true with an empty allow-list", origin)
		}
	}
}

type publicHandlersStub struct{ served []string }

func (s *publicHandlersStub) record(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		s.served = append(s.served, name)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *publicHandlersStub) TriggerHTTP(w http.ResponseWriter, r *http.Request) {
	s.record("http")(w, r)
}
func (s *publicHandlersStub) GetPublicSharedWorkflow(w http.ResponseWriter, r *http.Request) {
	s.record("share")(w, r)
}
func (s *publicHandlersStub) ServeWS(w http.ResponseWriter, r *http.Request) {
	s.record("ws")(w, r)
}

func TestMountPublic_RegistersEveryPublicRoute(t *testing.T) {
	stub := &publicHandlersStub{}
	r := chi.NewRouter()
	NewRoutes(nil, []string{"https://app.example.com"}).MountPublic(r, stub)

	requests := []struct{ method, path, want string }{
		{http.MethodPost, "/trigger/t1/workflows/wf-1", "http"},
		{http.MethodGet, "/share/token-1", "share"},
		{http.MethodGet, "/tenants/t1/ws/wf-1", "ws"},
	}
	for _, req := range requests {
		stub.served = nil
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(req.method, req.path, nil))
		if len(stub.served) != 1 || stub.served[0] != req.want {
			t.Errorf("%s %s reached %v (status %d), want %s", req.method, req.path, stub.served, rec.Code, req.want)
		}
	}
}

// The email and bot routes had no limit of their own: a holder of a valid
// signature could start runs as fast as the shared public limiter allowed.
func TestMountPublic_LimitsEachTriggerPerWorkflowAndClient(t *testing.T) {
	cases := []struct {
		name, method, path, otherWorkflow string
		limit                             int
	}{
		{"http", http.MethodPost, "/trigger/t1/workflows/wf-1", "/trigger/t1/workflows/wf-2", httpTriggerPerMinute},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			NewRoutes(nil, nil).MountPublic(r, &publicHandlersStub{})
			call := func(path string) int {
				req := httptest.NewRequest(tc.method, path, nil)
				req.RemoteAddr = "203.0.113.7:4000"
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				return rec.Code
			}
			for i := 0; i < tc.limit; i++ {
				if code := call(tc.path); code != http.StatusNoContent {
					t.Fatalf("request %d of %d was refused with %d", i+1, tc.limit, code)
				}
			}
			if code := call(tc.path); code != http.StatusTooManyRequests {
				t.Fatalf("request over the limit answered %d, want 429", code)
			}
			if code := call(tc.otherWorkflow); code != http.StatusNoContent {
				t.Fatalf("another workflow shares the bucket: status %d", code)
			}
		})
	}
}
