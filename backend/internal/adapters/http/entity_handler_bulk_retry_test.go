package http

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// retryingTxManager runs each transaction body twice, as TxManager does after
// a serialization failure; the second run's result is the one that commits.
type retryingTxManager struct{ testutil.NoOpTxManager }

func (m retryingTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	_ = m.NoOpTxManager.WithTx(ctx, fn)
	return m.NoOpTxManager.WithTx(ctx, fn)
}

func TestEntityHandler_BulkUpdateCountsOneAttemptAfterRetry(t *testing.T) {
	repo := newMockRepo()
	for _, id := range []string{"br-1", "br-2"} {
		_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": id, "name": id, "tenant_id": "test-tenant", "company_id": "test-company"})
	}
	routes := NewEntityHandler(crud.NewCRUDPort(repo), retryingTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "test-user", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(ctx, &platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role})
		routes.ServeHTTP(w, r.WithContext(ctx))
	})
	resp := doEntityPost(t, h, "/Product/bulk-update", map[string]any{
		"items": []map[string]any{{"id": "br-1", "name": "A"}, {"id": "br-2", "name": "B"}},
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("bulk-update: %d %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Data struct {
			Updated int              `json:"updated"`
			Results []map[string]any `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Updated != 2 || len(body.Data.Results) != 2 {
		t.Fatalf("a retried transaction double-counted: updated=%d results=%d", body.Data.Updated, len(body.Data.Results))
	}
}
