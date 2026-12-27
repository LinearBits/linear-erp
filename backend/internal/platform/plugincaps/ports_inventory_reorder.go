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
	// SuggestedQuantity and Priority are the answer of the company's own
	// reorder rule (0 and empty without one, or when it leaves them out).
	// HeldBack: that rule says not to order the item, however low.
	SuggestedQuantity float64
	Priority          string
	HeldBack          bool
	// Warehouses are the item's stock per working warehouse, when one of them
	// is low by its own level.
	Warehouses []ReorderWarehouse
}

// Low reports whether the company as a whole is low on the item.
func (i ReorderItem) Low() bool {
	return !i.HeldBack && i.Threshold > 0 && i.OnHand <= i.Threshold
}

// ReorderWarehouse is an item's stock in one warehouse.
type ReorderWarehouse struct {
	WarehouseID string
	// Available is what is on hand and not set aside.
	OnHand, Available float64
	// Incoming is what open transfers still bring.
	Incoming float64
	// Threshold and MaxStock are the warehouse's own (0: it has none).
	Threshold, MaxStock float64
	// SuggestedQuantity, Priority and HeldBack are as on ReorderItem, for this
	// warehouse.
	SuggestedQuantity float64
	Priority          string
	HeldBack          bool
}

// Low reports whether the warehouse is at or below its own level.
func (w ReorderWarehouse) Low() bool {
	return !w.HeldBack && w.Threshold > 0 && w.OnHand <= w.Threshold
}

// InventoryReorderPort is provided by the inventory module.
type InventoryReorderPort interface {
	// ReorderItems lists the low items. The company's own reorder rule
	// (inventory.reorder.policy), when it has one, decides which are.
	ReorderItems(ctx context.Context, q ReorderQuery) ([]ReorderItem, error)
	// ReorderAdvice is what the company's own reorder rule says about each of
	// items, in their order, on their stock in the warehouses of q; nil when
	// the company has no rule of its own.
	ReorderAdvice(ctx context.Context, q ReorderQuery, items []StockedItem) ([]ReorderAdvice, error)
}

// ReorderAdvice is a reorder rule's answer about an item. The zero value is no
// answer.
type ReorderAdvice struct {
	// Level is the stock at or below which the item is low (0: none).
	Level float64
	// HeldBack: the item is not to be ordered, however low.
	HeldBack bool
	// SuggestedQuantity is what to order, before what is on order already (0:
	// the rule leaves it out); Priority is how pressing that is.
	SuggestedQuantity float64
	Priority          string
}
