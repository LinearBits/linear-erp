package erp

import (
	"errors"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// runCompany is the company a step works in: the company the run executes
// under, or, for a run started by an ERP event, the event's company.
func runCompany(nc nodes.NodeContext) string {
	if company := tenant.FromContext(nc.Ctx).CompanyID; company != "" {
		return company
	}
	if env, ok := nc.Env.(nodes.Env); ok && env.ERPTrigger != nil {
		return env.ERPTrigger.CompanyID
	}
	return ""
}

// errValuationNeedsCompany fails an inventory valuation in a run that has no
// company: stock is valued per company, in its own currency and costing method.
var errValuationNeedsCompany = errors.New("inventory is valued per company, and this run has no company: run the workflow in a company to value its inventory")
