package repository

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/LinearBits/linear-bits/shared/pgkit"
)

// ListSaaSRevenueEntries returns ERP SaaS subscription invoices for Core
// Platform's unified revenue ledger without exposing cross-schema SQL.
func (r *Repository) ListSaaSRevenueEntries(ctx context.Context, since time.Time, searchQuery string) ([]erpcontract.UnifiedRevenueEntry, error) {
	q := strings.TrimSpace(searchQuery)
	var clauses []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	clauses = append(clauses, "si.deleted_at IS NULL")
	if !since.IsZero() {
		clauses = append(clauses, "COALESCE(si.paid_at, si.created_at) >= "+addArg(since.UTC()))
	}
	if q != "" {
		like := "%" + pgkit.EscapeLike(q) + "%"
		ph := addArg(like)
		clauses = append(clauses, "(COALESCE(si.stripe_invoice_id, '') ILIKE "+ph+` ESCAPE '\'`+
			" OR si.id ILIKE "+ph+` ESCAPE '\'`+
			" OR COALESCE(t.name, '') ILIKE "+ph+` ESCAPE '\')`)
	}

	sqlQuery := `
SELECT
  COALESCE(si.stripe_invoice_id, ''),
  si.tenant_id::text,
  COALESCE(t.name, ''),
  COALESCE(si.amount_paid, 0)::bigint,
  LOWER(COALESCE(si.currency, 'usd')),
  si.id,
  COALESCE(si.stripe_invoice_id, si.id),
  COALESCE(si.status, 'draft'),
  COALESCE(si.paid_at, si.created_at),
  si.paid_at
FROM stripe_invoices si
LEFT JOIN tenants t ON t.id = si.tenant_id
WHERE ` + strings.Join(clauses, " AND ") + `
ORDER BY COALESCE(si.paid_at, si.created_at) DESC, si.id DESC
LIMIT 5000`

	rows, err := r.Querier(ctx).Query(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]erpcontract.UnifiedRevenueEntry, 0, 32)
	for rows.Next() {
		var externalID, tenantID, tenantName, currency, invID, invNum, status string
		var amountMinor int64
		var occurredAt time.Time
		var postedAt *time.Time
		if err := rows.Scan(
			&externalID, &tenantID, &tenantName, &amountMinor, &currency,
			&invID, &invNum, &status, &occurredAt, &postedAt,
		); err != nil {
			return nil, err
		}
		idCopy, numCopy := invID, invNum
		out = append(out, erpcontract.UnifiedRevenueEntry{
			Source:           "erp_saas",
			ExternalID:       externalID,
			EntryKind:        "subscription_invoice",
			TenantID:         tenantID,
			TenantName:       tenantName,
			AmountMinor:      amountMinor,
			Currency:         currency,
			ERPInvoiceID:     &idCopy,
			ERPInvoiceNumber: &numCopy,
			Status:           status,
			OccurredAt:       occurredAt.UTC(),
			PostedAt:         postedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
