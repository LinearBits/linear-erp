package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// What reordering reads from a product: never negative.
var reorderFields = []string{"reorder_quantity", "max_stock_level", "lead_time_days"}

// fieldLabels name the fields a refusal mentions as the product form does.
var fieldLabels = map[string]string{
	"track_serial_numbers": "Serial number tracking",
	"track_batches":        "Batch tracking",
}

func labelledFields(fields []string) string {
	out := make([]string, len(fields))
	for i, f := range fields {
		if out[i] = fieldLabels[f]; out[i] == "" {
			out[i] = f
		}
	}
	return strings.Join(out, ", ")
}

// guardProductTracking refuses a save (patch, over the stored row) that makes
// a product tracked by serial number and by batch at once, or tracks one that
// keeps no stock. A row that already is so can still be saved otherwise.
func guardProductTracking(stored, patch map[string]any) error {
	next := maps.Clone(stored)
	if next == nil {
		next = map[string]any{}
	}
	maps.Copy(next, patch)
	if !tracked(next) {
		return nil
	}
	if turnsTrackingOn(stored, next) && conv.ToBool(next["track_serial_numbers"]) && conv.ToBool(next["track_batches"]) {
		return errBothTracked()
	}
	stocked := catalogrow.ProductTracksStock
	if !stocked(next) && (turnsTrackingOn(stored, next) || stocked(stored)) {
		return apperr.Validation("only goods kept in stock can be tracked by serial number or batch")
	}
	return nil
}

// guardVariantTracking is guardProductTracking for a variant, whose tracking
// adds to its product's.
func (s *DefaultService) guardVariantTracking(ctx context.Context, stored, patch map[string]any) error {
	next := maps.Clone(stored)
	if next == nil {
		next = map[string]any{}
	}
	maps.Copy(next, patch)
	movingProduct := stored != nil && patch != nil && patch["product_id"] != nil &&
		conv.AsString(next["product_id"]) != conv.AsString(stored["product_id"])
	if !tracked(next) || (!turnsTrackingOn(stored, next) && !movingProduct) {
		return nil
	}
	product, err := s.repo.Get(ctx, "Product", conv.AsString(next["product_id"]))
	if err != nil {
		return err
	}
	either := func(field string) bool { return conv.ToBool(next[field]) || conv.ToBool(product[field]) }
	if either("track_serial_numbers") && either("track_batches") {
		return errBothTracked()
	}
	if !catalogrow.ProductTracksStock(product) {
		return apperr.Validation("only goods kept in stock can be tracked by serial number or batch")
	}
	return nil
}

// guardProductChildrenTracking prevents parent product edits from creating
// mixed serial/batch conflicts or unstocked parents above tracked active variants.
func (s *DefaultService) guardProductChildrenTracking(ctx context.Context, productID string, stored, patch map[string]any) error {
	if s.repo == nil || productID == "" {
		return nil
	}
	next := maps.Clone(stored)
	if next == nil {
		next = map[string]any{}
	}
	maps.Copy(next, patch)
	nextSerial := conv.ToBool(next["track_serial_numbers"])
	nextBatch := conv.ToBool(next["track_batches"])
	nextStocked := catalogrow.ProductTracksStock(next)
	needSerialCheck := nextSerial || nextBatch
	needStockCheck := !nextStocked && (catalogrow.ProductTracksStock(stored) || turnsTrackingOn(stored, next))
	if !needSerialCheck && !needStockCheck {
		return nil
	}
	for offset := int32(0); ; offset += 200 {
		variants, _, err := s.repo.List(ctx, "ProductVariant", map[string]any{"product_id": productID, "__skip_total": true}, 200, offset)
		if err != nil {
			return err
		}
		for _, v := range variants {
			if conv.ToBool(v["archived"]) {
				continue
			}
			vSerial := conv.ToBool(v["track_serial_numbers"])
			vBatch := conv.ToBool(v["track_batches"])
			if (nextSerial && vBatch) || (nextBatch && vSerial) {
				return errBothTracked()
			}
			if needStockCheck && (vSerial || vBatch) {
				return apperr.Validation("only goods kept in stock can be tracked by serial number or batch")
			}
		}
		if len(variants) < 200 {
			break
		}
	}
	return nil
}

func errBothTracked() error {
	return apperr.Validation("track goods by serial number or by batch, not both")
}

func tracked(row map[string]any) bool {
	return conv.ToBool(row["track_serial_numbers"]) || conv.ToBool(row["track_batches"])
}

func turnsTrackingOn(stored, next map[string]any) bool {
	for _, f := range []string{"track_serial_numbers", "track_batches"} {
		if conv.ToBool(next[f]) && !conv.ToBool(stored[f]) {
			return true
		}
	}
	return false
}

// touchesTracking reports whether a patch can change what guardProductTracking
// checks.
func touchesTracking(patch map[string]any) bool {
	for _, f := range []string{"track_serial_numbers", "track_batches", "track_inventory", "product_type"} {
		if _, ok := patch[f]; ok {
			return true
		}
	}
	return false
}
