package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
)

func TestSessionLateSalesReportRejectsInvalidSaleTotal(t *testing.T) {
	for _, total := range []any{nil, "invalid", -1.0, math.NaN(), math.Inf(1)} {
		_, _, err := sessionLateSalesReport(context.Background(), nil, []map[string]any{{"id": "late-1", "total": total}})
		if err == nil {
			t.Errorf("accepted late sale total %v", total)
		}
	}
}

func TestSessionLateSalesReport_FallsBackToPaymentMethodWithoutPaymentRows(t *testing.T) {
	list, totals, err := sessionLateSalesReport(context.Background(), nil, []map[string]any{
		{"id": "late-cash", "sale_number": "S-1", "total": 18.5, "payment_method": "cash", "status": "completed"},
	})
	if err != nil {
		t.Fatalf("sessionLateSalesReport: %v", err)
	}
	if len(list) != 1 || list[0]["tenders"].(map[string]float64)["cash"] != 18.5 {
		t.Fatalf("unexpected late row tenders: %#v", list)
	}
	byTender, _ := totals["by_tender"].(map[string]float64)
	if byTender["cash"] != 18.5 || totals["total"] != 18.5 {
		t.Fatalf("unexpected totals: %#v", totals)
	}
}

// TestSplitLateSales: only money-taking sales dated on the session after it
// closed are late; other companies' rows and open sessions never are.
func TestSplitLateSales(t *testing.T) {
	closedAt := time.Date(2026, 9, 3, 18, 0, 0, 0, time.UTC)
	session := map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "closed", "closed_at": closedAt.Format(time.RFC3339)}
	sale := func(id, status string, created time.Time, extra ...string) map[string]any {
		m := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "session_id": "s1", "status": status, "created_at": created.Format(time.RFC3339Nano)}
		if len(extra) == 1 {
			m["company_id"] = extra[0]
		}
		return m
	}
	otherTenant := sale("other-tenant", "completed", closedAt.Add(time.Minute))
	otherTenant["tenant_id"] = "t2"
	otherSession := sale("other-session", "completed", closedAt.Add(time.Minute))
	otherSession["session_id"] = "s2"
	importedBeforeClose := sale("imported-before-close", "completed", closedAt.Add(time.Minute))
	importedBeforeClose["sale_date"] = closedAt.Add(-time.Minute).Format(time.RFC3339)
	backdatedCreation := sale("dated-after-close", "completed", closedAt.Add(-time.Minute))
	backdatedCreation["sale_date"] = closedAt.Add(time.Minute).Format(time.RFC3339)
	sales := []map[string]any{
		sale("before", "completed", closedAt.Add(-time.Minute)),
		sale("at-close", "completed", closedAt),
		importedBeforeClose,
		backdatedCreation,
		sale("late-completed", "completed", closedAt.Add(time.Minute)),
		sale("late-refunded", "refunded", closedAt.Add(2*time.Minute)),
		sale("late-partial", "partially_refunded", closedAt.Add(3*time.Minute)),
		sale("late-voided", "voided", closedAt.Add(time.Minute)),
		sale("late-pending", "pending", closedAt.Add(time.Minute)),
		sale("other-company", "completed", closedAt.Add(time.Minute), "c2"),
		otherTenant,
		otherSession,
	}
	cases := []struct {
		name           string
		session        map[string]any
		wantReconciled []string
		wantLate       []string
	}{
		{
			name:           "closed session",
			session:        session,
			wantReconciled: []string{"before", "at-close", "imported-before-close"},
			wantLate:       []string{"dated-after-close", "late-completed", "late-refunded", "late-partial"},
		},
		{
			name:           "force-closed session",
			session:        map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "force_closed", "closed_at": closedAt},
			wantReconciled: []string{"before", "at-close", "imported-before-close"},
			wantLate:       []string{"dated-after-close", "late-completed", "late-refunded", "late-partial"},
		},
		{
			name:           "open session has no late sales",
			session:        map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "open", "closed_at": closedAt},
			wantReconciled: []string{"before", "at-close", "imported-before-close", "dated-after-close", "late-completed", "late-refunded", "late-partial", "late-voided", "late-pending"},
		},
		{
			name:    "missing company scope",
			session: map[string]any{"id": "s1", "tenant_id": "t1", "status": "closed", "closed_at": closedAt},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reconciled, late := splitLateSales(tc.session, sales)
			if got := saleIDs(reconciled); !equalStrings(got, tc.wantReconciled) {
				t.Fatalf("reconciled = %v, want %v", got, tc.wantReconciled)
			}
			if got := saleIDs(late); !equalStrings(got, tc.wantLate) {
				t.Fatalf("late = %v, want %v", got, tc.wantLate)
			}
		})
	}
}

func TestSessionTaxSnapshotFallbackExcludesLateAndForeignSales(t *testing.T) {
	closedAt := time.Date(2026, 9, 3, 18, 0, 0, 0, time.UTC)
	session := &types.CashierSession{
		BaseModel: types.BaseModel{ID: "s1", TenantID: "t1", CompanyID: "c1"},
		Status:    "closed", ClosedAt: &closedAt,
	}
	sales := []map[string]any{
		{"session_id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed", "tax": 2.0, "created_at": closedAt.Add(-time.Minute)},
		{"session_id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed", "tax": 5.0, "created_at": closedAt.Add(time.Minute)},
		{"session_id": "s1", "tenant_id": "t1", "company_id": "c2", "status": "completed", "tax": 7.0, "created_at": closedAt.Add(-time.Minute)},
	}
	svc := &DefaultService{}
	tax, _, err := svc.sessionTaxAndTenderBreakdownForSession(context.Background(), nil, session, sales)
	if err != nil || tax != 2 {
		t.Fatalf("snapshot tax = %v, err = %v; want only the reconciled session tax", tax, err)
	}
}

// TestSessionSummary_LateSales: the summary of a closed session reports sales
// recorded after the close separately (per-sale tenders, totals by tender),
// and leaves them out of the session totals and expected cash.
func TestSessionSummary_LateSales(t *testing.T) {
	f := newCloseFixture(t,
		map[string]any{"opening_balance": 100.0, "total_cash": 40.0, "total_sales": 40.0, "total_transactions": 1},
		map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": "cash", "total": 40.0, "created_at": time.Now().Add(-time.Hour)})
	if _, err := f.svc.CloseSession(f.ctx, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 140.0}}); err != nil {
		t.Fatalf("close: %v", err)
	}
	later := time.Now().Add(time.Minute)
	f.repo.Seed("Sale", map[string]any{"id": "late-1", "sale_number": "INV-9", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": "cash", "total": 25.0, "created_at": later})
	f.repo.Seed("Sale", map[string]any{"id": "late-2", "sale_number": "INV-10", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": "card", "total": 50.0, "created_at": later.Add(time.Second)})
	f.repo.Seed("Payment", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "late-2", "payment_method": "card", "amount": 50.0, "status": "completed", "direction": "in", "payment_type": "sale_payment"})
	f.repo.Seed("Payment", map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "late-1", "payment_method": "cash", "amount": 25.0, "status": "completed", "direction": "in", "payment_type": "sale_payment"})
	f.repo.Seed("Sale", map[string]any{"id": "late-void", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "voided", "payment_method": "cash", "total": 99.0, "created_at": later})

	out, err := f.svc.GetSessionSummaryFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	summary, _ := out.(map[string]any)["summary"].(map[string]any)
	if summary["total_sales"] != 40.0 || summary["total_transactions"] != 1 || summary["total_cash"] != 40.0 {
		t.Fatalf("late sales leaked into the session totals: %v", summary)
	}
	if summary["expected_cash"] != 140.0 {
		t.Fatalf("expected_cash = %v, want 140 (late cash excluded)", summary["expected_cash"])
	}
	late, _ := summary["late_sales"].([]map[string]any)
	if len(late) != 2 || late[0]["id"] != "late-1" || late[1]["sale_number"] != "INV-10" {
		t.Fatalf("late_sales = %v", late)
	}
	if tenders, _ := late[1]["tenders"].(map[string]float64); tenders["card"] != 50 || tenders["cash"] != 0 {
		t.Fatalf("late sale tenders = %v", late[1]["tenders"])
	}
	totals, _ := summary["late_sales_summary"].(map[string]any)
	byTender, _ := totals["by_tender"].(map[string]float64)
	if totals["count"] != 2 || totals["total"] != 75.0 || byTender["cash"] != 25 || byTender["card"] != 50 {
		t.Fatalf("late_sales_summary = %v", totals)
	}
}

func TestSessionSummary_OpenSessionHasNoLateSales(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 10.0},
		map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "payment_method": "cash", "total": 5.0, "created_at": time.Now()})
	out, err := f.svc.GetSessionSummaryFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	summary, _ := out.(map[string]any)["summary"].(map[string]any)
	late, _ := summary["late_sales"].([]map[string]any)
	totals, _ := summary["late_sales_summary"].(map[string]any)
	if late == nil || len(late) != 0 || totals["count"] != 0 || summary["total_sales"] != 5.0 {
		t.Fatalf("open session summary = %v", summary)
	}
}

func saleIDs(rows []map[string]any) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, asString(r["id"]))
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
