package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RecurringInvoiceRuns stores which invoice a recurring invoice made for each
// of its dates, in the scope's tenant and company.
type RecurringInvoiceRuns struct{ pool db.Pool }

// NewRecurringInvoiceRuns returns the store.
func NewRecurringInvoiceRuns(pool db.Pool) *RecurringInvoiceRuns {
	return &RecurringInvoiceRuns{pool: pool}
}

// Record writes down the invoice made for period, in the caller's transaction.
// A period that has one already fails, so it is never billed twice.
func (r *RecurringInvoiceRuns) Record(ctx context.Context, recurringID string, period time.Time, invoiceID string) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		INSERT INTO recurring_invoice_runs (tenant_id, company_id, recurring_invoice_id, period, invoice_id)
		VALUES ($1::uuid, $2, $3, $4::date, $5)`,
		scope.TenantID, scope.CompanyID, recurringID, period.Format(time.DateOnly), invoiceID)
	if err != nil {
		return fmt.Errorf("record recurring invoice for %s: %w", period.Format(time.DateOnly), err)
	}
	return nil
}
