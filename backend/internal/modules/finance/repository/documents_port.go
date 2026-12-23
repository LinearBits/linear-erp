package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// DocumentsPort is finance's read side over invoices and payments for other
// suites (plugincaps.FinanceDocumentsPort). Every query runs on the
// transaction carried by ctx, when there is one.
type DocumentsPort struct {
	pool db.Pool
}

// NewDocumentsPort returns the finance.documents capability over pool.
func NewDocumentsPort(pool db.Pool) *DocumentsPort {
	return &DocumentsPort{pool: pool}
}

var _ plugincaps.FinanceDocumentsPort = (*DocumentsPort)(nil)

func (p *DocumentsPort) ready() bool { return p != nil && p.pool != nil }

// openInvoiceStatuses are issued sales invoices that may still owe money.
// Statuses are stored lowercase (chk_invoices_status), so the column is
// compared as stored and the status index finds the open ones.
const openInvoiceStatuses = `('sent', 'partially_paid', 'overdue')`

// tenderRevenueIDChunk caps each ANY($3::text[]) array sent to Postgres so wide
// dashboard windows stay index-friendly (idx_payments_scope_reference and
// idx_payments_return_refund_return_id) without huge parameter arrays.
const tenderRevenueIDChunk = 1000

// TenderRevenue implements plugincaps.FinanceDocumentsPort: each tender of a
// split payment under its own method, net of the refunds paid out through
// that method.
func (p *DocumentsPort) TenderRevenue(ctx context.Context, tenantID, companyID string, saleIDs, returnIDs []string) ([]plugincaps.TenderRevenue, error) {
	out := []plugincaps.TenderRevenue{}
	if !p.ready() || (len(saleIDs) == 0 && len(returnIDs) == 0) {
		return out, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	querier := postgres.Querier(ctx, p.pool)
	byMethod := map[string]*plugincaps.TenderRevenue{}
	acc := func(method string) *plugincaps.TenderRevenue {
		entry, ok := byMethod[method]
		if !ok {
			entry = &plugincaps.TenderRevenue{Method: method}
			byMethod[method] = entry
		}
		return entry
	}

	for start := 0; start < len(saleIDs); start += tenderRevenueIDChunk {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		chunk := saleIDs[start:min(start+tenderRevenueIDChunk, len(saleIDs))]
		rows, err := querier.Query(ctx, `
			SELECT LOWER(COALESCE(NULLIF(TRIM(p.payment_method), ''), 'other')) AS method,
			       COALESCE(SUM(p.amount), 0) AS taken
			FROM payments p
			WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.deleted_at IS NULL
			  AND p.reference_type = 'sale' AND p.payment_type = 'sale_payment'
			  AND p.reference_id = ANY($3::text[])
			GROUP BY 1
		`, tenantID, companyID, chunk)
		if err != nil {
			return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.tender_revenue_failed", "finance.repository.DocumentsPort.TenderRevenue", "query_sales", err)
		}
		for rows.Next() {
			var method string
			var taken float64
			if err := rows.Scan(&method, &taken); err != nil {
				rows.Close()
				return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.tender_revenue_scan_failed", "finance.repository.DocumentsPort.TenderRevenue", "scan_sales", err)
			}
			acc(method).Taken += taken
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.tender_revenue_rows_err", "finance.repository.DocumentsPort.TenderRevenue", "rows_err_sales", err)
		}
		rows.Close()
	}

	for start := 0; start < len(returnIDs); start += tenderRevenueIDChunk {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		chunk := returnIDs[start:min(start+tenderRevenueIDChunk, len(returnIDs))]
		rows, err := querier.Query(ctx, `
			SELECT LOWER(COALESCE(NULLIF(TRIM(p.payment_method), ''), 'other')) AS method,
			       COALESCE(SUM(p.amount), 0) AS refunded
			FROM payments p
			WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.deleted_at IS NULL
			  AND p.payment_type = 'return_refund'
			  AND p.raw_payload->>'return_id' = ANY($3::text[])
			GROUP BY 1
		`, tenantID, companyID, chunk)
		if err != nil {
			return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.tender_revenue_failed", "finance.repository.DocumentsPort.TenderRevenue", "query_returns", err)
		}
		for rows.Next() {
			var method string
			var refunded float64
			if err := rows.Scan(&method, &refunded); err != nil {
				rows.Close()
				return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.tender_revenue_scan_failed", "finance.repository.DocumentsPort.TenderRevenue", "scan_returns", err)
			}
			acc(method).Refunded += refunded
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.tender_revenue_rows_err", "finance.repository.DocumentsPort.TenderRevenue", "rows_err_returns", err)
		}
		rows.Close()
	}

	for _, entry := range byMethod {
		entry.Net = entry.Taken - entry.Refunded
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Net != out[j].Net {
			return out[i].Net > out[j].Net
		}
		return out[i].Method < out[j].Method
	})
	return out, nil
}

// OpenSalesInvoices implements plugincaps.FinanceDocumentsPort: a foreign
// invoice owes its balance at the rate it was posted with, and an invoice is
// overdue from the company's day after the one it is due on.
func (p *DocumentsPort) OpenSalesInvoices(ctx context.Context, tenantID, companyID string, scope plugincaps.RowScope) (plugincaps.OpenInvoiceSummary, error) {
	var out plugincaps.OpenInvoiceSummary
	scopeSQL, scopeArgs, err := scope.SQLPredicates("i", 5)
	if err != nil {
		return out, err
	}
	if !p.ready() {
		return out, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	var timezone string
	if err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT COALESCE(timezone, '') FROM companies WHERE tenant_id = $1 AND id = $2`,
		tenantID, companyID).Scan(&timezone); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.open_invoices_failed", "finance.repository.DocumentsPort.OpenSalesInvoices", "company", err)
	}
	loc := companyday.LocationNamed(timezone)
	today := companyday.Date(time.Now(), loc)
	err = postgres.Querier(ctx, p.pool).QueryRow(ctx, `
		SELECT COUNT(*),
			COALESCE(SUM(owed), 0)::float8,
			COUNT(*) FILTER (WHERE due_at < CASE WHEN (due_at AT TIME ZONE 'UTC')::time = '00:00' THEN $3::timestamptz ELSE $4::timestamptz END)
		FROM (
			SELECT i.due_at,
				COALESCE(i.balance_due, COALESCE(i.total, 0) - COALESCE(i.amount_paid, 0))
					* CASE WHEN i.exchange_rate > 0 THEN i.exchange_rate ELSE 1 END AS owed
			FROM invoices i
			WHERE i.tenant_id = $1 AND i.company_id = $2 AND i.deleted_at IS NULL
				AND i.status IN `+openInvoiceStatuses+`
				AND `+invoicekind.SQLIs("i.invoice_type", invoicekind.Sales)+scopeSQL+`
		) o
		WHERE owed > 0
	`, append([]any{tenantID, companyID, today, time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)}, scopeArgs...)...).Scan(&out.Count, &out.Amount, &out.Overdue)
	if err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.open_invoices_failed", "finance.repository.DocumentsPort.OpenSalesInvoices", "query", err)
	}
	return out, nil
}

// RecentSalesInvoices implements plugincaps.FinanceDocumentsPort: invoices
// raised outside the POS (a POS sale's own invoice is its sale), newest
// first, read from an index in date order.
func (p *DocumentsPort) RecentSalesInvoices(ctx context.Context, tenantID, companyID string, scope plugincaps.RowScope, limit int) ([]plugincaps.RecentDocument, error) {
	out := []plugincaps.RecentDocument{}
	if limit <= 0 {
		limit = 10
	}
	scopeSQL, scopeArgs, err := scope.SQLPredicates("i", 4)
	if err != nil {
		return out, err
	}
	if !p.ready() {
		return out, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT i.id, COALESCE(i.invoice_number, ''),
			COALESCE(i.invoice_date, i.created_at),
			COALESCE(i.customer_name, ''),
			-- In the company currency, as the list shows it: a foreign
			-- invoice at the rate it was posted with.
			(COALESCE(i.total, 0) * COALESCE(NULLIF(i.exchange_rate, 0), 1))::float8,
			COALESCE(i.status, '')
		FROM invoices i
		WHERE i.tenant_id = $1 AND i.company_id = $2 AND i.deleted_at IS NULL
			AND i.sale_id IS NULL
			-- A draft was never issued (like a draft or held sale).
			AND LOWER(COALESCE(i.status, '')) <> 'draft'
			AND `+invoicekind.SQLIs("i.invoice_type", invoicekind.Sales)+scopeSQL+`
		ORDER BY COALESCE(i.invoice_date, i.created_at) DESC
		LIMIT $3
	`, append([]any{tenantID, companyID, limit}, scopeArgs...)...)
	if err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.recent_invoices_failed", "finance.repository.DocumentsPort.RecentSalesInvoices", "query", err)
	}
	defer rows.Close()
	for rows.Next() {
		a := plugincaps.RecentDocument{Kind: "invoice"}
		var at time.Time
		if err := rows.Scan(&a.ID, &a.Number, &at, &a.Customer, &a.Total, &a.Status); err != nil {
			return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.recent_invoices_scan_failed", "finance.repository.DocumentsPort.RecentSalesInvoices", "scan", err)
		}
		a.Date = at
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.recent_invoices_rows_err", "finance.repository.DocumentsPort.RecentSalesInvoices", "rows_err", err)
	}
	return out, nil
}

// InvoicedByCustomer implements plugincaps.FinanceDocumentsPort. A credit note
// comes off what the customer was invoiced on its own day.
func (p *DocumentsPort) InvoicedByCustomer(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.CustomerPurchases, error) {
	out := []plugincaps.CustomerPurchases{}
	scopeSQL, scopeArgs, err := w.Scope.SQLPredicates("i", 6)
	if err != nil {
		return out, err
	}
	if !p.ready() {
		return out, nil
	}
	timezone := w.TZ
	if timezone == "" {
		timezone = "UTC"
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		WITH docs AS (
			SELECT i.customer_id, `+invoicekind.SQLIs("i.invoice_type", invoicekind.SalesCredit)+` AS credit,
				COALESCE(i.total, 0) * COALESCE(NULLIF(i.exchange_rate, 0), 1) AS amount,
				CASE WHEN (COALESCE(i.invoice_date, i.created_at) AT TIME ZONE 'UTC')::time = '00:00'
					THEN (COALESCE(i.invoice_date, i.created_at) AT TIME ZONE 'UTC')::date
					ELSE (COALESCE(i.invoice_date, i.created_at) AT TIME ZONE $5)::date END AS day
			FROM invoices i
			LEFT JOIN invoices credited ON credited.tenant_id = i.tenant_id AND credited.id = i.credited_invoice_id
			WHERE i.tenant_id = $1 AND i.company_id = $2 AND i.deleted_at IS NULL
				AND i.sale_id IS NULL AND credited.sale_id IS NULL AND COALESCE(i.customer_id, '') <> ''
				AND NOT COALESCE(i.is_opening, FALSE) AND NOT COALESCE(credited.is_opening, FALSE)
				AND LOWER(COALESCE(i.status, '')) NOT IN ('draft', 'cancelled', 'canceled', 'voided', 'void')
				AND NOT COALESCE(i.voided, FALSE)
				AND (`+invoicekind.SQLIs("i.invoice_type", invoicekind.Sales)+` OR `+invoicekind.SQLIs("i.invoice_type", invoicekind.SalesCredit)+`)
				AND COALESCE(i.invoice_date, i.created_at) >= $3::timestamptz - interval '1 day'
				AND COALESCE(i.invoice_date, i.created_at) < $4::timestamptz + interval '1 day'`+scopeSQL+`
		)
		SELECT customer_id, COUNT(*) FILTER (WHERE NOT credit),
			SUM(CASE WHEN credit THEN -ABS(amount) ELSE amount END)::float8,
			MIN(day) FILTER (WHERE NOT credit), MAX(day) FILTER (WHERE NOT credit)
		FROM docs
		WHERE day >= ($3::timestamptz AT TIME ZONE $5)::date AND day < ($4::timestamptz AT TIME ZONE $5)::date
		GROUP BY customer_id
		HAVING COUNT(*) FILTER (WHERE NOT credit) > 0`, append([]any{w.TenantID, w.CompanyID, w.Start, w.End, timezone}, scopeArgs...)...)
	if err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "finance.documents.invoiced_by_customer_failed", "finance.repository.DocumentsPort.InvoicedByCustomer", "query", err)
	}
	return pgx.AppendRows(out, rows, func(row pgx.CollectableRow) (plugincaps.CustomerPurchases, error) {
		var c plugincaps.CustomerPurchases
		return c, row.Scan(&c.CustomerID, &c.Orders, &c.Spent, &c.First, &c.Last)
	})
}

// salePaymentSummariesSQL groups the sale_payment rows of the sales per
// payment method: the rows not deleted (any status), and the completed
// inbound ones with their amount and cash share. Amounts are read as text so
// they stay exact.
const salePaymentSummariesSQL = `
SELECT p.reference_id, p.payment_method,
  COUNT(*) FILTER (WHERE p.deleted_at IS NULL),
  COUNT(*) FILTER (WHERE p.deleted_at IS NULL AND p.status = 'completed' AND p.direction = 'in'),
  COALESCE(SUM(p.amount) FILTER (WHERE p.deleted_at IS NULL
    AND p.status = 'completed' AND p.direction = 'in'), 0)::text,
  COALESCE(SUM(p.amount) FILTER (WHERE p.deleted_at IS NULL
    AND p.status = 'completed' AND p.direction = 'in'
    AND replace(replace(lower(btrim(p.payment_method)), ' ', '_'), '-', '_') IN ('cash', 'cash_payment')), 0)::text
FROM payments p
WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.reference_id = ANY($3::text[])
  AND p.reference_type = 'sale' AND p.payment_type = 'sale_payment'
GROUP BY p.reference_id, p.payment_method`

// SalePaymentSummaries implements plugincaps.FinanceDocumentsPort.
func (p *DocumentsPort) SalePaymentSummaries(ctx context.Context, tenantID, companyID string, saleIDs []string) (map[string]plugincaps.SalePaymentSummary, error) {
	out := make(map[string]plugincaps.SalePaymentSummary)
	if !p.ready() || len(saleIDs) == 0 {
		return out, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, salePaymentSummariesSQL, tenantID, companyID, saleIDs)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.documents.sale_payments_failed", "finance.repository.DocumentsPort.SalePaymentSummaries", "query", err)
	}
	defer rows.Close()
	for rows.Next() {
		var saleID string
		var method *string
		var recorded, completed int64
		var amountText, cashText string
		if err := rows.Scan(&saleID, &method, &recorded, &completed, &amountText, &cashText); err != nil {
			return nil, err
		}
		amount, err := decimal.NewFromString(amountText)
		if err != nil {
			return nil, fmt.Errorf("sale %s payment amount %q: %w", saleID, amountText, err)
		}
		cash, err := decimal.NewFromString(cashText)
		if err != nil {
			return nil, fmt.Errorf("sale %s cash amount %q: %w", saleID, cashText, err)
		}
		sum := out[saleID]
		if sum.TendersIn == nil {
			sum.TendersIn = map[string]decimal.Decimal{}
		}
		sum.Recorded += recorded
		sum.CashIn = sum.CashIn.Add(cash)
		if completed > 0 {
			key := ""
			if method != nil {
				key = *method
			}
			sum.TendersIn[key] = sum.TendersIn[key].Add(amount)
		}
		out[saleID] = sum
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

const sessionPaymentsSQL = `
SELECT COALESCE(p.payment_method, ''),
  SUM(CASE WHEN p.direction = 'out' THEN -p.amount ELSE p.amount END)::text
FROM payments p
WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.created_at >= $4
  AND p.raw_payload->>'session_id' = $3
  AND p.payment_type IN ('customer_deposit', 'deposit_refund', 'customer_settlement', 'store_credit_deposit', 'visit_deposit', 'visit_deposit_return')
  AND p.status = 'completed' AND p.deleted_at IS NULL
GROUP BY 1`

// SessionPayments implements plugincaps.FinanceDocumentsPort.
func (p *DocumentsPort) SessionPayments(ctx context.Context, tenantID, companyID, sessionID string, opened time.Time) (map[string]decimal.Decimal, error) {
	out := map[string]decimal.Decimal{}
	if !p.ready() || sessionID == "" {
		return out, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, sessionPaymentsSQL, tenantID, companyID, sessionID, opened)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.documents.session_payments_failed", "finance.repository.DocumentsPort.SessionPayments", "query", err)
	}
	defer rows.Close()
	for rows.Next() {
		var method, amount string
		if err := rows.Scan(&method, &amount); err != nil {
			return nil, err
		}
		net, err := decimal.NewFromString(amount)
		if err != nil {
			return nil, fmt.Errorf("session %s payments by %s %q: %w", sessionID, method, amount, err)
		}
		out[method] = net
	}
	return out, rows.Err()
}

// ReceiptBillID implements plugincaps.FinanceDocumentsPort.
func (p *DocumentsPort) ReceiptBillID(ctx context.Context, tenantID, companyID, billID, receiptID string) (string, error) {
	if !p.ready() {
		return "", nil
	}
	var id string
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT id FROM invoices
		WHERE id = $1 AND goods_receipt_id = $2 AND tenant_id = $3::uuid
		  AND company_id = $4 AND deleted_at IS NULL`,
		billID, receiptID, tenantID, companyID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load bill for posted receipt: %w", err)
	}
	return id, nil
}

// SubscriptionsWithOpenInvoicesDueBefore implements
// plugincaps.FinanceDocumentsPort.
func (p *DocumentsPort) SubscriptionsWithOpenInvoicesDueBefore(ctx context.Context, before time.Time) ([]plugincaps.SubscriptionInvoiceRef, error) {
	if !p.ready() {
		return nil, nil
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT DISTINCT i.tenant_id::text, i.company_id, i.subscription_id
		FROM invoices i
		WHERE i.tenant_id IS NOT NULL AND i.company_id IS NOT NULL AND i.subscription_id IS NOT NULL
		  AND i.deleted_at IS NULL
		  AND i.status IN ('sent', 'partially_paid', 'overdue')
		  AND i.due_at < $1::timestamptz`, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []plugincaps.SubscriptionInvoiceRef
	for rows.Next() {
		var ref plugincaps.SubscriptionInvoiceRef
		if err := rows.Scan(&ref.TenantID, &ref.CompanyID, &ref.SubscriptionID); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// overdueSubscriptionInvoiceSQL compares calendar days: is an open invoice of
// the subscription due on a day before $4? A due date is stored as a
// midnight, the company's ($5) when it was picked in a form and UTC when the
// renewal job wrote it, so the day is read under the same whole-day rule as
// other company dates; as an instant, a UTC midnight was overdue a day early
// west of UTC (on its issue day with no grace).
const overdueSubscriptionInvoiceSQL = `
SELECT EXISTS (
	SELECT 1 FROM invoices
	WHERE tenant_id = $1::uuid AND company_id = $2 AND subscription_id = $3
	  AND deleted_at IS NULL AND status IN ('sent', 'partially_paid', 'overdue')
	  AND CASE WHEN (due_at AT TIME ZONE 'UTC')::time = '00:00' AND (due_at AT TIME ZONE $5)::time <> '00:00'
	           THEN (due_at AT TIME ZONE 'UTC')::date
	           ELSE (due_at AT TIME ZONE $5)::date END < $4::date)`

// SubscriptionHasOverdueInvoice implements plugincaps.FinanceDocumentsPort.
func (p *DocumentsPort) SubscriptionHasOverdueInvoice(ctx context.Context, tenantID, companyID, subscriptionID string, cutoff time.Time, timezone string) (bool, error) {
	if !p.ready() {
		return false, nil
	}
	var overdue bool
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, overdueSubscriptionInvoiceSQL,
		tenantID, companyID, subscriptionID, cutoff.Format(time.DateOnly), timezone).Scan(&overdue)
	return overdue, err
}

const overdueSubscriptionSummarySQL = `
SELECT COUNT(*)::int, MIN(due_at)
FROM invoices
WHERE tenant_id = $1::uuid AND company_id = $2 AND subscription_id = $3
  AND deleted_at IS NULL AND status IN ('sent', 'partially_paid', 'overdue')
  AND CASE WHEN (due_at AT TIME ZONE 'UTC')::time = '00:00' AND (due_at AT TIME ZONE $5)::time <> '00:00'
           THEN (due_at AT TIME ZONE 'UTC')::date
           ELSE (due_at AT TIME ZONE $5)::date END < $4::date`

// SubscriptionOverdueSummary implements plugincaps.SubscriptionOverdueSummaryPort.
func (p *DocumentsPort) SubscriptionOverdueSummary(ctx context.Context, tenantID, companyID, subscriptionID string, cutoff time.Time, timezone string) (plugincaps.SubscriptionOverdueSummary, error) {
	if !p.ready() {
		return plugincaps.SubscriptionOverdueSummary{}, nil
	}
	var count int
	var oldest *time.Time
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, overdueSubscriptionSummarySQL,
		tenantID, companyID, subscriptionID, cutoff.Format(time.DateOnly), timezone).Scan(&count, &oldest)
	if err != nil {
		return plugincaps.SubscriptionOverdueSummary{}, err
	}
	return plugincaps.SubscriptionOverdueSummary{
		HasOverdue:    count > 0,
		OverdueCount:  count,
		OldestDueDate: oldest,
	}, nil
}
