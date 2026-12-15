package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// gateWritePool is an empty database that counts writes to tenant_settings.
type gateWritePool struct {
	emptyPool
	mu     sync.Mutex
	writes int
}

func (p *gateWritePool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "tenant_settings") {
		p.mu.Lock()
		p.writes++
		p.mu.Unlock()
	}
	return p.emptyPool.Exec(ctx, sql, args...)
}

// The logic approval gate is a tenant setting: it applies to every company of
// the tenant. A company administrator may approve logic changes in their
// company but may not switch the gate for all of them; a tenant administrator
// may. The read says which, so the Governance switch can be read-only.
func TestLogicApprovalGate_OnlyATenantAdminChangesIt(t *testing.T) {
	pool := &gateWritePool{}
	h := newDelegateTestHandler(t, pool)
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/logic/approval-gate", h.GetLogicApprovalGate)
	r.Put("/tenants/{tenantId}/logic/approval-gate", h.SetLogicApprovalGate)
	call := func(role, method, body string) (*httptest.ResponseRecorder, map[string]any) {
		req := httptest.NewRequest(method, "/tenants/t1/logic/approval-gate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var env struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		return rec, env.Data
	}

	rec, _ := call("company_admin", http.MethodPut, `{"enabled":false}`)
	if rec.Code != http.StatusForbidden || pool.writes != 0 {
		t.Fatalf("company admin PUT: status=%d writes=%d body=%s, want 403 and no write", rec.Code, pool.writes, rec.Body.String())
	}
	if _, data := call("company_admin", http.MethodGet, ""); data["canChange"] != false {
		t.Fatalf("company admin GET canChange = %v, want false", data["canChange"])
	}

	rec, _ = call("tenant_admin", http.MethodPut, `{"enabled":true}`)
	if rec.Code != http.StatusOK || pool.writes != 1 {
		t.Fatalf("tenant admin PUT: status=%d writes=%d body=%s, want 200 and one write", rec.Code, pool.writes, rec.Body.String())
	}
	if _, data := call("tenant_admin", http.MethodGet, ""); data["canChange"] != true {
		t.Fatalf("tenant admin GET canChange = %v, want true", data["canChange"])
	}
}
