package templates

import (
	"encoding/json"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// Service resolves three-tier templates and materializes copy-on-write overrides.
type Service struct {
	repo     Repository
	revs     *coderevision.Store
	overlay  RevisionOverlay
	hooks    Hooks
	notFound error
}

// NewService wires template resolution and COW orchestration.
func NewService(repo Repository, revs *coderevision.Store, overlay RevisionOverlay, hooks Hooks, notFound error) *Service {
	return &Service{repo: repo, revs: revs, overlay: overlay, hooks: hooks, notFound: notFound}
}

func (s *Service) catalogEntry(logicKey string) *CatalogEntry {
	if s.hooks.CatalogEntryByKey == nil {
		return nil
	}
	return s.hooks.CatalogEntryByKey(logicKey)
}

func logicTemplateToBundle(entry *CatalogEntry, tpl *wftypes.PlatformLogicTemplate, source string) *LogicBundle {
	bundle := &LogicBundle{
		Key:            entry.Key,
		Title:          entry.Title,
		Description:    entry.Description,
		Representation: entry.Representation,
		Status:         tpl.Status,
		Source:         source,
		InputSchema:    entry.InputSchema,
		OutputSchema:   entry.OutputSchema,
	}
	if tpl.Name != "" {
		bundle.Title = tpl.Name
	}
	if tpl.Description != "" {
		bundle.Description = tpl.Description
	}
	if tpl.Representation != "" {
		bundle.Representation = tpl.Representation
	}
	if len(tpl.InputSchema) > 0 {
		bundle.InputSchema = tpl.InputSchema
	}
	if len(tpl.OutputSchema) > 0 {
		bundle.OutputSchema = tpl.OutputSchema
	}
	if len(tpl.TableContent) > 0 && string(tpl.TableContent) != "{}" {
		bundle.Tables = []decisiontable.DecisionTable{{
			ID:          "platform-default",
			LogicKey:    entry.Key,
			Name:        tpl.Name,
			Description: tpl.Description,
			Content:     tpl.TableContent,
			DraftStatus: "published",
		}}
	}
	if len(tpl.GraphData) > 0 && string(tpl.GraphData) != "{}" {
		var g wftypes.WorkflowGraph
		if err := json.Unmarshal(tpl.GraphData, &g); err == nil {
			bundle.Graph = g
		}
	}
	return bundle
}

// LogicTemplateToBundle maps a platform logic template row into a logic bundle.
func LogicTemplateToBundle(entry *CatalogEntry, tpl *wftypes.PlatformLogicTemplate, source string) *LogicBundle {
	return logicTemplateToBundle(entry, tpl, source)
}

func tenantLogicTemplateToBundle(entry *CatalogEntry, tpl *wftypes.TenantLogicTemplate) *LogicBundle {
	pt := &wftypes.PlatformLogicTemplate{
		ID:             tpl.ID,
		LogicKey:       tpl.LogicKey,
		VariantKey:     tpl.VariantKey,
		Name:           tpl.Name,
		Description:    tpl.Description,
		Tags:           tpl.Tags,
		Representation: tpl.Representation,
		TableContent:   tpl.TableContent,
		GraphData:      tpl.GraphData,
		InputSchema:    tpl.InputSchema,
		OutputSchema:   tpl.OutputSchema,
		Version:        tpl.Version,
		Status:         tpl.Status,
	}
	b := logicTemplateToBundle(entry, pt, logicSourceTenant)
	b.Tables = renameSyntheticTableID(b.Tables, "tenant-default")
	return b
}

func renameSyntheticTableID(tables []decisiontable.DecisionTable, id string) []decisiontable.DecisionTable {
	if len(tables) == 0 {
		return tables
	}
	out := make([]decisiontable.DecisionTable, len(tables))
	copy(out, tables)
	if out[0].ID == "platform-default" {
		out[0].ID = id
	}
	return out
}

// ResolveLogicBundle resolves company → tenant → platform logic bundle with provenance.
