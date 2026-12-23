package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// A bundle (a gift box, a combo, a recipe) is one priced line whose parts
// leave stock. The server writes the parts on the line as it is sold, and the
// void and the returns of the sale read them from there: what the bundle is
// made of may change afterwards.

func isBundleProduct(product *types.Product) bool {
	return product != nil && strings.EqualFold(strings.TrimSpace(product.ProductType), plugincaps.ProductTypeBundle)
}

// saleLineParts are what a line takes from stock: the parts of a bundle for
// the line's whole quantity, else the line itself.
func saleLineParts(item types.ProcessSaleItem) []types.ProcessSaleItem {
	if len(item.Components) == 0 {
		return []types.ProcessSaleItem{item}
	}
	parts := make([]types.ProcessSaleItem, len(item.Components))
	for i, part := range item.Components {
		parts[i] = types.ProcessSaleItem{
			ProductID: part.ProductID, VariantID: part.VariantID, ProductName: part.Name,
			Quantity:    money.Round(part.Quantity*item.Quantity, money.MaxDecimals),
			WarehouseID: item.WarehouseID, Batches: part.Batches,
		}
	}
	return parts
}

// fillSaleBundles writes on each bundle line what one unit of it is made of,
// and takes the batches its parts come from, earliest expiry first.
func (s *DefaultService) fillSaleBundles(ctx context.Context, p saleParams) ([]types.ProcessSaleItem, error) {
	var ids []string
	for i := range p.Items {
		p.Items[i].Components = nil
		if isBundleProduct(p.ProductByID[p.Items[i].ProductID]) {
			ids = append(ids, p.Items[i].ProductID)
		}
	}
	if len(ids) == 0 {
		return p.Items, nil
	}
	catalog, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CatalogStockFactsCapability)
	if err != nil {
		return nil, apperr.Wrap("load bundle parts", err)
	}
	if !ok {
		return nil, apperr.ServiceUnavailable("the product catalog cannot say what the bundles are made of")
	}
	bundles, err := catalog.ProductParts(ctx, p.TenantID, p.CompanyID, ids)
	if err != nil {
		return nil, apperr.Wrap("load bundle parts", err)
	}
	tracked := false
	for i := range p.Items {
		item := &p.Items[i]
		product := p.ProductByID[item.ProductID]
		if !isBundleProduct(product) {
			continue
		}
		bundle, known := bundles.Of(item.ProductID, item.VariantID)
		if !known {
			bundle.Name = product.Name
		}
		if err := bundle.CheckBundle(); err != nil {
			return nil, err
		}
		for _, part := range bundle.Parts {
			item.Components = append(item.Components, types.SaleComponent{
				ProductID: part.ProductID, VariantID: part.VariantID, Name: part.Name, Quantity: part.Quantity,
			})
			tracked = tracked || part.Tracking.Batch
		}
	}
	if !tracked {
		return p.Items, nil
	}
	return p.Items, s.pickBundleBatches(ctx, p)
}

func (s *DefaultService) pickBundleBatches(ctx context.Context, p saleParams) error {
	port, ok := s.inventoryWrite.(plugincaps.BatchPickPort)
	if !ok {
		return apperr.ServiceUnavailable("inventory cannot choose the batches of the bundles' parts")
	}
	warehouse, err := s.resolveSaleWarehouseID(ctx, p)
	if err != nil {
		return err
	}
	var items []plugincaps.StockItem
	var into []*types.SaleComponent
	for i := range p.Items {
		item := &p.Items[i]
		for n, part := range saleLineParts(*item) {
			wid := part.WarehouseID
			if wid == "" {
				wid = warehouse
			}
			items = append(items, plugincaps.StockItem{
				ProductID: part.ProductID, VariantID: part.VariantID, WarehouseID: wid,
				Delta: -part.Quantity, Batches: stockBatches(part.Batches),
			})
			if len(item.Components) > 0 {
				into = append(into, &item.Components[n])
			} else {
				into = append(into, nil)
			}
		}
	}
	picked, err := port.PickBatches(ctx, plugincaps.StockUpdateRequest{TenantID: p.TenantID, CompanyID: p.CompanyID, Items: items})
	if err != nil {
		return err
	}
	for i, component := range into {
		if component == nil {
			continue
		}
		for _, batch := range picked[i] {
			component.Batches = append(component.Batches, types.SaleBatchPick{BatchNumber: batch.BatchNumber, Quantity: batch.Quantity})
		}
	}
	return nil
}

// soldBundle is a bundle line of a stored sale or return.
type soldBundle struct {
	soldLinePicks
	Components []types.SaleComponent `json:"components"`
}

func recordedBundles(items any) []soldBundle {
	var out []soldBundle
	for _, raw := range conv.ExtractItems(items) {
		m, ok := raw.(map[string]any)
		if !ok || m["components"] == nil {
			continue
		}
		var line soldBundle
		if err := conv.ToStruct(raw, &line); err == nil && len(line.Components) > 0 {
			out = append(out, line)
		}
	}
	return out
}

// recordedPartPicks are the batches the parts of a stored sale's bundles took,
// as lines of their own.
func recordedPartPicks(items any) []soldLinePicks {
	var out []soldLinePicks
	for _, bundle := range recordedBundles(items) {
		for _, part := range bundle.Components {
			out = append(out, soldLinePicks{
				ProductID: part.ProductID, VariantID: part.VariantID, WarehouseID: bundle.WarehouseID, Batches: part.Batches,
			})
		}
	}
	return out
}

// bundleReturns gives back the parts of a sale's returned bundles: what each
// was made of when it was sold, and which of the batches it took are still out.
type bundleReturns struct {
	parts map[string][]types.SaleComponent
	left  map[string]map[string]float64
	order map[string][]string
}

func newBundleReturns(saleRow map[string]any, priorReturns []map[string]any) *bundleReturns {
	b := &bundleReturns{
		parts: map[string][]types.SaleComponent{}, left: map[string]map[string]float64{}, order: map[string][]string{},
	}
	count := func(bundle soldBundle, sign float64) {
		for _, part := range bundle.Components {
			key := bundlePartKey(bundle.key(), part)
			if b.left[key] == nil {
				b.left[key] = map[string]float64{}
			}
			for _, pick := range part.Batches {
				if _, known := b.left[key][pick.BatchNumber]; !known {
					b.order[key] = append(b.order[key], pick.BatchNumber)
				}
				b.left[key][pick.BatchNumber] += sign * pick.Quantity
			}
		}
	}
	for _, bundle := range recordedBundles(saleRow["items"]) {
		if b.parts[bundle.key()] == nil {
			b.parts[bundle.key()] = bundle.Components
		}
		count(bundle, 1)
	}
	for _, ret := range priorReturns {
		for _, bundle := range recordedBundles(ret["items"]) {
			count(bundle, -1)
		}
	}
	return b
}

func bundlePartKey(bundle string, part types.SaleComponent) string {
	return bundle + ">" + saleStockLineKey(part.ProductID, part.VariantID)
}

// take is what quantity returned units of the bundle are made of, or nil for
// a product that was not sold as one.
func (b *bundleReturns) take(productID, variantID string, quantity float64) []types.SaleComponent {
	key := saleStockLineKey(productID, variantID)
	var out []types.SaleComponent
	for _, part := range b.parts[key] {
		back := types.SaleComponent{ProductID: part.ProductID, VariantID: part.VariantID, Name: part.Name, Quantity: part.Quantity}
		need := money.Round(part.Quantity*quantity, money.MaxDecimals)
		partKey := bundlePartKey(key, part)
		for _, number := range b.order[partKey] {
			units := money.Round(math.Min(need, b.left[partKey][number]), money.MaxDecimals)
			if units <= serialBatchEpsilon {
				continue
			}
			back.Batches = append(back.Batches, types.SaleBatchPick{BatchNumber: number, Quantity: units})
			b.left[partKey][number] -= units
			need = money.Round(need-units, money.MaxDecimals)
		}
		out = append(out, back)
	}
	return out
}

// restockLines are the stock lines that put quantity returned units' parts back.
func restockLines(parts []types.SaleComponent, quantity float64, warehouseID string) []returnCostLine {
	lines := make([]returnCostLine, 0, len(parts))
	for _, part := range parts {
		lines = append(lines, returnCostLine{
			ProductID: part.ProductID, VariantID: part.VariantID,
			Quantity: money.Round(part.Quantity*quantity, money.MaxDecimals),
			Batches:  stockBatches(part.Batches), WarehouseID: warehouseID,
		})
	}
	return lines
}

// mergeRestock puts lines of the same item and warehouse together: a return
// moves each item once.
func mergeRestock(lines []returnCostLine) []returnCostLine {
	index := map[string]int{}
	out := make([]returnCostLine, 0, len(lines))
	for _, line := range lines {
		key := saleStockLineKey(line.ProductID, line.VariantID) + "|" + line.WarehouseID
		i, ok := index[key]
		if !ok {
			index[key] = len(out)
			out = append(out, line)
			continue
		}
		out[i].Quantity = money.Round(out[i].Quantity+line.Quantity, money.MaxDecimals)
		out[i].SerialNumbers = append(out[i].SerialNumbers, line.SerialNumbers...)
		out[i].Batches = append(out[i].Batches, line.Batches...)
	}
	return out
}

// componentCOGS values a bundle line at what its parts left stock at.
func componentCOGS(item types.ProcessSaleItem, movementCost map[string]float64) []saleCOGSLine {
	var out []saleCOGSLine
	for _, part := range saleLineParts(item) {
		if cost := movementCost[saleStockLineKey(part.ProductID, part.VariantID)]; cost > 0 {
			out = append(out, saleCOGSLine{ProductID: part.ProductID, VariantID: part.VariantID, Quantity: part.Quantity, UnitCost: cost})
		}
	}
	return out
}
