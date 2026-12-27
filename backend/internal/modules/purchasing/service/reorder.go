package service

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxReorderLines = 1000
	reorderNotes    = "Drafted from what is running low."
)

// GetReorderPlan is what is low and how to bring it back: moves between
// warehouses first, then purchases from each item's usual supplier. A caller
// held to some branches gets the plan of those.
func (s *DomainService) GetReorderPlan(ctx context.Context) (*types.ReorderPlan, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.CompanyID == "" {
		return nil, apperr.BadRequest("company scope is required: select a company first")
	}
	q := plugincaps.ReorderQuery{TenantID: scope.TenantID, CompanyID: scope.CompanyID}
	q.WarehouseIDs, q.Restricted = plugincaps.BranchLimit(ctx, s.authz, "stocklevel", plugincaps.ActionView)
	plan, err := s.reorderPlan(ctx, q)
	if err != nil {
		return nil, err
	}
	if !plugincaps.SeesProductCost(ctx, s.authz) {
		for i := range plan.Purchases {
			if p := &plan.Purchases[i]; !p.Listed {
				p.UnitCost, p.CostHidden = 0, true
			}
		}
	}
	return plan, nil
}

func (s *DomainService) reorderPlan(ctx context.Context, q plugincaps.ReorderQuery) (*types.ReorderPlan, error) {
	empty := &types.ReorderPlan{Transfers: []types.TransferSuggestion{}, Purchases: []types.PurchaseSuggestion{}}
	stock, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.InventoryReorderCapability)
	if err != nil || !ok {
		return empty, err
	}
	items, err := stock.ReorderItems(ctx, q)
	if err != nil || len(items) == 0 {
		return empty, err
	}
	productIDs := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.Contains(productIDs, item.ProductID) {
			productIDs = append(productIDs, item.ProductID)
		}
	}
	products, err := s.reorderProducts(ctx, productIDs)
	if err != nil {
		return nil, err
	}
	onOrder, err := s.repo.OpenOrderQuantities(ctx, q.TenantID, q.CompanyID, productIDs)
	if err != nil {
		return nil, err
	}
	plan := planReorder(items, products, onOrder)
	if q.Restricted {
		// What the company as a whole is short of is not theirs to order.
		plan.Purchases = slices.DeleteFunc(plan.Purchases, func(p types.PurchaseSuggestion) bool { return p.WarehouseID == "" })
	}
	return &plan, s.priceReorder(ctx, q.CompanyID, plan.Purchases)
}

// reorderProducts reads the products and variants to plan for; a variant
// without its own figures has its product's.
func (s *DomainService) reorderProducts(ctx context.Context, productIDs []string) (map[plannedItem]reorderProduct, error) {
	out := map[plannedItem]reorderProduct{}
	facts := func(row map[string]any) reorderProduct {
		return reorderProduct{
			supplierID: strings.TrimSpace(conv.AsString(row["supplier_id"])), cost: productfields.UnitCost(row),
			reorderQuantity: conv.ToFloat64(row["reorder_quantity"]), maxStock: conv.ToFloat64(row["max_stock_level"]),
			leadTimeDays: int(conv.ToFloat64(row["lead_time_days"])),
		}
	}
	const pageSize int32 = 500
	for _, entity := range []string{"Product", "ProductVariant"} {
		field := "id"
		if entity == "ProductVariant" {
			field = "product_id"
		}
		for chunk := range slices.Chunk(productIDs, int(pageSize)) {
			for offset := int32(0); ; offset += pageSize {
				rows, err := s.deps.CRUD.ListData(ctx, entity, map[string]any{field: map[string]any{"$in": chunk}, "__skip_total": true}, pageSize, offset)
				if err != nil {
					return nil, err
				}
				for _, row := range rows {
					if entity == "Product" {
						out[plannedItem{productID: conv.AsString(row["id"])}] = facts(row)
						continue
					}
					product := out[plannedItem{productID: conv.AsString(row["product_id"])}]
					variant := facts(row)
					if variant.cost > 0 {
						product.cost = variant.cost
					}
					if variant.reorderQuantity > 0 {
						product.reorderQuantity = variant.reorderQuantity
					}
					out[plannedItem{conv.AsString(row["product_id"]), conv.AsString(row["id"])}] = product
				}
				if len(rows) < int(pageSize) {
					break
				}
			}
		}
	}
	return out, nil
}

// priceReorder prices the suggestions from their suppliers' lists. Rounding up
// to a pack can reach a better price, so a rounded one is priced again.
func (s *DomainService) priceReorder(ctx context.Context, companyID string, purchases []types.PurchaseSuggestion) error {
	var at []int
	for i, p := range purchases {
		if p.SupplierID != "" {
			at = append(at, i)
		}
	}
	if len(at) == 0 {
		return nil
	}
	vendors, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.VendorLookupCapability)
	if err != nil {
		return err
	}
	currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return err
	}
	today := companyday.TodayString(ctx, s.deps.CRUD, companyID, s.deps.Now(ctx))
	for range 2 {
		queries := make([]plugincaps.SupplierPriceQuery, len(at))
		for i, index := range at {
			p := purchases[index]
			queries[i] = plugincaps.SupplierPriceQuery{
				VendorID: p.SupplierID, ProductID: p.ProductID, VariantID: p.VariantID,
				Quantity: max(p.Quantity, 1), Unit: p.Unit, Currency: currency, Day: today,
			}
		}
		prices, err := vendors.SupplierPrices(ctx, queries)
		if err != nil {
			return err
		}
		var rounded []int
		for i, index := range at {
			if i >= len(prices) || prices[i] == nil {
				continue
			}
			before := purchases[index].Quantity
			purchases[index] = inWholePacks(purchases[index], *prices[i])
			if purchases[index].Quantity != before {
				rounded = append(rounded, index)
			}
		}
		if at = rounded; len(at) == 0 {
			return nil
		}
	}
	return nil
}

// DraftReorder drafts one purchase order for each supplier and warehouse of
// the lines, all in one transaction. A supplier that cannot be ordered from, or
// whose order is refused, is left out and named; the request fails only when
// every order is refused. The orders wait as drafts; nothing is submitted.
func (s *DomainService) DraftReorder(ctx context.Context, req types.DraftReorderRequest) (*types.DraftReorderResult, error) {
	if strings.TrimSpace(req.RequestID) == "" || len(req.RequestID) > 100 {
		return nil, apperr.Validation("request_id is required")
	}
	if len(req.Lines) > maxReorderLines {
		return nil, apperr.Validation(fmt.Sprintf("order at most %d lines at once", maxReorderLines))
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.CompanyID == "" {
		return nil, apperr.BadRequest("company scope is required: select a company first")
	}
	q := plugincaps.ReorderQuery{TenantID: scope.TenantID, CompanyID: scope.CompanyID}
	q.WarehouseIDs, q.Restricted = plugincaps.BranchLimit(ctx, s.authz, "stocklevel", plugincaps.ActionView)
	if q.Restricted {
		for _, line := range req.Lines {
			if !slices.Contains(q.WarehouseIDs, line.WarehouseID) {
				return nil, apperr.Forbidden("order only for your own branches")
			}
		}
	}
	return s.draftReorder(ctx, q, req)
}

func (s *DomainService) draftReorder(ctx context.Context, q plugincaps.ReorderQuery, req types.DraftReorderRequest) (*types.DraftReorderResult, error) {
	out := &types.DraftReorderResult{Orders: []types.DraftedOrder{}}
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(txCtx context.Context, _ db.Tx) error {
		// One draft run of a company at a time: the next one, reading what is
		// committed once it has the lock, plans with the orders of the one
		// before it already on order.
		if err := s.repo.LockReorder(txCtx, q.TenantID, q.CompanyID); err != nil {
			return err
		}
		done, ran, err := s.repo.OrdersOfReorder(txCtx, q.TenantID, q.CompanyID, req.RequestID)
		if err != nil {
			return err
		}
		if ran {
			out.Orders = done
			return nil
		}
		lines, payload := req.Lines, map[string]any{reorderRequestField: req.RequestID}
		if len(lines) == 0 {
			planCtx, decisions := logicinvoke.WithDecisions(txCtx)
			plan, err := s.reorderPlan(planCtx, q)
			if err != nil {
				return err
			}
			lines = plannedLines(plan.Purchases)
			if decided, ok := logicinvoke.PayloadWithDecisions(payload, decisions.List()); ok {
				payload = decided
			}
		}
		return s.draftOrders(txCtx, q, req.RequestID, lines, payload, out)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// plannedLines are the suggestions that still order something.
func plannedLines(purchases []types.PurchaseSuggestion) []types.ReorderLine {
	var out []types.ReorderLine
	for _, p := range purchases {
		if p.Quantity <= 0 {
			continue
		}
		line := types.ReorderLine{
			ProductID: p.ProductID, VariantID: p.VariantID, WarehouseID: p.WarehouseID, SupplierID: p.SupplierID,
			Description: itemLabel(p.Name, p.VariantName), Quantity: p.Quantity,
		}
		if p.PackQuantity > 0 {
			line.Unit, line.UnitsPerPack, line.PackQuantity, line.PackPrice = p.Unit, p.UnitsPerPack, p.PackQuantity, &p.PackPrice
		} else {
			line.UnitPrice = &p.UnitCost
		}
		out = append(out, line)
	}
	return out
}

func itemLabel(name, variant string) string {
	if variant == "" {
		return name
	}
	return name + " · " + variant
}

// orderTarget is who an order goes to and where it is delivered. part tells the
// orders of one supplier apart when its lines do not fit on a single one.
type orderTarget struct {
	supplierID, warehouseID string
	part                    int
}

func (s *DomainService) draftOrders(ctx context.Context, q plugincaps.ReorderQuery, requestID string, lines []types.ReorderLine, payload map[string]any, out *types.DraftReorderResult) error {
	groups := map[orderTarget][]types.ReorderLine{}
	var order []orderTarget
	unassigned := 0
	for _, line := range lines {
		target := orderTarget{supplierID: strings.TrimSpace(line.SupplierID), warehouseID: strings.TrimSpace(line.WarehouseID)}
		if target.supplierID == "" {
			unassigned++
			continue
		}
		for len(groups[target]) == docpricing.MaxLines {
			target.part++
		}
		if _, seen := groups[target]; !seen {
			order = append(order, target)
		}
		groups[target] = append(groups[target], line)
	}
	if unassigned > 0 {
		out.Skipped = append(out.Skipped, types.SkippedSupplier{Items: unassigned, Reason: "no usual supplier is set"})
	}
	var failed error
	refused := map[string]string{}
	for _, target := range order {
		if _, checked := refused[target.supplierID]; !checked {
			reason := ""
			if _, err := (rfqHooks{deps: s.deps}).activeVendor(ctx, target.supplierID); err != nil {
				if !apperr.IsClientStatus(err) {
					return err
				}
				reason = apperr.ClientMessage(err)
			}
			refused[target.supplierID] = reason
		}
		if reason := refused[target.supplierID]; reason != "" {
			out.Skipped = append(out.Skipped, types.SkippedSupplier{SupplierID: target.supplierID, Items: len(groups[target]), Reason: reason})
			continue
		}
		var drafted *types.DraftedOrder
		err := db.WithSavepoint(ctx, func(ctx context.Context) (err error) {
			drafted, err = s.draftOrder(ctx, q.CompanyID, orderDraft{
				id: reorderOrderID(q, requestID, target), target: target, lines: groups[target],
				notes: reorderNotes, payload: payload,
			})
			return err
		})
		if err != nil {
			if !apperr.IsClientStatus(err) {
				return err
			}
			if failed == nil {
				failed = err
			}
			out.Skipped = append(out.Skipped, types.SkippedSupplier{SupplierID: target.supplierID, Items: len(groups[target]), Reason: apperr.ClientMessage(err)})
			continue
		}
		out.Orders = append(out.Orders, *drafted)
	}
	if len(out.Orders) == 0 {
		return failed
	}
	return nil
}

// orderDraft is one purchase order to draft.
type orderDraft struct {
	id     string
	target orderTarget
	lines  []types.ReorderLine
	notes  string
	// expectedAt is when the goods are wanted; empty takes the slowest line's
	// lead time.
	expectedAt string
	payload    map[string]any
}

// draftOrder raises one draft purchase order in ctx's transaction.
func (s *DomainService) draftOrder(ctx context.Context, companyID string, draft orderDraft) (*types.DraftedOrder, error) {
	for i := range draft.lines {
		if err := s.unpackReorderLine(ctx, &draft.lines[i]); err != nil {
			return nil, err
		}
	}
	priced, err := s.pricedLines(ctx, companyID, draft.target.supplierID, draft.lines)
	if err != nil {
		return nil, err
	}
	leadDays := 0
	items := make([]map[string]any, len(draft.lines))
	for i, line := range draft.lines {
		leadDays = max(leadDays, priced[i].LeadTimeDays)
		items[i] = orderLine(line, priced[i])
	}
	currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return nil, err
	}
	today := companyday.TodayString(ctx, s.deps.CRUD, companyID, s.deps.Now(ctx))
	data := map[string]any{
		"id": draft.id, "supplier_id": draft.target.supplierID, "status": "draft", "currency": currency,
		"issued_at": today, "notes": draft.notes, "raw_payload": draft.payload, "items": items,
	}
	if draft.target.warehouseID != "" {
		data[orderWarehouseField] = draft.target.warehouseID
	}
	if draft.expectedAt != "" {
		data["expected_at"] = draft.expectedAt
	} else if day, err := time.Parse(time.DateOnly, today); err == nil && leadDays > 0 {
		data["expected_at"] = day.AddDate(0, 0, leadDays).Format(time.DateOnly)
	}
	created, err := s.orders.Create(ctx, data)
	if err != nil {
		return nil, err
	}
	return &types.DraftedOrder{
		ID: conv.AsString(created["id"]), OrderNumber: conv.AsString(created["order_number"]),
		SupplierID: draft.target.supplierID, WarehouseID: draft.target.warehouseID, Lines: len(items),
	}, nil
}

// unpackReorderLine completes the pack of a line ordered in packs and sets the
// quantity it holds.
func (s *DomainService) unpackReorderLine(ctx context.Context, line *types.ReorderLine) error {
	pack, err := itemunits.Resolve(ctx, s.deps.CRUD, itemunits.Item{ProductID: line.ProductID, VariantID: line.VariantID},
		packs.Packs{Unit: line.Unit, Size: line.UnitsPerPack, Quantity: line.PackQuantity})
	if err != nil || !pack.Used() {
		return err
	}
	if err := pack.CheckUnits(line.Quantity); err != nil {
		return err
	}
	line.Unit, line.UnitsPerPack, line.PackQuantity, line.Quantity = pack.Unit, pack.Size, pack.Quantity, pack.Units()
	return nil
}

// orderLine is a line as the order takes it. One without a price takes the
// supplier's from the list, or the product's cost when it is not on it.
func orderLine(line types.ReorderLine, priced types.PurchaseSuggestion) map[string]any {
	item := map[string]any{"product_id": line.ProductID, "description": line.Description, "quantity": line.Quantity}
	if line.VariantID != "" {
		item["product_variant_id"] = line.VariantID
	}
	if line.PackQuantity <= 0 {
		if line.UnitPrice != nil {
			item["unit_price"] = *line.UnitPrice
		} else if !priced.Listed {
			item["unit_price"] = priced.UnitCost
		}
		return item
	}
	item[packs.FieldUnit], item[packs.FieldSize], item[packs.FieldQuantity] = line.Unit, line.UnitsPerPack, line.PackQuantity
	if line.PackPrice != nil {
		item[packs.FieldPrice] = *line.PackPrice
	} else if !priced.Listed {
		item[packs.FieldPrice] = money.Round(priced.UnitCost*line.UnitsPerPack, money.MaxDecimals)
	}
	return item
}

// pricedLines is what the supplier's list, else the product, says each line
// costs and how long it takes.
func (s *DomainService) pricedLines(ctx context.Context, companyID, supplierID string, lines []types.ReorderLine) ([]types.PurchaseSuggestion, error) {
	productIDs := make([]string, len(lines))
	for i, line := range lines {
		productIDs[i] = line.ProductID
	}
	products, err := s.reorderProducts(ctx, productIDs)
	if err != nil {
		return nil, err
	}
	out := make([]types.PurchaseSuggestion, len(lines))
	for i, line := range lines {
		product := products[plannedItem{line.ProductID, line.VariantID}]
		out[i] = types.PurchaseSuggestion{
			ProductID: line.ProductID, VariantID: line.VariantID, SupplierID: supplierID, Quantity: line.Quantity, Unit: line.Unit,
			UnitCost: product.cost, LeadTimeDays: product.leadTimeDays,
		}
	}
	return out, s.priceReorder(ctx, companyID, out)
}

const reorderRequestField = "reorder_request_id"

// reorderOrderID is the same for the same click, supplier, warehouse and part.
func reorderOrderID(q plugincaps.ReorderQuery, requestID string, target orderTarget) string {
	name := []string{"reorder", q.TenantID, q.CompanyID, requestID, target.supplierID, target.warehouseID}
	if target.part > 0 {
		name = append(name, strconv.Itoa(target.part))
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(strings.Join(name, "|"))).String()
}
