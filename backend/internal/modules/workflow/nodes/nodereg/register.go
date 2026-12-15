// Package nodereg is the single registration list for workflow node categories.
// Workflow startup calls RegisterAll instead of blank-importing each category.
package nodereg

import (
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/ai"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/email"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/fetch"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/flowcontrol"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/loyalty"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/pricing"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/promotions"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/scheduled"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/slack"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/tax"
)

// RegisterAll loads every node category. Importing this package runs each
// category init, which registers its nodes on the default registry.
func RegisterAll() {}
