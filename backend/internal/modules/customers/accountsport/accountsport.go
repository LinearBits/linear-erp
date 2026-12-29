// Package accountsport serves the customer records other suites read and keep
// in step: the public store signup checks a customer email
// (customers.signup), and loyalty copies an account's points onto its
// customer (customers.loyalty_mirror).
package accountsport

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Port implements customers.signup and customers.loyalty_mirror over the
// customers table. Every statement runs in the transaction ctx carries, if
// any.
type Port struct {
	pool db.Pool
}

// New returns the customer records port over pool.
func New(pool db.Pool) *Port {
	return &Port{pool: pool}
}

var (
	_ plugincaps.CustomerSignupPort        = (*Port)(nil)
	_ plugincaps.CustomerLoyaltyMirrorPort = (*Port)(nil)
)

// CustomerEmailTaken implements plugincaps.CustomerSignupPort.
func (p *Port) CustomerEmailTaken(ctx context.Context, tenantID, companyID, email string) (bool, error) {
	var taken bool
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM customers
		                 WHERE tenant_id = $1 AND company_id = $2 AND lower(email) = $3 AND deleted_at IS NULL)`,
		tenantID, companyID, email,
	).Scan(&taken)
	return taken, err
}

// MirrorLoyaltyBalance implements plugincaps.CustomerLoyaltyMirrorPort.
func (p *Port) MirrorLoyaltyBalance(ctx context.Context, b plugincaps.CustomerLoyaltyBalance) error {
	if _, err := postgres.Querier(ctx, p.pool).Exec(ctx, `
		UPDATE customers c SET
			loyalty_points = $4,
			total_points_earned = $5,
			total_points_redeemed = $6,
			loyalty_tier = CASE WHEN NULLIF($7, '') IS NOT NULL THEN $7 ELSE c.loyalty_tier END
		WHERE c.id = $3 AND c.tenant_id = $1 AND c.company_id = $2`,
		b.TenantID, b.CompanyID, b.CustomerID, b.TotalPoints, b.TotalEarned, b.TotalRedeemed, b.Tier,
	); err != nil {
		return fmt.Errorf("mirror loyalty points onto customer: %w", err)
	}
	wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: b.TenantID, CompanyID: b.CompanyID})
	return crud.PublishUpdated(wsCtx, "Customer", b.CustomerID, nil, map[string]any{
		"id": b.CustomerID, "tenant_id": b.TenantID, "company_id": b.CompanyID,
		"loyalty_points": b.TotalPoints, "total_points_earned": b.TotalEarned, "total_points_redeemed": b.TotalRedeemed,
	})
}
