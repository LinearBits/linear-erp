package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func stubEntityMetricKey(entity string, filters map[string]any) string {
	e := strings.ToLower(strings.TrimSpace(entity))
	e = strings.ReplaceAll(e, "_", "")
	e = strings.ReplaceAll(e, "-", "")
	// A stock movement count is keyed by the sign of quantity it selects.
	direction := ""
	if q, ok := filters["quantity"].(map[string]any); ok {
		if _, in := q["$gt"]; in {
			direction = "in"
		} else if _, out := q["$lt"]; out {
			direction = "out"
		}
	}
	return e + "|" + crud.Stringify(filters["product_id"]) + "|" + direction
}

func stubEntitySumKey(entity, column string, filters map[string]any) string {
	e := strings.ToLower(strings.TrimSpace(entity))
	e = strings.ReplaceAll(e, "_", "")
	e = strings.ReplaceAll(e, "-", "")
	col := strings.ToLower(strings.TrimSpace(column))
	return e + "|" + col + "|" + crud.Stringify(filters["product_id"])
}

func TestDefaultService_ListProducts(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCatalogEntityRepo{}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))

	items, _, err := svc.ListProducts(ctx, types.ListProductsFilters{})
	if err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty list; got %d", len(items))
	}
}

// stubCatalogEntityRepo is the CRUD port the catalog tests run on.
type stubCatalogEntityRepo struct {
	get                     map[string]map[string]any
	list                    map[string][]map[string]any
	listErrByEntity         map[string]error
	createErrByEntity       map[string]error
	createErrByEntityAndSKU map[string]error
	createFailOnNthByEntity map[string]int
	createCountByEntity     map[string]int
	created                 map[string]map[string]any
	createdRows             map[string][]map[string]any
	updatedRowsByID         map[string]map[string]any
	updateErrByID           map[string]error
	countResults            map[string]int64
	sumResults              map[string]float64
	lastListFilters         map[string]any
	listPageCap             int32
	lockedProducts          map[string]map[string]any
}

func (s *stubCatalogEntityRepo) List(
	_ context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	s.lastListFilters = filters
	if s.listErrByEntity != nil {
		if err := s.listErrByEntity[entity]; err != nil {
			return nil, 0, err
		}
	}
	// Rows the test created are listed too, as the database would list them
	// (a SKU probe sees the copy made a moment ago).
	source := append(append([]map[string]any{}, s.list[entity]...), s.createdRows[entity]...)
	if len(source) == 0 {
		return nil, 0, nil
	}
	out := make([]map[string]any, 0, len(source))
	for _, row := range source {
		matches := true
		for key, value := range filters {
			if key == "include_archived" || key == "include_deleted" || key == "include_total" || key == "__skip_total" || key == "__fields" {
				continue
			}
			if key == "barcode" {
				if !catalogRowMatchesBarcode(row, crud.Stringify(value)) {
					matches = false
				}
				continue
			}
			if inMap, ok := value.(map[string]any); ok {
				if ieq, ok := inMap["$ieq"]; ok {
					if !strings.EqualFold(crud.Stringify(row[key]), crud.Stringify(ieq)) {
						matches = false
					}
					continue
				}
				if inList, ok := inMap["$in"].([]string); ok {
					found := false
					rowVal := crud.Stringify(row[key])
					for _, candidate := range inList {
						if rowVal == candidate {
							found = true
							break
						}
					}
					if !found {
						matches = false
					}
					continue
				}
			}
			if crud.Stringify(row[key]) != crud.Stringify(value) {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		// As the entity repository: a Customer or Employee list carries no
		// barcode unless the caller names it in __fields.
		fields, _ := filters["__fields"].([]string)
		cloned := make(map[string]any, len(row))
		for k, v := range row {
			if k == "barcode" && (entity == "Customer" || entity == "Employee") && !slices.Contains(fields, k) {
				continue
			}
			cloned[k] = v
		}
		out = append(out, cloned)
	}
	if s.listPageCap > 0 {
		total := int64(len(out))
		if offset >= int32(len(out)) {
			return nil, total, nil
		}
		end := min(int(offset)+int(min(limit, s.listPageCap)), len(out))
		return out[offset:end], total, nil
	}
	return out, int64(len(out)), nil
}

func (s *stubCatalogEntityRepo) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	if entity == "Product" {
		if id := crud.Stringify(filters["id"]); id != "" {
			if locked := s.lockedProducts[id]; locked != nil {
				row := make(map[string]any, len(locked))
				for key, value := range locked {
					row[key] = value
				}
				return []map[string]any{row}, 1, nil
			}
			row, err := s.Get(ctx, entity, id)
			if apperr.IsNotFound(err) {
				return nil, 0, nil
			}
			if err != nil {
				return nil, 0, err
			}
			return []map[string]any{row}, 1, nil
		}
	}
	return s.List(ctx, entity, filters, limit, offset)
}

func (s *stubCatalogEntityRepo) ListWithCursor(
	_ context.Context,
	_ string,
	_ map[string]any,
	_ int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (s *stubCatalogEntityRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if s.get == nil {
		return nil, apperr.NotFound(entity, id)
	}
	clone := func(m map[string]any) map[string]any {
		out := make(map[string]any, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	// Explicit composite key (e.g. ProductVariant:v1) for tests that need multiple entities.
	if id != "" {
		if row, ok := s.get[entity+":"+id]; ok {
			return clone(row), nil
		}
	}
	if entity == "Product" {
		if row, ok := s.get["Product"]; ok {
			if id == "" || crud.Stringify(row["id"]) == id {
				return clone(row), nil
			}
		}
	}
	if row, ok := s.get[entity]; ok {
		if id == "" || crud.Stringify(row["id"]) == id {
			return clone(row), nil
		}
	}
	return nil, apperr.NotFound(entity, id)
}

func (s *stubCatalogEntityRepo) Create(
	_ context.Context,
	entity string,
	payload map[string]any,
) (map[string]any, error) {
	if s.createErrByEntity != nil {
		if err := s.createErrByEntity[entity]; err != nil {
			return nil, err
		}
	}
	if s.createErrByEntityAndSKU != nil {
		key := entity + ":" + crud.Stringify(payload["sku"])
		if err := s.createErrByEntityAndSKU[key]; err != nil {
			return nil, err
		}
	}
	if s.createFailOnNthByEntity != nil {
		if s.createCountByEntity == nil {
			s.createCountByEntity = make(map[string]int)
		}
		s.createCountByEntity[entity]++
		if nth := s.createFailOnNthByEntity[entity]; nth > 0 && s.createCountByEntity[entity] == nth {
			return nil, errors.New("forced create failure")
		}
	}
	out := make(map[string]any)
	for k, v := range payload {
		out[k] = v
	}
	if out["id"] == nil || out["id"] == "" {
		out["id"] = "gen-id"
	}
	if s.created != nil {
		s.created[entity] = out
	}
	if s.createdRows != nil {
		s.createdRows[entity] = append(s.createdRows[entity], out)
	}
	return out, nil
}

func (s *stubCatalogEntityRepo) Update(
	_ context.Context,
	_ string,
	id string,
	payload map[string]any,
) (map[string]any, error) {
	if err := s.updateErrByID[id]; err != nil {
		return nil, err
	}
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		out[k] = v
	}
	if s.updatedRowsByID != nil {
		s.updatedRowsByID[id] = out
	}
	return out, nil
}

func (s *stubCatalogEntityRepo) Delete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (s *stubCatalogEntityRepo) HardDelete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (s *stubCatalogEntityRepo) Archive(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubCatalogEntityRepo) Restore(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubCatalogEntityRepo) Void(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubCatalogEntityRepo) Search(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_ int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCatalogEntityRepo) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	s.lastListFilters = filters
	items, _, err := s.List(ctx, entity, filters, limit, offset)
	return items, err
}

func (s *stubCatalogEntityRepo) Count(_ context.Context, entity string, filters map[string]any) (int64, error) {
	if s.countResults != nil {
		if v, ok := s.countResults[stubEntityMetricKey(entity, filters)]; ok {
			return v, nil
		}
	}
	return 0, nil
}

func (s *stubCatalogEntityRepo) SearchPage(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *stubCatalogEntityRepo) SearchPageData(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCatalogEntityRepo) SearchCount(_ context.Context, _ string, _ string, _ []string) (int64, error) {
	return 0, nil
}

func (s *stubCatalogEntityRepo) QueryEntityPage(
	_ context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	if entity == "PurchaseOrderItem" && params.GroupBy == "purchase_order_id" &&
		params.IncludeTotalGroups && !params.IncludeGroupItems && params.Limit == 1 {
		orders := make(map[string]struct{})
		for _, row := range s.list[entity] {
			id, _ := row["purchase_order_id"].(string)
			if id != "" && row["product_id"] == params.Filters["product_id"] {
				orders[id] = struct{}{}
			}
		}
		total := int64(len(orders))
		return plugincaps.QueryPageResult{TotalGroups: &total}, nil
	}
	return plugincaps.QueryPageResult{}, nil
}

func (s *stubCatalogEntityRepo) QueryEntityData(
	_ context.Context,
	_ string,
	_ plugincaps.QueryPageParams,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCatalogEntityRepo) CountEntity(
	_ context.Context,
	_ string,
	_ plugincaps.QueryPageParams,
) (int64, error) {
	return 0, nil
}

func (s *stubCatalogEntityRepo) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	items, _, err := s.List(ctx, entity, filters, int32(opts.Limit), int32(opts.Offset))
	return items, err
}

func (s *stubCatalogEntityRepo) Sum(_ context.Context, entity, column string, filters map[string]any) (float64, error) {
	if s.sumResults != nil {
		if v, ok := s.sumResults[stubEntitySumKey(entity, column, filters)]; ok {
			return v, nil
		}
	}
	return 0, nil
}

func (s *stubCatalogEntityRepo) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (s *stubCatalogEntityRepo) ResolveRegisterHome(context.Context, string) (string, string, error) {
	return "", "", nil
}

type stubTxManager struct{}

func (s *stubTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, &stubTx{})
}

func (s *stubTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, &stubTx{})
}

type stubTx struct{}

func (s *stubTx) Commit(ctx context.Context) error   { return nil }
func (s *stubTx) Rollback(ctx context.Context) error { return nil }

var _ plugincaps.CRUDPort = (*stubCatalogEntityRepo)(nil)

// stubScanCodes resolves the codes it holds, as the one-query scan lookup
// does against the barcode registry.
type stubScanCodes map[string]scanCodeMatch

func (s stubScanCodes) LookupScanCode(_ context.Context, _, _, code string) (scanCodeMatch, error) {
	return s[code], nil
}
func TestDefaultService_ListProducts_AppliesCategoryAndIsActiveFilters(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCatalogEntityRepo{}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: events.NewBus(), TxMgr: &stubTxManager{}}))
	active := true

	if _, _, err := svc.ListProducts(ctx, types.ListProductsFilters{
		CategoryID: "cat-1",
		IsActive:   &active,
	}); err != nil {
		t.Fatalf("ListProducts: %v", err)
	}

	filters := repo.lastListFilters
	if filters["category_id"] != "cat-1" {
		t.Fatalf("unexpected category filter: %#v", filters["category_id"])
	}
	isActive, ok := filters["is_active"].(bool)
	if !ok || !isActive {
		t.Fatalf("unexpected is_active filter: %#v", filters["is_active"])
	}
}

// soldQuantityLookup is a sales lookup that answers the sold quantity only.
type soldQuantityLookup struct {
	plugincaps.SalesLookupPort
	quantity float64
	sales    int64
	asked    string
}

func (l *soldQuantityLookup) ProductSoldQuantity(_ context.Context, tenantID, companyID, productID string) (float64, int64, error) {
	l.asked = tenantID + "/" + companyID + "/" + productID
	return l.quantity, l.sales, nil
}

func TestDefaultService_GetProductQuickStats_PopulatesAggregates(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"StockLevel": {
				{
					"quantity_on_hand":  10.0,
					"quantity_reserved": 2.0,
					"product_id":        "p1",
					"tenant_id":         "t1",
					"company_id":        "c1",
				},
			},
			"PurchaseOrderItem": {
				{"purchase_order_id": "po1", "product_id": "p1", "tenant_id": "t1", "company_id": "c1"},
				{"purchase_order_id": "po1", "product_id": "p1", "tenant_id": "t1", "company_id": "c1"},
				{"purchase_order_id": "po2", "product_id": "p2", "tenant_id": "t1", "company_id": "c1"},
			},
		},
		get: map[string]map[string]any{
			"Product": {
				"id": "p1", "tenant_id": "t1", "company_id": "c1",
				"name": "Widget", "sku": "W1",
				"min_stock_level": 3.0, "max_stock_level": 100.0, "unit_of_measure": "EA",
			},
		},
		countResults: map[string]int64{
			stubEntityMetricKey("SerialNumber", map[string]any{"product_id": "p1"}):                                        7,
			stubEntityMetricKey("StockMovement", map[string]any{"product_id": "p1", "quantity": map[string]any{"$gt": 0}}): 4,
			stubEntityMetricKey("StockMovement", map[string]any{"product_id": "p1", "quantity": map[string]any{"$lt": 0}}): 3,
		},
	}
	// "Sold" is the sales module's answer (sales that count, less returns),
	// not a sum over every sale line of the product.
	sold := &soldQuantityLookup{quantity: 12.5, sales: 2}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		r.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
		r.Register(plugincaps.CapSalesLookup, sold)
		return r
	}(), EventBus: events.NewBus(), TxMgr: &stubTxManager{}}))

	stats, err := svc.GetProductQuickStats(ctx, "p1")
	if err != nil {
		t.Fatalf("GetProductQuickStats: %v", err)
	}
	if stats.Unit != "EA" || stats.MinStock != 3 || stats.MaxStock != 100 {
		t.Fatalf("product fields: %#v", stats)
	}
	if stats.TotalStock != 10 || stats.TotalReserved != 2 || stats.ForecastedQty != 8 {
		t.Fatalf("stock: %#v", stats)
	}
	if stats.SerialCount != 7 || stats.InCount != 4 || stats.OutCount != 3 {
		t.Fatalf("counts: %#v", stats)
	}
	if stats.SoldQty != 12.5 || stats.SoldOrderCount != 2 || stats.PurchaseOrders != 1 {
		t.Fatalf("sales/po: %#v", stats)
	}
	if sold.asked != "t1/c1/p1" {
		t.Fatalf("sold quantity asked for %q, want the caller's company and the product", sold.asked)
	}
	if stats.DocumentsCount != 0 {
		t.Fatalf("expected DocumentsCount 0, got %d", stats.DocumentsCount)
	}
}

// ---------------------------------------------------------------------------
// GetProduct
// ---------------------------------------------------------------------------

func TestDefaultService_GetProduct_ReturnsProduct(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product": {"id": "p1", "name": "Widget", "sku": "W-1", "tenant_id": "t1", "company_id": "c1"},
		},
	}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: events.NewBus(), TxMgr: &stubTxManager{}}))

	p, err := svc.GetProduct(ctx, "p1")
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if p.Name != "Widget" || p.SKU != "W-1" {
		t.Fatalf("unexpected product: %#v", p)
	}
}

func TestDefaultService_GetProduct_NotFound(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCatalogEntityRepo{}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: events.NewBus(), TxMgr: &stubTxManager{}}))

	_, err := svc.GetProduct(ctx, "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent product")
	}
}

// ---------------------------------------------------------------------------
// UpdateProduct
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// DeleteProduct
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// GetGlobalAlerts
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// ImportPriceLists
// ---------------------------------------------------------------------------
