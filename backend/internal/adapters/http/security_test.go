package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestSecurity(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping security test in short mode")
	}

	t.Run("protected endpoints require Authorization header", func(t *testing.T) {
		jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
		authMW := platformhttp.AuthMiddleware(jwtMgr)

		repo := newMockRepoForSecurity()
		funcHandler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}

		r := chi.NewRouter()
		r.With(authMW).Mount("/functions", funcHandler.Routes())

		body, _ := json.Marshal(map[string]any{"tenant_id": "test"})
		req := httptest.NewRequest(http.MethodPost, "/functions/getUsers", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without auth, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("protected endpoints accept valid Bearer token", func(t *testing.T) {
		jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
		authMW := platformhttp.AuthMiddleware(jwtMgr)

		token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("user-1", "tenant-1", "user@test.com", ""))
		if err != nil {
			t.Fatalf("generate token: %v", err)
		}

		repo := newMockRepoForSecurity()
		funcHandler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}

		r := chi.NewRouter()
		r.With(authMW).Mount("/functions", funcHandler.Routes())

		body, _ := json.Marshal(map[string]any{"tenant_id": "test"})
		req := httptest.NewRequest(http.MethodPost, "/functions/getUsers", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)

		if rec.Code == http.StatusUnauthorized {
			t.Fatalf("expected non-401 with valid token, got 401: %s", rec.Body.String())
		}
	})

	t.Run("invalid token returns 401", func(t *testing.T) {
		jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
		authMW := platformhttp.AuthMiddleware(jwtMgr)

		repo := newMockRepoForSecurity()
		funcHandler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}

		r := chi.NewRouter()
		r.With(authMW).Mount("/functions", funcHandler.Routes())

		body, _ := json.Marshal(map[string]any{"tenant_id": "test"})
		req := httptest.NewRequest(http.MethodPost, "/functions/getUsers", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer invalid-token-here")
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for invalid token, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("auth login rejects empty credentials", func(t *testing.T) {
		svc := newStubAuthForIntegration()
		handler := authhttp.NewAuthHandler(integrationHandlerDeps(svc), nil, nil)

		body, _ := json.Marshal(map[string]string{"email": "", "password": ""})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.HandleLogin(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for empty credentials, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func newMockRepoForSecurity() repository.EntityRepository {
	return &mockRepoForSecurity{data: map[string]map[string]map[string]any{}}
}

type mockRepoForSecurity struct {
	data map[string]map[string]map[string]any
}

func (m *mockRepoForSecurity) List(
	_ context.Context,
	entity string,
	_ map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return []map[string]any{}, 0, nil
}

func (m *mockRepoForSecurity) ListForUpdate(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return []map[string]any{}, 0, nil
}

func (m *mockRepoForSecurity) ListWithCursor(
	_ context.Context,
	_ string,
	_ map[string]any,
	_ int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	return []map[string]any{}, 0, 0, nil
}

func (m *mockRepoForSecurity) Get(_ context.Context, entity, id string) (map[string]any, error) {
	return nil, nil
}

func (m *mockRepoForSecurity) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	return payload, nil
}

func (m *mockRepoForSecurity) Update(
	_ context.Context,
	entity, id string,
	payload map[string]any,
) (map[string]any, error) {
	return payload, nil
}

func (m *mockRepoForSecurity) Delete(_ context.Context, entity, id string) (bool, error) {
	return true, nil
}

func (m *mockRepoForSecurity) HardDelete(_ context.Context, entity, id string) (bool, error) {
	return true, nil
}

func (m *mockRepoForSecurity) Archive(_ context.Context, entity, id string, _ string) (map[string]any, error) {
	return map[string]any{"id": id, "archived": true}, nil
}

func (m *mockRepoForSecurity) Restore(_ context.Context, entity, id string) (map[string]any, error) {
	return map[string]any{"id": id, "archived": false}, nil
}

func (m *mockRepoForSecurity) Void(_ context.Context, entity, id string, _ string) (map[string]any, error) {
	return map[string]any{"id": id}, nil
}

func (m *mockRepoForSecurity) Search(
	_ context.Context,
	entity, query string,
	_ []string,
	limit int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (m *mockRepoForSecurity) ListData(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (m *mockRepoForSecurity) Count(_ context.Context, _ string, _ map[string]any) (int64, error) {
	return 0, nil
}

func (m *mockRepoForSecurity) SearchPage(
	_ context.Context,
	_, _ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (m *mockRepoForSecurity) SearchPageData(
	_ context.Context,
	_, _ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (m *mockRepoForSecurity) SearchCount(_ context.Context, _, _ string, _ []string) (int64, error) {
	return 0, nil
}

func (m *mockRepoForSecurity) QueryEntityPage(
	_ context.Context,
	_ string,
	_ plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (m *mockRepoForSecurity) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams, cb func(map[string]any) error) error {
	return nil
}

func (m *mockRepoForSecurity) CountEntity(_ context.Context, _ string, _ plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (m *mockRepoForSecurity) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (m *mockRepoForSecurity) Sum(_ context.Context, entity, column string, _ map[string]any) (float64, error) {
	return 0, nil
}

func (m *mockRepoForSecurity) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (m *mockRepoForSecurity) ResolveRegisterHome(_ context.Context, _ string) (string, string, error) {
	return "", "", errors.New("not found")
}
