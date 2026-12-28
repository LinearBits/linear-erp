//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestDocumentLocking runs the lock lifecycle against Postgres as the RLS-bound role.
func TestDocumentLocking(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	rlsPool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	entities := entityregistry.NewRegistry()
	original := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
	entities.Register(entityregistry.EntityDefinition{Name: "Document", TableName: "documents"})
	svc := &DefaultService{
		CompositeService: crud.NewCompositeService(
			crud.EntityConfigFor("AuditLog", "system"),
			crud.NewCRUDPort(repository.NewPostgresEntityRepository(rlsPool)),
			nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{},
		),
		dbPool: rlsPool,
	}

	tenantID, otherTenantID := uuid.NewString(), uuid.NewString()
	companyID, secondCompanyID, otherTenantCompanyID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	documentIDs := map[string]string{tenantID: uuid.NewString(), otherTenantID: uuid.NewString()}
	t.Cleanup(func() {
		for _, query := range []string{
			`DELETE FROM document_locks WHERE tenant_id = ANY($1)`,
			`DELETE FROM documents WHERE tenant_id = ANY($1)`,
			`DELETE FROM companies WHERE tenant_id = ANY($1)`,
			`DELETE FROM tenants WHERE id = ANY($1)`,
		} {
			if _, err := admin.Exec(context.Background(), query, []string{tenantID, otherTenantID}); err != nil {
				t.Errorf("clean up locks: %v", err)
			}
		}
	})
	for id, company := range map[string]string{tenantID: companyID, otherTenantID: otherTenantCompanyID} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'lock test')`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Lock test', 'USD')`, company, id); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, `INSERT INTO documents (id, tenant_id, company_id, title, status) VALUES ($3, $1, $2, 'Lock doc', 'draft')`, id, company, documentIDs[id]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Other company', 'USD')`, secondCompanyID, tenantID); err != nil {
		t.Fatal(err)
	}

	asCompany := func(tenantID, companyID, userID string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "manager"})
	}
	alice := asCompany(tenantID, companyID, "alice")
	bob := asCompany(tenantID, companyID, "bob")
	mallory := asCompany(otherTenantID, otherTenantCompanyID, "mallory")
	otherCompany := asCompany(tenantID, secondCompanyID, "eve")
	req := func(action string) types.DocumentLockRequest {
		return types.DocumentLockRequest{Action: action, DocumentType: "Document", DocumentID: documentIDs[tenantID]}
	}
	call := func(ctx context.Context, action string) types.DocumentLockResponse {
		t.Helper()
		res, err := svc.DocumentLocking(ctx, req(action))
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		return res
	}

	if res := call(alice, "lock"); !res.Locked || res.LockedBy != "alice" {
		t.Fatalf("alice lock = %+v", res)
	}
	if res := call(alice, "lock"); !res.Locked {
		t.Fatalf("re-lock by the holder = %+v", res)
	}
	if res := call(bob, "lock"); res.Locked || res.LockedBy != "alice" || res.Error == "" {
		t.Fatalf("bob lock while alice holds = %+v", res)
	}
	if res := call(bob, "refresh"); res.Locked {
		t.Fatalf("bob refreshed alice's lock: %+v", res)
	}
	if res := call(bob, "unlock"); !res.Locked || res.LockedBy != "alice" {
		t.Fatalf("bob released alice's lock: %+v", res)
	}
	// Another company within the same tenant must not inspect, lock, refresh, or unlock Company c1's document.
	for _, action := range []string{"check", "lock", "refresh", "unlock"} {
		if _, err := svc.DocumentLocking(otherCompany, req(action)); err == nil {
			t.Fatalf("company c2 %s succeeded on company c1's document", action)
		}
	}
	for _, action := range []string{"check", "lock", "refresh", "unlock"} {
		if _, err := svc.DocumentLocking(mallory, req(action)); err == nil {
			t.Fatalf("cross-tenant %s succeeded", action)
		}
	}
	own := req("lock")
	own.DocumentID = documentIDs[otherTenantID]
	if res, err := svc.DocumentLocking(mallory, own); err != nil || !res.Locked || res.LockedBy != "mallory" {
		t.Fatalf("other tenant's own lock = %+v, err=%v", res, err)
	}
	if res := call(alice, "refresh"); !res.Locked {
		t.Fatalf("alice refresh = %+v", res)
	}

	// An expired lock is free for the next user.
	if _, err := admin.Exec(ctx, `UPDATE document_locks SET locked_at = now() - interval '2 hours', expires_at = now() - interval '1 minute' WHERE tenant_id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if res := call(alice, "check"); res.Locked {
		t.Fatalf("expired lock reported as held: %+v", res)
	}
	if res := call(alice, "refresh"); res.Locked {
		t.Fatalf("expired lock refreshed: %+v", res)
	}
	if res := call(bob, "lock"); !res.Locked || res.LockedBy != "bob" {
		t.Fatalf("bob lock after expiry = %+v", res)
	}
	if res := call(bob, "unlock"); res.Locked {
		t.Fatalf("bob unlock = %+v", res)
	}
	if res := call(alice, "check"); res.Locked {
		t.Fatalf("lock survived unlock: %+v", res)
	}
}

func TestDocumentLockRequestValidate(t *testing.T) {
	bad := []types.DocumentLockRequest{
		{Action: "steal", DocumentType: "Document", DocumentID: "d"},
		{Action: "lock", DocumentType: "Invoice", DocumentID: "d"},
		{Action: "lock", DocumentType: "Document"},
		{Action: "lock", DocumentType: "Document", DocumentID: "d", TTLMinutes: 61},
		{Action: "lock", DocumentType: "Document", DocumentID: "d", TTLMinutes: -1},
	}
	for _, r := range bad {
		if err := r.Validate(); err == nil {
			t.Errorf("expected %+v to be rejected", r)
		}
	}
	ok := types.DocumentLockRequest{Action: "lock", DocumentType: "Document", DocumentID: "d"}
	if err := ok.Validate(); err != nil || ok.TTL() != 5*time.Minute {
		t.Fatalf("default request: err=%v ttl=%v", err, ok.TTL())
	}
}
