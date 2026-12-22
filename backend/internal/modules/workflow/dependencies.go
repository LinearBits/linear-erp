package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// LifecycleRef identifies an entity lifecycle verb referenced by a step.
type LifecycleRef struct {
	EntityType string `json:"entityType"`
	Action     string `json:"action"`
	NodeID     string `json:"nodeId,omitempty"`
}

// EventRef identifies an ERP event trigger configured on a step.
type EventRef struct {
	EventName  string `json:"eventName"`
	EntityType string `json:"entityType,omitempty"`
	NodeID     string `json:"nodeId,omitempty"`
}

// DependencyRef identifies a single referenced asset and the step using it.
type DependencyRef struct {
	Key    string `json:"key"`
	NodeID string `json:"nodeId,omitempty"`
}

// GraphDependencies lists every module, entity, lifecycle, event, rule,
// decision table, and edge function a workflow graph depends on.
type GraphDependencies struct {
	Rules          []DependencyRef `json:"rules"`
	DecisionTables []DependencyRef `json:"decisionTables"`
	EdgeFunctions  []DependencyRef `json:"edgeFunctions"`
	Entities       []DependencyRef `json:"entities"`
	Lifecycles     []LifecycleRef  `json:"lifecycles"`
	Events         []EventRef      `json:"events"`
	Modules        []string        `json:"modules"`
}

// DependentWorkflow reports a workflow that references a rule, decision table,
// edge function, entity, or module.
type DependentWorkflow struct {
	WorkflowID   string   `json:"workflowId"`
	Name         string   `json:"name"`
	Enabled      bool     `json:"enabled"`
	DraftStatus  string   `json:"draftStatus"`
	InPublished  bool     `json:"inPublished"`
	InDraft      bool     `json:"inDraft"`
	NodeIDs      []string `json:"nodeIds"`
	MatchedAs    string   `json:"matchedAs"` // e.g. rule, decision_table, edge_function, entity, lifecycle, event, module
	MatchedValue string   `json:"matchedValue"`
}

// DependencyImpact answers "Where is this used?" across workflows and, for
// built-in rules, the ERP modules/entities that invoke the rule directly.
type DependencyImpact struct {
	Kind      string              `json:"kind"`
	ID        string              `json:"id"`
	Workflows []DependentWorkflow `json:"workflows"`
	Entities  []string            `json:"entities,omitempty"`
	Module    string              `json:"module,omitempty"`
}

func nodeInputString(n wftypes.Node, name string) string {
	for _, p := range n.Inputs {
		if p.Name == name {
			return strings.TrimSpace(nodes.CoerceString(p.Value))
		}
	}
	if n.Metadata != nil {
		if v := strings.TrimSpace(n.Metadata[name]); v != "" {
			return v
		}
	}
	return ""
}

func isTemplateText(s string) bool {
	return strings.Contains(s, "{{") && strings.Contains(s, "}}")
}

// ExtractGraphDependencies inspects a workflow's nodes and returns its sorted,
// deduplicated dependencies across modules, entities, lifecycles, events,
// business rules, decision tables, and edge functions.
func ExtractGraphDependencies(nodeList []wftypes.Node) GraphDependencies {
	deps := GraphDependencies{
		Rules:          []DependencyRef{},
		DecisionTables: []DependencyRef{},
		EdgeFunctions:  []DependencyRef{},
		Entities:       []DependencyRef{},
		Lifecycles:     []LifecycleRef{},
		Events:         []EventRef{},
		Modules:        []string{},
	}
	entityModule := entityModuleMap()
	moduleSet := make(map[string]bool)
	addModule := func(mod string) {
		mod = strings.TrimSpace(mod)
		if mod != "" {
			moduleSet[mod] = true
		}
	}

	for _, n := range nodeList {
		switch n.Type {
		case "business-rule":
			key := nodeInputString(n, "ruleKey")
			if key != "" && !isTemplateText(key) {
				deps.Rules = append(deps.Rules, DependencyRef{Key: key, NodeID: n.ID})
				if entry := workflowcatalog.EntryOrCustomByKey(key); entry != nil && entry.Module != "" && entry.Module != workflowcatalog.CustomLogicModule && entry.Module != "system" {
					addModule(entry.Module)
				}
			}
		case "decision-table":
			tableID := nodeInputString(n, "tableId")
			if tableID != "" && !isTemplateText(tableID) {
				deps.DecisionTables = append(deps.DecisionTables, DependencyRef{Key: tableID, NodeID: n.ID})
			}
			logicKey := nodeInputString(n, "logicKey")
			if logicKey != "" && !isTemplateText(logicKey) {
				deps.Rules = append(deps.Rules, DependencyRef{Key: logicKey, NodeID: n.ID})
				if entry := workflowcatalog.EntryOrCustomByKey(logicKey); entry != nil && entry.Module != "" && entry.Module != workflowcatalog.CustomLogicModule && entry.Module != "system" {
					addModule(entry.Module)
				}
			}
		case "edge-function":
			fn := nodeInputString(n, "functionName")
			if fn != "" && !isTemplateText(fn) {
				deps.EdgeFunctions = append(deps.EdgeFunctions, DependencyRef{Key: fn, NodeID: n.ID})
				addModule(edgeFunctionsPluginID)
			}
		case "erp-create-entity", "erp-update-entity", "erp-delete-entity", "erp-find-entity":
			et := nodeInputString(n, "entityType")
			if et != "" && !isTemplateText(et) {
				deps.Entities = append(deps.Entities, DependencyRef{Key: et, NodeID: n.ID})
				addModule(entityModule[entitypolicy.NormalizeEntity(et)])
			}
		case "erp-record-action":
			et := nodeInputString(n, "entityType")
			act := strings.ToLower(nodeInputString(n, "action"))
			if et != "" && !isTemplateText(et) {
				deps.Entities = append(deps.Entities, DependencyRef{Key: et, NodeID: n.ID})
				addModule(entityModule[entitypolicy.NormalizeEntity(et)])
				if act != "" && !isTemplateText(act) {
					deps.Lifecycles = append(deps.Lifecycles, LifecycleRef{EntityType: et, Action: act, NodeID: n.ID})
				}
			}
		case "receive-erp-event":
			ev := nodeInputString(n, "eventName")
			et := nodeInputString(n, "entityType")
			if ev != "" && !isTemplateText(ev) {
				deps.Events = append(deps.Events, EventRef{EventName: ev, EntityType: et, NodeID: n.ID})
				if mod := moduleForEvent(ev); mod != "" {
					addModule(mod)
				}
			}
			if et != "" && !isTemplateText(et) {
				deps.Entities = append(deps.Entities, DependencyRef{Key: et, NodeID: n.ID})
				addModule(entityModule[entitypolicy.NormalizeEntity(et)])
			}
		}
	}

	for mod := range moduleSet {
		deps.Modules = append(deps.Modules, mod)
	}
	slices.Sort(deps.Modules)
	return deps
}

func entityModuleMap() map[string]string {
	list := erp.EntityTypes()
	out := make(map[string]string, len(list))
	for _, e := range list {
		if e.Module != "" && e.Module != "system" && e.Module != "auth" {
			out[entitypolicy.NormalizeEntity(e.Type)] = e.Module
		}
	}
	return out
}

// moduleForEvent maps an ERP event name to its owning plugin module ID when
// unambiguous; empty means core/cross-module.
func moduleForEvent(eventName string) string {
	prefix, _, _ := strings.Cut(strings.TrimSpace(eventName), ".")
	switch prefix {
	case "sale", "return", "quotation", "sales_order":
		return "sales"
	case "rma":
		return "rma"
	case "promotion":
		return "promotions"
	case "support_case":
		return "support"
	case "ticket":
		return "tickets"
	case "stock", "goods_receipt":
		return "inventory"
	case "payment", "bill", "invoice", "journal", "expense", "credit_note", "account", "fiscal_period":
		return "finance"
	case "budget":
		return "budgeting"
	case "purchase_order", "rfq", "vendor_quotation", "order":
		return "purchasing"
	case "customer":
		return "customers"
	case "loyalty":
		return "loyalty"
	case "gift_card":
		return "giftcards"
	case "product":
		return "catalog"
	case "employee", "leave":
		return "hr"
	case "payroll_run", "payslip":
		return "payroll"
	case "pos_session", "pos":
		return "pos"
	case "task":
		return "collaboration"
	case "workflow":
		return "workflow"
	default:
		return ""
	}
}

// isModuleEnabled reports whether pluginID is enabled for the caller's tenant.
// Core/system/empty module IDs are always enabled.
func (s *Service) isModuleEnabled(ctx context.Context, pluginID string) (bool, error) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" || pluginID == "system" || pluginID == "core" || pluginID == workflowcatalog.CustomLogicModule {
		return true, nil
	}
	if s.pluginEnabled == nil {
		return true, nil
	}
	tenantID := strings.TrimSpace(tenantIDFrom(ctx))
	if tenantID == "" {
		return true, nil
	}
	return s.pluginEnabled(ctx, tenantID, pluginID)
}

func tenantIDFrom(ctx context.Context) string {
	return tenant.FromContext(ctx).TenantID
}

// ValidateWorkflowDependencies enforces publish-time guardrails across live
// modules, business rules, decision tables, edge functions, entities, and
// lifecycle actions. Every issue returned carries Error severity and pins to
// the offending step.
func (s *Service) ValidateWorkflowDependencies(ctx context.Context, wf *wftypes.Workflow) []wftypes.GraphIssue {
	if wf == nil {
		return nil
	}
	var issues []wftypes.GraphIssue
	deps := ExtractGraphDependencies(wf.Nodes)

	// 1. Check referenced modules.
	disabledModules := make(map[string]bool)
	for _, mod := range deps.Modules {
		ok, err := s.isModuleEnabled(ctx, mod)
		if err != nil {
			issues = append(issues, wftypes.GraphIssue{
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("could not verify module %q: %s", mod, err.Error()),
			})
			continue
		}
		if !ok {
			disabledModules[mod] = true
		}
	}
	entityMod := entityModuleMap()

	// 2. Check entities & lifecycle verbs (module enablement + valid action).
	recordActions := erp.RecordActions()
	entityByNorm := make(map[string]erp.EntityTypeInfo)
	for _, info := range erp.EntityTypes() {
		entityByNorm[entitypolicy.NormalizeEntity(info.Type)] = info
	}
	for _, ref := range deps.Entities {
		norm := entitypolicy.NormalizeEntity(ref.Key)
		info, ok := entityByNorm[norm]
		if !ok {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "entityType",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("entity type %q is not available in this workspace", ref.Key),
			})
			continue
		}
		if disabledModules[entityMod[norm]] {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "entityType",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("module %q is disabled for this workspace (required by %s)", info.Module, info.Type),
			})
		}
	}
	for _, ref := range deps.Lifecycles {
		norm := entitypolicy.NormalizeEntity(ref.EntityType)
		info, ok := entityByNorm[norm]
		if !ok {
			continue
		}
		verbs := recordActions[info.Type]
		found := false
		for _, v := range verbs {
			if v.Action == ref.Action {
				found = true
				break
			}
		}
		if !found && s.erpFunctions != nil {
			if reg := s.erpFunctions(); reg != nil {
				for _, lc := range reg.ListLifecycles() {
					if entitypolicy.NormalizeEntity(lc.Entity) != norm {
						continue
					}
					if len(lc.Actions) > 0 {
						for _, v := range lc.Actions {
							if strings.ToLower(strings.TrimSpace(v)) == ref.Action {
								found = true
								break
							}
						}
					} else if strings.ToLower(strings.TrimSpace(lc.Verb)) == ref.Action {
						found = true
					}
					if found {
						break
					}
				}
			}
		}
		if !found {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "action",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("action %q is not supported on %s", ref.Action, info.Type),
			})
		}
	}

	// 3. Check events belong to enabled modules.
	for _, ref := range deps.Events {
		mod := moduleForEvent(ref.EventName)
		if mod != "" && disabledModules[mod] {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "eventName",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("module %q is disabled for this workspace (required by event %s)", mod, ref.EventName),
			})
		}
	}

	// 4. Check business rules exist, are not process rules, are enabled, and have a live published/template revision.
	for _, ref := range deps.Rules {
		entry := workflowcatalog.EntryOrCustomByKey(ref.Key)
		if entry == nil {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "ruleKey",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("business rule %q does not exist", ref.Key),
			})
			continue
		}
		if strings.EqualFold(entry.Kind, "process") || strings.EqualFold(entry.Representation, "process") {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "ruleKey",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("%q is a process rule and cannot run inside a single business-rule step", ref.Key),
			})
			continue
		}
		if entry.Module != "" && disabledModules[entry.Module] {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "ruleKey",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("module %q is disabled for this workspace (required by rule %s)", entry.Module, ref.Key),
			})
			continue
		}
		if !features.LogicKeyEnabled(ctx, ref.Key) {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "ruleKey",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  fmt.Sprintf("business rule %q is switched off for this company", ref.Key),
			})
			continue
		}
		if workflowcatalog.IsCustomLogicKey(ref.Key) && s.logic != nil {
			published, err := s.isLogicPublished(ctx, ref.Key)
			if err != nil || !published {
				issues = append(issues, wftypes.GraphIssue{
					NodeID:   ref.NodeID,
					Field:    "ruleKey",
					Code:     wftypes.IssueInvalidNodeSetting,
					Severity: wftypes.IssueSeverityError,
					Message:  fmt.Sprintf("custom rule %q must be published in Logic Studio before publishing this workflow", ref.Key),
				})
			}
		}
	}

	// 5. Check decision tables exist and belong to a published revision.
	if len(deps.DecisionTables) > 0 && s.logic != nil {
		publishedTables, err := s.logic.PublishedTableIDs(ctx)
		if err != nil {
			issues = append(issues, wftypes.GraphIssue{
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  "could not verify published decision tables: " + err.Error(),
			})
		} else {
			for _, ref := range deps.DecisionTables {
				if _, ok := publishedTables[ref.Key]; !ok {
					issues = append(issues, wftypes.GraphIssue{
						NodeID:   ref.NodeID,
						Field:    "tableId",
						Code:     wftypes.IssueInvalidNodeSetting,
						Severity: wftypes.IssueSeverityError,
						Message:  fmt.Sprintf("decision table %q must be published in Logic Studio before publishing this workflow", ref.Key),
					})
				}
			}
		}
	}

	// 6. Check edge functions belong to enabled module and are published (active).
	if len(deps.EdgeFunctions) > 0 {
		if disabledModules[edgeFunctionsPluginID] {
			for _, ref := range deps.EdgeFunctions {
				issues = append(issues, wftypes.GraphIssue{
					NodeID:   ref.NodeID,
					Field:    "functionName",
					Code:     wftypes.IssueInvalidNodeSetting,
					Severity: wftypes.IssueSeverityError,
					Message:  "Edge Functions module is disabled for this workspace",
				})
			}
		} else {
			for _, ref := range deps.EdgeFunctions {
				if _, err := s.CheckEdgeFunctionPublished(ctx, ref.Key); err != nil {
					msg := fmt.Sprintf("edge function %q is not published (active) in Edge Functions", ref.Key)
					if errors.Is(err, errNotFound) || apperr.IsNotFound(err) {
						msg = fmt.Sprintf("edge function %q does not exist or is not published", ref.Key)
					} else if strings.Contains(err.Error(), "more than one") {
						msg = err.Error()
					}
					issues = append(issues, wftypes.GraphIssue{
						NodeID:   ref.NodeID,
						Field:    "functionName",
						Code:     wftypes.IssueInvalidNodeSetting,
						Severity: wftypes.IssueSeverityError,
						Message:  msg,
					})
				}
			}
		}
	}

	return issues
}

// FindDependencies answers "Where is this used?" for a rule, decision table,
// edge function, entity, or module across all workflows in the caller's scope
// (checking both draft graphs and published revision snapshots).
func (s *Service) FindDependencies(ctx context.Context, kind, id string) (DependencyImpact, error) {
	kind = strings.TrimSpace(strings.ToLower(kind))
	id = strings.TrimSpace(id)
	impact := DependencyImpact{
		Kind:      kind,
		ID:        id,
		Workflows: []DependentWorkflow{},
	}
	if kind == "rule" {
		if entry := workflowcatalog.EntryOrCustomByKey(id); entry != nil {
			impact.Module = entry.Module
			impact.Entities = workflowcatalog.DefaultEntityTypesForKey(id)
		}
	}
	if s.repo == nil {
		return impact, nil
	}

	workflows, err := s.listAllWorkflowsForDeps(ctx)
	if err != nil {
		return impact, err
	}
	for _, wf := range workflows {
		draftNodes := matchDependency(wf.Nodes, kind, id)
		var pubNodes []string
		if wf.PublishedRevisionID != "" && s.revs != nil {
			if rev, rErr := s.revs.Get(ctx, wf.PublishedRevisionID); rErr == nil && rev != nil {
				var content struct {
					Nodes []wftypes.Node `json:"nodes"`
				}
				if json.Unmarshal(rev.Content, &content) == nil {
					pubNodes = matchDependency(content.Nodes, kind, id)
				}
			}
		}
		if len(draftNodes) == 0 && len(pubNodes) == 0 {
			continue
		}
		seen := make(map[string]bool)
		var nodeIDs []string
		for _, nid := range append(pubNodes, draftNodes...) {
			if !seen[nid] {
				seen[nid] = true
				nodeIDs = append(nodeIDs, nid)
			}
		}
		draftStatus := wf.Status
		if draftStatus == "" {
			if wf.PublishedRevisionID != "" {
				draftStatus = "published"
			} else {
				draftStatus = "draft"
			}
		}
		impact.Workflows = append(impact.Workflows, DependentWorkflow{
			WorkflowID:   wf.ID,
			Name:         wf.Name,
			Enabled:      wf.Enabled,
			DraftStatus:  draftStatus,
			InPublished:  len(pubNodes) > 0,
			InDraft:      len(draftNodes) > 0,
			NodeIDs:      nodeIDs,
			MatchedAs:    kind,
			MatchedValue: id,
		})
	}
	return impact, nil
}

func (s *Service) listAllWorkflowsForDeps(ctx context.Context) ([]wftypes.Workflow, error) {
	const pageSize = 200
	var out []wftypes.Workflow
	for page := 1; page <= 25; page++ {
		batch, err := s.repo.ListWorkflows(ctx, page, pageSize)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < pageSize {
			break
		}
	}
	return out, nil
}

func matchDependency(nodeList []wftypes.Node, kind, id string) []string {
	if id == "" {
		return nil
	}
	deps := ExtractGraphDependencies(nodeList)
	var hits []string
	switch kind {
	case "rule":
		for _, r := range deps.Rules {
			if r.Key == id {
				hits = append(hits, r.NodeID)
			}
		}
	case "decision_table":
		for _, t := range deps.DecisionTables {
			if t.Key == id {
				hits = append(hits, t.NodeID)
			}
		}
	case "edge_function":
		for _, f := range deps.EdgeFunctions {
			if f.Key == id {
				hits = append(hits, f.NodeID)
			}
		}
	case "entity":
		target := entitypolicy.NormalizeEntity(id)
		for _, e := range deps.Entities {
			if entitypolicy.NormalizeEntity(e.Key) == target {
				hits = append(hits, e.NodeID)
			}
		}
	case "module":
		for _, m := range deps.Modules {
			if m == id {
				hits = append(hits, "module:"+m)
				break
			}
		}
		// Include specific node IDs belonging to that module.
		if len(hits) > 0 {
			entityMod := entityModuleMap()
			var specific []string
			for _, f := range deps.EdgeFunctions {
				if id == edgeFunctionsPluginID {
					specific = append(specific, f.NodeID)
				}
			}
			for _, r := range deps.Rules {
				if entry := workflowcatalog.EntryOrCustomByKey(r.Key); entry != nil && entry.Module == id {
					specific = append(specific, r.NodeID)
				}
			}
			for _, e := range deps.Entities {
				if entityMod[entitypolicy.NormalizeEntity(e.Key)] == id {
					specific = append(specific, e.NodeID)
				}
			}
			for _, ev := range deps.Events {
				if moduleForEvent(ev.EventName) == id {
					specific = append(specific, ev.NodeID)
				}
			}
			if len(specific) > 0 {
				hits = specific
			}
		}
	}
	return hits
}

// WorkflowDependencies returns the dependency manifest for a workflow draft.
func (s *Service) WorkflowDependencies(ctx context.Context, workflowID string) (GraphDependencies, error) {
	wf, err := s.repo.GetWorkflow(ctx, workflowID)
	if err != nil {
		return GraphDependencies{}, err
	}
	return ExtractGraphDependencies(wf.Nodes), nil
}

// unused compile guard ensuring coderevision stays imported when needed.
var _ = coderevision.ResourceWorkflow
