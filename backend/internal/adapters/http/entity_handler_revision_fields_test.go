package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A revision snapshot is the whole row, so the history route must redact it
// like a read of the record: it used to return the fields the caller's role
// may not see (an employee's salary and bank details, a hidden cost).
func TestEntityRevisionsOmitReadRestrictedFields(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(context.Background(), "Product", map[string]any{"id": "p-1", "name": "Widget", "cost": 5})
	_, _ = repo.Create(context.Background(), "entity_revisions", map[string]any{
		"id": "rev-1", "entity_name": "Product", "entity_id": "p-1",
		"previous_data": map[string]any{"id": "p-1", "name": "Widget", "cost": 3, "price": 1234567890123456789},
		"new_data":      map[string]any{"id": "p-1", "name": "Widget", "cost": 5},
	})
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, restrictedAuth{}).Routes()
	req := httptest.NewRequest(http.MethodGet, "/Product/p-1/revisions", nil)
	ctx := tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	ctx = platformhttp.WithClaimsForTest(ctx, &platformauth.Claims{UserID: "u1", TenantID: "t1", Role: "admin"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("list revisions: %d %s", rec.Code, rec.Body.String())
	}

	var out struct {
		Data struct {
			Items []struct {
				PreviousData map[string]json.RawMessage `json:"previous_data"`
				NewData      map[string]json.RawMessage `json:"new_data"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Data.Items) != 1 {
		t.Fatalf("unexpected response (%v): %s", err, rec.Body.String())
	}
	rev := out.Data.Items[0]
	for name, snapshot := range map[string]map[string]json.RawMessage{"previous_data": rev.PreviousData, "new_data": rev.NewData} {
		if _, leaked := snapshot["cost"]; leaked {
			t.Fatalf("%s leaked a read-restricted field: %s", name, rec.Body.String())
		}
		if string(snapshot["name"]) != `"Widget"` {
			t.Fatalf("%s lost a readable field: %s", name, rec.Body.String())
		}
	}
	if got := string(rev.PreviousData["price"]); got != "1234567890123456789" {
		t.Fatalf("snapshot number was rewritten: %s", got)
	}
}
