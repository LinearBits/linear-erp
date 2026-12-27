package workflowsvc

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// ValidateGraph inspects a workflow graph and returns everything it finds, as
// issues the canvas can pin to a node, an edge or a field.
//
// An error-severity issue means the graph cannot be saved: an unknown node
// type, an edge that leads nowhere or leaves from a port its node never
// emits, incompatible ports, a cycle, a delay or a node setting outside the
// engine's limits. A warning marks what is
// normal while a workflow is being built but will fail or surprise at run
// time: a required input with no value, a template that cannot compile, two
// steps certain to feed the same input, no trigger, a step that hangs loose.
//
// Annotations (notes, groups, shapes) and the edges that touch them are not
// part of the executable graph and are not checked. The returned error is
// reserved for failures of validation itself.
func (s *Service) ValidateGraph(ctx context.Context, nodeList []wftypes.Node, edgeList []wftypes.Edge) ([]wftypes.GraphIssue, error) {
	v := newGraphValidator(nodeList, edgeList)
	v.checkDuplicateIDs(nodeList)
	if limit := s.maxWorkflowNodes(); len(nodeList) > limit {
		v.report(wftypes.GraphIssue{
			Code:     wftypes.IssueNodeLimitExceeded,
			Severity: wftypes.IssueSeverityError,
			Message:  fmt.Sprintf("workflow exceeds maximum node count of %d", limit),
			Params:   map[string]any{"count": len(nodeList), "limit": limit},
		})
	}
	v.checkNodes()
	v.checkEdges()
	v.checkStructure()
	return v.issues, nil
}

// CheckGraph is the save-time gate: it returns a validation failure (422)
// carrying every issue of the graph when at least one of them is an error,
// and nil when the graph can be saved. Warnings alone never block a save.
func (s *Service) CheckGraph(ctx context.Context, nodeList []wftypes.Node, edgeList []wftypes.Edge) error {
	_, err := s.GraphWarnings(ctx, nodeList, edgeList)
	return err
}

// GraphWarnings is CheckGraph for a caller that also wants to know what
// validation has to say about a graph that can be saved: its warnings.
func (s *Service) GraphWarnings(ctx context.Context, nodeList []wftypes.Node, edgeList []wftypes.Edge) ([]wftypes.GraphIssue, error) {
	issues, err := s.ValidateGraph(ctx, nodeList, edgeList)
	if err != nil {
		return nil, err
	}
	var first *wftypes.GraphIssue
	failures := 0
	for i := range issues {
		if issues[i].Severity != wftypes.IssueSeverityError {
			continue
		}
		if first == nil {
			first = &issues[i]
		}
		failures++
	}
	if first == nil {
		return issues, nil
	}
	message := first.Message
	if failures > 1 {
		message = fmt.Sprintf("%s (and %d more problems)", message, failures-1)
	}
	return nil, ValidationFailed(message, issues)
}

// ValidateWorkflowNodes checks a set of nodes on its own, with no edges.
func (s *Service) ValidateWorkflowNodes(ctx context.Context, nodeList []wftypes.Node) error {
	return s.CheckGraph(ctx, nodeList, nil)
}

// ValidateWorkflowEdges checks a graph's edges together with their nodes.
func (s *Service) ValidateWorkflowEdges(ctx context.Context, nodeList []wftypes.Node, edgeList []wftypes.Edge) error {
	return s.CheckGraph(ctx, nodeList, edgeList)
}

// graphValidator holds one graph while it is checked.
type graphValidator struct {
	policy wftypes.RunPolicy
	// exists has every node id of the graph, annotations included.
	exists map[string]bool
	// steps and wires are the executable graph; edges holds every edge as saved.
	steps []wftypes.Node
	wires []wftypes.Edge
	edges []wftypes.Edge
	// types is the catalog entry of each step whose type is known.
	types  map[string]nodes.NodeType
	issues []wftypes.GraphIssue
}

func newGraphValidator(nodeList []wftypes.Node, edgeList []wftypes.Edge) *graphValidator {
	v := &graphValidator{
		policy: wftypes.DefaultRunPolicy(),
		exists: make(map[string]bool, len(nodeList)),
		edges:  edgeList,
		types:  make(map[string]nodes.NodeType, len(nodeList)),
	}
	for _, n := range nodeList {
		v.exists[n.ID] = true
	}
	v.steps, v.wires = wftypes.ExecutableGraph(nodeList, edgeList)
	for _, step := range v.steps {
		if nodeType, known := v.lookupType(step.Type); known {
			v.types[step.ID] = nodeType
		}
	}
	return v
}

// checkDuplicateIDs refuses a graph in which two nodes share an id: the
// executable graph keys nodes by id, so the second one would silently replace
// the first in ordering, edges and run results.
func (v *graphValidator) checkDuplicateIDs(nodeList []wftypes.Node) {
	seen := make(map[string]bool, len(nodeList))
	for _, n := range nodeList {
		if seen[n.ID] {
			v.report(wftypes.GraphIssue{
				NodeID: n.ID, Code: wftypes.IssueDuplicateNodeID, Severity: wftypes.IssueSeverityError,
				Message: fmt.Sprintf("two steps have the id %q; every step needs its own id", n.ID),
			})
			continue
		}
		seen[n.ID] = true
	}
}

func (v *graphValidator) report(issue wftypes.GraphIssue) {
	v.issues = append(v.issues, issue)
}

// lookupType resolves a node type against the registry. A type the registry
// does not hold is unknown, and a graph with an unknown type is not saved.
func (v *graphValidator) lookupType(nodeType string) (nodes.NodeType, bool) {
	return nodes.Default.Lookup(nodeType)
}
func (v *graphValidator) checkNodes() {
	delivered := deliveredInputs(v.wires)
	for _, step := range v.steps {
		nodeType, known := v.types[step.ID]
		if !known {
			v.report(v.unknownType(step))
			continue
		}
		settings, err := wfexec.ParseNodeSettings(step.Metadata, v.policy)
		var settingErr *wfexec.SettingError
		if errors.As(err, &settingErr) {
			v.report(wftypes.GraphIssue{
				NodeID: step.ID, Field: settingErr.Key,
				Code: wftypes.IssueInvalidNodeSetting, Severity: wftypes.IssueSeverityError,
				Message: settingErr.Message,
			})
		}
		configured := configuredInputs(step, delivered[step.ID])
		v.checkTemplates(step, configured)
		v.checkRecordExpression(step, configured)
		v.checkEventTrigger(step, configured)
		v.checkDecisionTableNode(step, configured, delivered[step.ID])
		v.checkBusinessRuleNode(step, configured)
		v.checkRequiredInputs(step, nodeType, settings.PerItem, configured, delivered[step.ID])
		v.checkUnfinished(step, configured, delivered[step.ID])
		v.checkPlannedWait(step, configured)
	}
}

// The ERP event trigger and the inputs the event listener reads from it
// (service/triggers lists enabled triggers by these names).
const (
	erpEventTriggerType  = "receive-erp-event"
	erpEventTriggerEvent = "eventName"
	erpEventTriggerType_ = "entityType"
)

// checkEventTrigger refuses an ERP event trigger that could never fire: an
// event the ERP does not publish, or a record-type filter naming a type the
// ERP does not have. Saved, such a trigger used to be dropped in silence (the
// event listener only indexes known events), so the workflow looked live and
// never ran.
func (v *graphValidator) checkEventTrigger(step wftypes.Node, configured map[string]any) {
	if step.Type != erpEventTriggerType {
		return
	}
	if name, _ := configured[erpEventTriggerEvent].(string); strings.TrimSpace(name) != "" &&
		!expressions.HasTemplate(name) && erp.ResolveEventName(name) == "" {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: erpEventTriggerEvent,
			Code: wftypes.IssueUnknownTriggerEvent, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("the trigger listens for %q, which is not an event the ERP publishes, so the workflow would never start; pick an event from the list", strings.TrimSpace(name)),
			Params:  map[string]any{"eventName": strings.TrimSpace(name)},
		})
	}
	if recordType, _ := configured[erpEventTriggerType_].(string); strings.TrimSpace(recordType) != "" &&
		!expressions.HasTemplate(recordType) && !knownRecordType(strings.TrimSpace(recordType)) {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: erpEventTriggerType_,
			Code: wftypes.IssueUnknownRecordType, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("the trigger only accepts records of type %q, which the ERP does not have, so no event could pass it", strings.TrimSpace(recordType)),
			Params:  map[string]any{"entityType": strings.TrimSpace(recordType)},
		})
	}
}

const (
	decisionTableNodeType = "decision-table"
	businessRuleNodeType  = "business-rule"
	tableIDField          = "tableId"
	ruleKeyField          = "ruleKey"
)

func isResolvedTableRefPrefix(ref string) bool {
	return strings.HasPrefix(ref, "draft:") ||
		strings.HasPrefix(ref, "rev:") ||
		strings.HasPrefix(ref, "tpl:")
}

// checkDecisionTableNode refuses unsafe or non-runnable table references on
// decision-table steps at save time: edges feeding tableId, internal engine
// references (draft:/rev:/tpl:), and template placeholders (platform-default,
// tenant-default, template-table).
func (v *graphValidator) checkDecisionTableNode(step wftypes.Node, configured map[string]any, delivered map[string]bool) {
	if step.Type != decisionTableNodeType {
		return
	}
	if delivered[tableIDField] {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: tableIDField,
			Code: wftypes.IssueInvalidDecisionTableRef, Severity: wftypes.IssueSeverityError,
			Message: "decision-table step evaluates the table configured in its settings; remove the connection into tableId",
		})
		return
	}
	tableID, _ := configured[tableIDField].(string)
	tableID = strings.TrimSpace(tableID)
	if tableID == "" && step.Metadata != nil {
		tableID = strings.TrimSpace(step.Metadata[tableIDField])
	}
	if tableID == "" || expressions.HasTemplate(tableID) {
		return
	}
	if isResolvedTableRefPrefix(tableID) {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: tableIDField,
			Code: wftypes.IssueInvalidDecisionTableRef, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("decision table reference %q is an internal engine ref and cannot be saved in a workflow; select a stored decision table", tableID),
			Params:  map[string]any{"tableId": tableID},
		})
		return
	}
	if decisiontable.IsSyntheticTableID(tableID) {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: tableIDField,
			Code: wftypes.IssueInvalidDecisionTableRef, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("decision table %q is a template placeholder; choose a stored decision table or use a Business Rule step", tableID),
			Params:  map[string]any{"tableId": tableID},
		})
	}
}

// checkBusinessRuleNode refuses unknown rule keys and multi-step process rules
// (which wait for signals and cannot be decided in a single workflow step).
func (v *graphValidator) checkBusinessRuleNode(step wftypes.Node, configured map[string]any) {
	if step.Type != businessRuleNodeType {
		return
	}
	ruleKey, _ := configured[ruleKeyField].(string)
	ruleKey = strings.TrimSpace(ruleKey)
	if ruleKey == "" || expressions.HasTemplate(ruleKey) {
		return
	}
	entry := workflowcatalog.EntryOrCustomByKey(ruleKey)
	if entry == nil {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: ruleKeyField,
			Code: wftypes.IssueInvalidBusinessRule, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("%q is not a known business rule or custom table key; pick one from Logic Studio", ruleKey),
			Params:  map[string]any{"ruleKey": ruleKey},
		})
		return
	}
	if entry.StandsBeforeAChange() {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: ruleKeyField,
			Code: wftypes.IssueInvalidBusinessRule, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("%q decides on its own when the change is made, so a workflow step cannot run it", entry.Title),
			Params:  map[string]any{"ruleKey": ruleKey},
		})
		return
	}
	if strings.EqualFold(entry.Kind, "process") || strings.EqualFold(entry.Representation, "process") {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: ruleKeyField,
			Code: wftypes.IssueInvalidBusinessRule, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("%q is a multi-step process rule and cannot be evaluated in a single Business Rule step", ruleKey),
			Params:  map[string]any{"ruleKey": ruleKey},
		})
	}
}

// knownRecordType reports whether the ERP has a record type of that name: one
// a module manifest declares, one with a registered CRUD service, or one its
// module only announces. Events carry the type under the name the module
// registered it with.
func knownRecordType(name string) bool {
	if _, ok := entityregistry.Get(name); ok {
		return true
	}
	if _, ok := recordfields.AnnouncedFields(name); ok {
		return true
	}
	return crud.DefaultRegistry().Get(name) != nil
}

func (v *graphValidator) unknownType(step wftypes.Node) wftypes.GraphIssue {
	issue := wftypes.GraphIssue{
		NodeID: step.ID, Code: wftypes.IssueUnknownNodeType, Severity: wftypes.IssueSeverityError,
		Message: "unknown node type " + step.Type,
		Params:  map[string]any{"nodeType": step.Type},
	}
	return issue
}

// deliveredInputs lists, per node, the inputs an edge delivers a value to.
func deliveredInputs(wires []wftypes.Edge) map[string]map[string]bool {
	delivered := make(map[string]map[string]bool)
	for _, wire := range wires {
		if wire.TargetInput == "" {
			continue
		}
		if delivered[wire.Target] == nil {
			delivered[wire.Target] = make(map[string]bool)
		}
		delivered[wire.Target][wire.TargetInput] = true
	}
	return delivered
}

// configuredInputs returns the values the author set on a node that a run
// will actually use: an input an edge delivers to is replaced by that value,
// and an opaque payload is data, not configuration.
func configuredInputs(step wftypes.Node, delivered map[string]bool) map[string]any {
	configured := make(map[string]any, len(step.Inputs))
	for _, p := range step.Inputs {
		if _, opaque := p.Value.(wftypes.Opaque); opaque || p.Value == nil || delivered[p.Name] {
			continue
		}
		configured[p.Name] = p.Value
	}
	return configured
}

// checkTemplates compiles every {{ }} template of a node. A template that
// cannot compile fails its step on every run.
func (v *graphValidator) checkTemplates(step wftypes.Node, configured map[string]any) {
	for _, p := range step.Inputs {
		value, used := configured[p.Name]
		if !used {
			continue
		}
		for _, problem := range expressions.CheckTemplates(value) {
			v.report(wftypes.GraphIssue{
				NodeID: step.ID, Field: p.Name,
				Code: wftypes.IssueInvalidExpression, Severity: wftypes.IssueSeverityWarning,
				Message: fmt.Sprintf("input %q: %s", p.Name, problem),
				Params:  map[string]any{"input": p.Name, "expression": problem.Expression},
			})
		}
		// A read of a step the workflow does not have renders empty on every run.
		for _, ref := range expressions.TemplateNodeRefs(value) {
			if v.exists[ref.NodeID] {
				continue
			}
			v.report(wftypes.GraphIssue{
				NodeID: step.ID, Field: p.Name,
				Code: wftypes.IssueInvalidExpression, Severity: wftypes.IssueSeverityWarning,
				Message: fmt.Sprintf("input %q: %s reads step %q, which this workflow does not have", p.Name, ref.Expression, ref.NodeID),
				Params:  map[string]any{"input": p.Name, "expression": ref.Expression},
			})
		}
	}
}

// recordExpressionInputs names, per node type, the input that holds a bare
// CEL expression evaluated against a record (a condition such as
// amount > 1000) rather than a {{ }} template.
var recordExpressionInputs = map[string]string{
	"erp-condition":  "cel_expression",
	"cel-expression": "expression",
}

// checkRecordExpression compiles a node's condition the way it is evaluated
// at run time: fields of the record are bare names, so only a syntax error or
// an unknown function can be caught here.
func (v *graphValidator) checkRecordExpression(step wftypes.Node, configured map[string]any) {
	field, hasExpression := recordExpressionInputs[step.Type]
	if !hasExpression {
		return
	}
	expression, _ := configured[field].(string)
	if strings.TrimSpace(expression) == "" || expressions.HasTemplate(expression) {
		return
	}
	if err := plogic.CompileRecord(expression); err != nil {
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Field: field,
			Code: wftypes.IssueInvalidExpression, Severity: wftypes.IssueSeverityWarning,
			Message: fmt.Sprintf("input %q: %s", field, expressions.ConciseError(err)),
			Params:  map[string]any{"input": field, "expression": expression},
		})
	}
}

func (v *graphValidator) checkRequiredInputs(step wftypes.Node, nodeType nodes.NodeType, perItem bool, configured map[string]any, delivered map[string]bool) {
	for _, def := range nodeType.Inputs {
		_, set := configured[def.Name]
		metaTableID := step.Type == decisionTableNodeType && def.Name == tableIDField && strings.TrimSpace(step.Metadata[tableIDField]) != ""
		// A per-item node receives each element as its "item" input.
		if !def.Required || set || metaTableID || delivered[def.Name] || hasOpaqueInput(step, def.Name) || (perItem && def.Name == "item") {
			continue
		}
		v.missing(step, def.Name)
	}
}

func (v *graphValidator) missing(step wftypes.Node, input string) {
	v.report(wftypes.GraphIssue{
		NodeID: step.ID, Field: input,
		Code: wftypes.IssueMissingRequiredInput, Severity: wftypes.IssueSeverityWarning,
		Message: fmt.Sprintf("required input %q has no value and nothing is connected to it", input),
		Params:  map[string]any{"input": input},
	})
}

// checkUnfinished warns of a setting that is needed only because of what else
// is chosen in the step, such as the role that decides an approval.
func (v *graphValidator) checkUnfinished(step wftypes.Node, configured map[string]any, delivered map[string]bool) {
	instance, _ := nodes.Default.Create(step.Type)
	checker, ok := instance.(nodes.UnfinishedChecker)
	if !ok {
		return
	}
	settings := nodes.Settings{Known: make(map[string]string, len(configured)), Later: make(map[string]bool, len(delivered))}
	for _, p := range step.Inputs {
		if value, set := configured[p.Name]; set && !expressions.HasTemplate(value) {
			settings.Known[p.Name] = nodes.CoerceString(value)
		} else {
			settings.Later[p.Name] = set || hasOpaqueInput(step, p.Name)
		}
	}
	for name := range delivered {
		settings.Later[name] = true
	}
	for _, name := range checker.Unfinished(settings) {
		v.missing(step, name)
	}
}

func hasOpaqueInput(step wftypes.Node, name string) bool {
	for _, p := range step.Inputs {
		if _, opaque := p.Value.(wftypes.Opaque); opaque && p.Name == name {
			return true
		}
	}
	return false
}

// checkPlannedWait rejects a pause longer than the engine can hold. Only
// values known at save time can be judged: an input that is a template, or
// that an edge delivers, is checked when the step runs.
func (v *graphValidator) checkPlannedWait(step wftypes.Node, configured map[string]any) {
	instance, ok := nodes.Default.Create(step.Type)
	if !ok {
		return
	}
	waiter, waits := instance.(wfexec.PlannedWaiter)
	if !waits {
		return
	}
	known := make(map[string]any, len(configured))
	for name, value := range configured {
		if !expressions.HasTemplate(value) {
			known[name] = value
		}
	}
	_, err := waiter.PlannedWait(known)
	var limit *wftypes.DelayLimitError
	if !errors.As(err, &limit) {
		return
	}
	v.report(wftypes.GraphIssue{
		NodeID: step.ID, Field: limit.Input,
		Code: wftypes.IssueDelayTooLong, Severity: wftypes.IssueSeverityError,
		Message: fmt.Sprintf("%s; a run waits in place, so longer pauses are not supported", limit.Error()),
		Params: map[string]any{
			"input":       limit.Input,
			"requestedMs": limit.Requested.Milliseconds(),
			"maxMs":       limit.Max.Milliseconds(),
		},
	})
}
