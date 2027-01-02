package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestLeaveTypeSaveSetsPaidAndDays(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	types := NewLeaveTypeService(deps)
	ctx := context.Background()

	if _, err := types.Create(ctx, map[string]any{"name": "Annual", "status": "active"}); err == nil {
		t.Fatal("a status must be refused")
	}
	if _, err := types.Create(ctx, map[string]any{"name": "Annual", "days_per_year": -1}); err == nil {
		t.Fatal("negative days must be refused")
	}
	created, err := types.Create(ctx, map[string]any{"name": "  Annual  ", "days_per_year": 21.5, "is_paid": true})
	if err != nil {
		t.Fatalf("create leave type: %v", err)
	}
	if created["name"] != "Annual" || created["days_per_year"] != 21.5 || created["is_paid"] != true || created["is_active"] != true {
		t.Fatalf("leave type = %#v", created)
	}
	updated, err := types.Update(ctx, conv.AsString(created["id"]), map[string]any{"is_paid": false, "is_active": false, "days_per_year": 0})
	if err != nil {
		t.Fatalf("update leave type: %v", err)
	}
	if updated["is_paid"] != false || updated["is_active"] != false || updated["days_per_year"] != 0.0 {
		t.Fatalf("updated = %#v", updated)
	}
}

// A client that reads a leave type and saves it back sends every stored
// column, is_sample included. The save goes through and never writes it.
func TestLeaveTypeUpdateAcceptsTheStoredRecord(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("LeaveType", map[string]any{
		"id": "lt1", "name": "Annual", "description": nil, "days_per_year": 21.0,
		"is_paid": true, "is_active": true, "is_sample": false,
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	types := NewLeaveTypeService(deps)
	ctx := context.Background()

	record := map[string]any{
		"id": "lt1", "name": "Annual leave", "description": nil, "days_per_year": 21.0,
		"is_paid": true, "is_active": true, "is_sample": true,
	}
	if _, err := types.Update(ctx, "lt1", record); err != nil {
		t.Fatalf("saving the stored record with a new name: %v", err)
	}
	stored, err := repo.Get(ctx, "LeaveType", "lt1")
	if err != nil || stored["name"] != "Annual leave" || stored["is_sample"] != false {
		t.Fatalf("stored leave type = %#v, err = %v", stored, err)
	}
	if _, err := types.Create(ctx, map[string]any{"name": "Sick", "is_sample": true}); err == nil {
		t.Fatal("a new leave type must not be marked sample")
	}
}

func TestNormalizeLeaveType_CarryOverDays(t *testing.T) {
	created := map[string]any{"name": "Annual"}
	if err := normalizeLeaveType(created, true); err != nil || created["carry_over_max_days"] != 0.0 {
		t.Fatalf("create default = %v (%v)", created["carry_over_max_days"], err)
	}
	for _, ok := range []any{5.0, "7.5", ""} {
		data := map[string]any{"carry_over_max_days": ok}
		if err := normalizeLeaveType(data, false); err != nil {
			t.Errorf("%v refused: %v", ok, err)
		}
	}
	for _, bad := range []any{-1.0, 1000.0, 1.234, "many"} {
		if err := normalizeLeaveType(map[string]any{"carry_over_max_days": bad}, false); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// The leave type form sends a blank "Days / year" as null.
func TestNormalizeLeaveType_BlankDaysPerYearIsNone(t *testing.T) {
	for _, blank := range []any{nil, "", " "} {
		created := map[string]any{"name": "Sick", "days_per_year": blank}
		if err := normalizeLeaveType(created, true); err != nil || created["days_per_year"] != 0.0 {
			t.Errorf("create with %q: days = %v (%v), want 0", blank, created["days_per_year"], err)
		}
		cleared := map[string]any{"days_per_year": blank}
		if err := normalizeLeaveType(cleared, false); err != nil || cleared["days_per_year"] != 0.0 {
			t.Errorf("update clearing to %q: days = %v (%v), want 0", blank, cleared["days_per_year"], err)
		}
	}
	untouched := map[string]any{"name": "Sick"}
	if err := normalizeLeaveType(untouched, false); err != nil {
		t.Fatal(err)
	}
	if _, ok := untouched["days_per_year"]; ok {
		t.Fatal("an update without days_per_year must leave it alone")
	}
}

func TestNormalizeLeaveType_NoticeDays(t *testing.T) {
	created := map[string]any{"name": "Annual"}
	if err := normalizeLeaveType(created, true); err != nil || created["min_notice_days"] != 0 {
		t.Fatalf("create default = %v (%v)", created["min_notice_days"], err)
	}
	for _, bad := range []any{-1, 400, 1.5, "soon"} {
		if err := normalizeLeaveType(map[string]any{"min_notice_days": bad}, false); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestNormalizeLeaveType_AccrualMethod(t *testing.T) {
	created := map[string]any{"name": "Annual"}
	if err := normalizeLeaveType(created, true); err != nil || created["accrual_method"] != "none" {
		t.Fatalf("create default = %v (%v), want none", created["accrual_method"], err)
	}
	monthly := map[string]any{"accrual_method": " Monthly "}
	if err := normalizeLeaveType(monthly, false); err != nil || monthly["accrual_method"] != "monthly" {
		t.Fatalf("normalized accrual_method = %v (%v), want monthly", monthly["accrual_method"], err)
	}
	for _, bad := range []any{"weekly", "quarterly", ""} {
		if err := normalizeLeaveType(map[string]any{"accrual_method": bad}, false); err == nil {
			t.Errorf("%v accepted on update", bad)
		}
	}
}
