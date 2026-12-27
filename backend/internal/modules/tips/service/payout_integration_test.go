//go:build integration

package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type pausedPayoutFinance struct {
	plugincaps.FinancePostPort
	calls     atomic.Int32
	entered   chan struct{}
	release   chan struct{}
	journalID string
}

func (f *pausedPayoutFinance) PostJournalEntry(ctx context.Context, _ plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	if f.calls.Add(1) == 1 {
		close(f.entered)
		select {
		case <-f.release:
		case <-ctx.Done():
			return plugincaps.JournalPostResult{}, ctx.Err()
		}
	}
	return plugincaps.JournalPostResult{Posted: true, EntryID: f.journalID}, nil
}

func TestPayoutKeySerializesConcurrentRequestsForDifferentEmployees(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	employeeA, employeeB := uuid.NewString(), uuid.NewString()
	registerID, journalID := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM tip_entries WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM sales WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM registers WHERE id = $1`, registerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM journals WHERE id = $1`, journalID)
		_, _ = pool.Exec(cleanup, `DELETE FROM employees WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tax_zones WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Payout test", "Payout test")
	if _, err := pool.Exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Payout Register')`, registerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO journals (id, tenant_id, company_id, status) VALUES ($1, $2, $3, 'draft')`, journalID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []string{employeeA, employeeB} {
		if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status)
			VALUES ($1, $2, $3, 'Payout Employee', 'active')`, employee, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
		saleID := uuid.NewString()
		if _, err := pool.Exec(ctx, `INSERT INTO sales (id, tenant_id, company_id, register_id, cashier_id, currency, status) VALUES ($1, $2, $3, $4, $5, 'USD', 'completed')`, saleID, tenantID, companyID, registerID, employee); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO tip_entries (id, tenant_id, company_id, employee_id, sale_id, amount, currency, tip_date, status)
			VALUES ($1, $2, $3, $4, $5, 10, 'USD', '2026-09-19', 'unpaid')`, uuid.NewString(), tenantID, companyID, employee, saleID); err != nil {
			t.Fatal(err)
		}
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	finance := &pausedPayoutFinance{entered: make(chan struct{}), release: make(chan struct{}), journalID: journalID}
	svc := &Service{
		store: pgPayoutStore{}, txMgr: postgres.NewTxManager(pool), finance: finance, now: time.Now,
		crud: crud.NewCRUDPort(testutil.NewMockEntityRepository()),
	}
	first := validPayout()
	first.EmployeeID, first.Method = employeeA, "bank"
	second := first
	second.EmployeeID = employeeB
	firstDone := make(chan error, 1)
	go func() {
		_, err := svc.PayoutTips(ctx, first)
		firstDone <- err
	}()
	select {
	case <-finance.entered:
	case err := <-firstDone:
		t.Fatalf("first payout failed before reaching finance: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	duplicateCtx, stopDuplicate := context.WithTimeout(ctx, time.Second)
	_, concurrentErr := svc.PayoutTips(duplicateCtx, second)
	stopDuplicate()
	close(finance.release)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	_, retryErr := svc.PayoutTips(ctx, second)
	if !errors.Is(concurrentErr, context.DeadlineExceeded) || apperr.ToCode(retryErr) != apperr.CodeConflict || finance.calls.Load() != 1 {
		t.Fatalf("concurrent payout error = %v, retry error = %v, finance calls = %d", concurrentErr, retryErr, finance.calls.Load())
	}
}

// A retry reports the total the payout paid: each tip at the currency's minor
// units (0.13 + 0.13), not the rounded sum of the stored amounts (0.25).
func TestPayoutReplayReportsThePaidTotal(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	employeeID, registerID, journalID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM tip_entries WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM sales WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM registers WHERE id = $1`, registerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM journals WHERE id = $1`, journalID)
		_, _ = pool.Exec(cleanup, `DELETE FROM employees WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tax_zones WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Payout replay", "Payout replay")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Replay Register')`, registerID, tenantID, companyID)
	exec(`INSERT INTO journals (id, tenant_id, company_id, status) VALUES ($1, $2, $3, 'draft')`, journalID, tenantID, companyID)
	exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status)
		VALUES ($1, $2, $3, 'Replay Employee', 'active')`, employeeID, tenantID, companyID)
	for i := 0; i < 2; i++ {
		saleID := uuid.NewString()
		exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, cashier_id, currency, status)
			VALUES ($1, $2, $3, $4, $5, 'USD', 'completed')`, saleID, tenantID, companyID, registerID, employeeID)
		exec(`INSERT INTO tip_entries (id, tenant_id, company_id, employee_id, sale_id, amount, currency, tip_date, status)
			VALUES ($1, $2, $3, $4, $5, 0.125, 'USD', '2026-09-19', 'unpaid')`, uuid.NewString(), tenantID, companyID, employeeID, saleID)
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	finance := &pausedPayoutFinance{entered: make(chan struct{}), release: make(chan struct{}), journalID: journalID}
	close(finance.release)
	svc := &Service{
		store: pgPayoutStore{}, txMgr: postgres.NewTxManager(pool), finance: finance, now: time.Now,
		crud: crud.NewCRUDPort(testutil.NewMockEntityRepository()),
	}
	req := validPayout()
	req.EmployeeID, req.Method = employeeID, "bank"
	first, err := svc.PayoutTips(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := svc.PayoutTips(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 0.26 || !replay.Idempotent || replay.Total != first.Total || replay.Count != 2 || replay.Currency != "USD" {
		t.Fatalf("first payout = %+v, replay = %+v", first, replay)
	}
}
