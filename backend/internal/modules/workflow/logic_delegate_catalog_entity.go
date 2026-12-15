package workflow

import (
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func DefaultEntityTypesForLogicKey(logicKey string) []string {
	return workflowcatalog.DefaultEntityTypesForKey(logicKey)
}

func EntityTagsFromTypes(entityTypes []string) []string {
	return workflowcatalog.EntityTagsFromTypes(entityTypes)
}

func EntityTypesFromTags(tags []string) []string {
	return workflowcatalog.EntityTypesFromTags(tags)
}

func MergeLogicEntityTags(existing []string, entityTypes []string) []string {
	return workflowcatalog.MergeEntityTags(existing, entityTypes)
}

func ApplyDefaultEntityTags(graph *wftypes.WorkflowGraph, logicKey string) {
	workflowcatalog.ApplyDefaultEntityTags(graph, logicKey)
}

func filterCatalogByEntityType(entries []workflowcatalog.Entry, entityType string) []workflowcatalog.Entry {
	return workflowcatalog.FilterByEntityType(entries, entityType)
}
