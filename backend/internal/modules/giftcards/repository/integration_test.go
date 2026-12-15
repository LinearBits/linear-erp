//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// openGCPool connects to INTEGRATION_DATABASE_URL or skips.
func openGCPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	// A correct PIN mints a redemption token.
	approval.SetSigningSecret("giftcards-integration-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return testutil.OpenIntegrationPool(t, ctx)
}

// seedGCTenantCompany inserts tenant + company rows required by FK constraints.
func seedGCTenantCompany(t *testing.T, pool *pgxpool.Pool, tenantID, companyID string) {
	t.Helper()
	ctx := context.Background()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Gift Card Integ Tenant", "Gift Card Integ Company")
}

func seedGiftCard(t *testing.T, pool *pgxpool.Pool, c *types.GiftCard) {
	t.Helper()
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO gift_cards (
			id, tenant_id, company_id, created_at, updated_at, created_by,
			card_number, initial_balance, balance, status, expiry_date, currency, issued_date
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		c.ID, c.TenantID, c.CompanyID, c.CreatedAt, c.UpdatedAt, c.CreatedBy,
		c.Code, c.InitialBalance, c.CurrentBalance, c.Status, c.ExpiresAt, c.Currency, c.CreatedAt,
	)
	if err != nil {
		t.Fatalf("seed gift card %s: %v", c.ID, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			"DELETE FROM gift_card_transactions WHERE gift_card_id = $1", c.ID)
		_, _ = pool.Exec(context.Background(),
			"DELETE FROM gift_cards WHERE id = $1", c.ID)
	})
}

func makeGiftCard(tenantID, companyID, code string, balance float64) *types.GiftCard {
	return &types.GiftCard{
		Code:           code,
		InitialBalance: balance,
		CurrentBalance: balance,
		Currency:       "USD",
		Status:         "ACTIVE",
	}
}

func withGCBase(c *types.GiftCard, tenantID, companyID string) *types.GiftCard {
	c.ID = uuid.New().String()
	c.TenantID = tenantID
	c.CompanyID = companyID
	c.CreatedAt = time.Now().UTC()
	c.UpdatedAt = time.Now().UTC()
	c.CreatedBy = "integration-test"
	return c
}

// TestGetByCode_TenantIsolation verifies that a gift card belonging to tenant A
// cannot be retrieved by querying under tenant B.
func TestGetByCode_TenantIsolation(t *testing.T) {
	pool := openGCPool(t)
	ctx := context.Background()

	suffix := uuid.New().String()[:8]
	tenantA := uuid.NewString()
	tenantB := uuid.NewString()
	company := "integ-gc-co-" + suffix
	code := "GC-ISOLATION-" + suffix

	seedGCTenantCompany(t, pool, tenantA, company)
	cardA := withGCBase(makeGiftCard(tenantA, company, code, 100), tenantA, company)
	seedGiftCard(t, pool, cardA)

	repo := repository.NewRepository(pool)

	// Owner tenant can retrieve the card.
	got, err := repo.GetByCode(ctx, tenantA, company, code)
	if err != nil {
		t.Fatalf("GetByCode(tenantA): %v", err)
	}
	if got == nil {
		t.Fatal("GetByCode(tenantA): expected card, got nil")
	}
	if got.TenantID != tenantA {
		t.Fatalf("returned card has wrong tenant: %s", got.TenantID)
	}

	// Foreign tenant must NOT see the card.
	cross, err := repo.GetByCode(ctx, tenantB, company, code)
	if err != nil {
		t.Fatalf("GetByCode(tenantB): %v", err)
	}
	if cross != nil {
		t.Fatalf("cross-tenant lookup returned card for wrong tenant: %+v", cross)
	}
}

// TestGetByCode_CompanyIsolation verifies that a gift card belonging to
// company A cannot be retrieved by a lookup scoped to company B, even though
// both companies share the same tenant (repair 106: card_number has no
// unique constraint narrower than (tenant_id, card_number)).
func TestGetByCode_CompanyIsolation(t *testing.T) {
	pool := openGCPool(t)
	ctx := context.Background()

	suffix := uuid.New().String()[:8]
	tenantID := uuid.NewString()
	companyA := "integ-gc-samet-a-" + suffix
	companyB := "integ-gc-samet-b-" + suffix
	code := "GC-SAME-TENANT-" + suffix

	seedGCTenantCompany(t, pool, tenantID, companyA)
	seedGCTenantCompany(t, pool, tenantID, companyB)
	cardA := withGCBase(makeGiftCard(tenantID, companyA, code, 100), tenantID, companyA)
	seedGiftCard(t, pool, cardA)

	repo := repository.NewRepository(pool)

	// Owner company can retrieve the card.
	got, err := repo.GetByCode(ctx, tenantID, companyA, code)
	if err != nil {
		t.Fatalf("GetByCode(companyA): %v", err)
	}
	if got == nil || got.ID != cardA.ID {
		t.Fatalf("GetByCode(companyA): expected card %s, got %v", cardA.ID, got)
	}

	// A different company in the same tenant must NOT see the card, even
	// though it has the same code.
	cross, err := repo.GetByCode(ctx, tenantID, companyB, code)
	if err != nil {
		t.Fatalf("GetByCode(companyB): %v", err)
	}
	if cross != nil {
		t.Fatalf("cross-company lookup within the same tenant returned card: %+v", cross)
	}
}

// TestGetByCode_MultiTenantSameCode confirms that two tenants may independently
// hold gift cards with the same code and each sees only their own.
func TestGetByCode_MultiTenantSameCode(t *testing.T) {
	pool := openGCPool(t)
	ctx := context.Background()

	suffix := uuid.New().String()[:8]
	tenantA := uuid.NewString()
	tenantB := uuid.NewString()
	companyA := "integ-gc-mco-a-" + suffix
	companyB := "integ-gc-mco-b-" + suffix
	// Same code string for both tenants (tenant_id is part of the unique key).
	sharedCode := "GIFT-SHARED-" + suffix

	seedGCTenantCompany(t, pool, tenantA, companyA)
	seedGCTenantCompany(t, pool, tenantB, companyB)
	cardA := withGCBase(makeGiftCard(tenantA, companyA, sharedCode, 50), tenantA, companyA)
	cardB := withGCBase(makeGiftCard(tenantB, companyB, sharedCode, 75), tenantB, companyB)
	seedGiftCard(t, pool, cardA)
	seedGiftCard(t, pool, cardB)

	repo := repository.NewRepository(pool)

	gotA, err := repo.GetByCode(ctx, tenantA, companyA, sharedCode)
	if err != nil {
		t.Fatalf("GetByCode(tenantA): %v", err)
	}
	if gotA == nil || gotA.ID != cardA.ID {
		t.Fatalf("tenantA: expected card %s, got %v", cardA.ID, gotA)
	}

	gotB, err := repo.GetByCode(ctx, tenantB, companyB, sharedCode)
	if err != nil {
		t.Fatalf("GetByCode(tenantB): %v", err)
	}
	if gotB == nil || gotB.ID != cardB.ID {
		t.Fatalf("tenantB: expected card %s, got %v", cardB.ID, gotB)
	}
}

// TestChargeAtomic_TenantIsolation verifies that ChargeAtomic with the wrong
// tenant returns ErrChargeNotApplied (no row updated) rather than charging a
// card belonging to a different tenant.
func TestChargeAtomic_TenantIsolation(t *testing.T) {
	pool := openGCPool(t)
	ctx := context.Background()

	suffix := uuid.New().String()[:8]
	ownerTenant := uuid.NewString()
	attackerTenant := uuid.NewString()
	company := "integ-gc-co2-" + suffix

	seedGCTenantCompany(t, pool, ownerTenant, company)
	card := withGCBase(makeGiftCard(ownerTenant, company, "GC-CHARGE-"+suffix, 100), ownerTenant, company)
	seedGiftCard(t, pool, card)

	repo := repository.NewRepository(pool)

	// Attempt to charge using wrong tenant — must be rejected.
	_, _, err := repo.ChargeAtomic(ctx, attackerTenant, card.ID, 10, time.Now().UTC())
	if err == nil {
		t.Fatal("ChargeAtomic with wrong tenant: expected error, got nil")
	}
	if err != types.ErrChargeNotApplied {
		t.Fatalf("ChargeAtomic with wrong tenant: expected ErrChargeNotApplied, got %v", err)
	}

	// Verify balance is intact under the real owner tenant.
	got, err := repo.GetByCode(ctx, ownerTenant, company, card.Code)
	if err != nil {
		t.Fatalf("GetByCode after failed cross-tenant charge: %v", err)
	}
	if got == nil {
		t.Fatal("card not found after failed charge")
	}
	if got.CurrentBalance != 100 {
		t.Fatalf("balance was modified by cross-tenant charge attempt: got %v", got.CurrentBalance)
	}
}
