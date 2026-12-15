//go:build integration

package erp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type chartLoader interface {
	LoadStandardChart(ctx context.Context, tenantID, companyID string) (*financetypes.SeedChartOfAccountsResponse, error)
}

type platformBooks struct {
	tenantCode, companyCode, tenantID, companyID string
}

// newPlatformBooks provisions a USD workspace and names it as the platform
// company is named (a tenant code and a company code), with no sales tax.
func newPlatformBooks(ctx context.Context, t *testing.T, rt *Runtime, pool *pgxpool.Pool) platformBooks {
	t.Helper()
	noTax, inclusive := 0.0, true
	store := "Platform " + uuid.NewString()[:6]
	res, err := rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
		Email: uniqueEmail("platform"), DisplayName: "Platform owner", StoreName: store,
		Host:     "platform-" + uuid.NewString()[:8],
		Currency: "USD", Timezone: "UTC", Country: "Egypt",
		SalesTaxRate: &noTax, PricesIncludeTax: &inclusive, OwnerPOSPIN: "1234",
	})
	require.NoError(t, err)
	b := platformBooks{tenantCode: "LBIT-" + uuid.NewString()[:8], companyCode: "LB-PLATFORM", tenantID: res.TenantID, companyID: res.CompanyID}
	_, err = pool.Exec(ctx, `UPDATE tenants SET code = $2 WHERE id = $1::uuid`, b.tenantID, b.tenantCode)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE companies SET code = $2 WHERE id = $1`, b.companyID, b.companyCode)
	require.NoError(t, err)
	// The chart, posting accounts and default tax zone come from
	// company.provisioned on the outbox; the books need them now.
	raw, ok := rt.app.ModuleServices().GetExtension(pluginkit.ModuleServiceFinance)
	require.True(t, ok)
	_, err = raw.(chartLoader).LoadStandardChart(tenant.WithScope(ctx, tenant.Scope{TenantID: b.tenantID, CompanyID: b.companyID}), b.tenantID, b.companyID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO tax_zones (id, tenant_id, company_id, name, country_code, status, is_default, created_at, updated_at)
		SELECT $3, $1::uuid, $2, 'Platform sales', 'EG', 'active', true, now(), now()
		 WHERE NOT EXISTS (SELECT 1 FROM tax_zones WHERE tenant_id = $1::uuid AND company_id = $2 AND is_default)`,
		b.tenantID, b.companyID, uuid.NewString())
	require.NoError(t, err)
	return b
}

func (b platformBooks) event(kind, stripeID string, minor int64) PlatformRevenueEvent {
	return PlatformRevenueEvent{
		TenantCode: b.tenantCode, CompanyCode: b.companyCode, Kind: kind, StripeObjectID: stripeID,
		AmountMinor: minor, Currency: "usd", OccurredAt: time.Now().UTC().Add(-time.Hour),
		CustomerEmail: "Buyer@Example.com", CustomerName: "Ada Buyer", Description: "Linear Learn · Interview pack",
	}
}

// cardClearing is the net debit of the company's card clearing account.
func (b platformBooks) cardClearing(ctx context.Context, t *testing.T, pool *pgxpool.Pool) float64 {
	t.Helper()
	var net float64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COALESCE(sum(l.debit - l.credit), 0)
		  FROM transaction_ledgers l
		  JOIN posting_accounts pa ON pa.account_id = l.account_id AND pa.company_id = l.company_id
		 WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND pa.symbol = 'card_clearing'`, b.tenantID, b.companyID).Scan(&net))
	return net
}

func (b platformBooks) unbalanced(ctx context.Context, t *testing.T, pool *pgxpool.Pool) float64 {
	t.Helper()
	var diff float64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COALESCE(sum(debit - credit), 0) FROM transaction_ledgers WHERE tenant_id = $1::uuid AND company_id = $2`,
		b.tenantID, b.companyID).Scan(&diff))
	return diff
}

func TestPostPlatformRevenueBooksAChargeOnceAndItsRefund(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openEntityRuntime(ctx, t)
	b := newPlatformBooks(ctx, t, rt, pool)
	charge := "cs_test_" + uuid.NewString()[:12]

	require.NoError(t, rt.PlatformRevenueReady(ctx, b.tenantCode, b.companyCode))
	booked, err := rt.PostPlatformRevenue(ctx, b.event(PlatformRevenueCharge, charge, 1700))
	require.NoError(t, err)
	require.False(t, booked.Replayed)
	require.NotEmpty(t, booked.InvoiceNumber)
	require.NotEmpty(t, booked.PaymentID)

	var status, source, ref, customerID string
	var total, paid float64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT status, external_source, external_ref, customer_id, total, amount_paid FROM invoices WHERE id = $1`, booked.InvoiceID).
		Scan(&status, &source, &ref, &customerID, &total, &paid))
	require.Equal(t, "paid", status)
	require.Equal(t, PlatformRevenueSource, source)
	require.Equal(t, charge, ref)
	require.InDelta(t, 17.0, total, 0.001)
	require.InDelta(t, 17.0, paid, 0.001)
	var email string
	require.NoError(t, pool.QueryRow(ctx, `SELECT email FROM customers WHERE id = $1`, customerID).Scan(&email))
	require.Equal(t, "buyer@example.com", email)
	require.InDelta(t, 17.0, b.cardClearing(ctx, t, pool), 0.001)
	require.InDelta(t, 0, b.unbalanced(ctx, t, pool), 0.001, "journals balance")

	// A rerun books nothing new.
	again, err := rt.PostPlatformRevenue(ctx, b.event(PlatformRevenueCharge, charge, 1700))
	require.NoError(t, err)
	require.True(t, again.Replayed)
	require.Equal(t, booked.InvoiceID, again.InvoiceID)
	var invoices, payments int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM invoices WHERE tenant_id = $1::uuid AND external_ref = $2`, b.tenantID, charge).Scan(&invoices))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM payments WHERE tenant_id = $1::uuid AND reference_id = $2`, b.tenantID, booked.InvoiceID).Scan(&payments))
	require.Equal(t, 1, invoices)
	require.Equal(t, 1, payments)

	// The same buyer's second charge reuses the customer.
	second, err := rt.PostPlatformRevenue(ctx, b.event(PlatformRevenueCharge, charge+"_2", 500))
	require.NoError(t, err)
	var secondCustomer string
	require.NoError(t, pool.QueryRow(ctx, `SELECT customer_id FROM invoices WHERE id = $1`, second.InvoiceID).Scan(&secondCustomer))
	require.Equal(t, customerID, secondCustomer)

	// A partial refund: a credit note, and the card money net of it.
	refundID := "re_test_" + uuid.NewString()[:12]
	refund := b.event(PlatformRevenueRefund, refundID, 700)
	refund.ChargeObjectID = charge
	credited, err := rt.PostPlatformRevenue(ctx, refund)
	require.NoError(t, err)
	var noteType, noteCredits, noteRef string
	var noteTotal float64
	require.NoError(t, pool.QueryRow(ctx, `SELECT invoice_type, credited_invoice_id, external_ref, total FROM invoices WHERE id = $1`, credited.InvoiceID).
		Scan(&noteType, &noteCredits, &noteRef, &noteTotal))
	require.Equal(t, "credit_note", noteType)
	require.Equal(t, booked.InvoiceID, noteCredits)
	require.Equal(t, RefundExternalRef(refundID), noteRef)
	require.InDelta(t, 7.0, noteTotal, 0.001)
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM invoices WHERE id = $1`, booked.InvoiceID).Scan(&status))
	require.Equal(t, "paid", status, "the charge's invoice stays settled")
	require.InDelta(t, 17.0-7.0+5.0, b.cardClearing(ctx, t, pool), 0.001)
	require.InDelta(t, 0, b.unbalanced(ctx, t, pool), 0.001, "journals balance")

	replayed, err := rt.PostPlatformRevenue(ctx, refund)
	require.NoError(t, err)
	require.True(t, replayed.Replayed)
	require.InDelta(t, 15.0, b.cardClearing(ctx, t, pool), 0.001)

	// The rest of the charge refunded: nothing left on the card.
	rest := b.event(PlatformRevenueRefund, "re_rest_"+uuid.NewString()[:8], 1000)
	rest.ChargeObjectID = charge
	_, err = rt.PostPlatformRevenue(ctx, rest)
	require.NoError(t, err)
	require.InDelta(t, 5.0, b.cardClearing(ctx, t, pool), 0.001)

	// More than was charged is refused.
	over := b.event(PlatformRevenueRefund, "re_over_"+uuid.NewString()[:8], 100)
	over.ChargeObjectID = charge
	_, err = rt.PostPlatformRevenue(ctx, over)
	require.Error(t, err)

	// A refund of a charge never booked waits for it.
	orphan := b.event(PlatformRevenueRefund, "re_orphan_"+uuid.NewString()[:8], 100)
	orphan.ChargeObjectID = "cs_unknown_" + uuid.NewString()[:8]
	_, err = rt.PostPlatformRevenue(ctx, orphan)
	require.ErrorIs(t, err, ErrPlatformChargeNotPosted)
}

func TestPostPlatformRevenueIsUnavailableWithoutTheCompany(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	rt, _ := openIntegrationRuntime(ctx, t)
	missing := "NOPE-" + uuid.NewString()[:8]
	require.ErrorIs(t, rt.PlatformRevenueReady(ctx, missing, "LB-PLATFORM"), ErrPlatformRevenueUnavailable)
	_, err := rt.PostPlatformRevenue(ctx, PlatformRevenueEvent{
		TenantCode: missing, CompanyCode: "LB-PLATFORM", Kind: PlatformRevenueCharge,
		StripeObjectID: "cs_x", AmountMinor: 100, Currency: "usd",
	})
	require.True(t, errors.Is(err, ErrPlatformRevenueUnavailable), "got %v", err)
}
