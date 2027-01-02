package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// closingValueGrace is how long after a day ends its closing value still
// counts as recorded on time.
const closingValueGrace = 2 * time.Hour

// stockAtSQL is what each place held at $5, worked back from the position
// recorded for day $3 (which ended at $4 and knows the movements entered up to
// $6). A place without a recorded position has no cost.
const stockAtSQL = `
	WITH recorded AS (` + recordedStockSQL + `
	), later AS (
		SELECT product_id, COALESCE(product_variant_id, '') AS variant_id, warehouse_id, SUM(quantity) AS quantity
		FROM stock_movements
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
			AND moved_at >= $5 AND moved_at < $4 AND created_at <= $6
			AND product_id IS NOT NULL AND warehouse_id IS NOT NULL
		GROUP BY 1, 2, 3
	)
	SELECT product_id, variant_id, warehouse_id, (COALESCE(recorded.quantity, 0) - COALESCE(later.quantity, 0))::float8,
		COALESCE(recorded.unit_cost, 0)::float8, COALESCE(recorded.inventory_account, ''), recorded.unit_cost IS NOT NULL
	FROM recorded FULL JOIN later USING (product_id, variant_id, warehouse_id)`

// lateEntriesSQL is what was entered after $4 with a date before $3.
const lateEntriesSQL = `
	SELECT product_id, COUNT(*), SUM(quantity)::float8, SUM(quantity * COALESCE(unit_cost, 0))::float8
	FROM stock_movements
	WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL AND product_id IS NOT NULL
		AND moved_at < $3 AND created_at > $4
	GROUP BY product_id`

// inTransitAtSQL is what had left on a transfer before $3 and had neither
// arrived nor come back by then, at the cost it left at. A transfer lost whole
// has no arrival: it ended when its record last changed.
const inTransitAtSQL = `
	SELECT m.product_id, SUM(-m.quantity * COALESCE(m.unit_cost, 0))::float8
	FROM stock_movements m
	JOIN stock_transfers t ON t.id = m.reference_id AND t.tenant_id = m.tenant_id AND t.deleted_at IS NULL
	LEFT JOIN LATERAL (
		SELECT MIN(e.moved_at) AS ended_at
		FROM stock_movements e
		WHERE e.tenant_id = m.tenant_id AND e.reference_id = m.reference_id AND e.deleted_at IS NULL
			AND ((e.reference_type = $4 AND e.movement_type = 'transfer_in')
				OR (e.reference_type = $5 AND e.movement_type = 'transfer_rollback'))
	) ended ON true
	WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND m.deleted_at IS NULL AND m.product_id IS NOT NULL
		AND m.reference_type = $4 AND m.movement_type = 'transfer_out' AND m.moved_at < $3
		AND COALESCE(ended.ended_at, CASE WHEN LOWER(COALESCE(t.status, '')) = $6 THEN 'infinity' ELSE t.updated_at END) >= $3
	GROUP BY m.product_id`

// stockValueBasis is the position a day's stock is worked out from: the one
// recorded for the first recorded day from it on, or the present.
type stockValueBasis struct {
	recorded bool
	day      time.Time
	takenAt  time.Time
}

// GetStockValueAsOf is what the company's stock was worth when a day ended:
// the closing value recorded for the day, else an estimate worked back from
// the next recorded day (or from now). It also compares the value with the
// inventory accounts at the end of the same day.
func (s *DefaultService) GetStockValueAsOf(ctx context.Context, req types.GetStockValueAsOfRequest) (*types.GetStockValueAsOfResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetStockValueAsOf")
	defer span.End()
	if plugincaps.SeesPartOfCompany(ctx, s.auth, "") {
		return nil, apperr.Forbidden("the stock value covers the whole company, and your role sees only part of it")
	}
	if s.auth != nil && !plugincaps.SeesProductCost(ctx, s.auth) {
		return nil, plugincaps.ErrProductCostHidden
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(req.AsOf))
	if err != nil {
		return nil, apperr.Validation("as_of must be a date (YYYY-MM-DD)")
	}
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	loc := companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID)
	if day.After(companyday.Date(now, loc)) {
		return nil, apperr.Validation("as_of cannot be after today")
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	ended := startOfDay(day.AddDate(0, 0, 1), loc)
	basis, err := loadStockValueBasis(ctx, q, resolved, day)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_value.basis", err)
	}
	var positions map[stockPlace]stockPosition
	if basis.recorded {
		positions, err = stockAt(ctx, q, resolved, basis, startOfDay(basis.day.AddDate(0, 0, 1), loc), ended)
	} else {
		basis.takenAt = now
		positions, err = heldStock(ctx, q, resolved, ended)
	}
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_value.positions", err)
	}
	transit, err := stockInTransitAt(ctx, q, resolved, ended)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_value.in_transit", err)
	}
	late := map[string]types.StockValueLateEntries{}
	if basis.recorded {
		if late, err = stockEnteredLate(ctx, q, resolved, ended, basis.takenAt); err != nil {
			return nil, s.LogInfraError(ctx, "stock_value.late_entries", err)
		}
	}

	products := productsOf(positions)
	for _, extra := range [][]string{keysOf(transit), keysOf(late)} {
		products = append(products, extra...)
	}
	slices.Sort(products)
	facts, err := loadStockValueFacts(ctx, s.Repo(), resolved, slices.Compact(products))
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_value.products", err)
	}
	warehouses, err := s.warehouseNames(ctx, resolved)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_value.warehouses", err)
	}

	out := &types.GetStockValueAsOfResponse{
		AsOf: day.Format(time.DateOnly), ValuationMethod: valuationMethodWeightedAverage, Rows: []types.StockValueRow{},
		Estimated: !day.Equal(companyday.Date(now, loc)) && (!basis.day.Equal(day) || basis.takenAt.After(ended.Add(closingValueGrace))),
		ValuedAt:  basis.takenAt,
	}
	byAccount := map[string]float64{}
	for place, position := range positions {
		if position.quantity == 0 {
			continue
		}
		costKnown := position.costed
		if !position.costed {
			position.unitCost, costKnown = facts.unitCostWithPresence(place.productID, place.variantID)
			position.account = facts.account(place.productID)
		}
		value := money.Round(position.quantity*position.unitCost, decimals)
		out.TotalValue += value
		byAccount[position.account] += value
		out.Rows = append(out.Rows, types.StockValueRow{
			ProductID: place.productID, VariantID: place.variantID, ProductName: facts.name(place.productID, place.variantID),
			WarehouseID: place.warehouseID, WarehouseName: warehouses[place.warehouseID],
			Quantity: position.quantity, UnitCost: roundScale4(position.unitCost), TotalValue: value,
			NegativeStock: position.quantity < 0, CostUnknown: !costKnown, ProductDeleted: facts.deleted[place.productID],
		})
	}
	slices.SortFunc(out.Rows, func(a, b types.StockValueRow) int {
		return cmp.Or(cmp.Compare(a.ProductName, b.ProductName), cmp.Compare(a.WarehouseName, b.WarehouseName),
			cmp.Compare(a.ProductID+a.VariantID+a.WarehouseID, b.ProductID+b.VariantID+b.WarehouseID))
	})
	for productID, value := range transit {
		out.InTransitValue += value
		byAccount[facts.account(productID)] += value
	}
	for productID, entries := range late {
		out.LateEntries.Count += entries.Count
		out.LateEntries.Quantity += entries.Quantity
		out.LateEntries.Value += entries.Value
		byAccount[facts.account(productID)] += entries.Value
	}
	out.TotalValue = money.Round(out.TotalValue, decimals)
	out.InTransitValue = money.Round(out.InTransitValue, decimals)
	out.LateEntries.Quantity = roundScale4(out.LateEntries.Quantity)
	out.LateEntries.Value = money.Round(out.LateEntries.Value, decimals)
	out.ClosingValue = money.Round(out.TotalValue+out.InTransitValue+out.LateEntries.Value, decimals)
	if out.Accounts, err = s.stockValueAccounts(ctx, resolved, out.AsOf, byAccount, decimals); err != nil {
		return nil, s.LogInfraError(ctx, "stock_value.accounts", err)
	}
	return out, nil
}

func loadStockValueBasis(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, day time.Time) (stockValueBasis, error) {
	basis := stockValueBasis{recorded: true}
	err := q.QueryRow(ctx, `SELECT snapshot_date, taken_at FROM stock_value_days
		WHERE tenant_id = $1::uuid AND company_id = $2 AND snapshot_date >= $3::date
		ORDER BY snapshot_date LIMIT 1`, scope.TenantID, scope.CompanyID, day).Scan(&basis.day, &basis.takenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return stockValueBasis{}, nil
	}
	return basis, err
}

func stockAt(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, basis stockValueBasis, basisEnded, at time.Time) (map[stockPlace]stockPosition, error) {
	rows, err := q.Query(ctx, stockAtSQL, scope.TenantID, scope.CompanyID, basis.day, basisEnded, at, basis.takenAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[stockPlace]stockPosition{}
	for rows.Next() {
		var place stockPlace
		var position stockPosition
		if err := rows.Scan(&place.productID, &place.variantID, &place.warehouseID, &position.quantity, &position.unitCost, &position.account, &position.costed); err != nil {
			return nil, err
		}
		position.quantity = roundScale4(position.quantity)
		out[place] = position
	}
	return out, rows.Err()
}

func stockInTransitAt(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, at time.Time) (map[string]float64, error) {
	rows, err := q.Query(ctx, inTransitAtSQL, scope.TenantID, scope.CompanyID, at, stockTransferReferenceType, stockTransferCancelReferenceType, stockTransferInTransit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var productID string
		var value float64
		if err := rows.Scan(&productID, &value); err != nil {
			return nil, err
		}
		out[productID] = value
	}
	return out, rows.Err()
}

func stockEnteredLate(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, ended, takenAt time.Time) (map[string]types.StockValueLateEntries, error) {
	rows, err := q.Query(ctx, lateEntriesSQL, scope.TenantID, scope.CompanyID, ended, takenAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]types.StockValueLateEntries{}
	for rows.Next() {
		var productID string
		var entries types.StockValueLateEntries
		if err := rows.Scan(&productID, &entries.Count, &entries.Quantity, &entries.Value); err != nil {
			return nil, err
		}
		out[productID] = entries
	}
	return out, rows.Err()
}

func keysOf[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

func (s *DefaultService) warehouseNames(ctx context.Context, scope tenant.ResolvedScope) (map[string]string, error) {
	filters := withArchived(map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "include_deleted": true,
		"__fields": []string{"id", "name"}, "__skip_total": true,
	})
	rows, err := listAllRows(ctx, s.Repo(), "Warehouse", filters)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(rows))
	for _, row := range rows {
		names[conv.AsString(row["id"])] = conv.AsString(row["name"])
	}
	return names, nil
}

var inventoryAccountNames = map[string]string{
	plugincaps.InventoryAccount:              "Inventory",
	plugincaps.RawMaterialsInventoryAccount:  "Raw materials",
	plugincaps.FinishedGoodsInventoryAccount: "Finished goods",
}

// stockValueAccounts compares stock (its value per inventory account symbol)
// with the ledger balance of the account each symbol posts to at the end of
// asOf. nil when finance is not in use or the caller may not see the ledger.
func (s *DefaultService) stockValueAccounts(ctx context.Context, scope tenant.ResolvedScope, asOf string, stock map[string]float64, decimals int) ([]types.StockValueAccount, error) {
	if s.auth != nil && s.auth.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "journalentry", plugincaps.ActionView) != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return nil, nil
	}
	finance, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.FinanceLookupCapability)
	if err != nil || !ok {
		return nil, err
	}
	profile, err := finance.PostingAccounts(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("read posting accounts: %w", err)
	}
	balances, err := finance.AggregateLedgers(ctx, scope.TenantID, scope.CompanyID, "", asOf)
	if err != nil {
		return nil, fmt.Errorf("read ledger balances: %w", err)
	}
	ledger := make(map[string]plugincaps.FinanceLedgerAggregateRow, len(balances))
	for _, balance := range balances {
		ledger[balance.AccountID] = balance
	}
	var accounts []types.StockValueAccount
	at := map[string]int{}
	for _, symbol := range []string{plugincaps.InventoryAccount, plugincaps.RawMaterialsInventoryAccount, plugincaps.FinishedGoodsInventoryAccount} {
		id := profile[symbol]
		balance, posted := ledger[id]
		if !posted && stock[symbol] == 0 {
			continue
		}
		i, seen := at[cmp.Or(id, symbol)]
		if !seen {
			i = len(accounts)
			at[cmp.Or(id, symbol)] = i
			accounts = append(accounts, types.StockValueAccount{
				AccountID: id, AccountCode: balance.AccountCode, AccountName: cmp.Or(balance.AccountName, inventoryAccountNames[symbol]),
				LedgerBalance: money.Round(balance.Debit-balance.Credit, decimals),
			})
		}
		accounts[i].StockValue += stock[symbol]
	}
	for i := range accounts {
		accounts[i].StockValue = money.Round(accounts[i].StockValue, decimals)
		accounts[i].Difference = money.Round(accounts[i].StockValue-accounts[i].LedgerBalance, decimals)
	}
	return accounts, nil
}
