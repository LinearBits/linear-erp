package domain

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestFiscalPeriodManager_New(t *testing.T) {
	m := NewFiscalPeriodManager(nil)
	if m == nil {
		t.Fatal("NewFiscalPeriodManager returned nil")
	}
}

func fiscalTestManager(t *testing.T, periods ...map[string]any) *FiscalPeriodManager {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	for _, p := range periods {
		row := map[string]any{"tenant_id": "t1", "company_id": "c1"}
		for k, v := range p {
			row[k] = v
		}
		mock.Seed("FiscalPeriod", row)
	}
	return NewFiscalPeriodManager(crud.NewCRUDPort(mock))
}

func TestValidatePostingPeriod_CalendarDateRules(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	year := map[string]any{"id": "fy", "start_date": "2024-01-01", "end_date": "2024-12-31", "status": "open"}
	closedJan := map[string]any{"id": "jan", "start_date": "2024-01-01T00:00:00Z", "end_date": "2024-01-31T00:00:00Z", "status": "closed"}
	closedDec23 := map[string]any{"id": "dec23", "start_date": "2023-12-01", "end_date": "2023-12-31", "status": "locked"}
	lockedFeb := map[string]any{"id": "feb", "start_date": "2024-02-01", "end_date": "2024-02-29", "status": "locked"}
	cases := []struct {
		name     string
		periods  []map[string]any
		date     string
		allowed  bool
		override bool
	}{
		{"open year allows", []map[string]any{year}, "2024-06-15", true, false},
		{"closed month wins over open year (year first)", []map[string]any{year, closedJan}, "2024-01-15", false, true},
		{"closed month wins over open year (month first)", []map[string]any{closedJan, year}, "2024-01-15", false, true},
		{"intraday on last day of closed period (midnight bound)", []map[string]any{closedJan}, "2024-01-31T18:30:00Z", false, true},
		{"gap before closed history is blocked", []map[string]any{closedJan}, "2023-06-01", false, true},
		{"date after all closed periods stays postable", []map[string]any{closedDec23}, "2025-03-01", true, false},
		{"no periods at all allows", nil, "2024-06-15", true, false},
		{"locked period admits no override", []map[string]any{year, lockedFeb}, "2024-02-10", false, false},
		{"locked wins over an overlapping closed period", []map[string]any{closedJan, map[string]any{"id": "jan-l", "start_date": "2024-01-01", "end_date": "2024-01-31", "status": "locked"}}, "2024-01-15", false, false},
		{"gap before a locked period is hard-locked", []map[string]any{lockedFeb}, "2023-06-01", false, false},
		{"closed month after a locked month is soft", []map[string]any{closedDec23, closedJan}, "2024-01-10", false, true},
	}
	for _, tc := range cases {
		out, err := fiscalTestManager(t, tc.periods...).ValidatePostingPeriod(ctx, map[string]any{"posting_date": tc.date})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if out["allowed"] != tc.allowed {
			t.Fatalf("%s: allowed=%v want %v (%+v)", tc.name, out["allowed"], tc.allowed, out)
		}
		if got, _ := out["override_allowed"].(bool); !tc.allowed && got != tc.override {
			t.Fatalf("%s: override_allowed=%v want %v (%+v)", tc.name, got, tc.override, out)
		}
	}
}

func TestPostingCalendarDate_UsesCompanyTimezone(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	// 2024-02-01 02:00 UTC is still Jan 31 in New York.
	got, err := postingCalendarDate("2024-02-01T02:00:00Z", ny)
	if err != nil || got != "2024-01-31" {
		t.Fatalf("got %q err=%v", got, err)
	}
	if got, _ := postingCalendarDate("2024-02-01", ny); got != "2024-02-01" {
		t.Fatalf("date-only input shifted: %q", got)
	}
}
