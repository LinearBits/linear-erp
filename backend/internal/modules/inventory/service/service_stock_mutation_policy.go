package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/negativestock"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// --- helpers ---

type stockMutationCommand struct {
	ProductID        string
	VariantID        string
	WarehouseID      string
	Delta            float64
	UnitCost         float64
	UnitCostProvided bool
	OpeningStock     bool
	MovementType     string
	Reason           string
	ReferenceType    string
	ReferenceID      string
	ReferenceNumber  string
	// ReservationRef is the reservation reference whose holds a decrement
	// consumes (see consumeReservationHolds).
	ReservationRef string
	// SerialNumbers are the units the line moves (see StockUpdateItem).
	SerialNumbers []string
	// Batches are the batch units the line moves (see StockUpdateItem).
	Batches []plugincaps.StockBatch
}

// enforceNegativeStockPolicy refuses a decrement that leaves the row's on
// hand or available stock negative when the item opted out of negative stock
// (the product, or the variant sold, has allow_negative_stock off). A sale
// that takes on-hand below zero also needs the company's "Sell below zero
// stock" setting on (the till applies the same rule). Units another session
// still holds stay protected: available may not go negative while on-hand
// itself stays up, unless the item allows negative stock.
func (s *DefaultService) enforceNegativeStockPolicy(
	ctx context.Context,
	scope tenant.ResolvedScope,
	cmd stockMutationCommand,
	onHand, available float64,
) error {
	if cmd.Delta >= 0 || (onHand >= 0 && available >= 0) {
		return nil
	}
	product, err := s.productSnapshot(ctx, cmd.ProductID)
	if err != nil {
		return err
	}
	item := snapshotName(product.Name, cmd.ProductID)
	allowed, blockedBy := product.AllowNegativeStock, "product"
	if allowed && cmd.VariantID != "" {
		variant, err := s.variantSnapshot(ctx, cmd)
		if err != nil {
			return err
		}
		item, allowed = snapshotName(variant.Name, cmd.VariantID), variant.AllowNegativeStock
		blockedBy = "variant"
	}
	if !allowed {
		return apperr.InsufficientStock(negativeStockMessage(item, blockedBy, onHand, available))
	}
	if cmd.MovementType == "sale" && onHand < 0 {
		allow, err := negativestock.CompanyAllowsSale(ctx, s.deps.CRUD, scope.TenantID, scope.CompanyID)
		if err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "inventory.stock.negative_policy_unread", "inventory.service", "negative_stock", err)
		}
		if !allow {
			return apperr.InsufficientStock(fmt.Sprintf("Not enough stock of %s: this would leave %s on hand, and this company does not sell below zero stock. "+
				"Receive or adjust stock first, or turn on Sell below zero stock in Inventory settings.",
				item, strconv.FormatFloat(onHand, 'f', -1, 64)))
		}
	}
	return nil
}

// negativeStockMessage says what a refused decrement would have left and how
// to get past it, for whichever document took the stock (a till sale, an
// invoice, an adjustment). blockedBy is the record whose allow_negative_stock
// is off: "product", or "variant" when the product allows it but the variant
// sold does not.
func negativeStockMessage(item, blockedBy string, onHand, available float64) string {
	if onHand >= 0 {
		return fmt.Sprintf("Not enough stock of %s: this would leave %s on hand, and %s are set aside for customers or other work. "+
			"Free what is set aside or receive stock first, or allow negative stock on the %s.",
			item, strconv.FormatFloat(onHand, 'f', -1, 64), strconv.FormatFloat(money.Round(onHand-available, money.MaxDecimals), 'f', -1, 64), blockedBy)
	}
	return fmt.Sprintf("Not enough stock of %s: this would leave %s on hand (%s available), and stock cannot go negative. "+
		"Receive or adjust stock first, or allow negative stock on the %s.",
		item, strconv.FormatFloat(onHand, 'f', -1, 64), strconv.FormatFloat(available, 'f', -1, 64), blockedBy)
}

// snapshotName is the item's name for a message, or its id when it has none.
func snapshotName(name, id string) string {
	if name != "" {
		return name
	}
	return id
}

// trackedStockCommands skips non-stock product movements, except goods
// receipts, which must fail because receiving posts inventory value. Unknown
// products and invalid variant choices also fail.
func (s *DefaultService) trackedStockCommands(ctx context.Context, cmds []stockMutationCommand) ([]stockMutationCommand, error) {
	out := cmds[:0:0]
	products, variants := make(map[string]struct{}, len(cmds)), make(map[string]struct{})
	for _, cmd := range cmds {
		products[cmd.ProductID] = struct{}{}
		if cmd.VariantID != "" {
			variants[cmd.VariantID] = struct{}{}
		}
	}
	snaps, err := s.catalogSnap.GetSnapshots(ctx, slices.Sorted(maps.Keys(products)), slices.Sorted(maps.Keys(variants)))
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "inventory.stock_policy.load_failed", "inventory.service", "load_product_policy", err,
		)
	}
	for _, cmd := range cmds {
		snap, err := knownProduct(snaps.Products[cmd.ProductID], cmd.ProductID)
		if err != nil {
			return nil, err
		}
		if !snap.TrackInventory {
			if cmd.MovementType == "goods_receipt" {
				return nil, apperr.Validation(fmt.Sprintf("product %s does not track inventory and cannot be received into stock", cmd.ProductID))
			}
			continue
		}
		// A void or return puts stock back on the row it left, the product's
		// own when it was sold before its variants existed
		// (requireVariantForStyles exempts them the same way).
		exempt := styleStockExemptMovements[cmd.MovementType] && cmd.ReferenceType != creditNoteStockReference
		if cmd.VariantID == "" && snap.HasVariants && !exempt {
			return nil, apperr.Validation(fmt.Sprintf("%s has variants (sizes/colours): choose the variant to sell, receive or adjust", snapshotName(snap.Name, cmd.ProductID)))
		}
		if cmd.VariantID != "" {
			if _, err := knownVariant(snaps.Variants[cmd.VariantID], cmd); err != nil {
				return nil, err
			}
		}
		out = append(out, cmd)
	}
	return out, nil
}

func (s *DefaultService) productSnapshot(ctx context.Context, productID string) (*plugincaps.ProductSnapshot, error) {
	snap, err := s.catalogSnap.GetProductSnapshot(ctx, productID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "inventory.stock_policy.load_failed", "inventory.service", "load_product_policy", err,
		)
	}
	return knownProduct(snap, productID)
}

func knownProduct(snap *plugincaps.ProductSnapshot, productID string) (*plugincaps.ProductSnapshot, error) {
	if snap == nil || !snap.Exists {
		return nil, apperr.Validation(fmt.Sprintf("product %s not found", productID))
	}
	return snap, nil
}

// variantSnapshot loads the command's variant and checks it belongs to the
// command's product.
func (s *DefaultService) variantSnapshot(ctx context.Context, cmd stockMutationCommand) (*plugincaps.VariantSnapshot, error) {
	snap, err := s.catalogSnap.GetVariantSnapshot(ctx, cmd.VariantID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "inventory.variant_stock.load_failed", "inventory.service", "load_variant", err,
		)
	}
	return knownVariant(snap, cmd)
}

func knownVariant(snap *plugincaps.VariantSnapshot, cmd stockMutationCommand) (*plugincaps.VariantSnapshot, error) {
	if snap == nil || !snap.Exists || snap.ProductID != cmd.ProductID {
		return nil, apperr.Validation(fmt.Sprintf("product variant %s not found for product %s", cmd.VariantID, cmd.ProductID))
	}
	return snap, nil
}
