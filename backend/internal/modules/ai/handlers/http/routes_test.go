package aihttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	aitypes "github.com/LinearBits/linear-erp/internal/modules/ai/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type stubPredictions struct {
	called bool
}

func (s *stubPredictions) List(context.Context, string, string, string, int) ([]aitypes.PredictionRecord, error) {
	s.called = true
	return []aitypes.PredictionRecord{}, nil
}

func (s *stubPredictions) Summary(context.Context) ([]aitypes.PredictionTaskSummary, error) {
	s.called = true
	return []aitypes.PredictionTaskSummary{}, nil
}

type allowOnlyAI struct {
	authztest.DenyAll
}

func (allowOnlyAI) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "ai" {
		return nil
	}
	return apperr.Forbidden("permission denied")
}

func TestProtectedRouteRequiresAuth(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/ai", func(r chi.Router) {
		NewRoutes(nil, nil, authztest.RealAuthorizationPort()).Mount(r)
	})
	req := httptest.NewRequest(http.MethodPost, "/ai/chat", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestPredictionsRoute_DeniesUnknownAndUnauthorizedTasks(t *testing.T) {
	preds := &stubPredictions{}
	r := chi.NewRouter()
	r.Route("/ai", func(r chi.Router) {
		NewRoutes(nil, nil, allowOnlyAI{}).WithPredictions(preds).Mount(r)
	})
	authCtx := func(req *http.Request) *http.Request {
		return req.WithContext(context.WithValue(req.Context(), platformauth.ClaimsContextKey, &platformauth.Claims{UserID: "u1"}))
	}

	for _, url := range []string{
		"/ai/predictions?task=unknown.secret_task",
		"/ai/predictions?task=anomaly.ap_anomaly",
		"/ai/predictions?entity_type=SecretEntity",
		"/ai/predictions?entity_type=Customer",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, authCtx(httptest.NewRequest(http.MethodGet, url, nil)))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: got %d, want 403 (body: %s)", url, rec.Code, rec.Body.String())
		}
		if preds.called {
			t.Fatalf("%s: prediction provider must not be called when forbidden", url)
		}
	}
}
