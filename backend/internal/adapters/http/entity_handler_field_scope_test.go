package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// restrictedAuth hides "cost" from reads and puts records named "restricted"
// outside the caller's data scope.
type restrictedAuth struct{ testPlatformAuthPort }

func (restrictedAuth) StripReadRestrictedFields(_ context.Context, _ string, record map[string]any) map[string]any {
	out := make(map[string]any, len(record))
	for k, v := range record {
		if k != "cost" {
			out[k] = v
		}
	}
	return out
}

func (restrictedAuth) PassesDataScope(_ context.Context, _ string, record map[string]any) bool {
	return record["name"] != "restricted"
}

func restrictedEntityHandler() http.Handler {
	h := NewEntityHandler(crud.NewCRUDPort(newMockRepo()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, restrictedAuth{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(ctx, &platformauth.Claims{UserID: "u1", TenantID: "t1", Role: "admin"})
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func postJSON(t *testing.T, h http.Handler, method, path string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestEntityCreateResponseOmitsReadRestrictedFields(t *testing.T) {
	rec := postJSON(t, restrictedEntityHandler(), http.MethodPost, "/Product", map[string]any{"name": "Widget", "cost": 3})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if _, leaked := out["cost"]; leaked {
		t.Fatalf("create response leaked a read-restricted field: %v", out)
	}
}

func TestEntityCreateOutsideDataScopeIsRefused(t *testing.T) {
	rec := postJSON(t, restrictedEntityHandler(), http.MethodPost, "/Product", map[string]any{"name": "restricted"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for a row outside the data scope, got %d %s", rec.Code, rec.Body.String())
	}
}

type repoWithFirstPageTotal struct{ *mockRepo }

func (r repoWithFirstPageTotal) QueryEntityPage(
	_ context.Context, _ string, _ plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	total := int64(2)
	return plugincaps.QueryPageResult{
		Items: []map[string]any{
			{"id": "public", "name": "visible"},
			{"id": "private", "name": "restricted"},
		},
		FirstPageTotal: &total,
	}, nil
}

func TestAdvancedListKeepsTotalPendingWhenScopeRemovesARow(t *testing.T) {
	handler := NewEntityHandler(crud.NewCRUDPort(repoWithFirstPageTotal{newMockRepo()}), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, restrictedAuth{})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/Product", nil)
	handler.executeAdvancedListPlan(w, req, normalizedListRequest{
		entity: "Product", service: handler.getService("Product"),
		limit: 10, page: 1, countMode: countModePending, includeItems: true, responseModePaginated: true,
	}, listQueryOpts{})

	var result struct {
		Data struct {
			Items        []map[string]any `json:"items"`
			Total        int              `json:"total"`
			TotalPending bool             `json:"total_pending"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || len(result.Data.Items) != 1 || result.Data.Total != 0 || !result.Data.TotalPending {
		t.Fatalf("expected one visible row and a pending total, got %d %s", w.Code, w.Body.String())
	}
}
