// Package commerce registers the Commerce & POS ERP suite modules.
package commerce

import (
	_ "github.com/LinearBits/linear-erp/internal/modules/b2b"
	_ "github.com/LinearBits/linear-erp/internal/modules/catalog"
	_ "github.com/LinearBits/linear-erp/internal/modules/giftcards"
	_ "github.com/LinearBits/linear-erp/internal/modules/loyalty"
	_ "github.com/LinearBits/linear-erp/internal/modules/pos"
	_ "github.com/LinearBits/linear-erp/internal/modules/pos_session"
	_ "github.com/LinearBits/linear-erp/internal/modules/promotions"
	_ "github.com/LinearBits/linear-erp/internal/modules/returns"
	_ "github.com/LinearBits/linear-erp/internal/modules/rma"
	_ "github.com/LinearBits/linear-erp/internal/modules/sales"
)
