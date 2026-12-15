package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	defaultPromisedProducts = 50
	maxPromisedProducts     = 200
	// maxPromiseProducts is how many products one run works out; beyond it
	// the products with the least on order by customers are left out.
	maxPromiseProducts = 1000
	// maxOrdersAtRisk caps the orders listed.
	maxOrdersAtRisk = 200
)

var (
	// committedOrderStatuses are the sales orders the company has agreed to
	// deliver and has not invoiced yet. One still awaiting approval is not a
	// promise.
	committedOrderStatuses = []any{"confirmed", "processing"}
	// placedOrderStatuses are the purchase orders a supplier has been sent.
	placedOrderStatuses = map[string]bool{"sent": true, "partially_received": true}

	promiseOrderFields   = []string{"id", "order_number", "customer_name", "status", "delivery_date", "items"}
	promiseStockFields   = []string{"id", "product_id", "quantity_on_hand", "quantity_reserved"}
	promiseSupplyFields  = []string{"id", "purchase_order_id", "product_id", "quantity", "received_quantity"}
	promisePOFields      = []string{"id", "status", "expected_at"}
	promiseProductFields = []string{"id", "name", "sku"}
)

// OrderPromisingRequest is the payload of getOrderPromising. Left out, the 50
// products that most need a look are listed.
type OrderPromisingRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	// Limit caps the products listed (1 to 200).
	Limit int `json:"limit"`
}

// PromisedProduct is one product's position with what it is.
type PromisedProduct struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	SKU       string `json:"sku"`
	PromiseResult
}

// OrderAtRisk is an open sales order with a line that cannot be filled on
// its delivery day.
type OrderAtRisk struct {
	OrderID      string `json:"order_id"`
	Number       string `json:"number"`
	CustomerName string `json:"customer_name"`
	Due          string `json:"due"`
	// ShortLines of its Lines cannot be filled on the day, by Short units.
	Lines      int     `json:"lines"`
	ShortLines int     `json:"short_lines"`
	Short      float64 `json:"short"`
	// CoveredOn is the day every line can be filled from what is on order,
	// DaysLate how long after the delivery day that is. Unfilled: nothing on
	// order covers at least one line, and CoveredOn is empty.
	CoveredOn string `json:"covered_on"`
	DaysLate  int    `json:"days_late"`
	Unfilled  bool   `json:"unfilled"`
}

// PromisingSummary counts the open orders and what stands in their way.
type PromisingSummary struct {
	OpenOrders    int     `json:"open_orders"`
	OrdersAtRisk  int     `json:"orders_at_risk"`
	Products      int     `json:"products"`
	ProductsShort int     `json:"products_short"`
	UnitsShort    float64 `json:"units_short"`
}

// OrderPromising is what stock and purchase orders can still be promised to
// customers, and which open sales orders will not be filled on their day.
type OrderPromising struct {
	AsOf    string           `json:"as_of"`
	Summary PromisingSummary `json:"summary"`
	// Orders at risk, the earliest delivery day first.
	Orders []OrderAtRisk `json:"orders"`
	// Products with open orders: those that fall short first, then the most
	// ordered, cut to the limit.
	Products []PromisedProduct `json:"products"`
	// Truncated: more products or orders than are listed.
	Truncated bool `json:"truncated"`
	// Incomplete: there are more open orders than one run reads.
	Incomplete bool `json:"incomplete"`
}

// GetOrderPromising holds the open sales orders against stock and the
// purchase orders on their way, product by product (see Promise). It counts a
// product across all warehouses and variants, and a sales order as due on its
// delivery day. It reads; it reserves nothing.
func (s *DefaultReportService) GetOrderPromising(ctx context.Context, req OrderPromisingRequest) (*OrderPromising, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetOrderPromising")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit == 0 {
		limit = defaultPromisedProducts
	}
	if limit < 1 || limit > maxPromisedProducts {
		return nil, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxPromisedProducts))
	}
	ctx = logging.WithOperation(ctx, "reports", "GetOrderPromising")
	scope, resolved, err := s.buildScopeFilters(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID})
	if err != nil {
		return nil, err
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	today := calendarDay(time.Now(), loc)
	out := &OrderPromising{AsOf: today.Format(time.DateOnly), Orders: []OrderAtRisk{}, Products: []PromisedProduct{}}

	orderFilters := map[string]any{"status": map[string]any{"$in": committedOrderStatuses}, "__fields": promiseOrderFields}
	for k, v := range scope {
		orderFilters[k] = v
	}
	orderRows, capped, err := s.listAll(ctx, "SalesOrder", orderFilters)
	if err != nil {
		return nil, err
	}
	out.Incomplete = capped

	type openOrder struct {
		risk  OrderAtRisk
		due   time.Time
		worst time.Time
	}
	orders := map[string]*openOrder{}
	demands := map[string][]PromiseDemand{}
	committed := map[string]float64{}
	for _, row := range orderRows {
		id := crud.Stringify(row["id"])
		if id == "" {
			continue
		}
		order := &openOrder{risk: OrderAtRisk{
			OrderID: id, Number: crud.Stringify(row["order_number"]),
			CustomerName: strings.TrimSpace(crud.Stringify(row["customer_name"])),
		}}
		if day, dated := rowDay(row, loc, "delivery_date"); dated {
			order.due = day
			order.risk.Due = day.Format(time.DateOnly)
		}
		// A product on two lines of one order is one demand for the sum.
		perProduct := map[string]float64{}
		var products []string
		for _, raw := range conv.ExtractItems(row["items"]) {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			product, quantity := strings.TrimSpace(crud.Stringify(item["product_id"])), conv.ToFloat64(item["quantity"])
			if product == "" || quantity <= 0 {
				continue
			}
			if _, seen := perProduct[product]; !seen {
				products = append(products, product)
			}
			perProduct[product] += quantity
		}
		if len(products) == 0 {
			continue
		}
		order.risk.Lines = len(products)
		orders[id] = order
		out.Summary.OpenOrders++
		for _, product := range products {
			demands[product] = append(demands[product], PromiseDemand{OrderID: id, Due: order.due, Quantity: perProduct[product]})
			committed[product] += perProduct[product]
		}
	}

	productIDs := make([]string, 0, len(demands))
	for product := range demands {
		productIDs = append(productIDs, product)
	}
	sort.Slice(productIDs, func(i, j int) bool {
		if committed[productIDs[i]] != committed[productIDs[j]] {
			return committed[productIDs[i]] > committed[productIDs[j]]
		}
		return productIDs[i] < productIDs[j]
	})
	if len(productIDs) > maxPromiseProducts {
		productIDs, out.Truncated = productIDs[:maxPromiseProducts], true
	}
	out.Summary.Products = len(productIDs)
	if len(productIDs) == 0 {
		return out, nil
	}
	lookupIDs := make([]any, len(productIDs))
	for i, id := range productIDs {
		lookupIDs[i] = id
	}

	stockRows, err := s.lookup(ctx, scope, "StockLevel", "product_id", lookupIDs, promiseStockFields)
	if err != nil {
		return nil, err
	}
	onHand, reserved := map[string]float64{}, map[string]float64{}
	for _, row := range stockRows {
		product := crud.Stringify(row["product_id"])
		onHand[product] += conv.ToFloat64(row["quantity_on_hand"])
		reserved[product] += conv.ToFloat64(row["quantity_reserved"])
	}

	supplies, err := s.promiseSupplies(ctx, scope, lookupIDs, loc)
	if err != nil {
		return nil, err
	}

	products := make([]PromisedProduct, 0, len(productIDs))
	for _, product := range productIDs {
		result := Promise(PromiseInput{
			Today: today, OnHand: onHand[product], Reserved: reserved[product],
			Demands: demands[product], Supplies: supplies[product],
		})
		for i := range result.Shortfalls {
			sf := &result.Shortfalls[i]
			order := orders[sf.OrderID]
			sf.Number, sf.CustomerName = order.risk.Number, order.risk.CustomerName
			order.risk.ShortLines++
			order.risk.Short += sf.Short
			if sf.CoveredOn == "" {
				order.risk.Unfilled = true
				continue
			}
			order.risk.DaysLate = max(order.risk.DaysLate, sf.DaysLate)
			if day, err := time.Parse(time.DateOnly, sf.CoveredOn); err == nil && day.After(order.worst) {
				order.worst = day
			}
		}
		if result.Short > 0 {
			out.Summary.ProductsShort++
			out.Summary.UnitsShort += result.Short
		}
		products = append(products, PromisedProduct{ProductID: product, PromiseResult: result})
	}
	out.Summary.UnitsShort = roundQty(out.Summary.UnitsShort)

	for _, order := range orders {
		if order.risk.ShortLines == 0 {
			continue
		}
		order.risk.Short = roundQty(order.risk.Short)
		if order.risk.Unfilled {
			order.risk.DaysLate = 0
		} else if !order.worst.IsZero() {
			order.risk.CoveredOn = order.worst.Format(time.DateOnly)
		}
		out.Orders = append(out.Orders, order.risk)
	}
	out.Summary.OrdersAtRisk = len(out.Orders)
	sort.Slice(out.Orders, func(i, j int) bool {
		a, b := out.Orders[i], out.Orders[j]
		switch {
		case a.Due != b.Due:
			// An order with no delivery day is wanted now.
			return a.Due < b.Due
		case a.Short != b.Short:
			return a.Short > b.Short
		default:
			return a.OrderID < b.OrderID
		}
	})
	if len(out.Orders) > maxOrdersAtRisk {
		out.Orders, out.Truncated = out.Orders[:maxOrdersAtRisk], true
	}

	sort.SliceStable(products, func(i, j int) bool {
		a, b := products[i], products[j]
		switch {
		case a.Unfilled != b.Unfilled:
			return a.Unfilled > b.Unfilled
		case a.Short != b.Short:
			return a.Short > b.Short
		default:
			return a.Committed > b.Committed
		}
	})
	if len(products) > limit {
		products, out.Truncated = products[:limit], true
	}
	shown := make([]any, len(products))
	for i, product := range products {
		shown[i] = product.ProductID
	}
	// A product deleted since keeps its figures without a name.
	nameRows, err := s.lookup(ctx, scope, "Product", "id", shown, promiseProductFields)
	if err != nil {
		return nil, err
	}
	names := make(map[string]map[string]any, len(nameRows))
	for _, row := range nameRows {
		names[crud.Stringify(row["id"])] = row
	}
	for i := range products {
		if row := names[products[i].ProductID]; row != nil {
			products[i].Name = strings.TrimSpace(crud.Stringify(row["name"]))
			products[i].SKU = strings.TrimSpace(crud.Stringify(row["sku"]))
		}
	}
	out.Products = products
	return out, nil
}

// promiseSupplies reads what purchase orders already sent to their suppliers
// still owe of the products, by product, with the day each is expected.
func (s *DefaultReportService) promiseSupplies(ctx context.Context, scope map[string]any, productIDs []any, loc *time.Location) (map[string][]PromiseSupply, error) {
	lineRows, err := s.lookup(ctx, scope, "PurchaseOrderItem", "product_id", productIDs, promiseSupplyFields)
	if err != nil {
		return nil, err
	}
	type owed struct {
		product, order string
		quantity       float64
	}
	var lines []owed
	for _, row := range lineRows {
		left := conv.ToFloat64(row["quantity"]) - conv.ToFloat64(row["received_quantity"])
		if left > 0 {
			lines = append(lines, owed{
				product: crud.Stringify(row["product_id"]), order: crud.Stringify(row["purchase_order_id"]), quantity: left,
			})
		}
	}
	orderRows, err := s.lookup(ctx, scope, "PurchaseOrder", "id", idsOfStrings(lines, func(l owed) string { return l.order }), promisePOFields)
	if err != nil {
		return nil, err
	}
	type placed struct {
		day   time.Time
		dated bool
	}
	orders := make(map[string]placed, len(orderRows))
	for _, row := range orderRows {
		if !placedOrderStatuses[strings.ToLower(crud.Stringify(row["status"]))] {
			continue
		}
		day, dated := rowDay(row, loc, "expected_at")
		orders[crud.Stringify(row["id"])] = placed{day: day, dated: dated}
	}
	out := map[string][]PromiseSupply{}
	for _, line := range lines {
		order, ok := orders[line.order]
		if !ok {
			continue
		}
		supply := PromiseSupply{Quantity: line.quantity}
		if order.dated {
			supply.Day = order.day
		}
		out[line.product] = append(out[line.product], supply)
	}
	return out, nil
}

// idsOfStrings is the distinct non-empty ids key gives for items, in order.
func idsOfStrings[T any](items []T, key func(T) string) []any {
	seen := map[string]bool{}
	var out []any
	for _, item := range items {
		if id := key(item); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
