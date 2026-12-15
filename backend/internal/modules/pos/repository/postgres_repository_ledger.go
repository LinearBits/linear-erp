package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"go.opentelemetry.io/otel/attribute"
)

// SumSessionCashSales sums the drawer cash taken by a session's sales: the
// cash-method payment rows of its completed sales (net of change, including a
// cash tip). Void reversals, outflows and refund sales are not takings. Once
// the session is closed only sales whose business date is up to closed_at count.
func (r *PostgresRepository) SumSessionCashSales(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (float64, error) {
	if sessionID == "" {
		return 0, nil
	}
	totals, err := r.SumSessionsCashSales(ctx, tenantID, companyID, []string{sessionID})
	if err != nil {
		return 0, err
	}
	return totals[sessionID], nil
}

func (r *PostgresRepository) SumSessionsCashSales(
	ctx context.Context,
	tenantID, companyID string,
	sessionIDs []string,
) (map[string]float64, error) {
	out := make(map[string]float64, len(sessionIDs))
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	ids := uniqueSessionIDs(sessionIDs)
	if len(ids) == 0 {
		return out, nil
	}
	ctx, span := observability.StartSpan(ctx, "db.SumSessionsCashSales")
	span.SetAttributes(
		attribute.String("db.entity", "Sale"),
		attribute.String("db.operation", "SumSessionsCashSales"),
		attribute.Int("db.session_count", len(ids)),
	)
	defer span.End()
	sales, err := r.eligibleSessionSales(ctx, tenantID, companyID, ids)
	if err != nil {
		return nil, err
	}
	payments, err := r.salePaymentSummaries(ctx, tenantID, companyID, sales)
	if err != nil {
		return nil, err
	}
	for sessionID, total := range sessionCashSales(sales, payments) {
		out[sessionID], _ = total.Float64()
	}
	return out, nil
}

// eligibleSessionSalesSQL lists the sales a session's drawer and tender
// totals count: completed (or since refunded) non-negative sales, and once the
// session is closed only those whose business date is up to closed_at. Totals
// are read as text so they stay exact.
const eligibleSessionSalesSQL = `
SELECT s.id, s.session_id, s.total::text, s.payment_method,
  NULLIF(btrim(s.payment_method), '') IS NOT NULL,
  COALESCE(replace(replace(lower(btrim(s.payment_method)), ' ', '_'), '-', '_') IN ('cash', 'cash_payment'), false)
FROM sales s
JOIN cashier_sessions cs
  ON cs.id = s.session_id AND cs.tenant_id = s.tenant_id AND cs.company_id = s.company_id
WHERE s.tenant_id = $1 AND s.company_id = $2 AND s.session_id = ANY($3::text[])
  AND s.deleted_at IS NULL
  AND s.status IN ('completed', 'partially_refunded', 'refunded')
  AND COALESCE(s.total, 0) >= 0
  AND (cs.status = 'open' OR COALESCE(s.sale_date, s.created_at) <= cs.closed_at)`

// sessionSale is a sale a session's totals count.
type sessionSale struct {
	ID, SessionID string
	// Total is the sale's grand total (nil when unset).
	Total *decimal.Decimal
	// Method is the sale's own payment method as stored; HasMethod is set
	// when it is not blank, CashMethod when it names cash.
	Method                string
	HasMethod, CashMethod bool
}

func (r *PostgresRepository) eligibleSessionSales(ctx context.Context, tenantID, companyID string, sessionIDs []string) ([]sessionSale, error) {
	rows, err := r.Querier(ctx).Query(ctx, eligibleSessionSalesSQL, tenantID, companyID, sessionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sessionSale
	for rows.Next() {
		var sale sessionSale
		var total, method *string
		if err := rows.Scan(&sale.ID, &sale.SessionID, &total, &method, &sale.HasMethod, &sale.CashMethod); err != nil {
			return nil, err
		}
		if total != nil {
			d, err := decimal.NewFromString(*total)
			if err != nil {
				return nil, fmt.Errorf("sale %s total %q: %w", sale.ID, *total, err)
			}
			sale.Total = &d
		}
		if method != nil {
			sale.Method = *method
		}
		out = append(out, sale)
	}
	return out, rows.Err()
}

// SalePaymentsResolver resolves finance's read side of the sale payments
// (finance.documents) for one call.
type SalePaymentsResolver func(ctx context.Context) (plugincaps.FinanceDocumentsPort, error)

// WithSalePayments makes the drawer and tender totals read the sale payments
// finance recorded; without it, or while finance is unavailable to the
// tenant, each sale's own payment method and total stand for its tenders.
func (r *PostgresRepository) WithSalePayments(resolve SalePaymentsResolver) *PostgresRepository {
	r.salePayments = resolve
	return r
}

// salePaymentSummaries reads finance's sale payments of sales.
func (r *PostgresRepository) salePaymentSummaries(ctx context.Context, tenantID, companyID string, sales []sessionSale) (map[string]plugincaps.SalePaymentSummary, error) {
	if len(sales) == 0 || r.salePayments == nil {
		return nil, nil
	}
	finance, err := r.salePayments(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(sales))
	for _, s := range sales {
		ids = append(ids, s.ID)
	}
	return finance.SalePaymentSummaries(ctx, tenantID, companyID, ids)
}

// sessionCashSales sums the drawer cash each session's sales took. Completed
// sale payments are authoritative: their inbound cash tenders (net of change,
// including a cash tip). An imported single-tender sale without any
// sale_payment row counts its own total when its method is cash.
func sessionCashSales(sales []sessionSale, payments map[string]plugincaps.SalePaymentSummary) map[string]decimal.Decimal {
	out := make(map[string]decimal.Decimal)
	for _, sale := range sales {
		sum := out[sale.SessionID]
		paid := payments[sale.ID]
		if paid.Recorded == 0 && sale.CashMethod {
			if sale.Total != nil {
				sum = sum.Add(*sale.Total)
			}
		} else {
			sum = sum.Add(paid.CashIn)
		}
		out[sale.SessionID] = sum
	}
	return out
}

// sessionTenders sums the sales' completed inbound sale payments per payment
// method as stored; a sale without any sale_payment row counts its own total
// under its own method, when it has one.
func sessionTenders(sales []sessionSale, payments map[string]plugincaps.SalePaymentSummary) map[string]decimal.Decimal {
	out := make(map[string]decimal.Decimal)
	for _, sale := range sales {
		paid := payments[sale.ID]
		for method, amount := range paid.TendersIn {
			out[method] = out[method].Add(amount)
		}
		if paid.Recorded == 0 && sale.HasMethod {
			total := decimal.Zero
			if sale.Total != nil {
				total = *sale.Total
			}
			out[sale.Method] = out[sale.Method].Add(total)
		}
	}
	return out
}

func (r *PostgresRepository) SumSessionCashMovements(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (cashIn, cashOut float64, err error) {
	if sessionID == "" {
		return 0, 0, nil
	}
	in, out, err := r.SumSessionsCashMovements(ctx, tenantID, companyID, []string{sessionID})
	if err != nil {
		return 0, 0, err
	}
	return in[sessionID], out[sessionID], nil
}

func (r *PostgresRepository) SumSessionsCashMovements(
	ctx context.Context,
	tenantID, companyID string,
	sessionIDs []string,
) (cashIn, cashOut map[string]float64, err error) {
	cashIn = make(map[string]float64, len(sessionIDs))
	cashOut = make(map[string]float64, len(sessionIDs))
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, nil, err
	}
	ids := uniqueSessionIDs(sessionIDs)
	if len(ids) == 0 {
		return cashIn, cashOut, nil
	}
	ctx, span := observability.StartSpan(ctx, "db.SumSessionsCashMovements")
	span.SetAttributes(
		attribute.String("db.entity", "CashMovement"),
		attribute.String("db.operation", "SumSessionsCashMovements"),
		attribute.Int("db.session_count", len(ids)),
	)
	defer span.End()
	// Grouped per session and type and signed in Go with the directions the
	// register balance sync uses.
	rows, err := r.Querier(ctx).Query(ctx, `
SELECT session_id, movement_type, COALESCE(SUM(amount), 0)
FROM cash_movements m
JOIN cashier_sessions cs ON cs.id = m.session_id
  AND cs.tenant_id = m.tenant_id AND cs.company_id = m.company_id
WHERE m.tenant_id = $1 AND m.company_id = $2 AND m.session_id = ANY($3::text[])
  AND m.deleted_at IS NULL
  AND COALESCE(m.reference_type, '') <> $4
  AND (cs.status = 'open' OR COALESCE(m.timestamp, m.created_at) <= cs.closed_at)
GROUP BY 1, 2`, tenantID, companyID, ids, types.SessionVarianceReferenceType)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID, movementType string
		var sum float64
		if err := rows.Scan(&sessionID, &movementType, &sum); err != nil {
			return nil, nil, err
		}
		signed, err := signedCashMovement(movementType, sum)
		if err != nil {
			return nil, nil, fmt.Errorf("session %s: %w", sessionID, err)
		}
		if signed >= 0 {
			cashIn[sessionID] += signed
		} else {
			cashOut[sessionID] -= signed
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return cashIn, cashOut, nil
}

func signedCashMovement(movementType string, amount float64) (float64, error) {
	if types.CashMovementDirection(movementType) == 0 {
		return 0, fmt.Errorf("unknown cash movement type %q", movementType)
	}
	return types.CashMovementSignedAmount(movementType, amount), nil
}

func (r *PostgresRepository) SumSessionTenders(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (map[string]float64, error) {
	out := map[string]float64{}
	if sessionID == "" {
		return out, nil
	}
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db.SumSessionTenders")
	span.SetAttributes(
		attribute.String("db.entity", "Payment"),
		attribute.String("db.operation", "SumSessionTenders"),
	)
	defer span.End()
	sales, err := r.eligibleSessionSales(ctx, tenantID, companyID, []string{sessionID})
	if err != nil {
		return nil, err
	}
	payments, err := r.salePaymentSummaries(ctx, tenantID, companyID, sales)
	if err != nil {
		return nil, err
	}
	totals := sessionTenders(sales, payments)
	methods := make([]string, 0, len(totals))
	for method := range totals {
		methods = append(methods, method)
	}
	sort.Strings(methods)
	for _, method := range methods {
		total, _ := totals[method].Float64()
		out[tender.Key(method)] += total
	}
	return out, nil
}

func (r *PostgresRepository) SumSessionSalesLedger(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (total, tax float64, count int64, err error) {
	if sessionID == "" {
		return 0, 0, 0, nil
	}
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, 0, 0, err
	}
	ctx, span := observability.StartSpan(ctx, "db.SumSessionSalesLedger")
	span.SetAttributes(
		attribute.String("db.entity", "Sale"),
		attribute.String("db.operation", "SumSessionSalesLedger"),
	)
	defer span.End()
	err = r.Querier(ctx).QueryRow(ctx, sumSessionSalesLedgerSQL, tenantID, companyID, sessionID).
		Scan(&total, &tax, &count)
	if err != nil {
		return 0, 0, 0, err
	}
	return total, tax, count, nil
}

const sumSessionSalesLedgerSQL = `
SELECT COALESCE(SUM(s.total), 0), COALESCE(SUM(s.tax), 0), COUNT(*)
FROM sales s
JOIN cashier_sessions cs
  ON cs.id = s.session_id AND cs.tenant_id = s.tenant_id AND cs.company_id = s.company_id
WHERE s.tenant_id = $1 AND s.company_id = $2 AND s.session_id = $3
  AND s.deleted_at IS NULL
  AND s.status IN ('completed', 'partially_refunded', 'refunded')
  AND COALESCE(s.total, 0) >= 0
  AND (cs.status = 'open' OR COALESCE(s.sale_date, s.created_at) <= cs.closed_at)`

func uniqueSessionIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
