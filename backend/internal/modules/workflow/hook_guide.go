package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/actionrules"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// RulePlaces lists every place of the ERP a company can put a rule of its own,
// with the module it belongs to. Modules the workspace has turned off are left
// out.
type RulePlaces struct {
	Records []RecordPlace `json:"records"`
	Actions []ActionPlace `json:"actions"`
}

// RecordPlace is a record type and the moments of its life a rule can decide on.
type RecordPlace struct {
	Type    string        `json:"type"`
	Title   string        `json:"title"`
	Module  string        `json:"module"`
	Moments []MomentPlace `json:"moments"`
}

type MomentPlace struct {
	Moment string `json:"moment"`
	Key    string `json:"key"`
	When   string `json:"when"`
}

// ActionPlace is a named action of a module a rule can stand before.
type ActionPlace struct {
	Function string `json:"function"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	When     string `json:"when"`
	Module   string `json:"module"`
	// Record is the type of the record the action is about.
	Record string `json:"record,omitempty"`
}

// ListRulePlaces returns the places a rule of the company can stand.
func (s *Service) ListRulePlaces(ctx context.Context) (RulePlaces, error) {
	out := RulePlaces{Records: []RecordPlace{}, Actions: []ActionPlace{}}
	enabled := map[string]bool{}
	on := func(module string) (bool, error) {
		if known, ok := enabled[module]; ok {
			return known, nil
		}
		yes, err := s.isModuleEnabled(ctx, module)
		if err != nil {
			return false, fmt.Errorf("check whether %s is on: %w", module, err)
		}
		enabled[module] = yes
		return yes, nil
	}
	for _, record := range erp.EntityTypes() {
		moments := rulehooks.MomentsOf(record.Type)
		if len(moments) == 0 {
			continue
		}
		if yes, err := on(record.Module); err != nil || !yes {
			if err != nil {
				return RulePlaces{}, err
			}
			continue
		}
		place := RecordPlace{Type: record.Type, Title: recordfields.Phrase(record.Type), Module: record.Module}
		for _, moment := range moments {
			if moment == rulehooks.Status {
				moves, err := s.hasStatus(ctx, record.Type)
				if err != nil {
					return RulePlaces{}, fmt.Errorf("read whether %s has a status: %w", record.Type, err)
				}
				if !moves {
					continue
				}
			}
			hook := rulehooks.Record(record.Type, moment)
			place.Moments = append(place.Moments, MomentPlace{Moment: string(moment), Key: hook.Key(), When: hook.When(record.Type)})
		}
		out.Records = append(out.Records, place)
	}
	registry := s.functionRegistry()
	if registry == nil {
		return out, nil
	}
	for _, function := range registry.Names() {
		record, ok := actionrules.Entity(registry, function)
		if !ok {
			continue
		}
		module := hookOwners().functions[function]
		if yes, err := on(module); err != nil || !yes {
			if err != nil {
				return RulePlaces{}, err
			}
			continue
		}
		hook := rulehooks.Action(function)
		out.Actions = append(out.Actions, ActionPlace{
			Function: function, Key: hook.Key(), Title: recordfields.Phrase(function), When: hook.When(""),
			Module: module, Record: record,
		})
	}
	return out, nil
}

// hasStatus reports whether a record type has a status. A comment has none, and
// a rule that waits for it to move would never be asked.
func (s *Service) hasStatus(ctx context.Context, entity string) (bool, error) {
	if def, ok := entityregistry.Get(entity); ok && len(def.AllowedStatuses) > 0 {
		return true, nil
	}
	columns, err := s.judge.Columns(ctx, entity)
	if err != nil || len(columns) == 0 {
		return true, err
	}
	return statusField(entity, columns) != "", nil
}

func statusField(entity string, columns []recordfields.Field) string {
	return crud.StatusField(entity, func(name string) bool {
		_, known := recordfields.Find(columns, name)
		return known
	})
}

// RuleGuide lists what a rule on a record or an action can read and answer,
// for the person who asks: what they may not see is not offered to them.
func (s *Service) RuleGuide(ctx context.Context, logicKey string) (rulehooks.Guide, error) {
	hook, about, err := s.hookOf(logicKey)
	if err != nil {
		return rulehooks.Guide{}, err
	}
	guide, err := s.judge.Guide(ctx, hook, about)
	if err != nil {
		return rulehooks.Guide{}, fmt.Errorf("read what the rule %q can decide by: %w", logicKey, err)
	}
	guide = guide.Readable(func(record string, fields []string) map[string]bool { return s.hiddenFields(ctx, record, fields) })
	if hook.Entity != "" {
		columns, err := s.judge.Columns(ctx, hook.Entity)
		if err != nil {
			return rulehooks.Guide{}, fmt.Errorf("read the fields of %s: %w", hook.Entity, err)
		}
		guide.StatusField = statusField(hook.Entity, columns)
	}
	return guide, nil
}

func (s *Service) hookOf(logicKey string) (rulehooks.Hook, rulehooks.About, error) {
	hook, ok := rulehooks.Parse(logicKey)
	if !ok || LogicCatalogOrCustomEntry(logicKey) == nil {
		return rulehooks.Hook{}, rulehooks.About{}, errNotFound
	}
	if hook.Function == "" {
		return hook, rulehooks.About{}, nil
	}
	registry := s.functionRegistry()
	if registry == nil {
		return hook, rulehooks.About{Loose: true}, nil
	}
	about, ok := actionrules.About(registry, hook.Function)
	if !ok {
		return rulehooks.Hook{}, rulehooks.About{}, errNotFound
	}
	return hook, about, nil
}

// hiddenFields are the fields of a record type the caller may not see: every
// one where they may not open such a record at all.
func (s *Service) hiddenFields(ctx context.Context, record string, fields []string) map[string]bool {
	if s.erp == nil {
		return nil
	}
	if s.erp.requirePlugin(ctx, s.erp.entityOwner(record)) != nil ||
		entityaccess.CheckPermission(ctx, s.erp.authz, record, plugincaps.ActionView) != nil {
		all := make(map[string]bool, len(fields))
		for _, field := range fields {
			all[field] = true
		}
		return all
	}
	return s.erp.access.UnreadableFields(ctx, record, fields)
}

// RecordFields lists the fields of a record type a workflow or a rule can name,
// for the person who asks.
func (s *Service) RecordFields(ctx context.Context, entityType string) ([]recordfields.Field, error) {
	if fields, only := recordfields.AnnouncedFields(entityType); only {
		return fields, nil
	}
	place, known := recordPlaces()[entitypolicy.NormalizeEntity(entityType)]
	if !known {
		return nil, errNotFound
	}
	fields, err := s.judge.Fields(ctx, place.Entity)
	if err != nil {
		return nil, fmt.Errorf("read the fields of %s: %w", place.Entity, err)
	}
	names := make([]string, len(fields))
	for i, field := range fields {
		names[i] = field.Name
	}
	hidden := s.hiddenFields(ctx, place.Entity, names)
	return slices.DeleteFunc(slices.Clone(fields), func(field recordfields.Field) bool { return hidden[field.Name] }), nil
}

// TryRuleRequest puts a rule on a record or an action to a change that is not
// made.
type TryRuleRequest = workflowlogic.TryRuleRequest

// RuleTrial is what a rule would have answered.
type RuleTrial struct {
	// Facts is what the rule was given.
	Facts  map[string]any `json:"facts"`
	Output map[string]any `json:"output"`
	Trace  any            `json:"trace,omitempty"`
	// Answered is false when nothing in the rule matched: the change goes on.
	Answered bool `json:"answered"`
	Allowed  bool `json:"allowed"`
	// Message is what the person would read.
	Message string `json:"message,omitempty"`
	// Roles are the roles the change needs. Allowed is the answer for the
	// person who tries the rule.
	Roles []string       `json:"roles,omitempty"`
	Fills map[string]any `json:"fills,omitempty"`
}

// TryRule decides a rule on a record or an action without making the change.
// Records are read as the person who tries it may see them.
func (s *Service) TryRule(ctx context.Context, logicKey string, req TryRuleRequest) (*RuleTrial, error) {
	hook, about, err := s.hookOf(logicKey)
	if err != nil {
		return nil, err
	}
	if s.erp == nil || s.judge == nil {
		return nil, apperr.ServiceUnavailable("this server cannot try rules on records")
	}
	content, name, err := s.ruleToTry(ctx, logicKey, req)
	if err != nil {
		return nil, err
	}
	rule, err := describeHookRule(logicKey, name, content)
	if err != nil {
		return nil, apperr.Validation("this rule cannot be read: " + err.Error())
	}
	subject, err := s.trialSubject(ctx, hook, about, req)
	if err != nil {
		return nil, err
	}
	facts, err := s.judge.Reading(s.erp).Facts(ctx, hook, rule, subject)
	if apperr.IsForbidden(err) {
		return nil, apperr.Forbidden("this rule reads a record you may not open, so you cannot try it here. Ask somebody who may.")
	}
	if err != nil {
		return nil, err
	}
	evaluated, err := s.EvaluateDecisionDraft(ctx, logicKey, content, facts)
	if err != nil {
		return nil, err
	}
	answer := rulehooks.Answer(evaluated.Result)
	trial := &RuleTrial{
		Facts: facts, Output: answer, Trace: evaluated.Trace, Answered: len(answer) > 0, Allowed: true,
		Roles: rulehooks.RolesOf(evaluated.Result),
	}
	verdict, err := rulehooks.Weigh(ctx, rule, evaluated.Result)
	if err != nil {
		trial.Allowed, trial.Message = false, apperr.ClientMessage(err)
		return trial, nil
	}
	trial.Fills = verdict.Set
	return trial, nil
}

func (s *Service) ruleToTry(ctx context.Context, logicKey string, req TryRuleRequest) (jdm []byte, name string, err error) {
	if req.Unsaved() {
		jdm, err = decisiontable.MarshalDecisionTableContent(req.Content)
		return jdm, "", err
	}
	bundle, err := s.draftLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, "", err
	}
	if len(bundle.Tables) == 0 {
		return nil, "", apperr.Validation("this rule has no table yet")
	}
	jdm, err = decisiontable.MarshalDecisionTableContent(bundle.Tables[0].Content)
	return jdm, bundle.Tables[0].Name, err
}

func (s *Service) trialSubject(ctx context.Context, hook rulehooks.Hook, about rulehooks.About, req TryRuleRequest) (rulehooks.Subject, error) {
	entity := hook.Entity
	if hook.Function != "" {
		entity = about.Entity
	}
	var stored map[string]any
	names := hook.Function == "" || about.ID != ""
	if id := strings.TrimSpace(req.RecordID); id != "" && entity != "" && names {
		row, err := s.erp.Get(ctx, entity, id)
		if err != nil {
			return rulehooks.Subject{}, err
		}
		stored = row
	}
	if hook.Function != "" {
		request := req.Request
		if stored != nil {
			request = rulehooks.WithFields(request, map[string]any{about.ID: req.RecordID})
		}
		return rulehooks.Subject{Entity: entity, Record: stored, Request: request, Asked: about.Request}, nil
	}
	if stored == nil && hook.Moment != rulehooks.Create {
		return rulehooks.Subject{}, apperr.Validation("choose a record to try the rule on")
	}
	subject := rulehooks.Subject{Record: rulehooks.WithFields(stored, req.Changes)}
	switch hook.Moment {
	case rulehooks.Update, rulehooks.Status:
		subject.Before = stored
		subject.Changed = entitypolicy.ChangedFields(stored, req.Changes, slices.Sorted(maps.Keys(req.Changes)))
	}
	if hook.Moment == rulehooks.Status {
		subject.OldStatus, subject.NewStatus = crud.StatusOf(entity, stored), crud.StatusOf(entity, subject.Record)
	}
	return subject, nil
}

// RecordDecision is one decision a rule made about a record, without what it
// read.
type RecordDecision struct {
	ID       string `json:"id"`
	LogicKey string `json:"logicKey"`
	Title    string `json:"title"`
	When     string `json:"when,omitempty"`
	Status   string `json:"status"`
	// Output is what a rule of the company's own answered, Answers what a
	// built-in one did.
	Output    map[string]any   `json:"output,omitempty"`
	Answers   []RuleAnswer     `json:"answers,omitempty"`
	Error     string           `json:"error,omitempty"`
	AskedBy   *wftypes.AskedBy `json:"askedBy,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
}

// ListRecordDecisions returns what rules decided about a record the caller may
// open, newest first.
func (s *Service) ListRecordDecisions(ctx context.Context, entityType, entityID string, limit int) ([]RecordDecision, error) {
	entityType, entityID = strings.TrimSpace(entityType), strings.TrimSpace(entityID)
	if entityType == "" || entityID == "" {
		return nil, apperr.BadRequest("entityType and entityId are required")
	}
	place, known := recordPlaces()[entitypolicy.NormalizeEntity(entityType)]
	if !known {
		return nil, apperr.BadRequest(fmt.Sprintf("%q is not a record type", entityType))
	}
	if s.erp != nil {
		if _, err := s.erp.Get(ctx, place.Entity, entityID); err != nil {
			return nil, err
		}
	}
	runs, err := s.logic.ListRecordDecisions(ctx, rulehooks.RecordName(place.Entity), entityID, limit)
	if err != nil {
		return nil, err
	}
	runs = s.nameAskers(ctx, runs)
	answers, filled := make([]map[string]any, len(runs)), map[string]bool{}
	for i, run := range runs {
		var output map[string]any
		if json.Unmarshal(run.Output, &output) != nil {
			continue
		}
		answers[i] = decisionAnswer(run.LogicKey, output)
		for name := range recordFieldsIn(run.LogicKey, answers[i]) {
			filled[name] = true
		}
	}
	hidden := s.hiddenFields(ctx, place.Entity, slices.Sorted(maps.Keys(filled)))
	names := map[string]ruleName{}
	out := make([]RecordDecision, 0, len(runs))
	for i, run := range runs {
		name, seen := names[run.LogicKey]
		if !seen {
			name = s.ruleNamed(ctx, run.LogicKey)
			names[run.LogicKey] = name
		}
		maps.DeleteFunc(recordFieldsIn(run.LogicKey, answers[i]), func(field string, _ any) bool { return hidden[field] })
		decision := RecordDecision{
			ID: run.ID, LogicKey: run.LogicKey, Title: name.title, When: name.when, Status: run.Status, Error: run.Error,
			Answers: titledAnswers(run.LogicKey, answers[i]), AskedBy: run.AskedBy, CreatedAt: run.CreatedAt.UTC(),
		}
		if len(answers[i]) > 0 && rulehooks.Is(run.LogicKey) {
			decision.Output = answers[i]
		}
		out = append(out, decision)
	}
	return out, nil
}

type ruleName struct{ title, when string }

// ruleNamed is what people call a rule: its own name while it is live, and
// what the catalogue says otherwise.
func (s *Service) ruleNamed(ctx context.Context, logicKey string) ruleName {
	name := ruleName{title: logicKey}
	entry := LogicCatalogOrCustomEntry(logicKey)
	if entry == nil {
		return name
	}
	name.title = entry.Title
	if entry.Hook == nil {
		return name
	}
	name.when = entry.Hook.When
	if !entry.StandsBeforeAChange() {
		return name
	}
	if rule, err := s.hooks.Describe(ctx, logicKey); err == nil && rule.Title != "" {
		name.title = rule.Title
	}
	return name
}

// visibleRuns are the runs of a rule on a record or an action as the caller may
// see them: the fields they may not read are left out of what the rule was
// given.
func (s *Service) visibleRuns(ctx context.Context, logicKey string, runs []workflowrepo.LogicExecution) []workflowrepo.LogicExecution {
	if len(runs) == 0 || !rulehooks.Is(logicKey) {
		return runs
	}
	guide, err := s.RuleGuide(ctx, logicKey)
	for i := range runs {
		var given map[string]any
		if json.Unmarshal(runs[i].Input, &given) != nil {
			continue
		}
		var shown map[string]any
		if err == nil {
			shown = guide.Show(given)
		}
		if reflect.DeepEqual(shown, given) {
			continue
		}
		// The path repeats what the rule was given, step by step.
		runs[i].Trace = nil
		raw, _ := json.Marshal(shown)
		runs[i].Input = raw
	}
	return runs
}
