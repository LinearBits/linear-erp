// Package postal writes a record's address as the one line a document prints.
package postal

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Of joins the address, city and country of a company, supplier or warehouse
// record: "12 Market Street, Cairo, Egypt". A city or country the address
// already names is not repeated.
func Of(record map[string]any) string {
	var parts []string
	for _, key := range []string{"address", "city", "state", "postal_code", "country"} {
		part := strings.TrimSpace(conv.AsString(record[key]))
		if part != "" && !named(parts, part) {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ", ")
}

func named(parts []string, part string) bool {
	for _, segment := range strings.Split(strings.Join(parts, ","), ",") {
		if strings.EqualFold(strings.TrimSpace(segment), part) {
			return true
		}
	}
	return false
}

// Delivery is where a purchase order's goods go: the address on the order
// (shipping_address), or the buyer's own.
func Delivery(order, company map[string]any) string {
	if to, ok := order["shipping_address"].(map[string]any); ok {
		name := strings.TrimSpace(conv.AsString(to["name"]))
		if line := Of(to); line != "" {
			if name != "" && !strings.HasPrefix(line, name) {
				return name + ", " + line
			}
			return line
		}
	}
	return Of(company)
}
