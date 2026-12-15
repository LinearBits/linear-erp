// Package automation registers the Automation & AI ERP suite modules.
package automation

import (
	_ "github.com/LinearBits/linear-erp/internal/modules/ai"
	_ "github.com/LinearBits/linear-erp/internal/modules/edge_functions"
	_ "github.com/LinearBits/linear-erp/internal/modules/templates"
	_ "github.com/LinearBits/linear-erp/internal/modules/webhooks"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow"
)
