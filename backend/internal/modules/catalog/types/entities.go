package types

import "github.com/LinearBits/linear-erp/internal/platform/catalogrow"

// Product is a products row (shared with the modules that read products
// without importing the catalog).
type Product = catalogrow.Product
