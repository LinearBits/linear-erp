package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type spyListRepo struct {
	*mockRepo
	lastFilters map[string]any
}

func (s *spyListRepo) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	s.lastFilters = make(map[string]any, len(filters))
	for k, v := range filters {
		s.lastFilters[k] = v
	}
	return s.mockRepo.List(ctx, entity, filters, limit, offset)
}

func TestPrefetchBulkEntities_RequestsFullRowAndSkipsTotal(t *testing.T) {
	base := newMockRepo()
	base.data["Product"] = map[string]map[string]any{
		"p1": {"id": "p1", "name": "Prod 1", "created_by": "u1"},
	}
	spy := &spyListRepo{mockRepo: base}
	svc := crud.NewCRUDService(
		crud.EntityConfig{Module: "catalog", EntityName: "Product"},
		crud.NewCRUDPort(spy),
		nil,
		nil,
		testutil.BusOutbox{},
		testutil.NoOpTxManager{},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company"})

	got, err := prefetchBulkEntities(ctx, svc, []string{"p1"})
	if err != nil {
		t.Fatalf("prefetchBulkEntities failed: %v", err)
	}
	if _, ok := got["p1"]; !ok {
		t.Fatalf("expected prefetched p1 row, got %+v", got)
	}
	if spy.lastFilters["__full_row"] != true {
		t.Fatalf("expected __full_row=true in bulk prefetch filter, got %#v", spy.lastFilters)
	}
	if spy.lastFilters["__skip_total"] != true {
		t.Fatalf("expected __skip_total=true in bulk prefetch filter, got %#v", spy.lastFilters)
	}
}

type selectiveFieldAuthPort struct {
	testPlatformAuthPort
	denied map[string]bool
}

func (p selectiveFieldAuthPort) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	out := p.testPlatformAuthPort.StripUnpermittedFields(ctx, entity, data, action)
	for k := range p.denied {
		delete(out, k)
	}
	return out
}

func TestEntityHandlerRollback_IgnoresStrippedSystemAndRestrictedFields(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(context.Background(), "PurchaseOrder", map[string]any{
		"id":         "po-rb",
		"status":     "draft",
		"notes":      "current note",
		"updated_at": "2026-02-01T00:00:00Z",
		"version":    2,
		"created_by": "user-a",
	})
	_, _ = repo.Create(context.Background(), "entity_revisions", map[string]any{
		"id":          "rev-rb",
		"entity_name": "PurchaseOrder",
		"entity_id":   "po-rb",
		"previous_data": map[string]any{
			"id":         "po-rb",
			"status":     "draft",
			"notes":      "older note",
			"updated_at": "2026-01-01T00:00:00Z",
			"version":    1,
			"created_by": "user-a",
		},
	})
	entitypolicy.Register("PurchaseOrder", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
	})

	allowNotesHandler := NewEntityHandler(
		crud.NewCRUDPort(repo),
		testutil.NoOpTxManager{},
		nil,
		testutil.BusOutbox{},
		selectiveFieldAuthPort{denied: map[string]bool{"updated_at": true, "version": true, "created_by": true}},
	).Routes()

	withAdmin := func(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
		scope := tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "test-user", Role: "admin"}
		ctx := tenant.WithScope(req.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(ctx, &authcore.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}

	req := httptest.NewRequest(http.MethodPost, "/PurchaseOrder/po-rb/rollback/rev-rb", nil)
	resp := withAdmin(allowNotesHandler, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("rollback with only stripped metadata/system diffs denied should succeed, got %d body=%s", resp.Code, resp.Body.String())
	}

	// Changing a non-stripped field the caller cannot edit must still be rejected.
	denyNotesHandler := NewEntityHandler(
		crud.NewCRUDPort(repo),
		testutil.NoOpTxManager{},
		nil,
		testutil.BusOutbox{},
		selectiveFieldAuthPort{denied: map[string]bool{"notes": true}},
	).Routes()
	_, _ = repo.Update(context.Background(), "PurchaseOrder", "po-rb", map[string]any{"notes": "changed again"})
	req2 := httptest.NewRequest(http.MethodPost, "/PurchaseOrder/po-rb/rollback/rev-rb", nil)
	resp2 := withAdmin(denyNotesHandler, req2)
	if resp2.Code != http.StatusForbidden {
		t.Fatalf("rollback changing uneditable non-stripped field must be 403, got %d body=%s", resp2.Code, resp2.Body.String())
	}
}
