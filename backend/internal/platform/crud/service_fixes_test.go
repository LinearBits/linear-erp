package crud

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type deleteErrorRepo struct {
	*stubCRUDRepo
	err error
}

func (r *deleteErrorRepo) Delete(context.Context, string, string) (bool, error) {
	return false, r.err
}

func fixesCtx() context.Context {
	return tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
}

// BatchCreate and BatchDelete apply every row inside the transaction.
func TestBatchOps_AppliesEveryRow(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cs := NewCompositeService(EntityConfig{EntityName: "Product"}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	res, err := cs.BatchCreate(ctx, []map[string]any{
		{"id": "b1", "name": "Batch One"},
	})
	if err != nil {
		t.Fatalf("BatchCreate with nil txMgr returned error: %v", err)
	}
	if len(res) != 1 {
		t.Fatalf("expected 1 result, got %d", len(res))
	}

	if err := cs.BatchDelete(ctx, []string{"b1"}); err != nil {
		t.Fatalf("BatchDelete with nil txMgr returned error: %v", err)
	}
}

type createRetryManager struct {
	testutil.NoOpTxManager
	running bool
}

func (m *createRetryManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	if m.running {
		return m.NoOpTxManager.WithTx(ctx, fn)
	}
	m.running = true
	defer func() { m.running = false }()
	if err := m.NoOpTxManager.WithTx(ctx, fn); err != nil {
		return err
	}
	return m.NoOpTxManager.WithTx(ctx, fn)
}

func TestBatchCreateReturnsOnlyTheCommittedAttempt(t *testing.T) {
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	svc := NewCompositeService(EntityConfig{EntityName: "Product"}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, &createRetryManager{})
	rows, err := svc.BatchCreate(fixesCtx(), []map[string]any{{"name": "Imported product"}})
	if err != nil || len(rows) != 1 {
		t.Fatalf("batch response %v: %v", rows, err)
	}
}

func TestCreateRebuildsItsPayloadOnTransactionRetry(t *testing.T) {
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	svc := NewCompositeService(EntityConfig{EntityName: "Product", NormalizeCreate: func(_ context.Context, data map[string]any) error {
		data["name"] = Stringify(data["name"]) + " imported"
		return nil
	}}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, &createRetryManager{})
	input := map[string]any{"name": "Product"}
	row, err := svc.Create(fixesCtx(), input)
	if err != nil || row["name"] != "Product imported" || input["name"] != "Product" {
		t.Fatalf("record %v from input %v: %v", row, input, err)
	}
}

func TestUpdateRebuildsItsPatchOnTransactionRetry(t *testing.T) {
	repo := &stubCRUDRepo{created: map[string]map[string]any{"Product": {"id": "existing", "name": "Original"}}}
	bus := events.NewBus()
	svc := NewCompositeService(EntityConfig{EntityName: "Product", NormalizeUpdate: func(_ context.Context, _ string, patch map[string]any) error {
		patch["name"] = Stringify(patch["name"]) + " imported"
		return nil
	}}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, &createRetryManager{})
	patch := map[string]any{"name": "Product"}
	row, err := svc.Update(fixesCtx(), "existing", patch)
	if err != nil || row["name"] != "Product imported" || patch["name"] != "Product" {
		t.Fatalf("record %v from patch %v: %v", row, patch, err)
	}
}

func TestDelete_PreservesRepositoryConflict(t *testing.T) {
	repo := &deleteErrorRepo{
		stubCRUDRepo: &stubCRUDRepo{created: make(map[string]map[string]any)},
		err:          apperr.Conflict("product must be archived"),
	}
	cs := NewCompositeService(EntityConfig{EntityName: "Product"}, repo, events.NewBus(), nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})

	err := cs.Delete(fixesCtx(), "p1")
	if !apperr.IsConflict(err) {
		t.Fatalf("expected repository conflict to remain typed, got code=%v err=%v", apperr.ToCode(err), err)
	}
}

// A delete the database refuses because rows still reference the record keeps
// the readable message, not the "crud.delete.failed: " log-event prefix.
func TestDelete_InUseRecordKeepsReadableMessage(t *testing.T) {
	repo := &deleteErrorRepo{
		stubCRUDRepo: &stubCRUDRepo{created: make(map[string]map[string]any)},
		err:          &pgconn.PgError{Code: "23503", Detail: `Key (id)=(c1) is still referenced from table "products".`},
	}
	cs := NewCompositeService(EntityConfig{EntityName: "Category"}, repo, events.NewBus(), nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})

	err := cs.Delete(fixesCtx(), "c1")
	if !apperr.IsConflict(err) {
		t.Fatalf("expected a conflict, got code=%v err=%v", apperr.ToCode(err), err)
	}
	if got := apperr.ClientMessage(err); got != "this record is still in use by other records and cannot be deleted" {
		t.Fatalf("client message = %q", got)
	}
}

// A partial PATCH that omits required fields already present on the persisted
// row should pass validation (merged-document validation), not fail.
func TestUpdate_PartialPatchPassesRequiredValidation(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cfg := EntityConfig{
		EntityName: "Product",
		Validators: RequireFields("name"),
	}
	cs := NewCompositeService(cfg, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	// Seed a row that already satisfies the required "name" field.
	if _, err := cs.Create(ctx, map[string]any{"id": "p1", "name": "Seeded"}); err != nil {
		t.Fatalf("seed create failed: %v", err)
	}

	// Partial update omitting "name" must succeed because the row already has it.
	if _, err := cs.Update(ctx, "p1", map[string]any{"status": "active"}); err != nil {
		t.Fatalf("partial update failed required validation: %v", err)
	}
}

// Create must not mutate the caller's map (no injected id/timestamps/status).
func TestCreate_DoesNotMutateCallerMap(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cs := NewCompositeService(EntityConfig{
		EntityName:    "Product",
		DefaultStatus: "draft",
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	in := map[string]any{"name": "Immutable"}
	if _, err := cs.Create(ctx, in); err != nil {
		t.Fatalf("create failed: %v", err)
	}

	for _, k := range []string{"id", "created_at", "updated_at", "status"} {
		if _, ok := in[k]; ok {
			t.Errorf("caller map was mutated: unexpected key %q present", k)
		}
	}
}

func TestCreate_InjectsTrustedScopeBeforeValidation(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	cs := NewCompositeService(EntityConfig{
		EntityName: "Product",
		Validators: RequireFields("tenant_id", "company_id"),
	}, repo, events.NewBus(), nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})

	in := map[string]any{"name": "Scoped"}
	created, err := cs.Create(ctx, in)
	if err != nil {
		t.Fatalf("create failed scope validation: %v", err)
	}
	if got := Stringify(created["tenant_id"]); got != "t1" {
		t.Fatalf("tenant_id = %q, want t1", got)
	}
	if got := Stringify(created["company_id"]); got != "c1" {
		t.Fatalf("company_id = %q, want c1", got)
	}
	if _, ok := in["tenant_id"]; ok {
		t.Fatal("create mutated caller tenant_id")
	}
	if _, ok := in["company_id"]; ok {
		t.Fatal("create mutated caller company_id")
	}
}

// BeforeUpdate runs on the merged (existing + patch) document so create-shaped
// normalizers do not fail when required fields are omitted from the patch.
func TestUpdate_BeforeUpdateRunsOnMergedDocument(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cfg := EntityConfig{
		EntityName: "Product",
		BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			if Stringify(data["name"]) == "" {
				t.Fatalf("merged doc should include persisted name, got %#v", data)
			}
			return nil
		},
	}
	cs := NewCompositeService(cfg, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	if _, err := cs.Create(ctx, map[string]any{"id": "p2", "name": "Seeded", "status": "active"}); err != nil {
		t.Fatalf("seed create failed: %v", err)
	}
	if _, err := cs.Update(ctx, "p2", map[string]any{"status": "archived"}); err != nil {
		t.Fatalf("partial update with BeforeUpdate failed: %v", err)
	}
	stored := repo.created["Product"]
	if stored["status"] != "archived" {
		t.Fatalf("expected status archived, got %v", stored["status"])
	}
	if stored["name"] != "Seeded" {
		t.Fatalf("expected name preserved, got %v", stored["name"])
	}
}

// Create-shaped status defaulting in BeforeUpdate must not inject status when the
// patch omits it (merged doc already carries the persisted status).
func TestUpdate_BeforeUpdateDoesNotInjectAbsentStatus(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cfg := EntityConfig{
		EntityName: "Product",
		BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			if Stringify(data["status"]) == "" {
				data["status"] = "active"
			}
			return nil
		},
	}
	cs := NewCompositeService(cfg, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	if _, err := cs.Create(ctx, map[string]any{"id": "p3", "name": "Done", "status": "completed"}); err != nil {
		t.Fatalf("seed create failed: %v", err)
	}
	if _, err := cs.Update(ctx, "p3", map[string]any{"name": "Done Renamed"}); err != nil {
		t.Fatalf("partial update failed: %v", err)
	}
	stored := repo.created["Product"]
	if stored["status"] != "completed" {
		t.Fatalf("expected status to remain completed, got %v", stored["status"])
	}
}

func TestCreate_MergesEphemeralResponseFields(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cs := NewCompositeService(EntityConfig{
		EntityName: "Product",
		BeforeCreate: func(_ context.Context, data map[string]any) error {
			data["used_logic"] = true
			data["logic_keys_applied"] = []string{"customer_discount_eligibility"}
			return nil
		},
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	out, err := cs.Create(ctx, map[string]any{"id": "p-logic", "name": "Logic Product"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if out["used_logic"] != true {
		t.Fatalf("expected used_logic in response, got %v", out["used_logic"])
	}
	stored := repo.created["Product"]
	if stored == nil {
		t.Fatal("expected persisted row")
	}
	if stored["used_logic"] != nil {
		t.Fatalf("used_logic should not be persisted, got %v", stored["used_logic"])
	}
}

func TestCreate_DropsClientEphemeralFields(t *testing.T) {
	ctx := fixesCtx()
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()
	cs := NewCompositeService(EntityConfig{EntityName: "Product"}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	out, err := cs.Create(ctx, map[string]any{
		"id": "p-spoof", "name": "Spoof", "used_logic": true,
		"logic_applied": []any{map[string]any{"key": "pos.checkout.validate"}},
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if out["used_logic"] != nil || out["logic_applied"] != nil {
		t.Fatalf("client logic claims must not be echoed, got %v / %v", out["used_logic"], out["logic_applied"])
	}
	stored := repo.created["Product"]
	if stored["used_logic"] != nil || stored["logic_applied"] != nil {
		t.Fatalf("client logic claims must not be stored, got %v", stored)
	}
}
