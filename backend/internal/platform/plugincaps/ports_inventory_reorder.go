package plugincaps

import "context"

// ---------------------------------------------------------------------------
// inventory.reorder
// ---------------------------------------------------------------------------

// CapInventoryReorder is the inventory module's list of what is low and where
// else it lies, for purchasing's reorder plan.
const CapInventoryReorder = "inventory.reorder"

// ReorderQuery asks for the low items of a company.
type ReorderQuery struct {
	TenantID, CompanyID string
	// WarehouseIDs, when Restricted, are the only warehouses looked at.
	WarehouseIDs []string
	Restricted   bool
}

// ReorderItem is a sellable item (a variant, or a product without variants)
// that is low: over the whole company, or in a warehouse with a level of its
// own.
type ReorderItem struct {
	ProductID, VariantID, Name, VariantName, SKU string
	// OnHand and Threshold are the company's: every warehouse together, and
	// the item's own level or else the company's default (0: none).
	OnHand, Threshold float64
	// Warehouses are the item's stock per working warehouse, when one of them
	// is low by its own level.
	Warehouses []ReorderWarehouse
}

// Low reports whether the company as a whole is low on the item.
func (i ReorderItem) Low() bool { return i.Threshold > 0 && i.OnHand <= i.Threshold }

// ReorderWarehouse is an item's stock in one warehouse.
type ReorderWarehouse struct {
	WarehouseID string
	// Available is what is on hand and not set aside.
	OnHand, Available float64
	// Incoming is what open transfers still bring.
	Incoming float64
	// Threshold and MaxStock are the warehouse's own (0: it has none).
	Threshold, MaxStock float64
}

// Low reports whether the warehouse is at or below its own level.
func (w ReorderWarehouse) Low() bool { return w.Threshold > 0 && w.OnHand <= w.Threshold }

// InventoryReorderPort is provided by the inventory module.
type InventoryReorderPort interface {
	ReorderItems(ctx context.Context, q ReorderQuery) ([]ReorderItem, error)
}
