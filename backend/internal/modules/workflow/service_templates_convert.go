package workflow

import (
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	templatesvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/templates"
)

func catalogEntryFromWorkflow(entry *workflowcatalog.Entry) *templatesvc.CatalogEntry {
	if entry == nil {
		return nil
	}
	return &templatesvc.CatalogEntry{
		Key:            entry.Key,
		Title:          entry.Title,
		Description:    entry.Description,
		Representation: entry.Representation,
		InputSchema:    entry.InputSchema,
		OutputSchema:   entry.OutputSchema,
	}
}

func logicTemplateToBundle(entry *workflowcatalog.Entry, tpl *wftypes.PlatformLogicTemplate, source string) *workflowbundle.Bundle {
	return logicBundleFromResolver(templatesvc.LogicTemplateToBundle(catalogEntryFromWorkflow(entry), tpl, source))
}

func logicBundleFromResolver(b *templatesvc.LogicBundle) *workflowbundle.Bundle {
	if b == nil {
		return nil
	}
	return &workflowbundle.Bundle{
		Key:            b.Key,
		Title:          b.Title,
		Description:    b.Description,
		Representation: b.Representation,
		Status:         b.Status,
		Source:         b.Source,
		Graph:          b.Graph,
		Tables:         b.Tables,
		InputSchema:    b.InputSchema,
		OutputSchema:   b.OutputSchema,
		Provenance:     b.Provenance,
		Tags:           b.Tags,
	}
}

func resolvedBundleFromResolver(res *templatesvc.ResolvedLogicBundle) *ResolvedLogicBundle {
	if res == nil {
		return nil
	}
	return &ResolvedLogicBundle{
		Bundle:     logicBundleFromResolver(res.Bundle),
		Provenance: res.Provenance,
	}
}
