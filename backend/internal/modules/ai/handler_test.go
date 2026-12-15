package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// mockService is a simple mock for testing the handlers.
type mockService struct{}

func (m *mockService) GenerateText(ctx context.Context, req types.GenerateRequest) (*types.GenerateResponse, error) {
	return &types.GenerateResponse{Text: "mock completion"}, nil
}
func (m *mockService) GenerateSimple(ctx context.Context, prompt, systemPrompt, model string) (string, string, string, error) {
	return "mock", "mock", "mock", nil
}
func (m *mockService) Chat(ctx context.Context, req types.ChatRequest) (*types.GenerateResponse, error) {
	return &types.GenerateResponse{Text: "mock chat response"}, nil
}
func (m *mockService) GenerateImage(ctx context.Context, prompt string) (string, error) {
	return "https://img.example/mock.png", nil
}
func (m *mockService) GetProvider(ctx context.Context) string {
	return "mock"
}

func setupTestModule() *AIModule {
	svc := &mockService{}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return NewModule(depstest.Complete(pluginkit.ServiceDeps{Registry: reg}), svc)
}

func testRouter(m *AIModule) *chi.Mux {
	r := chi.NewRouter()
	m.RegisterRoutes(r)
	return r
}

func aiTestRequest(method, path string, body []byte) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	claims := &platformauth.Claims{
		UserID:   "test-user",
		Role:     "tenant_admin",
		TenantID: "test-tenant",
	}
	return req.WithContext(platformhttp.WithClaimsForTest(req.Context(), claims))
}

func TestHandleChat(t *testing.T) {
	m := setupTestModule()
	router := testRouter(m)

	reqBody := map[string]any{
		"messages": []map[string]any{
			{"role": "user", "content": "Hello"},
		},
	}
	b, _ := json.Marshal(reqBody)
	req := aiTestRequest("POST", "/ai/chat", b)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

// Only the assistant chat is served over HTTP.
func TestOnlyChatIsRouted(t *testing.T) {
	router := testRouter(setupTestModule())
	for _, path := range []string{"/ai/generate", "/ai/analyze", "/ai/commands"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, aiTestRequest("POST", path, []byte(`{}`)))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s: status %d, want not found", path, rec.Code)
		}
	}
}

// The AI capability is registered with the other capabilities, after every
// module is constructed.
func TestRegisterCapabilitiesProvidesAI(t *testing.T) {
	m := setupTestModule()
	reg := pluginkit.NewServiceRegistry()
	m.RegisterCapabilities(reg, nil)
	if !reg.Has(plugincaps.CapAI) {
		t.Fatal("CapAI not registered")
	}
}

// Every authenticated request already counts against the API-wide budget of
// its tenant. The AI routes' own limit is a separate budget: the tenant's
// other traffic must not use it up.
func TestAIRateLimitIsSeparateFromTheTenantAPIBudget(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		_ = rdb.Close()
		mr.Close()
	})
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	m := NewModule(depstest.Complete(pluginkit.ServiceDeps{Registry: reg, Redis: rdb}), &mockService{})

	// The authenticated chain in front of every module route.
	router := chi.NewRouter()
	router.Use(ratelimit.TenantRateLimitMiddleware(rdb, 6000))
	router.Get("/ping", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	m.RegisterRoutes(router)

	call := func(method, path, tenantID string) int {
		req := aiTestRequest(method, path, []byte(`{"messages":[{"role":"user","content":"Hello"}]}`))
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: tenantID}))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	for range 2 * aiHTTPRateLimitPerMinute {
		if code := call(http.MethodGet, "/ping", "tenant-1"); code != http.StatusOK {
			t.Fatalf("ordinary request: status %d", code)
		}
	}
	for i := range aiHTTPRateLimitPerMinute {
		if code := call(http.MethodPost, "/ai/chat", "tenant-1"); code != http.StatusOK {
			t.Fatalf("chat %d after the tenant's other requests: status %d", i+1, code)
		}
	}
	if code := call(http.MethodPost, "/ai/chat", "tenant-1"); code != http.StatusTooManyRequests {
		t.Fatalf("chat over the AI limit: status %d, want 429", code)
	}
	if code := call(http.MethodPost, "/ai/chat", "tenant-2"); code != http.StatusOK {
		t.Fatalf("another tenant's chat: status %d", code)
	}
	if code := call(http.MethodGet, "/ping", "tenant-1"); code != http.StatusOK {
		t.Fatalf("ordinary request after the AI limit: status %d", code)
	}
}

// Opening the assistant or a report page asks GET /ai/assistant, which calls
// no model: it must not use up the budget the questions themselves need.
func TestAIRateLimitCountsOnlyModelCalls(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		_ = rdb.Close()
		mr.Close()
	})
	for name, redisClient := range map[string]*redis.Client{"shared": rdb, "in memory": nil} {
		t.Run(name, func(t *testing.T) {
			reg := pluginkit.NewServiceRegistry()
			reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
			m := NewModule(depstest.Complete(pluginkit.ServiceDeps{Registry: reg, Redis: redisClient}), &mockAssistant{})
			router := testRouter(m)
			call := func(method string) int {
				req := aiTestRequest(method, "/ai/assistant", []byte(`{"messages":[{"role":"user","content":"Hello"}]}`))
				req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-" + name}))
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				return rec.Code
			}
			for i := range 2 * aiHTTPRateLimitPerMinute {
				if code := call(http.MethodGet); code != http.StatusOK {
					t.Fatalf("status check %d: status %d", i+1, code)
				}
			}
			for i := range aiHTTPRateLimitPerMinute {
				if code := call(http.MethodPost); code != http.StatusOK {
					t.Fatalf("question %d after the status checks: status %d", i+1, code)
				}
			}
			if code := call(http.MethodPost); code != http.StatusTooManyRequests {
				t.Fatalf("question over the AI limit: status %d, want 429", code)
			}
		})
	}
}
