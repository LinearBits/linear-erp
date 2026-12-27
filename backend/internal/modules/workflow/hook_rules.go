package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/actionrules"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// hookRules answers the ERP's own writes and actions with the rules a company
// has live on them (platform/rulehooks). A workspace that turns the workflow
// module off keeps its rules, and none of them runs.
type hookRules struct {
	svc *Service
	// described keeps what the live rules read and fill in between requests.
	described *rulecache.Shared[rulehooks.Rule]
}

const describedRulesMax = 4096

func newHookRules(svc *Service) *hookRules {
	return &hookRules{
		svc:       svc,
		described: rulecache.NewShared[rulehooks.Rule](logicsvc.DefaultCrossRequestCacheTTL, describedRulesMax),
	}
}

func (r *hookRules) Live(ctx context.Context) (map[string]struct{}, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return nil, nil
	}
	on := func(ctx context.Context) (bool, error) { return r.svc.isModuleEnabled(ctx, workflowPluginID) }
	return r.svc.logic.LiveKeys(ctx, "hooks", on, rulehooks.Is)
}

func (r *hookRules) Describe(ctx context.Context, key string) (rulehooks.Rule, error) {
	return r.described.Load(ctx, key, func() (rulehooks.Rule, error) {
		live, err := r.svc.logic.ResolveSource(ctx, key, true)
		if err != nil {
			return rulehooks.Rule{}, offOr(err)
		}
		if len(live.Tables) == 0 {
			return rulehooks.Rule{}, fmt.Errorf("the published rule %q has no table", key)
		}
		return describeHookRule(key, live.Tables[0].Name, live.Tables[0].Content)
	})
}

// describeHookRule is what a rule reads and fills in, by its document.
func describeHookRule(key, name string, jdm []byte) (rulehooks.Rule, error) {
	names, err := plogic.DocumentNames(jdm)
	if err != nil {
		return rulehooks.Rule{}, err
	}
	rule := rulehooks.Rule{Key: key, Title: strings.TrimSpace(name), Open: names.Open}
	if rule.Title == "" {
		if entry := LogicCatalogOrCustomEntry(key); entry != nil {
			rule.Title = entry.Title
		}
	}
	for _, read := range names.Reads {
		if !slices.Contains(rule.Reads, read.Name) {
			rule.Reads = append(rule.Reads, read.Name)
		}
	}
	for _, answer := range names.Answers {
		if field, fills := strings.CutPrefix(answer.Name, rulehooks.OutputSet); fills && !slices.Contains(rule.Sets, field) {
			rule.Sets = append(rule.Sets, field)
		}
	}
	return rule, nil
}

// Run decides the live rule. A refusal is kept with the rule's other runs at
// once. What lets a change through is kept when the change is saved: an import
// tries its lines before it brings them in, and a save can still fail.
func (r *hookRules) Run(ctx context.Context, key string, question rulehooks.Question) (map[string]any, error) {
	resp, err := r.svc.logic.ExecuteLogic(ctx, key, ExecuteLogicRequest{
		Input: question.Facts, RequirePublished: true, About: logicsvc.RecordRef(question.About),
		Keep: func(output map[string]any, store func()) {
			if _, refused := rulehooks.Weigh(ctx, rulehooks.Rule{Key: key}, output); refused != nil {
				store()
			} else if !question.Again {
				rulehooks.WhenSaved(ctx, store)
			}
		},
	})
	if err != nil {
		return nil, offOr(err)
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	if question.Again {
		return resp.Output, nil
	}
	revision, _ := resp.Trace["revision"].(int)
	logicinvoke.RecordDecision(ctx, key, logicinvoke.SourceCompany, revision, rulehooks.Answer(resp.Output))
	return resp.Output, nil
}

func offOr(err error) error {
	if errors.Is(err, logicsvc.ErrNotPublished) {
		return rulehooks.ErrOff
	}
	return err
}

func (r *hookRules) close() {
	if r != nil {
		r.described.Close()
	}
}

// hookPlace is where a hook stands in the running ERP, false for a record type
// or a function it does not have. The catalog asks for every rule it names.
func (s *Service) hookPlace(hook rulehooks.Hook) (workflowcatalog.Place, bool) {
	if hook.Function != "" {
		registry := s.functionRegistry()
		if registry == nil {
			return workflowcatalog.Place{}, true
		}
		entity, ok := actionrules.Entity(registry, hook.Function)
		return workflowcatalog.Place{Entity: entity, Module: hookOwners().functions[hook.Function]}, ok
	}
	if !slices.Contains(rulehooks.MomentsOf(hook.Entity), hook.Moment) {
		return workflowcatalog.Place{}, false
	}
	place := workflowcatalog.Place{Entity: rulehooks.RecordName(hook.Entity), Module: hookOwners().entities[hook.Entity]}
	if known, ok := recordPlaces()[hook.Entity]; ok {
		place = known
	}
	return place, true
}

func (s *Service) functionRegistry() *functions.Registry {
	if s.erpFunctions == nil {
		return nil
	}
	return s.erpFunctions()
}

var (
	hookOwners   = sync.OnceValue(manifestOwners)
	recordPlaces = sync.OnceValue(func() map[string]workflowcatalog.Place {
		out := map[string]workflowcatalog.Place{}
		for _, record := range erp.EntityTypes() {
			out[entitypolicy.NormalizeEntity(record.Type)] = workflowcatalog.Place{Entity: record.Type, Module: record.Module}
		}
		return out
	})
)
