package erp

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

// --- erp-record-action ---
//
// A lifecycle status (approved, rejected, submitted, shipped, ...) cannot be
// set by updating a record: the ERP function that owns the transition posts
// its journals, checks approval limits and stamps who decided. This node runs
// that function for the user the run acts for. The verbs come from the ERP
// itself: every lifecycle function a module registers (functions.Lifecycle,
// listed in erp_catalog.gen.go) is a verb of its entity type. Where the ERP
// itself treats a status as a plain edit (sending an invoice, completing a
// task), the action is that edit, under the same generic-write policy as
// erp-update-entity.
//
// Approving or rejecting a record that waits in the Approvals inbox decides
// its pending approval request (decideApprovalRequest), as its approver
// would there: the request's chain moves the record. Only a record with no
// pending request (filed before approval requests, or below every chain) is
// decided by the record's own approve or reject function, where it has one.

type RecordActionNode struct{}

// recordAction is how one action of one entity type is performed.
type recordAction struct {
	// function is the ERP function behind the action; empty when the action
	// is a plain status edit.
	function string
	// idKey is the payload field that carries the record id.
	idKey string
	// fixed are payload fields the action always sends.
	fixed map[string]any
	// reasonKey is the payload field the reason input goes to; empty when the
	// function takes no reason. reasonRequired: the function refuses to act
	// without one.
	reasonKey      string
	reasonRequired bool
	// status is what a plain status edit sets.
	status string
	// approvalRecord is the approval record type (approvalchain.Record*) of
	// an action that decides the record's pending approval request, and
	// decision what it decides (approved or rejected). function, when set,
	// decides a record that has no pending request.
	approvalRecord, decision string
}

// takesReason reports whether the action records a reason, and whether it
// refuses to act without one. A rejection decided through an approval
// request always needs one (decideApprovalRequest refuses it otherwise).
func (a recordAction) takesReason() (taken, required bool) {
	if a.decision != "" {
		return true, a.decision == approvalchain.StatusRejected
	}
	return a.reasonKey != "", a.reasonRequired
}

func statusEdit(status string) recordAction { return recordAction{status: status} }

// statusEdits are the lifecycle statuses the ERP sets from a plain save,
// with no function of its own: the entity's status rules are the only guard.
var statusEdits = map[string]map[string]string{
	"Quotation":  {"send": "sent", "accept": "accepted", "reject": "rejected", "cancel": "cancelled"},
	"SalesOrder": {"confirm": "confirmed", "cancel": "cancelled"},
	"Invoice":    {"send": "sent", "cancel": "cancelled"},
	"RFQ":        {"send": "sent", "cancel": "cancelled"},
	"Task":       {"complete": "completed"},
}

// approvalDecision names the approve and reject verbs that decide the pending
// approval request of one approval record type, on the entity type whose
// records the chain moves. A record type whose requests concern only one
// side of an entity (supplier bills among invoices, supplier payments among
// payments) or one field of it (a customer's credit limit) is named by the
// verb, so an author never approves "an invoice" that is a customer invoice
// with nothing pending.
type approvalDecision struct {
	record, entity, approve, reject string
}

var approvalDecisions = []approvalDecision{
	{approvalchain.RecordPurchaseOrder, "PurchaseOrder", "approve", "reject"},
	{approvalchain.RecordExpense, "Expense", "approve", "reject"},
	{approvalchain.RecordLeaveRequest, "LeaveRequest", "approve", "reject"},
	{approvalchain.RecordPayrollRun, "PayrollRun", "approve", "reject"},
	{approvalchain.RecordStockCount, "StockCount", "approve", "reject"},
	{approvalchain.RecordStockAdjustment, "StockAdjustment", "approve", "reject"},
	{approvalchain.RecordTimesheet, "Timesheet", "approve", "reject"},
	{approvalchain.RecordSalesOrder, "SalesOrder", "approve", "reject"},
	{approvalchain.RecordJournalEntry, "JournalEntry", "approve", "reject"},
	{approvalchain.RecordBudget, "Budget", "approve", "reject"},
	{approvalchain.RecordCustomerCreditLimit, "Customer", "approve_credit_limit", "reject_credit_limit"},
	{approvalchain.RecordSupplierBill, "Invoice", "approve_bill", "reject_bill"},
	{approvalchain.RecordSupplierPayment, "Payment", "approve_supplier_payment", "reject_supplier_payment"},
	{approvalchain.RecordCustomerRefund, "Payment", "approve_customer_refund", "reject_customer_refund"},
}

// ApprovalDecisionRecordTypes maps each approval record type the node decides
// to the entity type its records are.
func ApprovalDecisionRecordTypes() map[string]string {
	out := make(map[string]string, len(approvalDecisions))
	for _, decision := range approvalDecisions {
		out[decision.record] = decision.entity
	}
	return out
}

// recordActions lists, per entity type, the actions the node performs: the
// ERP's lifecycle functions, the plain status edits, and the approval
// decisions, which wrap the direct function of the same verb where the
// entity has one.
var recordActions = buildRecordActions()

func buildRecordActions() map[string]map[string]recordAction {
	out := map[string]map[string]recordAction{}
	add := func(entityType, verb string, action recordAction) {
		if out[entityType] == nil {
			out[entityType] = map[string]recordAction{}
		}
		out[entityType][verb] = action
	}
	for _, lifecycle := range erpLifecycles {
		entityType := canonicalEntityType(lifecycle.Entity)
		if entityType == "" {
			// The contract test in platform/app reports it; a verb on an
			// entity the API does not serve could never be run.
			continue
		}
		base := recordAction{
			function: lifecycle.Function, idKey: lifecycle.IDKey,
			reasonKey: lifecycle.ReasonKey, reasonRequired: lifecycle.ReasonRequired,
		}
		if lifecycle.ActionKey == "" {
			add(entityType, lifecycle.Verb, base)
			continue
		}
		for _, verb := range lifecycle.Actions {
			action := base
			action.fixed = map[string]any{lifecycle.ActionKey: verb}
			add(entityType, verb, action)
		}
	}
	for entityType, edits := range statusEdits {
		for verb, status := range edits {
			add(entityType, verb, statusEdit(status))
		}
	}
	for _, decision := range approvalDecisions {
		for verb, outcome := range map[string]string{
			decision.approve: approvalchain.StatusApproved, decision.reject: approvalchain.StatusRejected,
		} {
			direct := out[decision.entity][verb]
			direct.status = ""
			direct.approvalRecord, direct.decision = decision.record, outcome
			add(decision.entity, verb, direct)
		}
	}
	return out
}

// RecordActionInfo describes one action erp-record-action offers on an entity
// type: its verb, and whether it records a reason ("" when it takes none,
// "optional", or "required" when the ERP refuses to act without one).
type RecordActionInfo struct {
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}

// RecordActions lists the actions erp-record-action offers per entity type,
// each list sorted by verb.
func RecordActions() map[string][]RecordActionInfo {
	out := make(map[string][]RecordActionInfo, len(recordActions))
	for entityType, actions := range recordActions {
		list := make([]RecordActionInfo, 0, len(actions))
		for verb, action := range actions {
			info := RecordActionInfo{Action: verb}
			if taken, required := action.takesReason(); required {
				info.Reason = "required"
			} else if taken {
				info.Reason = "optional"
			}
			list = append(list, info)
		}
		slices.SortFunc(list, func(a, b RecordActionInfo) int { return strings.Compare(a.Action, b.Action) })
		out[entityType] = list
	}
	return out
}

// recordActionVerbs lists the verbs of each entity type, sorted.
func recordActionVerbs() map[string][]string {
	out := make(map[string][]string, len(recordActions))
	for entityType, actions := range recordActions {
		out[entityType] = slices.Sorted(maps.Keys(actions))
	}
	return out
}

func recordActionSchema() map[string]any {
	byEntity := recordActionVerbs()
	entityTypeNames := slices.Sorted(maps.Keys(byEntity))
	var all []string
	for _, actions := range byEntity {
		all = append(all, actions...)
	}
	slices.Sort(all)
	schema := inputOptions(map[string][]string{"entityType": entityTypeNames, "action": slices.Compact(all)})
	// actionsByEntityType narrows the action list once an entity type is chosen.
	narrowed := make(map[string]any, len(byEntity))
	for entityType, actions := range byEntity {
		list := make([]any, len(actions))
		for i, action := range actions {
			list[i] = action
		}
		narrowed[entityType] = list
	}
	schema["actionsByEntityType"] = narrowed
	return schema
}

var recordActionType = nodes.NodeType{
	ID: "erp-record-action", Name: "Record Action", Type: "erp-record-action",
	Category: nodes.CategoryERP, SideEffects: true,
	Description: "Approve, reject, submit, cancel or otherwise move an ERP record through its lifecycle, as the ERP's own action would. Approve and reject decide the record's pending approval request.",
	Icon:        "check-circle",
	Tags:        []string{"ERP", "Entity", "Approve", "Reject", "Submit", "Lifecycle"},
	Inputs: []nodes.Parameter{
		{Name: "entityType", Type: "string", Description: "Entity type of the record (e.g. PurchaseOrder, Expense, LeaveRequest)", Required: true},
		{Name: "entityId", Type: "string", Description: "ID of the record to act on", Required: true},
		{Name: "action", Type: "string", Description: "Action to perform (e.g. approve, reject, submit); the actions depend on the entity type", Required: true},
		{Name: "reason", Type: "string", Description: "Reason or comment recorded with the action, where the action takes one (a rejection needs it)"},
	},
	Outputs: []nodes.Parameter{
		{Name: "record", Type: "json", Description: "The record after the action"},
		{Name: "status", Type: "string", Description: "The record's status after the action"},
		{Name: "action", Type: "string", Description: "The action that was performed"},
		{Name: "result", Type: "json", Description: "What the ERP action returned (empty for a plain status edit)"},
	},
	ConfigSchema: recordActionSchema(),
}

// Unfinished names the reason of an action that the ERP refuses without one.
func (RecordActionNode) Unfinished(settings nodes.Settings) []string {
	if settings.Later["entityType"] || settings.Later["action"] || !settings.Missing("reason") {
		return nil
	}
	_, spec, err := findRecordAction(settings.Known["entityType"], strings.ToLower(strings.TrimSpace(settings.Known["action"])))
	if err != nil {
		return nil
	}
	if _, required := spec.takesReason(); !required {
		return nil
	}
	return []string{"reason"}
}

func (RecordActionNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	crud, err := envCRUD(nc)
	if err != nil {
		return notWritten(err), nil
	}
	entityID := nodes.CoerceString(nc.Inputs["entityId"])
	action := strings.ToLower(strings.TrimSpace(nodes.CoerceString(nc.Inputs["action"])))
	rawEntity := nodes.CoerceString(nc.Inputs["entityType"])
	entityType, spec, err := findRecordAction(rawEntity, action)
	if err != nil {
		if env, ok := nc.Env.(nodes.Env); ok {
			if resolver, ok := env.Functions.(nodes.LifecycleResolver); ok {
				if dyn, found := resolver.ResolveLifecycle(rawEntity, action); found {
					entityType = dyn.EntityType
					spec = recordAction{
						function:       dyn.Function,
						idKey:          dyn.IDKey,
						reasonKey:      dyn.ReasonKey,
						reasonRequired: dyn.ReasonRequired,
					}
					if dyn.ActionKey != "" {
						spec.fixed = map[string]any{dyn.ActionKey: action}
					}
					err = nil
				}
			}
		}
		if err != nil {
			return notWritten(err), nil
		}
	}
	if entityID == "" {
		return notWritten(errEntityIDRequired), nil
	}
	reason := strings.TrimSpace(nodes.CoerceString(nc.Inputs["reason"]))
	if _, required := spec.takesReason(); required && reason == "" {
		return notWritten(fmt.Errorf("a reason is required to %s a %s", action, entityType)), nil
	}

	// Reading the record first holds the action to the rows the user may see.
	if _, err := crud.Get(nc.Ctx, entityType, entityID); err != nil {
		return notWritten(err), nil
	}
	record, result, err := spec.perform(nc, crud, entityType, entityID, reason)
	if err != nil {
		var performed *performedError
		if errors.As(err, &performed) {
			// The action went through; trying the step again would repeat it.
			return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
		}
		return notWritten(err), nil
	}
	return nodes.NodeResult{Outputs: nodes.NormalizeOutputs(map[string]any{
		"record": record,
		"status": nodes.CoerceString(record["status"]),
		"action": action,
		"result": result,
	})}, nil
}

// findRecordAction resolves the entity type to its catalog spelling and the
// action to how it is performed.
func findRecordAction(entityType, action string) (string, recordAction, error) {
	canonical, err := requireEntity(entityType, opRead)
	if err != nil {
		return "", recordAction{}, err
	}
	actions, ok := recordActions[canonical]
	if !ok {
		return "", recordAction{}, fmt.Errorf("%s has no workflow actions; entity types with actions: %s",
			canonical, strings.Join(slices.Sorted(maps.Keys(recordActions)), ", "))
	}
	spec, ok := actions[action]
	if !ok {
		return "", recordAction{}, fmt.Errorf("unknown action %q for %s; use one of: %s",
			action, canonical, strings.Join(slices.Sorted(maps.Keys(actions)), ", "))
	}
	return canonical, spec, nil
}

// perform runs the action and returns the record as it is afterwards, plus
// the ERP function's own result when a function did the work.
func (a recordAction) perform(nc nodes.NodeContext, crud nodes.EntityCRUD, entityType, entityID, reason string) (map[string]any, any, error) {
	if a.function == "" && a.decision == "" {
		record, err := crud.Update(nc.Ctx, entityType, entityID, map[string]any{"status": a.status})
		return record, nil, err
	}
	env, _ := nc.Env.(nodes.Env)
	if env.Functions == nil {
		return nil, nil, fmt.Errorf("ERP actions are not configured")
	}
	function, payload := a.function, map[string]any{}
	if a.decision != "" {
		pending, err := pendingApproval(nc, crud, a.approvalRecord, entityID)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case pending != "":
			function, payload = fnDecideApproval, map[string]any{"approval_id": pending, "decision": a.decision}
			if reason != "" {
				payload["reason"] = reason
			}
		case a.function == "":
			return nil, nil, fmt.Errorf("%s %s has no pending approval request to decide", entityType, entityID)
		}
	}
	if function == a.function {
		payload = maps.Clone(a.fixed)
		if payload == nil {
			payload = map[string]any{}
		}
		payload[a.idKey] = entityID
		if reason != "" && a.reasonKey != "" {
			payload[a.reasonKey] = reason
		}
	}
	result, err := env.Functions.Call(nc.Ctx, function, payload)
	if err != nil {
		return nil, nil, err
	}
	record, err := crud.Get(nc.Ctx, entityType, entityID)
	if err != nil {
		return nil, nil, &performedError{fmt.Errorf("%s was performed, but the record could not be read back: %w", function, err)}
	}
	return record, result, nil
}

// performedError is a failure that came after the action itself went through.
type performedError struct{ err error }

func (e *performedError) Error() string { return e.err.Error() }
func (e *performedError) Unwrap() error { return e.err }

// fnDecideApproval decides an approval request as its approver would in the
// Approvals inbox.
const fnDecideApproval = "decideApprovalRequest"

// pendingApproval returns the id of the record's pending approval request of
// recordType that the run's user can see, or "" when there is none.
func pendingApproval(nc nodes.NodeContext, crud nodes.EntityCRUD, recordType, entityID string) (string, error) {
	rows, _, err := crud.List(nc.Ctx, approvalchain.RequestEntity, map[string]any{
		"entity_type": recordType, "entity_id": entityID, "status": approvalchain.StatusPending,
	}, 1, 0)
	if err != nil {
		return "", fmt.Errorf("find the pending approval request: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return nodes.CoerceString(rows[0]["id"]), nil
}

func init() {
	nodes.Register[RecordActionNode](recordActionType)
}
