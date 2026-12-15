package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestQuotationPastValidity(t *testing.T) {
	now := time.Date(2026, 10, 10, 1, 0, 0, 0, time.UTC) // 04:00 in Cairo, 21:00 the 9th in New York
	day := func(d int) time.Time { return time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		name       string
		validUntil time.Time
		tz         string
		want       bool
	}{
		{"valid through yesterday", day(9), "Africa/Cairo", true},
		{"valid through today", day(10), "Africa/Cairo", false},
		{"west of UTC it is still the 9th", day(9), "America/New_York", false},
		{"an instant read in the company's day", time.Date(2026, 10, 9, 20, 0, 0, 0, time.UTC), "Africa/Cairo", true},
		{"no timezone reads UTC", day(9), "", true},
	} {
		if got := quotationPastValidity(tc.validUntil, tc.tz, now); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

type recordingExpirer struct{ calls map[string][]string }

func (r *recordingExpirer) ExpireQuotations(ctx context.Context, ids []string) (int, error) {
	sc := tenant.FromContext(ctx)
	r.calls[sc.TenantID+"/"+sc.CompanyID] = append(r.calls[sc.TenantID+"/"+sc.CompanyID], ids...)
	return len(ids), nil
}

func TestQuotationExpiryJob_GroupsLapsedQuotationsByCompany(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	day := func(d int) time.Time { return time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC) }
	rec := &recordingExpirer{calls: map[string][]string{}}
	job := &QuotationExpiryJob{
		expirer: rec,
		now:     func() time.Time { return now },
		candidates: func(context.Context, quotationExpiryCandidate) ([]quotationExpiryCandidate, error) {
			return []quotationExpiryCandidate{
				{TenantID: "t1", CompanyID: "c1", ID: "q1", ValidUntil: day(9)},
				{TenantID: "t1", CompanyID: "c1", ID: "q2", ValidUntil: day(10)},
				{TenantID: "t1", CompanyID: "c2", ID: "q3", ValidUntil: day(1)},
			}, nil
		},
		pluginEnabled: func(_ context.Context, tenantID, _ string) bool { return tenantID == "t1" },
	}
	n, err := job.RunOnce(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("RunOnce = %d, %v; want 2", n, err)
	}
	if got := rec.calls["t1/c1"]; len(got) != 1 || got[0] != "q1" {
		t.Fatalf("c1 expired %v, want [q1]", got)
	}
	if got := rec.calls["t1/c2"]; len(got) != 1 || got[0] != "q3" {
		t.Fatalf("c2 expired %v, want [q3]", got)
	}
}

func TestQuotationExpiryJob_ContinuesPastDisabledTenantPage(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	yesterday := now.AddDate(0, 0, -1)
	rec := &recordingExpirer{calls: map[string][]string{}}
	var calls int
	job := &QuotationExpiryJob{
		expirer: rec,
		now:     func() time.Time { return now },
		candidates: func(_ context.Context, after quotationExpiryCandidate) ([]quotationExpiryCandidate, error) {
			calls++
			if calls == 1 {
				rows := make([]quotationExpiryCandidate, quotationExpiryPageSize)
				for i := range rows {
					rows[i] = quotationExpiryCandidate{TenantID: "t1", CompanyID: "c1", ID: fmt.Sprintf("%04d", i), ValidUntil: yesterday}
				}
				return rows, nil
			}
			if after.TenantID != "t1" || after.CompanyID != "c1" || after.ID != fmt.Sprintf("%04d", quotationExpiryPageSize-1) {
				t.Fatalf("the next page resumes after %v", after)
			}
			return []quotationExpiryCandidate{{TenantID: "t2", CompanyID: "c2", ID: "eligible", ValidUntil: yesterday}}, nil
		},
		pluginEnabled: func(_ context.Context, tenantID, _ string) bool { return tenantID == "t2" },
	}
	n, err := job.RunOnce(context.Background())
	if err != nil || n != 1 || calls != 2 {
		t.Fatalf("RunOnce = %d, %v after %d pages; want 1 success from the second page", n, err, calls)
	}
	if got := rec.calls["t2/c2"]; len(got) != 1 || got[0] != "eligible" {
		t.Fatalf("eligible quotation calls = %v", got)
	}
}

func TestExpireQuotations_RechecksTheCurrentValidityAndStatus(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, row := range []struct{ id, status, validUntil string }{
		{"overdue", "sent", "2026-10-08"},
		{"accepted", "accepted", "2026-10-08"},
		{"extended", "sent", "2026-10-10"},
		{"cleared", "sent", ""},
	} {
		repo.Seed("Quotation", map[string]any{"id": row.id, "tenant_id": "t1", "company_id": "c1", "status": row.status, "valid_until": row.validUntil})
	}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		registerTestLookupPorts(r, crud.NewCRUDPort(repo))
		return r
	}(), TxMgr: &stubTxManager{}, Clock: pluginkit.FixedClock{Fixed: time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)}}), newMockSaleStore(repo)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	n, err := svc.ExpireQuotations(ctx, []string{"overdue", "accepted", "extended", "cleared", "missing"})
	if err != nil || n != 1 {
		t.Fatalf("ExpireQuotations = %d, %v; want 1", n, err)
	}
	for id, want := range map[string]string{"overdue": "expired", "accepted": "accepted", "extended": "sent", "cleared": "sent"} {
		if q, _ := repo.Get(ctx, "Quotation", id); q["status"] != want {
			t.Errorf("%s status = %v, want %s", id, q["status"], want)
		}
	}
}
