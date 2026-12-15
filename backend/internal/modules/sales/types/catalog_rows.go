package types

import "github.com/LinearBits/linear-erp/internal/platform/catalogrow"

// Product and ProductVariant are the catalog rows a sale reads.
type (
	Product        = catalogrow.Product
	ProductVariant = catalogrow.ProductVariant
)
