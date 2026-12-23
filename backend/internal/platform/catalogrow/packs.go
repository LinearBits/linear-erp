package catalogrow

import (
	"encoding/json"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Pack is a size a product is bought, counted or sold in: Units of the
// product's own unit. A pack without a price is one the product is not sold
// by at a price of its own (PackageTiers are those that are).
type Pack struct {
	Name    string
	Units   float64
	Barcode string
	Price   float64
}

// Packs are the packs a product comes in, and those of the variant when there
// is one, the variant's own first: the same rows PackageTiers prices by,
// whether or not they have a price. A name listed twice is the first.
func Packs(product, variant map[string]any) []Pack {
	var out []Pack
	seen := map[string]bool{}
	add := func(row map[string]any) {
		name := strings.TrimSpace(conv.AsString(conv.FirstNonNil(row["package_name"], row["name"])))
		units := conv.ToFloat64(row["units_per_package"])
		key := strings.ToLower(name)
		if name == "" || units <= 0 || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Pack{
			Name: name, Units: units,
			Barcode: strings.TrimSpace(conv.AsString(conv.FirstNonNil(row["package_barcode"], row["barcode"]))),
			Price:   max(conv.ToFloat64(conv.FirstNonNil(row["package_price"], row["price"])), 0),
		})
	}
	for _, row := range []map[string]any{variant, product} {
		if row == nil {
			continue
		}
		packaging := PackagingObject(row["packaging"])
		add(packaging)
		for _, list := range []any{row["additional_packages"], packaging["additional_packages"], packaging["inner_packages"]} {
			for _, pack := range tierRows(list) {
				add(pack)
			}
		}
	}
	return out
}

// PackagingObject reads a packaging column, stored as JSON or already decoded.
func PackagingObject(raw any) map[string]any {
	switch v := raw.(type) {
	case map[string]any:
		return v
	case json.RawMessage:
		return decodePackaging(v)
	case []byte:
		return decodePackaging(v)
	case string:
		return decodePackaging([]byte(v))
	}
	return nil
}

func decodePackaging(raw []byte) map[string]any {
	var packaging map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &packaging)
	}
	return packaging
}

// PackRows are the pack lists a product or variant write carries, by the
// field they are in, so a save can check them.
func PackRows(data map[string]any) []map[string]any {
	packaging := PackagingObject(data["packaging"])
	rows := tierRows(data["additional_packages"])
	rows = append(rows, tierRows(packaging["additional_packages"])...)
	return append(rows, tierRows(packaging["inner_packages"])...)
}
