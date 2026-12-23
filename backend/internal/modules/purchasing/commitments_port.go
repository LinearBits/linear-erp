package purchasing

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NewCommitmentsPort returns the purchasing.commitments capability over pool.
// Queries run on the transaction carried by ctx, when there is one.
func NewCommitmentsPort(pool db.Pool) plugincaps.PurchasingCommitmentsPort {
	return &commitmentsPort{pool: pool}
}

type commitmentsPort struct {
	pool db.Pool
}

// companyZoneSQL is the timezone of company $2, UTC when it names none or
// one Postgres does not know (as companyday.Location reads it).
const companyZoneSQL = `COALESCE((SELECT z.name FROM companies zc JOIN pg_timezone_names z ON z.name = BTRIM(zc.timezone)
		  WHERE zc.id = $2 AND zc.tenant_id = $1::uuid LIMIT 1), 'UTC')`

// orderDaySQL is the company's calendar day an order was approved (else
// issued or created) on: the day its approval charged the budget.
const orderDaySQL = `(COALESCE(po.approved_at, po.issued_at, po.created_at) AT TIME ZONE ` + companyZoneSQL + `)::date`

// openOrdersWhereSQL selects, as po, the company's ($1/$2) approved, sent or
// partially received orders dated from $3 to $4 (dates, open when NULL),
// leaving out order $5.
const openOrdersWhereSQL = `po.tenant_id = $1::uuid AND po.company_id = $2 AND po.deleted_at IS NULL
		  AND lower(COALESCE(po.status, '')) IN ('approved', 'sent', 'partially_received')
		  AND ($3::date IS NULL OR ` + orderDaySQL + ` >= $3::date)
		  AND ($4::date IS NULL OR ` + orderDaySQL + ` <= $4::date)
		  AND po.id <> $5`

// poLineValueSQL derives the line value from the same pricing terms used by
// purchasing and receiving; stored line_total may be stale.
const poLineValueSQL = `GREATEST(COALESCE(poi.pack_quantity * poi.pack_price, poi.quantity * poi.unit_price) - COALESCE(poi.discount_amount, 0), 0)`

func orderDateParam(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

// openOrderArgs are the parameters $1..$5 of openOrdersWhereSQL.
func openOrderArgs(s plugincaps.OpenOrderScope) []any {
	return []any{s.TenantID, s.CompanyID, orderDateParam(s.From), orderDateParam(s.To), s.ExcludeOrderID}
}

func (p *commitmentsPort) OpenOrderProductIDs(ctx context.Context, s plugincaps.OpenOrderScope) ([]string, error) {
	ids := []string{}
	if p == nil || p.pool == nil {
		return ids, nil
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `SELECT DISTINCT poi.product_id
		FROM purchase_orders po
		JOIN purchase_order_items poi ON poi.purchase_order_id = po.id AND poi.tenant_id = po.tenant_id AND poi.deleted_at IS NULL
		WHERE `+openOrdersWhereSQL+` AND poi.product_id IS NOT NULL`, openOrderArgs(s)...)
	if err != nil {
		return nil, fmt.Errorf("list products on open purchase orders: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// OpenOrderCommitment: foreign orders use their approval rate and base
// currency orders use one; a foreign order without a valid rate is counted in
// MissingRates instead.
func (p *commitmentsPort) OpenOrderCommitment(ctx context.Context, s plugincaps.OpenOrderScope, productIDs []string, includeUnlinked bool) (plugincaps.OpenOrderCommitment, error) {
	var out plugincaps.OpenOrderCommitment
	if p == nil || p.pool == nil {
		return out, nil
	}
	if productIDs == nil {
		productIDs = []string{}
	}
	args := append(openOrderArgs(s), productIDs, includeUnlinked)
	// An order's lines (less its discount) are shared down to its net value,
	// its total less tax: with supplier prices that include tax, the lines
	// carry the tax, and the budget was charged net of it at approval.
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT COALESCE(SUM(open.value
			* LEAST(GREATEST(COALESCE(NULLIF(po.total, 0) - COALESCE(po.tax_total, 0), open.line_value), 0),
				GREATEST(open.line_value - GREATEST(COALESCE(po.discount_total, 0), 0), 0)) / NULLIF(open.line_value, 0)
			* CASE WHEN NOT po_fx.foreign_currency THEN 1
				WHEN po.exchange_rate > 0 AND po.exchange_rate::text <> 'NaN' THEN po.exchange_rate END), 0)::float8,
			COUNT(*) FILTER (WHERE po_fx.foreign_currency
				AND (po.exchange_rate IS NULL OR po.exchange_rate <= 0 OR po.exchange_rate::text = 'NaN')
				AND open.value > 0 AND open.line_value > GREATEST(COALESCE(po.discount_total, 0), 0))
		FROM purchase_orders po
		LEFT JOIN companies c ON c.id = po.company_id AND c.tenant_id = po.tenant_id
		CROSS JOIN LATERAL (
			SELECT NULLIF(UPPER(BTRIM(po.currency)), '') IS NOT NULL
				AND NULLIF(UPPER(BTRIM(po.currency)), '') IS DISTINCT FROM NULLIF(UPPER(BTRIM(c.currency)), '') AS foreign_currency
		) po_fx
		CROSS JOIN LATERAL (
			SELECT SUM(CASE WHEN (poi.product_id = ANY($6::text[]) OR (poi.product_id IS NULL AND $7::bool))
				THEN CASE WHEN poi.quantity > 0
					THEN GREATEST(poi.quantity - COALESCE(poi.received_quantity, 0), 0) / poi.quantity ELSE 0 END
					* `+poLineValueSQL+` ELSE 0 END) AS value,
				SUM(`+poLineValueSQL+`) AS line_value
			FROM purchase_order_items poi
			WHERE poi.purchase_order_id = po.id AND poi.tenant_id = po.tenant_id AND poi.deleted_at IS NULL
		) open
		WHERE `+openOrdersWhereSQL, args...).Scan(&out.Value, &out.MissingRates)
	if err != nil {
		return out, fmt.Errorf("read open purchase orders: %w", err)
	}
	return out, nil
}
