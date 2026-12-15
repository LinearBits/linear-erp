package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestClosedAtDayRange(t *testing.T) {
	gte, lt, ok := closedAtDayRange("2026-09-03", time.UTC)
	if !ok {
		t.Fatal("expected range")
	}
	if gte != "2026-09-03T00:00:00Z" || lt != "2026-09-04T00:00:00Z" {
		t.Fatalf("range = %s .. %s", gte, lt)
	}
	// Cairo is UTC+3 in September: its 3 September starts at 21:00 UTC on the 2nd.
	cairo, _ := time.LoadLocation("Africa/Cairo")
	gte, lt, _ = closedAtDayRange("2026-09-03", cairo)
	if gte != "2026-09-02T21:00:00Z" || lt != "2026-09-03T21:00:00Z" {
		t.Fatalf("cairo range = %s .. %s", gte, lt)
	}
	if !sessionClosedOnDay(map[string]any{"closed_at": "2026-09-02T22:00:00Z"}, "2026-09-03", cairo) {
		t.Fatal("a session closed at 01:00 Cairo time belongs to Cairo's 3 September")
	}
	if _, _, ok := closedAtDayRange("not-a-day", time.UTC); ok {
		t.Fatal("expected invalid day to fail")
	}
}

type countingEntityRepo struct {
	repository.EntityRepository
	lists      map[string]int
	skipTotals map[string]int
}

func (c *countingEntityRepo) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	if c.lists == nil {
		c.lists = map[string]int{}
	}
	c.lists[entity]++
	if filters["__skip_total"] == true {
		if c.skipTotals == nil {
			c.skipTotals = map[string]int{}
		}
		c.skipTotals[entity]++
	}
	if entity == "CashierSession" {
		// The mock treats unknown operator maps as equality; strip the closed_at
		// range so sessionClosedOnDay can apply the day window.
		stripped := make(map[string]any, len(filters))
		for k, v := range filters {
			if k == "closed_at" {
				continue
			}
			stripped[k] = v
		}
		filters = stripped
	}
	return c.EntityRepository.List(ctx, entity, filters, limit, offset)
}

// ledgerRepo answers the expected-cash sums per session.
type ledgerRepo struct {
	types.POSRepository
	cash    map[string]float64
	in, out map[string]float64
	failFor string
	calls   map[string]int
}

func (r ledgerRepo) SumSessionCashSales(_ context.Context, _, _, sessionID string) (float64, error) {
	if r.calls != nil {
		r.calls[sessionID]++
	}
	if sessionID == r.failFor {
		return 0, errors.New("db down")
	}
	return r.cash[sessionID], nil
}

func (r ledgerRepo) SumSessionCashMovements(_ context.Context, _, _, sessionID string) (float64, float64, error) {
	return r.in[sessionID], r.out[sessionID], nil
}

func (r ledgerRepo) SumSessionsCashSales(ctx context.Context, tenantID, companyID string, sessionIDs []string) (map[string]float64, error) {
	if r.calls != nil {
		r.calls["batch_sales"]++
	}
	out := make(map[string]float64, len(sessionIDs))
	for _, id := range sessionIDs {
		total, err := r.SumSessionCashSales(ctx, tenantID, companyID, id)
		if err != nil {
			return nil, err
		}
		out[id] = total
	}
	return out, nil
}

func (r ledgerRepo) SumSessionsCashMovements(ctx context.Context, tenantID, companyID string, sessionIDs []string) (map[string]float64, map[string]float64, error) {
	if r.calls != nil {
		r.calls["batch_movements"]++
	}
	in := make(map[string]float64, len(sessionIDs))
	out := make(map[string]float64, len(sessionIDs))
	for _, id := range sessionIDs {
		cashIn, cashOut, err := r.SumSessionCashMovements(ctx, tenantID, companyID, id)
		if err != nil {
			return nil, nil, err
		}
		in[id] = cashIn
		out[id] = cashOut
	}
	return in, out, nil
}

type reconciliationSystemLookup struct {
	plugincaps.SystemLookupPort
	companies []map[string]any
}

func (reconciliationSystemLookup) ListTenants(context.Context, int32, int32) ([]map[string]any, int64, error) {
	return []map[string]any{{"id": "t1"}}, 1, nil
}

func (s reconciliationSystemLookup) ListCompanies(context.Context, string, int32, int32) ([]map[string]any, int64, error) {
	if len(s.companies) > 0 {
		return s.companies, int64(len(s.companies)), nil
	}
	return []map[string]any{{"id": "c1"}}, 1, nil
}

func TestRunDailyReportsFailedSession(t *testing.T) {
	inner := testutil.NewMockEntityRepository()
	inner.Seed("CashierSession", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "closed",
		"closed_at":       "2026-09-03T10:00:00Z",
		"opening_balance": 10.0, "expected_balance": 10.0, "closing_balance": 10.0,
	})
	inner.Seed("CashierSession", map[string]any{
		"id": "s2", "tenant_id": "t1", "company_id": "c2", "status": "closed",
		"closed_at":       "2026-09-03T11:00:00Z",
		"opening_balance": 10.0, "expected_balance": 10.0, "closing_balance": 10.0,
	})
	calls := map[string]int{}
	job := NewReconciliationJob(&countingEntityRepo{EntityRepository: inner}, ledgerRepo{failFor: "s1", calls: calls},
		reconciliationSystemLookup{companies: []map[string]any{{"id": "c1"}, {"id": "c2"}}},
		func(context.Context, string, string) bool { return true })
	job.now = func() time.Time { return time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC) }
	if err := job.RunDaily(context.Background()); err == nil || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("daily reconciliation reported success after a failed ledger read: %v", err)
	}
	if calls["s2"] != 1 {
		t.Fatalf("healthy company was skipped after another failed: calls=%v", calls)
	}
}

// The job recomputes expected cash with the close's formula and flags only
// sessions whose stored expected_balance no longer matches it; a counted
// variance recorded at close is totalled, not re-flagged.
func TestReconcileCompanyDay(t *testing.T) {
	session := func(id, status, closedAt string, opening, expected float64, counted any) map[string]any {
		return map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": status, "closed_at": closedAt,
			"opening_balance": opening, "expected_balance": expected, "closing_balance": counted,
		}
	}
	tests := []struct {
		name     string
		sessions []map[string]any
		repo     ledgerRepo
		want     reconciliationSummary
	}{
		{
			name: "matching ledger, recorded shortage is not re-flagged",
			sessions: []map[string]any{
				session("s1", "closed", "2026-09-03T10:00:00Z", 10, 32, 32.0),
				session("s2", "closed", "2026-09-03T12:00:00Z", 5, 19, 16.0),
				session("old", "closed", "2026-09-02T12:00:00Z", 5, 5, 0.0),
			},
			repo: ledgerRepo{cash: map[string]float64{"s1": 20, "s2": 15}, in: map[string]float64{"s1": 2}, out: map[string]float64{"s2": 1}},
			want: reconciliationSummary{SessionsClosed: 2, ExpectedCashTotal: 51, CountedCashTotal: 48, Variance: -3},
		},
		{
			name:     "ledger changed after close is drift",
			sessions: []map[string]any{session("s1", "closed", "2026-09-03T10:00:00Z", 10, 30, 30.0)},
			repo:     ledgerRepo{cash: map[string]float64{"s1": 25}},
			want:     reconciliationSummary{SessionsClosed: 1, SessionsDrifted: 1, ExpectedCashTotal: 30, CountedCashTotal: 30},
		},
		{
			name: "uncounted force-close is reported, open sessions ignored",
			sessions: []map[string]any{
				session("f1", "force_closed", "2026-09-03T11:00:00Z", 50, 50, nil),
				session("o1", "open", "2026-09-03T11:00:00Z", 50, 0, 1.0),
			},
			repo: ledgerRepo{},
			want: reconciliationSummary{SessionsClosed: 1, SessionsUncounted: 1, UncountedExpectedCashTotal: 50},
		},
		{
			name: "uncounted cash does not become a shortage beside counted cash",
			sessions: []map[string]any{
				session("f1", "force_closed", "2026-09-03T11:00:00Z", 50, 50, nil),
				session("s1", "closed", "2026-09-03T12:00:00Z", 5, 19, 16.0),
			},
			repo: ledgerRepo{cash: map[string]float64{"s1": 15}, out: map[string]float64{"s1": 1}},
			want: reconciliationSummary{SessionsClosed: 2, SessionsUncounted: 1, CountedCashTotal: 16, ExpectedCashTotal: 19, UncountedExpectedCashTotal: 50, Variance: -3},
		},
		{
			name:     "ledger read failure is counted, never silently balanced",
			sessions: []map[string]any{session("s1", "closed", "2026-09-03T10:00:00Z", 10, 10, 10.0)},
			repo:     ledgerRepo{failFor: "s1"},
			want:     reconciliationSummary{SessionsFailed: 1},
		},
		{
			name: "batch failure isolates the bad session",
			sessions: []map[string]any{
				session("s1", "closed", "2026-09-03T10:00:00Z", 10, 10, 10.0),
				session("s2", "closed", "2026-09-03T11:00:00Z", 5, 5, 5.0),
			},
			repo: ledgerRepo{failFor: "s1"},
			want: reconciliationSummary{SessionsClosed: 1, SessionsFailed: 1, CountedCashTotal: 5, ExpectedCashTotal: 5},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inner := testutil.NewMockEntityRepository()
			for _, s := range tc.sessions {
				inner.Seed("CashierSession", s)
			}
			job := NewReconciliationJob(&countingEntityRepo{EntityRepository: inner}, tc.repo, nil, nil)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			got, err := job.reconcileCompanyDay(ctx, "t1", "c1", "2026-09-03", time.UTC)
			if (err != nil) != (tc.want.SessionsFailed > 0) {
				t.Fatalf("reconciliation error = %v, sessions failed = %d", err, tc.want.SessionsFailed)
			}
			tc.want.TenantID, tc.want.CompanyID, tc.want.Day = "t1", "c1", "2026-09-03"
			if got != tc.want {
				t.Fatalf("summary = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestReconcileCompanyDayRejectsMalformedCash(t *testing.T) {
	for _, field := range []string{"opening_balance", "expected_balance", "closing_balance"} {
		t.Run(field, func(t *testing.T) {
			inner := testutil.NewMockEntityRepository()
			session := map[string]any{
				"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "closed",
				"closed_at": "2026-09-03T10:00:00Z", "opening_balance": 10.0,
				"expected_balance": 10.0, "closing_balance": 10.0,
			}
			session[field] = "invalid"
			inner.Seed("CashierSession", session)
			job := NewReconciliationJob(&countingEntityRepo{EntityRepository: inner}, ledgerRepo{}, nil, nil)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			summary, err := job.reconcileCompanyDay(ctx, "t1", "c1", "2026-09-03", time.UTC)
			if err == nil || !strings.Contains(err.Error(), field) || summary.SessionsFailed != 1 || summary.SessionsClosed != 0 {
				t.Fatalf("malformed %s was treated as reconciled: summary=%+v err=%v", field, summary, err)
			}
		})
	}
}

func TestReconcileCompanyDayScansEveryPageWithoutCounts(t *testing.T) {
	inner := testutil.NewMockEntityRepository()
	for i := 0; i < int(reconciliationPageSize)+1; i++ {
		inner.Seed("CashierSession", map[string]any{
			"id": fmt.Sprintf("s-%03d", i), "tenant_id": "t1", "company_id": "c1", "status": "closed",
			"closed_at": "2026-09-03T10:00:00Z", "opening_balance": 0.0,
			"expected_balance": 0.0, "closing_balance": 0.0,
		})
	}
	repo := &countingEntityRepo{EntityRepository: inner}
	calls := map[string]int{}
	job := NewReconciliationJob(repo, ledgerRepo{calls: calls}, nil, nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	summary, err := job.reconcileCompanyDay(ctx, "t1", "c1", "2026-09-03", time.UTC)
	if err != nil || summary.SessionsClosed != int(reconciliationPageSize)+1 ||
		repo.lists["CashierSession"] != 2 || repo.skipTotals["CashierSession"] != 2 ||
		calls["batch_sales"] != 2 || calls["batch_movements"] != 2 {
		t.Fatalf("paged reconciliation: summary=%+v lists=%v skipTotals=%v batch_sales=%d batch_movements=%d err=%v",
			summary, repo.lists, repo.skipTotals, calls["batch_sales"], calls["batch_movements"], err)
	}
}
