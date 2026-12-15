package service

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// testSaleKey is a fresh checkout idempotency key.
func testSaleKey() string { return uuid.NewString() }

const (
	testSessionID = "sess-test"
	testCashierID = "emp-1"
)

// seedTestSession adds the open cashier session test checkouts are rung on,
// and the company's base currency (USD).
func seedTestSession(repo *testutil.MockEntityRepository, tenantID, companyID string) {
	repo.Seed("CashierSession", map[string]any{
		"id": testSessionID, "tenant_id": tenantID, "company_id": companyID,
		"register_id": "reg-test", "cashier_id": testCashierID, "status": "open",
	})
	seedBaseCurrency(repo, tenantID, companyID)
}

// seedBaseCurrency adds the company with USD as its base currency.
func seedBaseCurrency(repo *testutil.MockEntityRepository, tenantID, companyID string) {
	repo.Seed("Company", map[string]any{"id": companyID, "tenant_id": tenantID, "name": "Test company", "currency": "USD"})
}

// Unit tests have no database: document numbers come from an in-memory
// series per (tenant, company, series).
func init() {
	var mu sync.Mutex
	next := map[string]int64{}
	nextDocumentNumber = func(_ context.Context, _ db.DBTX, tenantID, companyID, series string) (int64, error) {
		mu.Lock()
		defer mu.Unlock()
		key := tenantID + "|" + companyID + "|" + series
		next[key]++
		return next[key], nil
	}
	peekDocumentNumber = func(_ context.Context, _ db.DBTX, tenantID, companyID, series string) (int64, error) {
		mu.Lock()
		defer mu.Unlock()
		return next[tenantID+"|"+companyID+"|"+series] + 1, nil
	}
	claimDocumentNumber = func(_ context.Context, _ db.DBTX, tenantID, companyID, series string, n int64) error {
		mu.Lock()
		defer mu.Unlock()
		key := tenantID + "|" + companyID + "|" + series
		if next[key]+1 != n {
			return docnumber.ErrNumberTaken
		}
		next[key] = n
		return nil
	}
}
