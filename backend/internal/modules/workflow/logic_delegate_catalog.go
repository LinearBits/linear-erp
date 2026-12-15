package workflow

import (
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
)

// LogicCatalog returns the full logic catalog (primary + extended keys).
func LogicCatalog() []workflowcatalog.Entry {
	return workflowcatalog.LogicCatalog()
}

// LogicCatalogEntryByKey returns a catalog entry or nil.
func LogicCatalogEntryByKey(key string) *workflowcatalog.Entry {
	return workflowcatalog.EntryByKey(key)
}
