package repository

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/observability"

	"go.opentelemetry.io/otel/attribute"
)

func (r *PostgresRepository) GetPaymentByID(
	ctx context.Context,
	tenantID, companyID, paymentID string,
) (*types.Payment, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.get_payment.resolve_scope_failed", "finance.repository.PostgresRepository.GetPaymentByID", "resolve_scope", err)
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db.GetPaymentByID")
	span.SetAttributes(attribute.String("db.entity", "Payment"), attribute.String("db.operation", "GetPaymentByID"))
	defer span.End()
	// Generic entity writes fill the typed columns and leave raw_payload '{}';
	// service writes fill both. Typed (non-null) columns win.
	q := `SELECT COALESCE(p.raw_payload, '{}'::jsonb) || jsonb_strip_nulls(to_jsonb(p) - 'raw_payload')
		FROM payments p WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.id = $3 AND p.deleted_at IS NULL`
	var raw []byte
	if err := r.Querier(ctx).QueryRow(ctx, q, tenantID, companyID, paymentID).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	var out types.Payment
	if err := json.Unmarshal(raw, &out); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.get_payment.scan_failed", "finance.repository.PostgresRepository.GetPaymentByID", "scan", err)
		return nil, err
	}
	return &out, nil
}

// AggregateFinanceMetrics sums the company's issued sales invoices and its
// payments in base currency, uncached: a posting shows at once.
func (r *PostgresRepository) AggregateFinanceMetrics(
	ctx context.Context,
	tenantID, companyID string,
) (*FinanceMetricsSnapshot, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.aggregate_metrics.resolve_scope_failed", "finance.repository.PostgresRepository.AggregateFinanceMetrics", "resolve_scope", err)
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db.AggregateFinanceMetrics")
	defer span.End()

	out := &FinanceMetricsSnapshot{}
	if err := r.Querier(ctx).QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(COALESCE(total, 0) * COALESCE(NULLIF(exchange_rate, 0), 1)), 0)
		FROM invoices
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		  AND status NOT IN ('draft', 'cancelled', 'voided')
		  AND `+invoicekind.SQLIs("invoice_type", invoicekind.Sales)+`
	`, tenantID, companyID).Scan(&out.InvoicesCount, &out.InvoicedTotal); err != nil {
		return nil, err
	}
	if err := r.Querier(ctx).QueryRow(ctx, `
		SELECT
		  COALESCE(SUM(`+paymentflow.SQLAmount("")+`) FILTER (WHERE status = 'pending'), 0),
		  COUNT(*) FILTER (WHERE status = 'pending'),
		  COALESCE(SUM(`+paymentflow.SQLAmount("")+`) FILTER (WHERE status = 'completed' AND NOT `+paymentflow.SQLIsOutflow("")+`), 0)
		FROM payments
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
	`, tenantID, companyID).Scan(&out.PendingPaymentsAmount, &out.PendingPaymentsCount, &out.ReceivedPayments); err != nil {
		return nil, err
	}
	return out, nil
}

// AggregateInvoiceMetrics returns scoped invoice list KPI counts/totals in one SQL pass.
// invoiceType is sales, purchase, or empty for every type. A draft is neither
// open (nothing is owed on it) nor invoiced (it was never issued): it counts
// only in the total count.
func (r *PostgresRepository) AggregateInvoiceMetrics(
	ctx context.Context,
	tenantID, companyID, invoiceType string,
) (*types.InvoiceListMetricsSnapshot, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.aggregate_invoice_metrics.resolve_scope_failed", "finance.repository.PostgresRepository.AggregateInvoiceMetrics", "resolve_scope", err)
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db.AggregateInvoiceMetrics")
	defer span.End()

	out := &types.InvoiceListMetricsSnapshot{}
	var amountsByCurrency []byte
	q, args := postgres.AppendRecordScopeFilters(`
		WITH currency_totals AS (
		SELECT
		  COALESCE(NULLIF(UPPER(currency), ''),
		    (SELECT currency FROM companies WHERE tenant_id = $1 AND id = $2), 'EGP') AS currency,
		  COUNT(*) AS total_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) = 'paid'
		  ) AS paid_count,
		  COUNT(*) FILTER (
		    WHERE LOWER(COALESCE(status, '')) IN ('sent', 'partially_paid', 'overdue')
		  ) AS open_count,
		  COALESCE(SUM(COALESCE(total, 0)) FILTER (
		    WHERE LOWER(COALESCE(status, '')) NOT IN ('draft', 'voided', 'cancelled')
		  ), 0) AS total_amount,
		  COALESCE(SUM(COALESCE(total, 0) * COALESCE(NULLIF(exchange_rate, 0), 1)) FILTER (
		    WHERE LOWER(COALESCE(status, '')) NOT IN ('draft', 'voided', 'cancelled')
		  ), 0) AS base_amount
		FROM invoices
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		  AND ($3 = '' OR LOWER(COALESCE(invoice_type, 'sales')) = $3)
	`, []any{tenantID, companyID, invoiceType}, "Invoice", authcore.ApplyDataScopeToFilters(ctx, "Invoice", nil))
	q += `
		GROUP BY 1
		)
		SELECT COALESCE(SUM(total_count), 0), COALESCE(SUM(paid_count), 0),
		  COALESCE(SUM(open_count), 0), COALESCE(SUM(base_amount), 0),
		  COALESCE(jsonb_object_agg(currency, total_amount), '{}'::jsonb)
		FROM currency_totals
	`
	err := r.Querier(ctx).QueryRow(ctx, q, args...).Scan(
		&out.TotalCount,
		&out.PaidCount,
		&out.OpenCount,
		&out.TotalAmount,
		&amountsByCurrency,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(amountsByCurrency, &out.AmountsByCurrency); err != nil {
		return nil, err
	}
	return out, nil
}
