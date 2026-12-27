package workflow

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// CatalogEntity describes an ERP entity type available to workflows with live
// tenant module enablement state.
type CatalogEntity struct {
	Type          string `json:"type"`
	Module        string `json:"module"`
	ModuleEnabled bool   `json:"moduleEnabled"`
	Readable      bool   `json:"readable"`
	Creatable     bool   `json:"creatable"`
	Updatable     bool   `json:"updatable"`
	Deletable     bool   `json:"deletable"`
	// Announced marks a type that workflows can start on and nothing more: its
	// module keeps it to itself.
	Announced bool `json:"announced,omitempty"`
}

// CatalogLifecycleAction describes a module lifecycle verb available on an
// entity type through erp-record-action.
type CatalogLifecycleAction struct {
	EntityType    string `json:"entityType"`
	Action        string `json:"action"`
	Function      string `json:"function,omitempty"`
	Reason        string `json:"reason,omitempty"` // "", "optional", "required"
	Module        string `json:"module"`
	ModuleEnabled bool   `json:"moduleEnabled"`
}

// CatalogTrigger describes a built-in or live ERP domain event trigger.
type CatalogTrigger struct {
	Type          string `json:"type"`
	EventName     string `json:"eventName,omitempty"`
	Label         string `json:"label"`
	Category      string `json:"category"` // "trigger" | "erp"
	Module        string `json:"module,omitempty"`
	ModuleEnabled bool   `json:"moduleEnabled"`
}

// CatalogRule wraps a logic catalog entry with live tenant module enablement.
type CatalogRule struct {
	workflowcatalog.Entry
	ModuleEnabled bool `json:"moduleEnabled"`
}

// AutomationCatalogResponse is the single live, tenant-scoped, module-aware
// catalog driving the Workflow Designer, Logic Studio, and dependency checks.
type AutomationCatalogResponse struct {
	Nodes          []nodes.NodeType                            `json:"nodes"`
	Entities       []CatalogEntity                             `json:"entities"`
	Actions        []CatalogLifecycleAction                    `json:"actions"`
	Triggers       []CatalogTrigger                            `json:"triggers"`
	Rules          []CatalogRule                               `json:"rules"`
	DecisionTables []decisiontable.CompanyDecisionTableSummary `json:"decisionTables"`
	EdgeFunctions  []EdgeFunctionSummary                       `json:"edgeFunctions"`
	Modules        map[string]bool                             `json:"modules"`
	GeneratedAt    string                                      `json:"generatedAt"`
}

// AutomationCatalog builds the unified live catalog for the caller's tenant
// and company. Every module enablement flag is evaluated against the tenant's
// current plugin state so newly enabled/disabled modules, rules, decision
// tables, lifecycle actions, and edge functions appear immediately.
func (s *Service) AutomationCatalog(ctx context.Context) (AutomationCatalogResponse, error) {
	moduleState := make(map[string]bool)
	moduleEnabled := func(mod string) bool {
		mod = strings.TrimSpace(mod)
		if mod == "" || mod == "system" || mod == "core" || mod == workflowcatalog.CustomLogicModule {
			return true
		}
		if cached, ok := moduleState[mod]; ok {
			return cached
		}
		enabled, err := s.isModuleEnabled(ctx, mod)
		if err != nil {
			// Keep catalog readable on a transient lookup issue while marking unknown modules true only if unconfigured.
			enabled = s.pluginEnabled == nil
		}
		moduleState[mod] = enabled
		return enabled
	}

	// 1. Entities
	rawEntities := erp.EntityTypes()
	entities := make([]CatalogEntity, 0, len(rawEntities))
	entityModByNorm := make(map[string]string, len(rawEntities))
	entityCanonByNorm := make(map[string]string, len(rawEntities))
	for _, e := range rawEntities {
		norm := entitypolicy.NormalizeEntity(e.Type)
		entityModByNorm[norm] = e.Module
		entityCanonByNorm[norm] = e.Type
		entities = append(entities, CatalogEntity{
			Type:          e.Type,
			Module:        e.Module,
			ModuleEnabled: moduleEnabled(e.Module),
			Readable:      e.Readable,
			Creatable:     e.Creatable,
			Updatable:     e.Updatable,
			Deletable:     e.Deletable,
		})
	}

	for _, a := range recordfields.Announced() {
		entities = append(entities, CatalogEntity{Type: a.Type, Module: a.Module, ModuleEnabled: moduleEnabled(a.Module), Announced: true})
	}

	// 2. Lifecycle actions (static catalog + any live lifecycle functions registered by modules)
	actions := s.collectLifecycleActions(entityCanonByNorm, entityModByNorm, moduleEnabled)

	// 3. Triggers (built-in + live ERP KnownEvents)
	triggers := collectCatalogTriggers(moduleEnabled)

	// 4. Logic rules (built-in + company custom.<slug> tables)
	rawRules, err := s.ListLogicCatalog(ctx)
	if err != nil {
		return AutomationCatalogResponse{}, err
	}
	rules := make([]CatalogRule, 0, len(rawRules))
	for _, r := range rawRules {
		rules = append(rules, CatalogRule{
			Entry:         r,
			ModuleEnabled: moduleEnabled(r.Module),
		})
	}

	// 5. Company decision tables
	tables, err := s.ListAllCompanyDecisionTables(ctx)
	if err != nil {
		return AutomationCatalogResponse{}, err
	}

	// 6. Edge functions
	edgeEnabled := moduleEnabled(edgeFunctionsPluginID)
	edgeFns := []EdgeFunctionSummary{}
	if edgeEnabled {
		if fns, fnErr := s.ListEdgeFunctions(ctx); fnErr == nil {
			edgeFns = fns
		}
	}

	return AutomationCatalogResponse{
		Nodes:          s.NodeTypes(ctx),
		Entities:       entities,
		Actions:        actions,
		Triggers:       triggers,
		Rules:          rules,
		DecisionTables: tables,
		EdgeFunctions:  edgeFns,
		Modules:        moduleState,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) collectLifecycleActions(
	entityCanonByNorm map[string]string,
	entityModByNorm map[string]string,
	moduleEnabled func(string) bool,
) []CatalogLifecycleAction {
	seen := make(map[string]CatalogLifecycleAction)
	add := func(entityType, action, fn, reason string) {
		norm := entitypolicy.NormalizeEntity(entityType)
		canon := entityCanonByNorm[norm]
		if canon == "" {
			canon = entityType
		}
		mod := entityModByNorm[norm]
		verb := strings.ToLower(strings.TrimSpace(action))
		if canon == "" || verb == "" {
			return
		}
		key := canon + "\x00" + verb
		existing, exists := seen[key]
		if exists {
			if existing.Function == "" && fn != "" {
				existing.Function = fn
			}
			if existing.Reason == "" && reason != "" {
				existing.Reason = reason
			}
			seen[key] = existing
			return
		}
		seen[key] = CatalogLifecycleAction{
			EntityType:    canon,
			Action:        verb,
			Function:      fn,
			Reason:        reason,
			Module:        mod,
			ModuleEnabled: moduleEnabled(mod),
		}
	}

	for entityType, list := range erp.RecordActions() {
		for _, info := range list {
			add(entityType, info.Action, "", info.Reason)
		}
	}

	var reg *functions.Registry
	if s.erpFunctions != nil {
		reg = s.erpFunctions()
	}
	if reg != nil {
		for _, lc := range reg.ListLifecycles() {
			reason := ""
			if lc.ReasonRequired {
				reason = "required"
			} else if lc.ReasonKey != "" {
				reason = "optional"
			}
			if len(lc.Actions) > 0 {
				for _, verb := range lc.Actions {
					add(lc.Entity, verb, lc.Name, reason)
				}
			} else if lc.Verb != "" {
				add(lc.Entity, lc.Verb, lc.Name, reason)
			}
		}
	}

	out := make([]CatalogLifecycleAction, 0, len(seen))
	for _, a := range seen {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].EntityType != out[j].EntityType {
			return out[i].EntityType < out[j].EntityType
		}
		return out[i].Action < out[j].Action
	})
	return out
}

func collectCatalogTriggers(moduleEnabled func(string) bool) []CatalogTrigger {
	out := []CatalogTrigger{
		{Type: "manual", Label: "Manual run", Category: "trigger", ModuleEnabled: true},
		{Type: "scheduled", Label: "On a schedule", Category: "trigger", ModuleEnabled: true},
		{Type: "webhook", Label: "HTTP webhook", Category: "trigger", ModuleEnabled: true},
	}
	for _, ev := range slices.Sorted(maps.Keys(erp.KnownEvents)) {
		mod := moduleForEvent(ev)
		out = append(out, CatalogTrigger{
			Type:          "erp",
			EventName:     ev,
			Label:         humanizeEventName(ev),
			Category:      "erp",
			Module:        mod,
			ModuleEnabled: moduleEnabled(mod),
		})
	}
	return out
}

func humanizeEventName(ev string) string {
	s := strings.NewReplacer(".", " ", "_", " ").Replace(strings.TrimSpace(ev))
	if s == "" {
		return ev
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
