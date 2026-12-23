package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// cogsReportRowCap bounds the per-product rows returned.
const cogsReportRowCap = 5000

// GetCOGSReport sums cost of goods sold per product over a date range from
// the sale stock movements: each sale leaves at the moving average cost it
// was relieved at (the cost its COGS journal posted), a void reversal or a
// return restock brings it back, and voiding a credit note takes its restock
// out again (an adjustment movement that re-posts the cost of goods sold).
// Goods a delivery sent cost nothing until an invoice bills them, so their
// movements are left out and delivered_goods_costs is read instead.
func (s *DefaultService) GetCOGSReport(ctx context.Context, req types.GetCOGSReportRequest) (*types.GetCOGSReportResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetCOGSReport")
	defer span.End()
	if s.auth != nil && !plugincaps.SeesProductCost(ctx, s.auth) {
		return nil, plugincaps.ErrProductCostHidden
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	from, to, err := cogsReportRange(req, companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID))
	if err != nil {
		return nil, err
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	pool := s.deps.ReadPool
	readCtx := pluginkit.ReadCtx(ctx)
	// A product's movements are one group (products have one name, SKU and
	// category); catalog names them afterwards (catalog.stock_facts).
	rows, err := pool.Query(readCtx, `
		WITH sold AS (
			SELECT sm.product_id, -sm.quantity AS units, -sm.quantity * COALESCE(sm.unit_cost, 0) AS cost
			FROM stock_movements sm
			WHERE sm.tenant_id = $1 AND sm.company_id = $2 AND sm.deleted_at IS NULL
				AND (sm.movement_type IN ('sale', 'void_reversal', 'return_restock')
					OR (sm.movement_type = 'adjustment' AND sm.reference_type = $6))
				AND COALESCE(sm.reference_type, '') NOT IN ($8, $9)
				AND ($3::timestamptz IS NULL OR sm.moved_at >= $3)
				AND ($4::timestamptz IS NULL OR sm.moved_at < $4)
			UNION ALL
			SELECT d.product_id, d.quantity, d.amount
			FROM delivered_goods_costs d
			WHERE d.tenant_id = $1 AND d.company_id = $2
				AND ($3::timestamptz IS NULL OR d.moved_at >= $3)
				AND ($4::timestamptz IS NULL OR d.moved_at < $4)
		)
		SELECT product_id, SUM(units)::float8, SUM(cost)::float8,
			SUM(ROUND(SUM(cost), $7)) OVER ()::float8, COUNT(*) OVER () > $5
		FROM sold
		GROUP BY 1
		HAVING SUM(units) <> 0 OR SUM(cost) <> 0
		ORDER BY 3 DESC, product_id
		LIMIT $5`, resolved.TenantID, resolved.CompanyID, from, to, cogsReportRowCap, creditNoteVoidStockReference, decimals,
		deliveryStockReference, deliveryReturnStockReference)
	if err != nil {
		return nil, s.LogInfraError(ctx, "cogs_report.query", err)
	}
	defer rows.Close()
	out := &types.GetCOGSReportResponse{Rows: []types.COGSReportRow{}}
	for rows.Next() {
		var r types.COGSReportRow
		if err := rows.Scan(&r.ProductID, &r.UnitsSold, &r.COGS, &out.TotalCOGS, &out.Truncated); err != nil {
			return nil, s.LogInfraError(ctx, "cogs_report.scan", err)
		}
		r.COGS = money.Round(r.COGS, decimals)
		if r.UnitsSold != 0 {
			r.AvgUnitCost = math.Round(r.COGS/r.UnitsSold*10000) / 10000
		}
		out.Rows = append(out.Rows, r)
	}
	if err := rows.Err(); err != nil {
		return nil, s.LogInfraError(ctx, "cogs_report.rows", err)
	}
	if err := s.labelCOGSRows(readCtx, resolved.TenantID, out.Rows); err != nil {
		return nil, s.LogInfraError(ctx, "cogs_report.labels", err)
	}
	return out, nil
}

// labelCOGSRows fills in each row's product name, SKU and category name.
func (s *DefaultService) labelCOGSRows(ctx context.Context, tenantID string, rows []types.COGSReportRow) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ProductID
	}
	labels, err := s.productLabels(ctx, tenantID, ids)
	if err != nil {
		return err
	}
	for i := range rows {
		l := labels[rows[i].ProductID]
		rows[i].ProductName, rows[i].SKU, rows[i].Category = l.Name, l.SKU, l.Category
	}
	return nil
}

// cogsReportRange parses the inclusive date range (YYYY-MM-DD) into
// [from, to+1day) bounds of the company's days (loc), so a sale late in the
// evening is reported on the day the shop made it; an empty end is open.
func cogsReportRange(req types.GetCOGSReportRequest, loc *time.Location) (from, to *time.Time, err error) {
	if loc == nil {
		loc = time.UTC
	}
	parse := func(v string) (*time.Time, error) {
		v = strings.TrimSpace(v)
		if v == "" {
			return nil, nil
		}
		t, perr := time.ParseInLocation(time.DateOnly, v, loc)
		if perr != nil {
			return nil, apperr.Validation("dates must be YYYY-MM-DD")
		}
		return &t, nil
	}
	if from, err = parse(req.DateFrom); err != nil {
		return nil, nil, err
	}
	if to, err = parse(req.DateTo); err != nil {
		return nil, nil, err
	}
	if to != nil {
		next := to.AddDate(0, 0, 1)
		to = &next
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, nil, apperr.Validation("date_from must not be after date_to")
	}
	return from, to, nil
}
