//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A card names only a customer of its company: the database refused any
// other while it held the key, refguard does where the suite schemas dropped
// it (the customer lives in another suite).
func TestGiftCardNeedsACustomerOfTheCompany(t *testing.T) {
	pool := openGCPool(t)
	tenantID, companyID := uuid.NewString(), "integ-gc-key-"+uuid.NewString()[:8]
	seedGCTenantCompany(t, pool, tenantID, companyID)
	refguard.Default().Bind(pool)
	t.Cleanup(func() { refguard.Default().Bind(nil) })
	customerID := uuid.NewString()
	bg := context.Background()
	if _, err := pool.Exec(bg, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Gift Card Key Customer')`,
		customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(bg, `DELETE FROM gift_cards WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	repo := repository.NewRepository(pool)
	ctx := tenant.WithScope(bg, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	card := func(customer string) *types.GiftCard {
		now := time.Now().UTC()
		c := &types.GiftCard{Code: uuid.NewString()[:16], InitialBalance: 10, CurrentBalance: 10, Currency: "USD", Status: "ACTIVE", CustomerID: customer}
		c.ID, c.TenantID, c.CompanyID, c.CreatedAt, c.UpdatedAt, c.CreatedBy = uuid.NewString(), tenantID, companyID, now, now, "tester"
		return c
	}
	if err := repo.Create(ctx, card(customerID)); err != nil {
		t.Fatalf("a card for a customer of the company: %v", err)
	}
	if err := repo.Create(ctx, card(uuid.NewString())); err == nil {
		t.Fatal("a card was issued to a customer that does not exist")
	}
	var cards int
	if err := pool.QueryRow(bg, `SELECT count(*) FROM gift_cards WHERE company_id = $1`, companyID).Scan(&cards); err != nil || cards != 1 {
		t.Fatalf("cards = %d, %v; want only the valid one", cards, err)
	}
}
