package crud

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCRUDService_CaptureRevision(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	cfg := EntityConfig{
		EntityName:     "TestEntity",
		Module:         "test",
		EnableRevision: true,
	}
	svc := NewCRUDService(cfg, NewCRUDPort(repo), nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1",
	})

	// Initial data
	id := "e1"
	initial := map[string]any{
		"id": id, "name": "initial", "tenant_id": "t1", "company_id": "c1",
	}
	repo.Seed("TestEntity", initial)

	// Update data
	update := map[string]any{"name": "updated"}
	_, err := svc.Update(ctx, id, update)
	if err != nil {
		t.Fatal(err)
	}

	// Verify revision
	revs, _, err := repo.List(ctx, "entity_revisions", map[string]any{"entity_id": id}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(revs) != 1 {
		t.Fatalf("expected 1 revision, got %d", len(revs))
	}

	rev := revs[0]
	if Stringify(rev["entity_name"]) != "TestEntity" {
		t.Errorf("expected entity_name TestEntity, got %s", rev["entity_name"])
	}

	var changed []string
	switch cf := rev["changed_fields"].(type) {
	case []string:
		changed = cf
	case string:
		_ = json.Unmarshal([]byte(cf), &changed)
	case []byte:
		_ = json.Unmarshal(cf, &changed)
	default:
		t.Logf("changed_fields type: %T", rev["changed_fields"])
	}

	found := false
	for _, f := range changed {
		if f == "name" {
			found = true
			break
		}
	}
	// Note: changed_fields might also include updated_at
	if !found {
		t.Errorf("expected 'name' in changed_fields, got %v", rev["changed_fields"])
	}
}

func TestCRUDService_CaptureTenantWideRevisionUsesNullCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := NewCRUDService(EntityConfig{EntityName: "TenantSetting", EnableRevision: true}, NewCRUDPort(repo), nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})
	if err := svc.captureRevision(ctx, "setting-1", map[string]any{"value": "old"}, map[string]any{"value": "new"}, ""); err != nil {
		t.Fatal(err)
	}
	revisions, _, err := repo.List(ctx, "entity_revisions", map[string]any{"entity_id": "setting-1"}, 1, 0)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("revisions=%v err=%v", revisions, err)
	}
	if revisions[0]["tenant_id"] != "t1" || revisions[0]["company_id"] != nil {
		t.Fatalf("revision scope=%v/%v, want tenant with null company", revisions[0]["tenant_id"], revisions[0]["company_id"])
	}
}

func TestCRUDService_UpdateFailsWhenRevisionCaptureFails(t *testing.T) {
	baseRepo := testutil.NewMockEntityRepository()
	repo := &failingRevisionRepo{MockEntityRepository: baseRepo}
	cfg := EntityConfig{
		EntityName:     "TestEntity",
		Module:         "test",
		EnableRevision: true,
	}
	svc := NewCRUDService(cfg, NewCRUDPort(repo), nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1",
	})

	baseRepo.Seed("TestEntity", map[string]any{
		"id": "e1", "name": "initial", "tenant_id": "t1", "company_id": "c1",
	})

	_, err := svc.Update(ctx, "e1", map[string]any{"name": "updated"})
	if err == nil {
		t.Fatal("expected revision capture error")
	}
	if !strings.Contains(err.Error(), "capture revision") {
		t.Fatalf("expected capture revision error, got %v", err)
	}
}

type failingRevisionRepo struct {
	*testutil.MockEntityRepository
}

func (r *failingRevisionRepo) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if entity == "entity_revisions" {
		return nil, errors.New("revision store down")
	}
	return r.MockEntityRepository.Create(ctx, entity, payload)
}

func TestRollback_AcceptsStringEncodedPreviousData(t *testing.T) {
	baseRepo := testutil.NewMockEntityRepository()
	svc := NewCRUDService(
		EntityConfig{EntityName: "TestEntity", Module: "test", EnableRevision: true},
		NewCRUDPort(baseRepo), nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1",
	})
	baseRepo.Seed("TestEntity", map[string]any{
		"id": "e1", "name": "updated", "tenant_id": "t1", "company_id": "c1",
	})
	baseRepo.Seed("entity_revisions", map[string]any{
		"id":            "rev-1",
		"entity_name":   "TestEntity",
		"entity_id":     "e1",
		"previous_data": `{"name":"initial"}`,
		"tenant_id":     "t1",
		"company_id":    "c1",
	})

	out, err := svc.Rollback(ctx, "rev-1")
	if err != nil {
		t.Fatalf("Rollback with string previous_data failed: %v", err)
	}
	if out["name"] != "initial" {
		t.Fatalf("name = %v, want initial", out["name"])
	}
}
