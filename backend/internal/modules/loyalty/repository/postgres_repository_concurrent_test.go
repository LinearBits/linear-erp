package repository_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// memRepository is an in-memory implementation of types.Repository that
// faithfully reproduces the ON CONFLICT upsert semantics of CreateAccount:
// concurrent inserts for the same (tenantID, companyID, customerID) collapse onto a single
// row and fold their points together when it is active.
type memRepository struct {
	mu       sync.Mutex
	accounts map[string]*types.LoyaltyAccount // key: tenantID+":"+companyID+":"+customerID
	ledgers  []*types.LoyaltyLedger
}

func newMemRepository() *memRepository {
	return &memRepository{accounts: make(map[string]*types.LoyaltyAccount)}
}

func key(tenantID, companyID, customerID string) string {
	return tenantID + ":" + companyID + ":" + customerID
}

func (r *memRepository) GetAccount(_ context.Context, tenantID, companyID, customerID string) (*types.LoyaltyAccount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.accounts[key(tenantID, companyID, customerID)]
	if a == nil {
		return nil, nil
	}
	cp := *a
	return &cp, nil
}

// CreateAccount simulates the ON CONFLICT DO UPDATE upsert: if a row already
// exists for (tenantID, customerID) the incoming points are folded into the
// existing balance; otherwise a new row is inserted. Both paths are serialised
// under a mutex, matching the serialisability guarantee provided by a single
// PostgreSQL row lock.
func (r *memRepository) CreateAccount(_ context.Context, account *types.LoyaltyAccount) (string, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(account.TenantID, account.CompanyID, account.CustomerID)
	if existing, ok := r.accounts[k]; ok {
		if !strings.EqualFold(existing.Status, "active") {
			return "", 0, types.ErrInactiveAccount
		}
		existing.TotalPoints += account.TotalPoints
		existing.TotalEarned += account.TotalEarned
		existing.UpdatedAt = account.UpdatedAt
		return existing.ID, existing.TotalPoints, nil
	}
	cp := *account
	if cp.Status == "" {
		cp.Status = "active"
	}
	r.accounts[k] = &cp
	return cp.ID, cp.TotalPoints, nil
}

func (r *memRepository) UpdateAccount(_ context.Context, account *types.LoyaltyAccount) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(account.TenantID, account.CompanyID, account.CustomerID)
	if existing, ok := r.accounts[k]; ok {
		existing.TotalPoints = account.TotalPoints
		existing.TotalEarned = account.TotalEarned
		existing.TotalRedeemed = account.TotalRedeemed
		existing.UpdatedAt = time.Now().UTC()
	}
	return nil
}

func (r *memRepository) AwardAtomic(_ context.Context, tenantID, companyID, customerID, _ string, points float64) (string, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(tenantID, companyID, customerID)
	existing, ok := r.accounts[k]
	if !ok || !strings.EqualFold(existing.Status, "active") {
		return "", 0, types.ErrRedeemNotApplied
	}
	existing.TotalPoints += points
	existing.TotalEarned += points
	existing.UpdatedAt = time.Now().UTC()
	return existing.ID, existing.TotalPoints, nil
}

func (r *memRepository) RestoreAtomic(_ context.Context, tenantID, companyID, customerID string, points float64) (string, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(tenantID, companyID, customerID)
	existing, ok := r.accounts[k]
	if !ok {
		return "", 0, types.ErrRedeemNotApplied
	}
	existing.TotalPoints += points
	existing.TotalEarned += points
	existing.UpdatedAt = time.Now().UTC()
	return existing.ID, existing.TotalPoints, nil
}

func (r *memRepository) RedeemAtomic(_ context.Context, tenantID, companyID, customerID string, points float64) (string, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(tenantID, companyID, customerID)
	existing, ok := r.accounts[k]
	if !ok || existing.TotalPoints < points {
		return "", 0, types.ErrRedeemNotApplied
	}
	existing.TotalPoints -= points
	existing.TotalRedeemed += points
	existing.UpdatedAt = time.Now().UTC()
	return existing.ID, existing.TotalPoints, nil
}

func (r *memRepository) SetTier(_ context.Context, tenantID, companyID, customerID, tier, tierID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.accounts[key(tenantID, companyID, customerID)]; ok {
		existing.Tier, existing.TierID = tier, tierID
	}
	return nil
}

func (r *memRepository) AddLedgerEntry(_ context.Context, entry *types.LoyaltyLedger) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *entry
	r.ledgers = append(r.ledgers, &cp)
	return nil
}

func (r *memRepository) FindLedgerByReference(_ context.Context, tenantID, companyID, customerID, txType, refType, refID string) (*types.LoyaltyLedger, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.ledgers {
		if l.TenantID == tenantID && l.CompanyID == companyID && l.CustomerID == customerID &&
			l.TransactionType == txType && l.ReferenceType == refType && l.ReferenceID == refID {
			cp := *l
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memRepository) SumSalePoints(ctx context.Context, tenantID, companyID, customerID, saleID string) (float64, float64, error) {
	return r.SumDocumentPoints(ctx, tenantID, companyID, customerID, "SALE", saleID)
}

func (r *memRepository) SumDocumentPoints(_ context.Context, tenantID, companyID, customerID, refType, refID string) (float64, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var earned, redeemed float64
	for _, l := range r.ledgers {
		if l.TenantID != tenantID || l.CompanyID != companyID || l.CustomerID != customerID || l.ReferenceID != refID {
			continue
		}
		if !strings.EqualFold(l.ReferenceType, refType) {
			continue
		}
		points := l.Points
		if points < 0 {
			points = -points
		}
		switch l.TransactionType {
		case "EARN":
			earned += points
		case "REDEEM":
			redeemed += points
		}
	}
	return earned, redeemed, nil
}

func (r *memRepository) ReverseAtomic(_ context.Context, tenantID, companyID, customerID string, earned, redeemed float64) (string, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	existing, ok := r.accounts[key(tenantID, companyID, customerID)]
	if !ok {
		return "", 0, types.ErrRedeemNotApplied
	}
	existing.TotalPoints = max(existing.TotalPoints-earned+redeemed, 0)
	existing.TotalEarned = max(existing.TotalEarned-earned, 0)
	existing.TotalRedeemed = max(existing.TotalRedeemed-redeemed, 0)
	return existing.ID, existing.TotalPoints, nil
}

func (r *memRepository) GetAccountForUpdate(ctx context.Context, tenantID, companyID, customerID string) (*types.LoyaltyAccount, error) {
	return r.GetAccount(ctx, tenantID, companyID, customerID)
}

func (r *memRepository) SumSaleReturnPoints(_ context.Context, tenantID, companyID, customerID, saleID string) (float64, float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var reversed, restored float64
	for _, l := range r.ledgers {
		if l.TenantID != tenantID || l.CompanyID != companyID || l.CustomerID != customerID || l.TransactionID != saleID {
			continue
		}
		switch l.TransactionType {
		case "RETURN":
			reversed += max(l.Points, -l.Points)
		case "RETURN_RESTORE":
			restored += max(l.Points, -l.Points)
		}
	}
	return reversed, restored, nil
}

// countLedger counts rows of one transaction type for a reference id.
func (r *memRepository) countLedger(txType, refID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, l := range r.ledgers {
		if l.TransactionType == txType && l.ReferenceID == refID {
			n++
		}
	}
	return n
}

// rowCount returns the number of distinct loyalty accounts currently stored.
func (r *memRepository) rowCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.accounts)
}

// totalPoints returns the total_points for the given customer, or 0 if absent.
func (r *memRepository) totalPoints(tenantID, companyID, customerID string) float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a := r.accounts[key(tenantID, companyID, customerID)]; a != nil {
		return a.TotalPoints
	}
	return 0
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestCreateAccount_ConcurrentFirstAward verifies that N goroutines all trying
// to create the loyalty account for the same customer at the same time result
// in exactly one account row and a total_points balance equal to N×pointsEach.
// This exercises the ON CONFLICT DO UPDATE path described in migration 000244
// and documented in CreateAccount's comments.
func TestCreateAccount_ConcurrentFirstAward(t *testing.T) {
	repo := newMemRepository()
	ctx := context.Background()

	const (
		workers    = 20
		pointsEach = 10.0
		tenantID   = "tenant-concurrent"
		customerID = "customer-concurrent"
		companyID  = "company-1"
	)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			now := time.Now().UTC()
			acc := &types.LoyaltyAccount{
				BaseModel: store.BaseModel{
					ID:        uuid.NewString(),
					TenantID:  tenantID,
					CompanyID: companyID,
					CreatedAt: now,
					UpdatedAt: now,
				},
				CustomerID:  customerID,
				TotalPoints: pointsEach,
				TotalEarned: pointsEach,
				Tier:        "Bronze",
			}
			if _, _, err := repo.CreateAccount(ctx, acc); err != nil {
				t.Errorf("CreateAccount: %v", err)
			}
		}()
	}
	wg.Wait()

	if n := repo.rowCount(); n != 1 {
		t.Fatalf("expected exactly 1 account row, got %d (duplicate accounts created)", n)
	}
	want := float64(workers) * pointsEach
	if got := repo.totalPoints(tenantID, companyID, customerID); got != want {
		t.Fatalf("expected total_points=%v (all awards folded in), got %v", want, got)
	}
}

// TestAwardAtomic_ConcurrentCredits verifies that N concurrent AwardAtomic
// calls against an already-existing account yield the correct summed balance
// with no lost updates. Each goroutine increments by pointsEach; the final
// balance must equal N×pointsEach.
func TestAwardAtomic_ConcurrentCredits(t *testing.T) {
	repo := newMemRepository()
	ctx := context.Background()

	const (
		workers    = 20
		pointsEach = 5.0
		tenantID   = "tenant-award"
		customerID = "customer-award"
		companyID  = "company-1"
	)

	// Pre-create the account so AwardAtomic finds an existing row.
	now := time.Now().UTC()
	seed := &types.LoyaltyAccount{
		BaseModel: store.BaseModel{
			ID:        uuid.NewString(),
			TenantID:  tenantID,
			CompanyID: companyID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		CustomerID:  customerID,
		TotalPoints: 0,
		TotalEarned: 0,
		Tier:        "Bronze",
	}
	if _, _, err := repo.CreateAccount(ctx, seed); err != nil {
		t.Fatalf("seed account: %v", err)
	}

	var (
		wg      sync.WaitGroup
		errored int64
	)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			if _, _, err := repo.AwardAtomic(ctx, tenantID, companyID, customerID, uuid.NewString(), pointsEach); err != nil {
				atomic.AddInt64(&errored, 1)
				t.Errorf("AwardAtomic: %v", err)
			}
		}()
	}
	wg.Wait()

	if errored > 0 {
		t.Fatalf("%d AwardAtomic calls failed", errored)
	}
	want := float64(workers) * pointsEach
	if got := repo.totalPoints(tenantID, companyID, customerID); got != want {
		t.Fatalf("expected total_points=%v after %d concurrent credits, got %v (lost update)", want, workers, got)
	}
}

func TestInactiveAccountRejectsFirstAwardPostgres(t *testing.T) {
	url := os.Getenv("LOYALTY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("LOYALTY_TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, query := range []string{
		`CREATE TEMP TABLE loyalty_accounts (
			id text PRIMARY KEY, tenant_id text, company_id text, customer_id text,
			created_at timestamptz, updated_at timestamptz, created_by_id text,
			total_points numeric(14,4), total_earned numeric(14,4), total_redeemed numeric(14,4),
			tier text, status text DEFAULT 'active' NOT NULL, voided boolean DEFAULT false, archived boolean DEFAULT false
		) ON COMMIT DROP`,
		`CREATE UNIQUE INDEX loyalty_account_active_test_unique ON loyalty_accounts (tenant_id, company_id, customer_id)
			WHERE voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL AND company_id IS NOT NULL`,
		`CREATE TEMP TABLE customers (
			id text PRIMARY KEY, tenant_id text, company_id text,
			loyalty_points numeric(14,4), total_points_earned numeric(14,4), total_points_redeemed numeric(14,4),
			loyalty_tier text
		) ON COMMIT DROP`,
		`INSERT INTO customers (id, tenant_id, company_id, loyalty_points, total_points_earned, total_points_redeemed)
			VALUES ('customer-1', 'tenant-1', 'company-1', 0, 0, 0)`,
		`INSERT INTO loyalty_accounts (id, tenant_id, company_id, customer_id, status, total_points, total_earned, total_redeemed)
			VALUES ('account-1', 'tenant-1', 'company-1', 'customer-1', 'inactive', 0, 0, 0)`,
	} {
		if _, err := tx.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	repo := loyaltyrepo.NewPostgresRepository(pool, accountsport.New(pool))
	txCtx := db.ContextWithTx(ctx, tx)
	if _, _, err := repo.AwardAtomic(txCtx, "tenant-1", "company-1", "customer-1", "", 5); !errors.Is(err, types.ErrRedeemNotApplied) {
		t.Fatalf("inactive account award = %v", err)
	}
	account := &types.LoyaltyAccount{
		BaseModel:  store.BaseModel{ID: "new-account", TenantID: "tenant-1", CompanyID: "company-1", CreatedAt: time.Now(), UpdatedAt: time.Now()},
		CustomerID: "customer-1", TotalPoints: 5, TotalEarned: 5,
	}
	if _, _, err := repo.CreateAccount(txCtx, account); !errors.Is(err, types.ErrInactiveAccount) {
		t.Fatalf("first award conflicting with inactive account = %v", err)
	}
	var accountPoints, customerPoints float64
	if err := tx.QueryRow(ctx, `SELECT a.total_points, c.loyalty_points FROM loyalty_accounts a
		JOIN customers c ON c.id = a.customer_id WHERE a.id = 'account-1'`).Scan(&accountPoints, &customerPoints); err != nil || accountPoints != 0 || customerPoints != 0 {
		t.Fatalf("inactive account changed: account=%v customer=%v err=%v", accountPoints, customerPoints, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE loyalty_accounts SET status = 'active' WHERE id = 'account-1'`); err != nil {
		t.Fatal(err)
	}
	if id, balance, err := repo.CreateAccount(txCtx, account); err != nil || id != "account-1" || balance != 5 {
		t.Fatalf("active account upsert: id=%q balance=%v err=%v", id, balance, err)
	}
	if err := tx.QueryRow(ctx, `SELECT loyalty_points FROM customers WHERE id = 'customer-1'`).Scan(&customerPoints); err != nil || customerPoints != 5 {
		t.Fatalf("customer points after active upsert = %v, err=%v", customerPoints, err)
	}
}
