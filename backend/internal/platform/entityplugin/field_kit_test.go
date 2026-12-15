package entityplugin

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestIsBlank(t *testing.T) {
	for v, want := range map[any]bool{nil: true, "": true, "  ": true, "x": false, 0: false, false: false} {
		if got := IsBlank(v); got != want {
			t.Errorf("IsBlank(%#v) = %v, want %v", v, got, want)
		}
	}
}

func TestParseDateOnly(t *testing.T) {
	want := time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)
	for _, raw := range []any{"2026-09-28", " 2026-09-28T17:30:00Z ", time.Date(2026, 9, 28, 17, 30, 0, 0, time.UTC)} {
		got, err := ParseDateOnly(raw, "due_date")
		if err != nil || !got.Equal(want) {
			t.Errorf("ParseDateOnly(%#v) = %v, %v", raw, got, err)
		}
	}
	if _, err := ParseDateOnly("  ", "due_date"); err == nil || err.Error() != apperr.Validation("due_date is required").Error() {
		t.Errorf("blank: %v", err)
	}
	if _, err := ParseDateOnly("28/09/2026", "due_date"); err == nil || err.Error() != apperr.Validation("due_date must be a date (YYYY-MM-DD)").Error() {
		t.Errorf("invalid: %v", err)
	}
}

func TestWithLockedRow(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Thing", map[string]any{"id": "t-1", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	deps := depstest.New(crud.NewCRUDPort(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	var status string
	err := WithLockedRow(ctx, deps, "Thing", "t-1", func(_ context.Context, row map[string]any) error {
		status = StatusOf(row)
		return nil
	})
	if err != nil || status != "open" {
		t.Fatalf("WithLockedRow: status %q, err %v", status, err)
	}
	err = WithLockedRow(ctx, deps, "Thing", "missing", func(context.Context, map[string]any) error {
		t.Fatal("fn ran for a missing row")
		return nil
	})
	if !apperr.IsNotFound(err) {
		t.Fatalf("missing row: err = %v, want not found", err)
	}
}
