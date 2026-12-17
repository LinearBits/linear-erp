package workflow

import (
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
)

// LogicCatalog returns the full logic catalog (primary + extended keys).
func LogicCatalog() []workflowcatalog.Entry {
	return workflowcatalog.LogicCatalog()
}

// LogicCatalogEntryByKey returns a built-in catalog entry or nil.
func LogicCatalogEntryByKey(key string) *workflowcatalog.Entry {
	return workflowcatalog.EntryByKey(key)
}

// LogicCatalogOrCustomEntry returns a built-in catalog entry or a synthetic
// entry for a valid custom.<slug> standalone decision table key.
func LogicCatalogOrCustomEntry(key string) *workflowcatalog.Entry {
	return workflowcatalog.EntryOrCustomByKey(key)
}

// IsCustomLogicKey reports whether key names a standalone company custom table.
func IsCustomLogicKey(key string) bool {
	return workflowcatalog.IsCustomLogicKey(key)
}
