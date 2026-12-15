package workflow

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

//go:embed logic_templates/*.jdm.json logic_templates/*.graph.json
var logicTemplateFS embed.FS

type logicTemplateVariant struct {
	id          string
	logicKey    string
	name        string
	description string
	tags        []string
	tableFile   string
	tableName   string
	graphFile   string
}

// logicTemplateVariants is generated in logic_template_variants.gen.go.

func tenantTierLogicTemplateID(id string) string {
	return "tenant-tier:" + id
}

// newLogicTemplate starts a catalog entry for a logic key with the module the
// key belongs to. Entries are installable unless the caller says otherwise.
func newLogicTemplate(id, logicKey, source string) workflowbundle.Template {
	module := "logic"
	if entry := LogicCatalogEntryByKey(logicKey); entry != nil {
		module = entry.Module
	}
	return workflowbundle.Template{ID: id, LogicKey: logicKey, Module: module, Source: source, Installable: true}
}

// templateHasGraph reports stored graph JSON with at least one node.
func templateHasGraph(raw json.RawMessage) bool {
	var graph struct {
		Nodes []json.RawMessage `json:"nodes"`
	}
	return json.Unmarshal(raw, &graph) == nil && len(graph.Nodes) > 0
}

// templateHasTable reports stored table JSON that is a non-empty document.
func templateHasTable(raw json.RawMessage) bool {
	var table map[string]json.RawMessage
	return json.Unmarshal(raw, &table) == nil && len(table) > 0
}

// ListLogicTemplates lists every starting point a company can see for its
// rules: platform defaults and variants, the tenant's own defaults, the
// company's saved templates.
func (s *Service) ListLogicTemplates(ctx context.Context) ([]workflowbundle.Template, error) {
	out, err := s.platformLogicTemplates(ctx)
	if err != nil {
		return nil, err
	}
	tenantTier, err := s.tenantTierLogicTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out = append(out, tenantTier...)
	out = append(out, embeddedLogicVariants(out)...)
	saved, err := s.savedLogicTemplates(ctx)
	if err != nil {
		return nil, err
	}
	return append(out, saved...), nil
}

func (s *Service) platformLogicTemplates(ctx context.Context) ([]workflowbundle.Template, error) {
	records, err := s.repo.ListPlatformLogicTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]workflowbundle.Template, 0, len(records))
	for _, rec := range records {
		// A template its operator has not published is not offered to tenants.
		if !platformTemplateOffered(rec.Status) {
			continue
		}
		id, source := "platform:"+rec.ID, logicTemplateSourcePlatform
		if rec.VariantKey != "" {
			id, source = rec.VariantKey, logicTemplateSourceVariant
		} else if rec.ID == "" {
			id = platformLogicTemplateID(rec.LogicKey)
		}
		tpl := newLogicTemplate(id, rec.LogicKey, source)
		tpl.Name = rec.Name
		tpl.Description = rec.Description
		tpl.Tags = append([]string{source}, rec.Tags...)
		tpl.HasGraph = templateHasGraph(rec.GraphData)
		tpl.HasTable = templateHasTable(rec.TableContent)
		out = append(out, tpl)
	}
	return out, nil
}

// tenantTierLogicTemplates lists the tenant's own defaults. They apply to
// every company without an override, so they are shown but not installable.
func (s *Service) tenantTierLogicTemplates(ctx context.Context) ([]workflowbundle.Template, error) {
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		return nil, nil
	}
	records, err := s.repo.ListTenantLogicTemplates(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]workflowbundle.Template, 0, len(records))
	for _, rec := range records {
		tpl := newLogicTemplate(tenantTierLogicTemplateID(rec.ID), rec.LogicKey, logicTemplateSourceTenant)
		tpl.Name = rec.Name
		tpl.Description = rec.Description
		tpl.Tags = append([]string{"tenant", "default"}, rec.Tags...)
		tpl.HasGraph = templateHasGraph(rec.GraphData)
		tpl.HasTable = templateHasTable(rec.TableContent)
		tpl.Installable = false
		out = append(out, tpl)
	}
	return out, nil
}

// embeddedLogicVariants lists the built-in variants that the database does
// not already list under the same id.
func embeddedLogicVariants(listed []workflowbundle.Template) []workflowbundle.Template {
	seen := make(map[string]bool, len(listed))
	for _, tpl := range listed {
		seen[tpl.ID] = true
	}
	var out []workflowbundle.Template
	for _, variant := range logicTemplateVariants {
		if seen[variant.id] {
			continue
		}
		tpl := newLogicTemplate(variant.id, variant.logicKey, logicTemplateSourceVariant)
		tpl.Name = variant.name
		tpl.Description = variant.description
		tpl.Tags = variant.tags
		tpl.HasGraph = variant.graphFile != ""
		tpl.HasTable = variant.tableFile != ""
		out = append(out, tpl)
	}
	return out
}

// savedLogicTemplates lists the templates the company saved from its own rules.
func (s *Service) savedLogicTemplates(ctx context.Context) ([]workflowbundle.Template, error) {
	records, err := s.repo.ListLogicBundleTemplates(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]workflowbundle.Template, 0, len(records))
	for _, rec := range records {
		var export workflowbundle.Export
		if err := json.Unmarshal(rec.Content, &export); err != nil {
			// One unreadable template must not hide the rest of the catalog.
			logging.LogInfraFailure(ctx, "workflow.logic.templates.saved_template_unreadable",
				"workflow.Service.savedLogicTemplates", "decode", fmt.Errorf("saved logic template %s: %w", rec.ID, err))
			continue
		}
		tpl := newLogicTemplate(tenantLogicTemplateID(rec.ID), rec.LogicKey, logicTemplateSourceTenant)
		tpl.Name = rec.Name
		tpl.Description = rec.Description
		tpl.Tags = append([]string{"tenant", "shared"}, rec.Tags...)
		tpl.HasGraph = len(export.Graph.Nodes) > 0
		tpl.HasTable = len(export.Tables) > 0
		out = append(out, tpl)
	}
	return out, nil
}

// platformTemplateOffered reports whether a platform template with this row
// status is one tenants may see and install: a published one. A row an
// operator keeps as a draft, or archived, is the operator's only.
func platformTemplateOffered(status string) bool {
	status = strings.ToLower(strings.TrimSpace(status))
	return status == "" || status == "published"
}
