package service

import (
	"bytes"
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type stripCostAuthz struct{ readAllAuthz }

func (stripCostAuthz) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	for k, v := range item {
		if k != "cost_price" {
			out[k] = v
		}
	}
	return out
}

type undoScopeAuthz struct {
	authztest.DenyAll
	allowDelete bool
	allowEdit   bool
	scopeDelete bool
	scopeEdit   bool
}

func (a undoScopeAuthz) CheckPermission(_ context.Context, _, action string) error {
	switch action {
	case plugincaps.ActionDelete:
		if a.allowDelete {
			return nil
		}
	case plugincaps.ActionEdit:
		if a.allowEdit {
			return nil
		}
	}
	return apperr.Forbidden("denied")
}

func (a undoScopeAuthz) PassesDataScope(ctx context.Context, _ string, _ map[string]any) bool {
	switch plugincaps.RecordAction(ctx) {
	case plugincaps.ActionDelete:
		return a.scopeDelete
	case plugincaps.ActionEdit:
		return a.scopeEdit
	default:
		return false
	}
}

func TestExportFiltersRejectMetadataAndRawPayload(t *testing.T) {
	called := false
	repo := &mockExportRepo{
		listFunc: func(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
			called = true
			return nil, 0, nil
		},
	}
	svc := NewService(exportTestDeps(repo), 0)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	for _, key := range []string{"metadata", "metadata.internal", "raw_payload", "raw_payload.secret"} {
		var buf bytes.Buffer
		err := svc.ExportCSV(ctx, "Product", map[string]any{key: "x"}, nil, &buf)
		if apperr.HTTPStatus(err) != 400 {
			t.Fatalf("ExportCSV filter %q err = %v (status %d), want 400", key, err, apperr.HTTPStatus(err))
		}
		buf.Reset()
		err = svc.ExportJSON(ctx, "Product", map[string]any{key: "x"}, &buf)
		if apperr.HTTPStatus(err) != 400 {
			t.Fatalf("ExportJSON filter %q err = %v (status %d), want 400", key, err, apperr.HTTPStatus(err))
		}
	}
	if called {
		t.Fatal("repo.List must not be called when filter key is rejected")
	}
}

func TestExportCSV_NoAllowedColumnsReturnsBadRequestWithoutBOM(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
			return []map[string]any{{"id": "p1", "name": "Widget", "cost_price": 4.5}}, 1, nil
		},
	}
	svc := &Service{repo: repo, authz: stripCostAuthz{}, maxRows: 10}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	var buf bytes.Buffer

	err := svc.ExportCSV(ctx, "Product", nil, []string{"cost_price"}, &buf)
	if apperr.HTTPStatus(err) != 400 {
		t.Fatalf("ExportCSV err = %v (status %d), want 400", err, apperr.HTTPStatus(err))
	}
	if buf.Len() != 0 {
		t.Fatalf("expected no output or BOM on 400, got %q", buf.String())
	}
}

func TestImportUndo_EnforcesEditPermissionAndDeleteEditScopesForArchiveOnlyEntity(t *testing.T) {
	reg := entityregistry.NewRegistry()
	reg.Register(entityregistry.EntityDefinition{Name: "ImportHistory", TableName: "import_histories"})
	reg.Register(entityregistry.EntityDefinition{Name: "Customer", TableName: "customers"})
	prevReg := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(reg)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(prevReg) })
	entitypolicy.RegisterEntitySupport("ImportHistory", entitypolicy.SupportImplemented)
	entitypolicy.RegisterEntitySupport("Customer", entitypolicy.SupportImplemented)
	t.Cleanup(func() {
		entitypolicy.UnregisterEntitySupport("ImportHistory")
		entitypolicy.UnregisterEntitySupport("Customer")
	})
	entitypolicy.Register("ImportHistory", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	entitypolicy.Register("Customer", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	run := ImportRun{Entity: "Customer", OnMatch: matchAdd}

	denyEdit := undoScopeAuthz{allowDelete: true, allowEdit: false}
	if err := (&ImportService{authz: denyEdit}).mayUndo(ctx, run); !apperr.IsForbidden(err) {
		t.Fatalf("mayUndo without edit permission err = %v, want 403", err)
	}

	allowBoth := undoScopeAuthz{allowDelete: true, allowEdit: true}
	if err := (&ImportService{authz: allowBoth}).mayUndo(ctx, run); err != nil {
		t.Fatalf("mayUndo with delete+edit failed: %v", err)
	}

	repo := testutil.NewMockEntityRepository()
	record := map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "phone": "555-0100"}

	for name, auth := range map[string]undoScopeAuthz{
		"out of delete scope": {allowDelete: true, allowEdit: true, scopeDelete: false, scopeEdit: true},
		"out of edit scope":   {allowDelete: true, allowEdit: true, scopeDelete: true, scopeEdit: false},
	} {
		access := entityaccess.New(crud.NewCRUDPort(repo), nil, auth, nil)
		svc := &ImportService{authz: auth, access: access}
		_, err := svc.remove(ctx, "Customer", record)
		if !apperr.IsForbidden(err) {
			t.Fatalf("%s: remove err = %v, want 403", name, err)
		}
	}
}
