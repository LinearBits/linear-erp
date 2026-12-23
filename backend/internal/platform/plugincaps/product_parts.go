package plugincaps

import (
	"fmt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// ProductTypeBundle is a product that keeps no stock of its own: a gift box, a
// combo, a recipe. What it is made of leaves stock when it is sold.
const ProductTypeBundle = "bundle"

// ProductPart is one component of a product: how much of it one unit takes, in
// the component's own stock unit.
type ProductPart struct {
	ProductID string
	VariantID string
	Name      string
	Quantity  float64
	Tracking  TrackingFlags
	// Unusable says why the component cannot be taken from stock ("is
	// archived"), or is empty.
	Unusable string
}

// ProductParts is what one product (or one of its variants) is made of.
type ProductParts struct {
	Name string
	// Bundle products are made as they are sold; any other product with parts
	// is made ahead, by an assembly.
	Bundle bool
	// Unit is the product's unit of measure ("kg"), often empty.
	Unit  string
	Parts []ProductPart
}

// MadeAheadItem is a product kept in stock, or one of its variants, that has a
// list of parts.
type MadeAheadItem struct {
	ProductID string
	VariantID string
	Name      string
	Unit      string
}

// ProductPartLists are the lists of parts of several products. A product's
// own list has no VariantID; a variant is there when it has a list of its own.
type ProductPartLists map[TrackingKey]ProductParts

// Of is what the product, or its variant, is made of: the variant's own list,
// else its product's.
func (l ProductPartLists) Of(productID, variantID string) (ProductParts, bool) {
	if own, ok := l[TrackingKey{ProductID: productID, VariantID: variantID}]; ok {
		return own, true
	}
	parts, ok := l[TrackingKey{ProductID: productID}]
	return parts, ok
}

// CheckBundle refuses to sell a bundle whose components cannot leave stock.
func (p ProductParts) CheckBundle() error {
	if len(p.Parts) == 0 {
		return bundleProblem(p.Name + " has no parts yet: add what it is made of on the product before selling it")
	}
	for _, part := range p.Parts {
		switch {
		case part.Unusable != "":
			return bundleProblem(fmt.Sprintf("%s cannot be sold: its part %s %s", p.Name, part.Name, part.Unusable))
		case part.Tracking.Serial:
			return bundleProblem(fmt.Sprintf("%s cannot be sold: its part %s is tracked by serial number, and a bundle cannot say which one it takes", p.Name, part.Name))
		}
	}
	return nil
}

func bundleProblem(message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"reason": "bundle_incomplete"})
}
