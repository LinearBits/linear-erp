// Package supply registers the Supply Chain & Inventory ERP suite modules.
package supply

import (
	_ "github.com/LinearBits/linear-erp/internal/modules/forecasting"
	_ "github.com/LinearBits/linear-erp/internal/modules/inventory"
	_ "github.com/LinearBits/linear-erp/internal/modules/purchasing"
	_ "github.com/LinearBits/linear-erp/internal/modules/receiving"
	_ "github.com/LinearBits/linear-erp/internal/modules/vendors"
)
