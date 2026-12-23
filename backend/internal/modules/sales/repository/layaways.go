package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Layaways stores what the sales orders set aside at a till were agreed on, in
// the scope's tenant and company.
type Layaways struct{ pool db.Pool }

// NewLayaways returns the store, or nil without a database.
func NewLayaways(pool db.Pool) *Layaways {
	if pool == nil {
		return nil
	}
	return &Layaways{pool: pool}
}

// Create records a layaway in the caller's transaction.
func (r *Layaways) Create(ctx context.Context, l salestypes.Layaway) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		INSERT INTO layaways (tenant_id, company_id, sales_order_id, register_id, collect_by, keep_percent, keep_account_id, request_key, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5::date, $6, NULLIF($7, ''), $8, NULLIF($9, ''))`,
		scope.TenantID, scope.CompanyID, l.SalesOrderID, l.RegisterID, l.CollectBy, l.KeepPercent, l.KeepAccountID, l.RequestKey, l.CreatedBy)
	if err != nil {
		return fmt.Errorf("record layaway: %w", err)
	}
	return nil
}

// OfOrder is the layaway of a sales order, nil when it is an ordinary one.
func (r *Layaways) OfOrder(ctx context.Context, orderID string) (*salestypes.Layaway, error) {
	return r.find(ctx, "sales_order_id", orderID)
}

// OfRequest is the layaway a request made, nil when it made none yet.
func (r *Layaways) OfRequest(ctx context.Context, key string) (*salestypes.Layaway, error) {
	return r.find(ctx, "request_key", key)
}

func (r *Layaways) find(ctx context.Context, column, value string) (*salestypes.Layaway, error) {
	scope := tenant.FromContext(ctx)
	var l salestypes.Layaway
	var collectBy time.Time
	err := postgres.Querier(ctx, r.pool).QueryRow(ctx, `
		SELECT id, sales_order_id, register_id, collect_by, keep_percent::float8, COALESCE(keep_account_id, ''), COALESCE(cancel_reason, '')
		FROM layaways WHERE tenant_id = $1::uuid AND company_id = $2 AND `+column+` = $3`,
		scope.TenantID, scope.CompanyID, value).
		Scan(&l.ID, &l.SalesOrderID, &l.RegisterID, &collectBy, &l.KeepPercent, &l.KeepAccountID, &l.CancelReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read layaway: %w", err)
	}
	l.CollectBy = collectBy.Format(time.DateOnly)
	return &l, nil
}

// SetCollectBy gives the customer until another day.
func (r *Layaways) SetCollectBy(ctx context.Context, id, day string) error {
	return r.set(ctx, id, "collect_by = $4::date", day)
}

// SetCancelReason keeps why it was cancelled.
func (r *Layaways) SetCancelReason(ctx context.Context, id, reason string) error {
	return r.set(ctx, id, "cancel_reason = NULLIF($4, '')", reason)
}

func (r *Layaways) set(ctx context.Context, id, assignment, value string) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx,
		`UPDATE layaways SET `+assignment+` WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`,
		scope.TenantID, scope.CompanyID, id, value)
	if err != nil {
		return fmt.Errorf("change layaway: %w", err)
	}
	return nil
}

// TillOrdersFilter narrows the orders a till looks for.
type TillOrdersFilter struct {
	// Query matches a number or a name; CustomerIDs are customers it matches in
	// another way (a phone).
	Query       string
	CustomerIDs []string
	CustomerID  string
	Layaways    bool
	// Branches are the warehouses the caller is held to when Limited.
	Branches []string
	Limited  bool
	Limit    int
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// FindTillOrders lists the open sales orders and accepted quotations that match,
// goods set aside first, by the day they are to be collected.
func (r *Layaways) FindTillOrders(ctx context.Context, f TillOrdersFilter) ([]salestypes.TillOrderRow, error) {
	scope := tenant.FromContext(ctx)
	query := strings.TrimSpace(f.Query)
	pattern := ""
	if query != "" {
		pattern = "%" + likeEscaper.Replace(query) + "%"
	}
	rows, err := postgres.Querier(ctx, r.pool).Query(ctx, `
		SELECT document, id, number, status, customer_id, customer_name, currency, total, collect_by FROM (
			SELECT 'order' AS document, o.id, COALESCE(o.order_number, '') AS number, COALESCE(o.status, '') AS status,
				COALESCE(o.customer_id, '') AS customer_id, COALESCE(o.customer_name, '') AS customer_name,
				'' AS currency, COALESCE(o.total, 0)::float8 AS total, l.collect_by, o.created_at
			FROM sales_orders o
			LEFT JOIN layaways l ON l.tenant_id = o.tenant_id AND l.company_id = o.company_id AND l.sales_order_id = o.id
			WHERE o.tenant_id = $1::uuid AND o.company_id = $2 AND o.deleted_at IS NULL
			  AND o.status IN ('pending', 'pending_approval', 'confirmed', 'processing')
			  AND (l.id IS NOT NULL OR NOT $6)
			  AND ($3 <> '' OR $5 <> '' OR l.id IS NOT NULL OR o.deposit_percent IS NOT NULL OR o.deposit_amount IS NOT NULL)
			  AND (NOT $8 OR o.warehouse_id IS NULL OR o.warehouse_id = ANY ($7::text[]))
			UNION ALL
			SELECT 'quotation', q.id, COALESCE(q.quotation_number, ''), COALESCE(q.status, ''),
				COALESCE(q.customer_id, ''), COALESCE(q.customer_name, ''),
				COALESCE(q.currency, ''), COALESCE(q.total, 0)::float8, NULL, q.created_at
			FROM quotations q
			WHERE q.tenant_id = $1::uuid AND q.company_id = $2 AND q.deleted_at IS NULL AND q.status = 'accepted' AND NOT $6
			  AND ($3 <> '' OR $5 <> '' OR q.deposit_percent IS NOT NULL OR q.deposit_amount IS NOT NULL)
		) d
		WHERE ($3 = '' OR d.number ILIKE $3 OR d.customer_name ILIKE $3 OR d.customer_id = ANY ($4::text[]))
		  AND ($5 = '' OR d.customer_id = $5)
		ORDER BY d.collect_by NULLS LAST, d.created_at DESC, d.id
		LIMIT $9`,
		scope.TenantID, scope.CompanyID, pattern, f.CustomerIDs, f.CustomerID, f.Layaways, f.Branches, f.Limited, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("find orders at the till: %w", err)
	}
	defer rows.Close()
	out := []salestypes.TillOrderRow{}
	for rows.Next() {
		var row salestypes.TillOrderRow
		var collectBy *time.Time
		if err := rows.Scan(&row.Document, &row.ID, &row.Number, &row.Status, &row.CustomerID, &row.CustomerName, &row.Currency, &row.Total, &collectBy); err != nil {
			return nil, err
		}
		if collectBy != nil {
			row.CollectBy = collectBy.Format(time.DateOnly)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
