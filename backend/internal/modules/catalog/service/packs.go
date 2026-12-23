package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
)

const maxItemUnits = 500

// ItemUnitsRequest names the items whose units a form offers.
type ItemUnitsRequest struct {
	Items []itemunits.Item `json:"items"`
}

// ItemUnitsResponse has the units of each item asked about, in order, without
// the ones that are not in the catalog.
type ItemUnitsResponse struct {
	Items []itemunits.Units `json:"items"`
}

// GetItemUnits lists the units products can be entered in: their own, their
// packs, and other units of measure of the same kind.
func (s *DefaultService) GetItemUnits(ctx context.Context, req ItemUnitsRequest) (*ItemUnitsResponse, error) {
	if len(req.Items) > maxItemUnits {
		return nil, apperr.Validation("ask for the units of at most 500 items at a time")
	}
	loaded, err := itemunits.Load(ctx, s.repo, req.Items)
	if err != nil {
		return nil, err
	}
	out := &ItemUnitsResponse{Items: make([]itemunits.Units, 0, len(req.Items))}
	for _, item := range req.Items {
		if units, ok := loaded[item]; ok {
			out.Items = append(out.Items, units)
		}
	}
	return out, nil
}

// guardPacks checks the packs a product or variant save carries: a named pack
// holds some units, is listed once, and is not sold for less than nothing.
func guardPacks(data map[string]any) error {
	seen := map[string]bool{}
	for _, row := range catalogrow.PackRows(data) {
		name := strings.TrimSpace(conv.AsString(conv.FirstNonNil(row["package_name"], row["name"])))
		if name == "" {
			continue
		}
		if units, ok := conv.AsFloat64(row["units_per_package"]); !ok || units <= 0 {
			return apperr.Validation("say how many units one " + name + " holds").WithDetails(map[string]any{"field": "packaging"})
		}
		if raw := conv.FirstNonNil(row["package_price"], row["price"]); raw != nil && raw != "" {
			if price, ok := conv.AsFloat64(raw); !ok || price < 0 {
				return apperr.Validation("the price of one " + name + " must be zero or more").WithDetails(map[string]any{"field": "packaging"})
			}
		}
		key := strings.ToLower(name)
		if seen[key] {
			return apperr.Validation(name + " is listed twice; give each pack its own name").WithDetails(map[string]any{"field": "packaging"})
		}
		seen[key] = true
	}
	return nil
}

// scannedPack is the pack of row whose barcode was scanned, if it was a pack.
func scannedPack(product, variant map[string]any, code string) *catalogrow.Pack {
	for _, pack := range catalogrow.Packs(product, variant) {
		if pack.Barcode != "" && pack.Barcode == code {
			return &pack
		}
	}
	return nil
}
