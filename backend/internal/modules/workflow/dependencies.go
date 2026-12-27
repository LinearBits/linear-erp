package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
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
	for _, a := range recordfields.Announced() {
		if a.Module != "system" && a.Module != "auth" {
			out[entitypolicy.NormalizeEntity(a.Type)] = a.Module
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
	case "stock", "goods_receipt", "stock_count", "stock_transfer":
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
	// A workflow can start on these and do nothing else with one.
	announced := make(map[string]erp.EntityTypeInfo)
	for _, a := range recordfields.Announced() {
		announced[entitypolicy.NormalizeEntity(a.Type)] = erp.EntityTypeInfo{Type: a.Type, Module: a.Module}
	}
	for _, ref := range deps.Entities {
		norm := entitypolicy.NormalizeEntity(ref.Key)
		info, ok := entityByNorm[norm]
		if !ok && slices.ContainsFunc(deps.Events, func(ev EventRef) bool { return ev.NodeID == ref.NodeID }) {
			info, ok = announced[norm]
		}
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
		if entry.StandsBeforeAChange() {
			issues = append(issues, wftypes.GraphIssue{
				NodeID:   ref.NodeID,
				Field:    "ruleKey",
				Code:     wftypes.IssueInvalidNodeSetting,
				Severity: wftypes.IssueSeverityError,
				Message:  hookRuleInStep(entry.Title),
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
