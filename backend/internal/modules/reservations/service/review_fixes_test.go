package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPrepareReservationUpdateRunsSeatingWhenDepositFieldsPresent(t *testing.T) {
	stub := &stubSeatingRunner{out: map[string]any{
		"turn_time_minutes": 150.0,
		"require_deposit":   true,
		"deposit_per_guest": 20.0,
	}}
	runner.Register(stub)
	t.Cleanup(func() { runner.Register(nil) })

	now := time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)
	deps, repo := depstest.Stored(t, "Reservation", map[string]any{
		"id": "r-1", "status": "confirmed", "party_size": 2,
		"table_layout_id": "t-1", "reservation_time": now.Add(time.Hour).Format(time.RFC3339),
		"deposit_status": "due", "deposit_amount": 40.0,
	})
	repo.Seed("Company", map[string]any{"id": "co-1", "tenant_id": "te-1", "currency": "USD"})
	repo.Seed("TableLayout", map[string]any{"id": "t-1", "area": "Main Hall", "seat_capacity": 6, "table_count": 2})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "te-1", CompanyID: "co-1"})
	svc := New(deps)

	stored, err := repo.Get(ctx, "Reservation", "r-1")
	if err != nil {
		t.Fatal(err)
	}
	patch := map[string]any{
		"deposit_status": "held",
		"deposit_amount": 60.0,
		"party_size":     3,
	}
	if err := svc.PrepareReservationUpdate(crud.WithLifecyclePersist(ctx), stored, patch); err != nil {
		t.Fatalf("PrepareReservationUpdate: %v", err)
	}
	if stub.asked == nil {
		t.Fatal("expected seating policy to run even though deposit fields were in the patch")
	}
	if stub.asked["party_size"] != 3.0 {
		t.Fatalf("seating policy party_size = %v, want 3.0", stub.asked["party_size"])
	}
	if patch["deposit_status"] != "held" || patch["deposit_amount"] != 60.0 {
		t.Fatalf("expected caller deposit patch to stay intact, got %+v", patch)
	}
}

func TestCompletedReservationReleasesTableAndChecksSlotEdits(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	now := time.Date(2026, 12, 18, 19, 0, 0, 0, time.UTC)
	past := now.Add(-20 * time.Minute)
	doneEarlier := now.Add(-4 * time.Hour)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout",
		map[string]any{"id": "tbl-1", "tenant_id": "t1", "company_id": "c1", "seat_capacity": 4, "table_count": 1},
		map[string]any{"id": "tbl-past", "tenant_id": "t1", "company_id": "c1", "seat_capacity": 4, "table_count": 1},
		map[string]any{"id": "tbl-busy", "tenant_id": "t1", "company_id": "c1", "seat_capacity": 4, "table_count": 1},
	)
	repo.Seed("Reservation",
		map[string]any{"id": "r-earlier", "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl-past", "status": "completed", "party_size": 2, "reservation_time": doneEarlier},
		map[string]any{"id": "r-done", "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl-1", "status": "completed", "party_size": 2, "reservation_time": past},
		map[string]any{"id": "r-other", "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl-busy", "status": "confirmed", "party_size": 2, "reservation_time": past},
	)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:  rangeFilterlessCRUD{crud.NewCRUDPort(repo)},
		Clock: pluginkit.FixedClock{Fixed: now},
	}))

	// Finished earlier completed booking does not block a later booking at now.
	if err := svc.BeforeCreateReservation(ctx, map[string]any{
		"table_layout_id": "tbl-past", "status": "confirmed", "party_size": 2, "reservation_time": now,
	}); err != nil {
		t.Fatalf("new booking after earlier completed turn ended: %v", err)
	}

	// Non-slot note edit on completed booking passes without re-checking availability.
	if err := svc.BeforeUpdateReservation(ctx, "r-done", map[string]any{"notes": "paid tip"}); err != nil {
		t.Fatalf("note update on completed booking: %v", err)
	}

	// Expanding party_size over table capacity on completed booking must be refused.
	if err := svc.BeforeUpdateReservation(ctx, "r-done", map[string]any{"party_size": 6}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("over-capacity edit on completed booking: %v", err)
	}

	// Moving completed booking onto an already occupied table must conflict.
	if err := svc.BeforeUpdateReservation(ctx, "r-done", map[string]any{"table_layout_id": "tbl-busy"}); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("moving completed booking onto busy table: %v", err)
	}
}
