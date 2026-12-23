package catalogrow

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// PackageTier is a quantity threshold with its package price: from
// UnitsPerPackage units on, a line is priced at PackagePrice/UnitsPerPackage
// a unit (weight-tier pricing, as the POS terminal shows it).
type PackageTier struct {
	Name            string
	UnitsPerPackage float64
	PackagePrice    float64
}

// UnitPrice is the tier's price of one unit.
func (t PackageTier) UnitPrice() float64 {
	return t.PackagePrice / t.UnitsPerPackage
}

// packageQtyEpsilon absorbs scale noise (9.998 kg meets a 10 kg tier).
const packageQtyEpsilon = 0.01

// PackageTiers are the sellable package tiers of a product, and of the
// variant sold when there is one: the packaging's own package when it sells
// by package, its additional packages (the variant's additional_packages
// column when it has rows, else the packaging's list) and its inner packages.
// The POS terminal mirrors this in collectPackageTiers
// (resolvePackageTierForQuantity.ts).
func PackageTiers(product *Product, variant *ProductVariant) []PackageTier {
	var tiers []PackageTier
	if product != nil {
		tiers = appendPackagingTiers(tiers, product.Packaging, nil)
	}
	if variant != nil {
		tiers = appendPackagingTiers(tiers, variant.Packaging, variant.AdditionalPackages)
	}
	return tiers
}

// BestPackageTier is the tier with the highest threshold qty meets, or nil.
func BestPackageTier(tiers []PackageTier, qty float64) *PackageTier {
	if qty <= 0 {
		return nil
	}
	met := make([]PackageTier, 0, len(tiers))
	for _, t := range tiers {
		if qty+packageQtyEpsilon >= t.UnitsPerPackage {
			met = append(met, t)
		}
	}
	if len(met) == 0 {
		return nil
	}
	sort.SliceStable(met, func(i, j int) bool { return met[i].UnitsPerPackage > met[j].UnitsPerPackage })
	return &met[0]
}

func appendPackagingTiers(tiers []PackageTier, rawPackaging, additional json.RawMessage) []PackageTier {
	var packaging map[string]any
	if len(rawPackaging) > 0 {
		_ = json.Unmarshal(rawPackaging, &packaging)
	}
	if conv.ToBool(packaging["sell_by_package"]) {
		tiers = appendTier(tiers, packaging)
	}
	extra := tierRows(additional)
	if len(extra) == 0 {
		extra = tierRows(packaging["additional_packages"])
	}
	for _, row := range extra {
		tiers = appendTier(tiers, row)
	}
	for _, row := range tierRows(packaging["inner_packages"]) {
		tiers = appendTier(tiers, row)
	}
	return tiers
}

func appendTier(tiers []PackageTier, row map[string]any) []PackageTier {
	name := strings.TrimSpace(conv.AsString(conv.FirstNonNil(row["package_name"], row["name"])))
	if name == "" {
		name = "Package"
	}
	units := conv.ToFloat64(row["units_per_package"])
	price := conv.ToFloat64(conv.FirstNonNil(row["package_price"], row["price"]))
	if units <= 0 || price <= 0 {
		return tiers
	}
	return append(tiers, PackageTier{Name: name, UnitsPerPackage: units, PackagePrice: price})
}

// tierRows reads a list of tier objects, stored as JSON or already decoded.
func tierRows(raw any) []map[string]any {
	switch v := raw.(type) {
	case nil:
		return nil
	case json.RawMessage:
		var rows []map[string]any
		if len(v) > 0 && json.Unmarshal(v, &rows) == nil {
			return rows
		}
		return nil
	case string:
		return tierRows(json.RawMessage(v))
	case []byte:
		return tierRows(json.RawMessage(v))
	case []map[string]any:
		return v
	case []any:
		rows := make([]map[string]any, 0, len(v))
		for _, item := range v {
			if row, ok := item.(map[string]any); ok {
				rows = append(rows, row)
			}
		}
		return rows
	}
	return nil
}
