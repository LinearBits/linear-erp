package pluginkit

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// CatalogProductSnapshotFromRegistry returns a CatalogProductSnapshotPort that resolves CapCatalogProductSnapshot through registry
// on every call.
func CatalogProductSnapshotFromRegistry(registry ServiceRegistry) plugincaps.CatalogProductSnapshotPort {
	return &catalogProductSnapshotProxy{resolve: NewPort(registry, CatalogProductSnapshotCapability).Resolve}
}

type catalogProductSnapshotProxy struct {
	resolve func(context.Context) (plugincaps.CatalogProductSnapshotPort, error)
}

func (p *catalogProductSnapshotProxy) GetProductSnapshot(ctx context.Context, productID string) (*plugincaps.ProductSnapshot, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetProductSnapshot(ctx, productID)
}

func (p *catalogProductSnapshotProxy) GetVariantSnapshot(ctx context.Context, variantID string) (*plugincaps.VariantSnapshot, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetVariantSnapshot(ctx, variantID)
}

func (p *catalogProductSnapshotProxy) GetSnapshots(ctx context.Context, productIDs, variantIDs []string) (plugincaps.CatalogSnapshots, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.CatalogSnapshots{}, err
	}
	return port.GetSnapshots(ctx, productIDs, variantIDs)
}

func (p *catalogProductSnapshotProxy) ProductExists(ctx context.Context, productID string) (bool, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return false, err
	}
	return port.ProductExists(ctx, productID)
}

var _ plugincaps.CatalogProductSnapshotPort = (*catalogProductSnapshotProxy)(nil)

// InventoryStockFromRegistry returns a InventoryPort that resolves CapInventoryStock through registry
// on every call.
func InventoryStockFromRegistry(registry ServiceRegistry) plugincaps.InventoryPort {
	return &inventoryStockProxy{resolve: NewPort(registry, InventoryStockCapability).Resolve}
}

type inventoryStockProxy struct {
	resolve func(context.Context) (plugincaps.InventoryPort, error)
}

func (p *inventoryStockProxy) AtomicStockUpdate(ctx context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.StockUpdateResult{}, err
	}
	return port.AtomicStockUpdate(ctx, req)
}

var _ plugincaps.InventoryPort = (*inventoryStockProxy)(nil)

// OpeningStockFromRegistry returns an OpeningStockPort served by the
// CapInventoryStock provider, resolved through registry on every call.
func OpeningStockFromRegistry(registry ServiceRegistry) plugincaps.OpeningStockPort {
	return &inventoryStockProxy{resolve: NewPort(registry, InventoryStockCapability).Resolve}
}

func (p *inventoryStockProxy) PostOpeningStock(ctx context.Context, req plugincaps.OpeningStockRequest) (plugincaps.OpeningStockResult, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.OpeningStockResult{}, err
	}
	opening, ok := port.(plugincaps.OpeningStockPort)
	if !ok {
		return plugincaps.OpeningStockResult{}, fmt.Errorf("%s provider does not post opening stock", plugincaps.CapInventoryStock)
	}
	return opening.PostOpeningStock(ctx, req)
}

var _ plugincaps.OpeningStockPort = (*inventoryStockProxy)(nil)

// ReturnedGoodsFromRegistry returns a ReturnedGoodsPort served by the
// CapInventoryStock provider, resolved through registry on every call.
func ReturnedGoodsFromRegistry(registry ServiceRegistry) plugincaps.ReturnedGoodsPort {
	return &inventoryStockProxy{resolve: NewPort(registry, InventoryStockCapability).Resolve}
}

func (p *inventoryStockProxy) TakeOutReturnedGoods(ctx context.Context, req plugincaps.ReturnedGoodsRequest) ([]plugincaps.ReturnedGoodsAdjustment, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	goods, ok := port.(plugincaps.ReturnedGoodsPort)
	if !ok {
		return nil, fmt.Errorf("%s provider does not take returned goods out", plugincaps.CapInventoryStock)
	}
	return goods.TakeOutReturnedGoods(ctx, req)
}

var _ plugincaps.ReturnedGoodsPort = (*inventoryStockProxy)(nil)

func (p *inventoryStockProxy) CheckSaleStock(ctx context.Context, req plugincaps.StockUpdateRequest) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	check, ok := port.(plugincaps.SaleStockPort)
	if !ok {
		return fmt.Errorf("%s provider does not check sale stock", plugincaps.CapInventoryStock)
	}
	return check.CheckSaleStock(ctx, req)
}

var _ plugincaps.SaleStockPort = (*inventoryStockProxy)(nil)

func (p *inventoryStockProxy) PickBatches(ctx context.Context, req plugincaps.StockUpdateRequest) ([][]plugincaps.StockBatch, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	picker, ok := port.(plugincaps.BatchPickPort)
	if !ok {
		return nil, fmt.Errorf("%s provider does not choose batches", plugincaps.CapInventoryStock)
	}
	return picker.PickBatches(ctx, req)
}

var _ plugincaps.BatchPickPort = (*inventoryStockProxy)(nil)

// UnitPickFromRegistry returns a UnitPickPort served by the CapInventoryStock
// provider, resolved through registry on every call.
func UnitPickFromRegistry(registry ServiceRegistry) plugincaps.UnitPickPort {
	return &inventoryStockProxy{resolve: NewPort(registry, InventoryStockCapability).Resolve}
}

func (p *inventoryStockProxy) PickUnits(ctx context.Context, req plugincaps.UnitPickRequest) (plugincaps.UnitPick, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.UnitPick{}, err
	}
	picker, ok := port.(plugincaps.UnitPickPort)
	if !ok {
		return plugincaps.UnitPick{}, fmt.Errorf("%s provider does not choose units", plugincaps.CapInventoryStock)
	}
	return picker.PickUnits(ctx, req)
}

var _ plugincaps.UnitPickPort = (*inventoryStockProxy)(nil)

// InventoryTrackingFromRegistry returns an InventoryTrackingPort that resolves CapInventoryTracking through registry
// on every call.
func InventoryTrackingFromRegistry(registry ServiceRegistry) plugincaps.InventoryTrackingPort {
	return &inventoryTrackingProxy{resolve: NewPort(registry, InventoryTrackingCapability).Resolve}
}

type inventoryTrackingProxy struct {
	resolve func(context.Context) (plugincaps.InventoryTrackingPort, error)
}

func (p *inventoryTrackingProxy) ProductTracking(ctx context.Context, tenantID string, companyID string, keys []plugincaps.TrackingKey) (map[plugincaps.TrackingKey]plugincaps.TrackingFlags, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ProductTracking(ctx, tenantID, companyID, keys)
}

func (p *inventoryTrackingProxy) ExistingSerials(ctx context.Context, tenantID string, companyID string, serials []string) ([]string, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ExistingSerials(ctx, tenantID, companyID, serials)
}

func (p *inventoryTrackingProxy) RecordTracking(ctx context.Context, tenantID string, companyID string, userID string, head plugincaps.InventoryTrackingHead, lines []plugincaps.InventoryTrackingLine) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.RecordTracking(ctx, tenantID, companyID, userID, head, lines)
}

var _ plugincaps.InventoryTrackingPort = (*inventoryTrackingProxy)(nil)

// InvoiceStockFromRegistry returns a InvoiceStockPort that resolves CapInvoiceStock through registry
// on every call.
func InvoiceStockFromRegistry(registry ServiceRegistry) plugincaps.InvoiceStockPort {
	return &invoiceStockProxy{resolve: NewPort(registry, InvoiceStockCapability).Resolve}
}

type invoiceStockProxy struct {
	resolve func(context.Context) (plugincaps.InvoiceStockPort, error)
}

func (p *invoiceStockProxy) IssueInvoiceStock(ctx context.Context, invoice map[string]any) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.IssueInvoiceStock(ctx, invoice)
}

func (p *invoiceStockProxy) RestockVoidedInvoice(ctx context.Context, invoice map[string]any) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.RestockVoidedInvoice(ctx, invoice)
}

func (p *invoiceStockProxy) RestockCreditNote(ctx context.Context, note map[string]any) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.RestockCreditNote(ctx, note)
}

func (p *invoiceStockProxy) UnstockVoidedCreditNote(ctx context.Context, note map[string]any) error {
	port, err := p.resolve(ctx)
	if err != nil {
		return err
	}
	return port.UnstockVoidedCreditNote(ctx, note)
}

var _ plugincaps.InvoiceStockPort = (*invoiceStockProxy)(nil)

// PurchasingReceiveFromRegistry returns a PurchasingReceivePort that resolves CapPurchasingReceive through registry
// on every call.
func PurchasingReceiveFromRegistry(registry ServiceRegistry) plugincaps.PurchasingReceivePort {
	return &purchasingReceiveProxy{resolve: NewPort(registry, PurchasingReceiveCapability).Resolve}
}

type purchasingReceiveProxy struct {
	resolve func(context.Context) (plugincaps.PurchasingReceivePort, error)
}

func (p *purchasingReceiveProxy) LockPurchaseOrder(ctx context.Context, tenantID string, companyID string, purchaseOrderID string) (plugincaps.PurchaseOrderReceiptHead, []plugincaps.PurchaseOrderReceiptLine, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.PurchaseOrderReceiptHead{}, nil, err
	}
	return port.LockPurchaseOrder(ctx, tenantID, companyID, purchaseOrderID)
}

func (p *purchasingReceiveProxy) ApplyPurchaseOrderReceipt(ctx context.Context, tenantID string, companyID string, purchaseOrderID string, received map[string]float64, overReceiptPct float64) (string, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return "", err
	}
	return port.ApplyPurchaseOrderReceipt(ctx, tenantID, companyID, purchaseOrderID, received, overReceiptPct)
}

func (p *purchasingReceiveProxy) ReturnPurchaseOrderReceipt(ctx context.Context, tenantID string, companyID string, purchaseOrderID string, returned map[string]float64) (string, error) {
	port, err := p.resolve(ctx)
	if err != nil {
		return "", err
	}
	return port.ReturnPurchaseOrderReceipt(ctx, tenantID, companyID, purchaseOrderID, returned)
}

var _ plugincaps.PurchasingReceivePort = (*purchasingReceiveProxy)(nil)
