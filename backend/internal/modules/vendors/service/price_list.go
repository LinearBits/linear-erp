package service

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const vendorItemEntity = "VendorItem"

// ConfigureItem puts the price checks on the VendorItem entity.
func (s *Service) ConfigureItem(cfg *crud.EntityConfig) {
	cfg.NormalizeCreate = s.normalizeItemCreate
	cfg.NormalizeUpdate = s.normalizeItemUpdate
	cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error { return s.checkItem(ctx, "", data) }
	cfg.BeforeUpdate = s.checkItem
}

// normalizeItemCreate validates a new price on a supplier's list. One without
// a currency is in the supplier's.
func (s *Service) normalizeItemCreate(ctx context.Context, data map[string]any) error {
	if strings.TrimSpace(conv.AsString(data["currency"])) == "" {
		currency, err := s.supplierCurrency(ctx, conv.AsString(data["vendor_id"]))
		if err != nil {
			return err
		}
		data["currency"] = currency
	}
	if data["min_quantity"] == nil {
		data["min_quantity"] = 0.0
	}
	if err := s.packItem(ctx, data, nil); err != nil {
		return err
	}
	return normalizeItem(ctx, data)
}

// normalizeItemUpdate validates a change of a price. The pack it is for keeps
// its size until another pack is chosen.
func (s *Service) normalizeItemUpdate(ctx context.Context, id string, patch map[string]any) error {
	_, unit := patch[packs.FieldUnit]
	_, size := patch[packs.FieldSize]
	if unit || size {
		stored, err := s.deps.CRUD.Get(ctx, vendorItemEntity, id)
		if err != nil {
			return err
		}
		if err := s.packItem(ctx, patch, stored); err != nil {
			return err
		}
	}
	return normalizeItem(ctx, patch)
}

// packItem settles the pack a price is for: no pack prices one of the
// product's own unit. A size that is sent is the supplier's own; without one
// it is the product's pack of that name.
func (s *Service) packItem(ctx context.Context, data, stored map[string]any) error {
	field := func(name string) any {
		if value, sent := data[name]; sent || stored == nil {
			return value
		}
		return stored[name]
	}
	unit := strings.TrimSpace(conv.AsString(field(packs.FieldUnit)))
	if unit == "" {
		data[packs.FieldUnit], data[packs.FieldSize] = nil, nil
		return nil
	}
	pack := packs.Packs{Unit: unit, Quantity: 1}
	size := data[packs.FieldSize]
	if size == nil && stored != nil && strings.EqualFold(unit, conv.AsString(stored[packs.FieldUnit])) {
		size = stored[packs.FieldSize]
	}
	if size != nil && size != "" {
		pack.Size = conv.ToFloat64(size)
		if pack.Size <= 0 {
			return apperr.Validation("say how many units one " + unit + " holds").WithDetails(map[string]any{"field": packs.FieldSize})
		}
	}
	pack, err := itemunits.Resolve(ctx, s.deps.CRUD, itemunits.Item{
		ProductID: conv.AsString(field("product_id")), VariantID: conv.AsString(field("product_variant_id")),
	}, pack)
	if err != nil {
		return err
	}
	data[packs.FieldUnit], data[packs.FieldSize] = pack.Unit, pack.Size
	return nil
}

// normalizeItem validates the fields sent for a price.
func normalizeItem(_ context.Context, data map[string]any) error {
	for _, field := range []string{"product_variant_id", "supplier_sku", "notes"} {
		entityplugin.NormalizeNullableString(data, field)
	}
	for _, f := range []struct{ field, label string }{{"unit_price", "the price"}, {"min_quantity", "the quantity it starts at"}} {
		value, sent := data[f.field]
		if !sent {
			continue
		}
		number, ok := conv.AsFloat64(value)
		if !ok || number < 0 || !validate.NumericFitsScale(number, 10, 4) {
			return apperr.Validation(f.label + " must be zero or more, with at most four decimal places").
				WithDetails(map[string]any{"field": f.field})
		}
		data[f.field] = number
	}
	if value, sent := data["lead_time_days"]; sent && !entityplugin.IsBlank(value) {
		days, ok := conv.AsFloat64(value)
		if !ok || days < 0 || days != math.Trunc(days) || days > 3650 {
			return apperr.Validation("the lead time must be a whole number of days").
				WithDetails(map[string]any{"field": "lead_time_days"})
		}
		data["lead_time_days"] = int64(days)
	} else if sent {
		data["lead_time_days"] = nil
	}
	if err := entityplugin.NormalizeDatePeriod(data, "valid_from", "valid_to"); err != nil {
		return err
	}
	return entityplugin.NormalizeCurrency(data, false)
}

// checkItem validates a whole price before it is saved: its supplier, product
// and variant are the company's, its dates run forward, and no other price of
// the item for the same unit starts on the same day at the same quantity.
func (s *Service) checkItem(ctx context.Context, id string, data map[string]any) error {
	if err := entityplugin.NormalizeDatePeriod(data, "valid_from", "valid_to"); err != nil {
		return err
	}
	vendorID, productID := conv.AsString(data["vendor_id"]), conv.AsString(data["product_id"])
	if _, err := s.GetVendor(ctx, vendorID); err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("the supplier of the price was not found")
		}
		return err
	}
	product, err := s.deps.CRUD.Get(ctx, "Product", productID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if product == nil {
		return apperr.Validation("the product of the price was not found")
	}
	variantID := conv.AsString(data["product_variant_id"])
	if variantID != "" {
		variant, err := s.deps.CRUD.Get(ctx, "ProductVariant", variantID)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if variant == nil || conv.AsString(variant["product_id"]) != productID {
			return apperr.Validation("choose a variant of this product, or leave it empty for all of them").
				WithDetails(map[string]any{"field": "product_variant_id"})
		}
	}
	rows, err := s.priceRows(ctx, []string{vendorID}, []string{productID})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if conv.AsString(row["id"]) != id && conv.AsString(row["id"]) != conv.AsString(data["id"]) &&
			conv.AsString(row["product_variant_id"]) == variantID &&
			conv.AsString(row["currency"]) == conv.AsString(data["currency"]) &&
			strings.EqualFold(conv.AsString(row[packs.FieldUnit]), conv.AsString(data[packs.FieldUnit])) &&
			conv.ToFloat64(row["min_quantity"]) == conv.ToFloat64(data["min_quantity"]) &&
			dayText(row["valid_from"]) == dayText(data["valid_from"]) {
			return apperr.Conflict("this supplier already has a price for this item from the same quantity and date; change that one, or give this one another start date")
		}
	}
	return nil
}

func (s *Service) supplierCurrency(ctx context.Context, vendorID string) (string, error) {
	if vendorID = strings.TrimSpace(vendorID); vendorID != "" {
		vendor, err := s.deps.CRUD.Get(ctx, "Vendor", vendorID)
		if err != nil && !apperr.IsNotFound(err) {
			return "", err
		}
		if currency := strings.TrimSpace(conv.AsString(vendor["currency"])); currency != "" {
			return currency, nil
		}
	}
	return plugincaps.CompanyCurrency(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
}

// priceRows reads every price the suppliers list for the products.
func (s *Service) priceRows(ctx context.Context, vendorIDs, productIDs []string) ([]map[string]any, error) {
	// A filter takes no more values than this either.
	const pageSize int32 = 500
	var out []map[string]any
	for vendors := range slices.Chunk(vendorIDs, int(pageSize)) {
		for products := range slices.Chunk(productIDs, int(pageSize)) {
			for offset := int32(0); ; offset += pageSize {
				page, err := s.deps.CRUD.ListData(ctx, vendorItemEntity, map[string]any{
					"vendor_id":  map[string]any{"$in": vendors},
					"product_id": map[string]any{"$in": products},
				}, pageSize, offset)
				if err != nil {
					return nil, err
				}
				out = append(out, page...)
				if int32(len(page)) < pageSize {
					break
				}
			}
		}
	}
	return out, nil
}
