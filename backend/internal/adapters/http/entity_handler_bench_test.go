package http_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func benchEntityHandler(b *testing.B) *http.Handler {
	b.Helper()
	repo := newMockRepoForContract()
	for i := 0; i < 50; i++ {
		id := fmt.Sprintf("bench-id-%d", i)
		_, _ = repo.Create(
			tenant.WithScope(
				b.Context(),
				tenant.Scope{TenantID: "bench-tenant", CompanyID: "bench-company", UserID: "bench-user", Role: "admin"},
			),
			"Product",
			map[string]any{"id": id, "name": fmt.Sprintf("Product %d", i), "status": "active"},
		)
	}
	eh := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	handler := withAdminScope(eh.Routes())
	return &handler
}

func BenchmarkEntityList(b *testing.B) {
	handler := *benchEntityHandler(b)
	body, _ := json.Marshal(map[string]any{"limit": 20, "page": 1})

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/Product/list", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(
			tenant.WithScope(
				req.Context(),
				tenant.Scope{TenantID: "bench-tenant", CompanyID: "bench-company", UserID: "bench-user", Role: "admin"},
			),
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	}
}

func BenchmarkEntitySearch(b *testing.B) {
	handler := *benchEntityHandler(b)
	body, _ := json.Marshal(map[string]any{"q": "Product", "limit": 20})

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/Product/search", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(
			tenant.WithScope(
				req.Context(),
				tenant.Scope{TenantID: "bench-tenant", CompanyID: "bench-company", UserID: "bench-user", Role: "admin"},
			),
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	}
}

func BenchmarkEntityCreate(b *testing.B) {
	handler := *benchEntityHandler(b)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		body, _ := json.Marshal(map[string]any{
			"id":   fmt.Sprintf("create-bench-%d", i),
			"name": fmt.Sprintf("Bench Created %d", i),
		})
		req := httptest.NewRequest(http.MethodPost, "/Product/", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(
			tenant.WithScope(
				req.Context(),
				tenant.Scope{TenantID: "bench-tenant", CompanyID: "bench-company", UserID: "bench-user", Role: "admin"},
			),
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			b.Fatalf("expected 201/200, got %d: %s", rec.Code, rec.Body.String())
		}
	}
}

func BenchmarkEntityGet(b *testing.B) {
	handler := *benchEntityHandler(b)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/Product/bench-id-%d", i%50), nil)
		req = req.WithContext(
			tenant.WithScope(
				req.Context(),
				tenant.Scope{TenantID: "bench-tenant", CompanyID: "bench-company", UserID: "bench-user", Role: "admin"},
			),
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	}
}
