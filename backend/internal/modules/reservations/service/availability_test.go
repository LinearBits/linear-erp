package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTableAvailabilityChecksAllPagesOfBookings(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout", map[string]any{"id": "tbl", "tenant_id": "t1", "company_id": "c1", "table_count": 201})
	at := time.Date(2026, 10, 1, 19, 0, 0, 0, time.UTC)
	for i := 0; i < 201; i++ {
		repo.Seed("Reservation", map[string]any{
			"id": fmt.Sprintf("r-%d", i), "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl",
			"status": "confirmed", "reservation_time": at,
		})
	}
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: rangeFilterlessCRUD{crud.NewCRUDPort(repo)}}))
	err := svc.BeforeCreateReservation(ctx, map[string]any{"table_layout_id": "tbl", "status": "confirmed", "reservation_time": at})
	if apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("booking 202 for a 201-table layout: %v", err)
	}
}

func TestTableAvailabilityCountsSimultaneousBookings(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout", map[string]any{"id": "tbl", "tenant_id": "t1", "company_id": "c1", "table_count": 2})
	at := time.Date(2026, 10, 1, 19, 0, 0, 0, time.UTC)
	seed := func(id string, when time.Time) {
		repo.Seed("Reservation", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl",
			"status": "confirmed", "reservation_time": when,
		})
	}
	seed("before", at.Add(-time.Hour))
	seed("after", at.Add(time.Hour))
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: rangeFilterlessCRUD{crud.NewCRUDPort(repo)}}))
	booking := map[string]any{"table_layout_id": "tbl", "status": "confirmed", "reservation_time": at}
	if err := svc.BeforeCreateReservation(ctx, booking); err != nil {
		t.Fatalf("one table stays available during the whole slot: %v", err)
	}
	seed("extra", at.Add(-30*time.Minute))
	if err := svc.BeforeCreateReservation(ctx, booking); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("both tables are busy during part of the slot: %v", err)
	}
}

func TestCheckTableAvailability(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout", map[string]any{"id": "tbl", "tenant_id": "t1", "company_id": "c1", "seat_capacity": 4, "table_count": 1})
	at := time.Date(2026, 10, 1, 19, 0, 0, 0, time.UTC)
	repo.Seed("Reservation", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl",
		"status": "confirmed", "reservation_time": at, "party_size": 2,
	})
	reg := pluginkit.NewServiceRegistry()
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: rangeFilterlessCRUD{crud.NewCRUDPort(repo)}, Registry: reg}))

	booking := func(id string, when time.Time, party int, status string) map[string]any {
		return map[string]any{"id": id, "table_layout_id": "tbl", "reservation_time": when, "party_size": party, "status": status}
	}
	if err := svc.checkTableAvailability(ctx, "r2", booking("r2", at.Add(time.Hour), 2, "scheduled")); err == nil {
		t.Fatal("overlapping booking of a single table must be refused")
	}
	if err := svc.checkTableAvailability(ctx, "r2", booking("r2", at.Add(3*time.Hour), 6, "scheduled")); err == nil {
		t.Fatal("party larger than the seats must be refused")
	}
	if err := svc.checkTableAvailability(ctx, "r2", booking("r2", at.Add(3*time.Hour), 4, "scheduled")); err != nil {
		t.Fatalf("free slot refused: %v", err)
	}
	// Re-saving the existing booking does not conflict with itself.
	if err := svc.checkTableAvailability(ctx, "r1", booking("r1", at, 2, "confirmed")); err != nil {
		t.Fatalf("self conflict: %v", err)
	}
	if err := svc.checkTableAvailability(ctx, "r2", booking("r2", at, 2, "cancelled")); err != nil {
		t.Fatalf("a cancelled booking holds no table: %v", err)
	}
	// A patch that only moves the time is checked against the stored table.
	repo.Seed("Reservation", map[string]any{
		"id": "r3", "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl",
		"status": "confirmed", "reservation_time": at.Add(5 * time.Hour), "party_size": 2,
	})
	if err := svc.BeforeUpdateReservation(ctx, "r3", map[string]any{"reservation_time": at.Add(30 * time.Minute)}); err == nil {
		t.Fatal("moving a booking onto a taken slot must be refused")
	}
	if err := svc.BeforeUpdateReservation(ctx, "r3", map[string]any{"notes": "window seat"}); err != nil {
		t.Fatalf("an update that does not touch the booking slot: %v", err)
	}
	if err := svc.BeforeUpdateReservation(ctx, "r3", map[string]any{"status": "no_show"}); err == nil {
		t.Fatal("a save must not mark a no-show")
	}
	if err := svc.BeforeUpdateReservation(ctx, "r3", map[string]any{"status": "confirmed", "party_size": 2}); err != nil {
		t.Fatalf("keeping a confirmed reservation: %v", err)
	}
	if err := svc.BeforeUpdateReservation(ctx, "r1", map[string]any{"status": "completed", "party_size": 2}); err != nil {
		t.Fatalf("recording a seated party: %v", err)
	}

	// The hook receives the stored booking with the patch applied. A booking
	// whose table has shrunk since (6 guests, 4 seats now) still takes a note;
	// only a change to its slot is checked again.
	big := map[string]any{
		"id": "r4", "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl",
		"status": "scheduled", "reservation_time": at.Add(24 * time.Hour).Format(time.RFC3339), "party_size": 6,
	}
	repo.Seed("Reservation", big)
	edited := func(patch map[string]any) map[string]any {
		doc := map[string]any{}
		for k, v := range big {
			doc[k] = v
		}
		for k, v := range patch {
			doc[k] = v
		}
		return doc
	}
	if err := svc.BeforeUpdateReservation(ctx, "r4", edited(map[string]any{"contact_phone": "555-0100"})); err != nil {
		t.Fatalf("a note on an unchanged booking: %v", err)
	}
	if err := svc.BeforeUpdateReservation(ctx, "r4", edited(map[string]any{"party_size": 7})); err == nil {
		t.Fatal("a larger party must be checked against the table")
	}
}

func TestInactiveLayoutsAndFutureCompletionCannotReleaseReservationSlots(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout", map[string]any{"id": "closed", "status": "inactive"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Clock: pluginkit.FixedClock{Fixed: now},
	}))
	upcoming := now.Add(time.Hour)
	data := map[string]any{"id": "r1", "reservation_time": upcoming, "status": "scheduled", "table_layout_id": "closed"}
	repo.Seed("Reservation", data)
	if err := svc.BeforeCreateReservation(ctx, data); err == nil || !strings.Contains(err.Error(), "active table layout") {
		t.Fatalf("booking an inactive table layout: %v", err)
	}
	if err := svc.BeforeUpdateReservation(ctx, "r1", map[string]any{"status": "completed"}); err == nil {
		t.Fatal("a future reservation was completed")
	}
	data["status"] = "completed"
	if err := svc.BeforeCreateReservation(ctx, data); err == nil {
		t.Fatal("a future reservation was created as complete")
	}
	data["reservation_time"] = now
	if err := svc.BeforeCreateReservation(ctx, data); err != nil {
		t.Fatalf("recording completed seating: %v", err)
	}
}

func TestSeatingAWaitingPartyChecksItsTableInTheSameSave(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	now := time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	layout := func(id string, seats, tables int) {
		repo.Seed("TableLayout", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "seat_capacity": seats, "table_count": tables,
		})
	}
	layout("full", 4, 1)
	layout("small", 2, 1)
	layout("free", 4, 1)
	booking := func(id, table, status string, when time.Time) {
		row := map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": status, "reservation_time": when, "party_size": 4,
		}
		if table != "" {
			row["table_layout_id"] = table
		}
		repo.Seed("Reservation", row)
	}
	booking("held", "full", "confirmed", now)
	booking("walkin", "", "pending", now.Add(-10*time.Minute))
	booking("early", "", "pending", now.Add(time.Hour))
	svc := New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: rangeFilterlessCRUD{crud.NewCRUDPort(repo)}, Clock: pluginkit.FixedClock{Fixed: now},
	}))
	seat := func(id, table string) error {
		return svc.BeforeUpdateReservation(ctx, id, map[string]any{"table_layout_id": table, "status": "completed"})
	}
	if err := seat("walkin", "full"); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("seating at a layout with no free table: %v", err)
	}
	if err := seat("walkin", "small"); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("seating a party of four at a table for two: %v", err)
	}
	if err := seat("walkin", "gone"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("seating at a layout that does not exist: %v", err)
	}
	if err := seat("early", "free"); err == nil || !strings.Contains(err.Error(), "after it starts") {
		t.Fatalf("seating a party whose booking has not started: %v", err)
	}
	if err := seat("walkin", "free"); err != nil {
		t.Fatalf("seating at a free table that fits: %v", err)
	}
	// Completing a booking at the table it already holds is not a new claim on it.
	if err := svc.BeforeUpdateReservation(ctx, "held", map[string]any{"status": "completed"}); err != nil {
		t.Fatalf("completing a booking at its own table: %v", err)
	}
}

// A seated party (completed) still sits at its table: seating it must not free
// the table for another booking within its slot.
func TestSeatedPartyKeepsItsTableForTheSlot(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	seated := time.Date(2026, 11, 1, 19, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout", map[string]any{"id": "tbl", "tenant_id": "t1", "company_id": "c1", "table_count": 1})
	repo.Seed("Reservation", map[string]any{
		"id": "seated", "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl",
		"status": "completed", "reservation_time": seated, "party_size": 2,
	})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: rangeFilterlessCRUD{crud.NewCRUDPort(repo)}}))
	booking := map[string]any{"table_layout_id": "tbl", "status": "scheduled", "reservation_time": seated.Add(30 * time.Minute)}
	if err := svc.BeforeCreateReservation(ctx, booking); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("booking the table a seated party sits at: %v", err)
	}
	booking["reservation_time"] = seated.Add(reservationSlot)
	if err := svc.BeforeCreateReservation(ctx, booking); err != nil {
		t.Fatalf("booking the table once the seated party's slot is over: %v", err)
	}
}

// rangeFilterlessCRUD drops range filters the mock repository cannot evaluate;
// the service re-checks the time window itself.
type rangeFilterlessCRUD struct{ plugincaps.CRUDPort }

func (c rangeFilterlessCRUD) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	trimmed := map[string]any{}
	for k, v := range filters {
		if k != "reservation_time" {
			trimmed[k] = v
		}
	}
	return c.CRUDPort.ListData(ctx, entity, trimmed, limit, offset)
}
