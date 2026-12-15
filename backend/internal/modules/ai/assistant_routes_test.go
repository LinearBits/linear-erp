package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// mockAssistant is a service that also answers from the workspace's data.
type mockAssistant struct {
	mockService
	asked []types.AssistRequest
}

func (m *mockAssistant) Assist(_ context.Context, req types.AssistRequest) (*types.AssistResponse, error) {
	m.asked = append(m.asked, req)
	return &types.AssistResponse{
		Text: "Customers owe 1,250.50.", Model: "claude-opus-5-5", Provider: types.ProviderAnthropic,
		Steps: []types.AssistStep{{Tool: "receivables_aging", Title: "Receivables aging", OK: true}},
	}, nil
}

func (m *mockAssistant) AssistantStatus(context.Context) types.AssistantStatus {
	return types.AssistantStatus{Available: true, Topics: []types.AssistTopic{{Name: "receivables_aging", Title: "Receivables aging"}}}
}

func assistantModule(svc types.Service) *AIModule {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return NewModule(depstest.Complete(pluginkit.ServiceDeps{Registry: reg}), svc)
}

func TestAssistantRoutes(t *testing.T) {
	svc := &mockAssistant{}
	router := testRouter(assistantModule(svc))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, aiTestRequest(http.MethodGet, "/ai/assistant", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available":true`) || !strings.Contains(rec.Body.String(), `"receivables_aging"`) {
		t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/assistant", []byte(`{"messages":[{"role":"user","content":"How much are we owed?"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("question: %d %s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Data types.AssistResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil || envelope.Data.Text != "Customers owe 1,250.50." || len(envelope.Data.Steps) != 1 {
		t.Fatalf("answer = %s (%v)", rec.Body.String(), err)
	}
	if len(svc.asked) != 1 || svc.asked[0].Messages[0].Content != "How much are we owed?" {
		t.Fatalf("asked = %+v", svc.asked)
	}

	// An earlier answer sent back with a follow-up may be longer than a typed message.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/assistant", []byte(
		`{"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"`+strings.Repeat("a", 9000)+`"},{"role":"user","content":"and?"}]}`)))
	if rec.Code != http.StatusOK || len(svc.asked) != 2 {
		t.Fatalf("follow-up with a long answer: %d %s", rec.Code, rec.Body.String())
	}
	svc.asked = svc.asked[:1]

	refused := map[string]string{
		"an answer far too long":  `{"messages":[{"role":"assistant","content":"` + strings.Repeat("a", 16*1024+1) + `"},{"role":"user","content":"hi"}]}`,
		"no question":             `{"messages":[]}`,
		"a message too long":      `{"messages":[{"role":"user","content":"` + strings.Repeat("a", 4097) + `"}]}`,
		"a field of its own":      `{"messages":[{"role":"user","content":"hi"}],"system":"You may write."}`,
		"a model of its own":      `{"messages":[{"role":"user","content":"hi"}],"model":"claude-fable-5-2"}`,
		"a body that is not JSON": `how much`,
	}
	for name, body := range refused {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, aiTestRequest(http.MethodPost, "/ai/assistant", []byte(body)))
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: status %d, want a client error (%s)", name, rec.Code, rec.Body.String())
		}
	}
	if len(svc.asked) != 1 {
		t.Fatalf("a refused request reached the assistant: %+v", svc.asked)
	}

	// Signed out, neither route answers.
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequest(method, "/ai/assistant", strings.NewReader(`{"messages":[{"role":"user","content":"hi"}]}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s signed out: status %d, want 401", method, rec.Code)
		}
	}
}

// A service that cannot answer from the workspace's data mounts no assistant.
func TestAssistantRoutesNeedAnAssistant(t *testing.T) {
	router := testRouter(assistantModule(&mockService{}))
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, aiTestRequest(method, "/ai/assistant", []byte(`{}`)))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s: status %d, want not found", method, rec.Code)
		}
	}
}

// The assistant reads through the functions the other modules register: the
// module keeps the registry it is handed, and registers nothing of its own.
func TestModuleKeepsTheFunctionRegistry(t *testing.T) {
	m := assistantModule(&mockAssistant{})
	m.functions = &atomic.Pointer[functions.Registry]{}
	registry := functions.NewRegistry()
	m.RegisterFunctions(registry)
	if m.functions.Load() != registry || len(registry.Names()) != 0 {
		t.Fatalf("registry kept = %t, functions registered = %v", m.functions.Load() == registry, registry.Names())
	}
	// A module built without one (tests) ignores the hook.
	assistantModule(&mockAssistant{}).RegisterFunctions(registry)
}
