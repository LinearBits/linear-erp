package nodes

import "slices"

// The Category* constants name the palette family a node belongs to. They are
// stable keys, not display text: the studio translates them. A node declares
// exactly one; its Tags stay free-form search keywords.
const (
	CategoryTrigger     = "trigger"
	CategoryLogic       = "logic"
	CategoryFlow        = "flow"
	CategoryERP         = "erp"
	CategoryIntegration = "integration"
)

// categories lists every valid category in the order the palette shows them.
var categories = []string{
	CategoryTrigger, CategoryLogic, CategoryFlow, CategoryERP, CategoryIntegration,
}

// Categories returns every valid node category in palette order.
func Categories() []string {
	return slices.Clone(categories)
}
