//go:build integration

package http_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	purchasingrepo "github.com/LinearBits/linear-erp/internal/modules/purchasing/repository"
	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDocumentListCurrencyMetricsIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Postgres")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID, otherCompanyID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Currency metrics tenant", "Currency metrics company")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompanyID, "Currency metrics tenant", "Other metrics company")
	// A sales invoice is a customer's: each company has one, with the id
	// "customer-" + the company id.
	for _, company := range []string{companyID, otherCompanyID} {
		_, err := db.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ('customer-' || $2::text, $1, $2, 'Currency metrics customer')`, tenantID, company)
		require.NoError(t, err)
	}
	// A list's metrics are read in a session bound to the company: invoices
	// and sales orders are data-scoped, and a session with no company sees
	// none of them.
	sctx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-metrics", Role: "tenant_admin"})

	for _, table := range []string{"invoices", "purchase_orders", "sales_orders", "quotations"} {
		t.Run(table, func(t *testing.T) {
			rows := []struct {
				currency, status, company string
				amount                    float64
				deleted                   bool
			}{
				{"EGP", "draft", companyID, 5, false},
				{"usd", "draft", companyID, 10, false},
				{"", "draft", companyID, 7, false},
				{"EGP", "cancelled", companyID, 999, false},
				{"EGP", "draft", companyID, 999, true},
				{"EGP", "draft", otherCompanyID, 999, false},
			}
			for _, row := range rows {
				if table == "sales_orders" && row.status == "draft" {
					row.status = "pending"
				}
				// Committed spend counts approved orders; a draft is checked below.
				if table == "purchase_orders" && row.status == "draft" {
					row.status = "approved"
				}
				// A draft invoice was never issued: it counts, but adds
				// nothing to the amounts.
				if table == "invoices" && row.status == "draft" {
					row.status = "sent"
				}
				// A sales order has no currency column; its writer keeps the
				// currency in raw_payload. A quotation's is in its column.
				currencyColumn, currencyValue := "currency", "$6"
				if table == "sales_orders" {
					currencyColumn, currencyValue = "raw_payload", "jsonb_build_object('currency', $6::text)"
				}
				invoiceColumn, invoiceValue := "", ""
				if table == "invoices" {
					// Nothing is paid on these: the whole total is due.
					invoiceColumn = ", invoice_type, invoice_number, customer_id, amount_paid, balance_due"
					invoiceValue = ", 'sales', 'QA-' || $1::text, 'customer-' || $3::text, 0, $5"
				}
				query := fmt.Sprintf(`INSERT INTO %s (id, tenant_id, company_id, status, total, %s, deleted_at%s)
					VALUES ($1, $2, $3, $4, $5, %s, CASE WHEN $7 THEN NOW() END%s)`, table, currencyColumn, invoiceColumn, currencyValue, invoiceValue)
				_, err := db.Exec(ctx, query, uuid.NewString(), tenantID, row.company, row.status, row.amount, row.currency, row.deleted)
				require.NoError(t, err)
			}
			var amounts map[string]float64
			var count int64
			switch table {
			case "invoices":
				metrics, err := finrepo.NewRepository(db).AggregateInvoiceMetrics(sctx, tenantID, companyID, "sales")
				require.NoError(t, err)
				amounts, count = metrics.AmountsByCurrency, metrics.TotalCount
			case "purchase_orders":
				metrics, err := purchasingrepo.NewRepository(db).AggregatePurchaseOrderMetrics(sctx, tenantID, companyID)
				require.NoError(t, err)
				amounts, count = metrics.AmountsByCurrency, metrics.TotalCount
			case "sales_orders":
				metrics, err := salesrepo.NewRepository(db).AggregateSalesOrderMetrics(sctx, tenantID, companyID)
				require.NoError(t, err)
				amounts, count = metrics.AmountsByCurrency, metrics.TotalCount
			case "quotations":
				metrics, err := salesrepo.NewRepository(db).AggregateQuotationMetrics(sctx, tenantID, companyID)
				require.NoError(t, err)
				amounts, count = metrics.AmountsByCurrency, metrics.TotalCount
			}
			require.EqualValues(t, 4, count)
			require.Equal(t, map[string]float64{"EGP": 5, "USD": 17}, amounts)
			if table == "purchase_orders" {
				// A draft or an order awaiting approval commits nothing yet.
				for _, status := range []string{"draft", "submitted"} {
					_, err := db.Exec(ctx, `INSERT INTO purchase_orders (id, tenant_id, company_id, status, total, currency)
						VALUES ($1, $2, $3, $4, 50, 'EGP')`, uuid.NewString(), tenantID, companyID, status)
					require.NoError(t, err)
				}
				metrics, err := purchasingrepo.NewRepository(db).AggregatePurchaseOrderMetrics(sctx, tenantID, companyID)
				require.NoError(t, err)
				require.EqualValues(t, 6, metrics.TotalCount)
				require.EqualValues(t, 2, metrics.PendingCount)
				require.Equal(t, map[string]float64{"EGP": 5, "USD": 17}, metrics.AmountsByCurrency)
				require.InDelta(t, 22, metrics.TotalAmount, 1e-9)
			}
		})
	}
}
