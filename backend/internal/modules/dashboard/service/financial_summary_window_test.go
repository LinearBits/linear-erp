package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The financial summary covers the dashboard's own period: "30d" is the 30
// company days ending today (it was 31, and every period but "7d" read as
// 30 days), the window the KPI and sales widgets show.
func TestQueryWidgetData_FinancialSummaryPeriodIsTheDashboardPeriod(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "timezone": "Africa/Cairo"})
	loc, _ := time.LoadLocation("Africa/Cairo")
	for period, days := range map[string]int{"": 30, "today": 1, "7d": 7, "30d": 30, "90d": 90, "1y": 365} {
		svc := newConfigTestService(t, nil, repo, nil)
		reports := &recordingReportsPort{}
		svc.reportsPort = reports
		if _, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: "financial-summary",
			Config: map[string]any{"period": period},
		}); err != nil {
			t.Fatal(err)
		}
		start, end, _, _ := getPeriodRange(period, loc)
		window := dashboardWindow(start, end, "Africa/Cairo")
		from, to := reports.req.PeriodStart.Format(time.DateOnly), reports.req.PeriodEnd.Format(time.DateOnly)
		if from != window.From || to != window.To {
			t.Fatalf("period %q: statement %s to %s, want the dashboard's %s to %s", period, from, to, window.From, window.To)
		}
		first, _ := time.Parse(time.DateOnly, from)
		last, _ := time.Parse(time.DateOnly, to)
		if got := int(last.Sub(first).Hours()/24) + 1; got != days {
			t.Fatalf("period %q covers %d days, want %d", period, got, days)
		}
	}
}
