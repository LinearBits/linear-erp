package flowcontrol

import (
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// --- workflow-request-approval ---

// Inputs of the request-approval step.
const (
	approverTypeInput   = "approverType"
	approverRoleInput   = "approverRole"
	approverUserInput   = "approverUserId"
	approvalTitleInput  = "title"
	approvalNoticeInput = "message"
	escalateHoursInput  = "escalateAfterHours"
	escalateRoleInput   = "escalateToRole"
)

// Outputs of the request-approval step. Exactly one of the two decision
// ports is emitted, so the steps wired to it run and the others are skipped.
const (
	ApprovedOutput = "approved"
	RejectedOutput = "rejected"
)

// RequestApprovalNode asks a role or a user to approve and parks the run
// until they decide in the Approvals inbox. The run then continues on the
// approved or the rejected port. A request an administrator cancels, or that
// nobody decides within the engine's limit, stops the run instead.
type RequestApprovalNode struct{}

var requestApprovalType = nodes.NodeType{
	ID: "workflow-request-approval", Name: "Request approval", Type: "workflow-request-approval",
	Category:    nodes.CategoryERP,
	Description: "Ask a role or a person to approve in the Approvals inbox. The run waits for the decision and continues on the approved or the rejected path.",
	Icon:        "user-check",
	Tags:        []string{"Approval", "Flow", "Wait"},
	Inputs: []nodes.Parameter{
		{Name: approverTypeInput, Type: "string", Description: `Who decides: "role" (anyone with the role) or "user" (one person); defaults to "role"`},
		{Name: approverRoleInput, Type: "string", Description: "Role that decides, when the approver is a role: company_admin, manager, supervisor, or one of the company's custom roles (by id or name) based on one of them"},
		{Name: approverUserInput, Type: "string", Description: "User who decides, when the approver is a user"},
		{Name: approvalTitleInput, Type: "string", Description: "What is asked, shown in the Approvals inbox", Required: true},
		{Name: approvalNoticeInput, Type: "string", Description: "Details for the approver"},
		{Name: escalateHoursInput, Type: "number", Description: "Hours the request may wait before the escalation role may decide it too; empty or 0 never escalates"},
		{Name: escalateRoleInput, Type: "string", Description: "Role that may also decide once the request is overdue (an approver role, or a custom role based on one)"},
	},
	Outputs: []nodes.Parameter{
		{Name: ApprovedOutput, Type: "boolean", Description: "Emitted when the request is approved"},
		{Name: RejectedOutput, Type: "boolean", Description: "Emitted when the request is rejected"},
		{Name: "decision", Type: "string", Description: `"approved" or "rejected"`},
		{Name: "reason", Type: "string", Description: "The approver's reason, when one was given"},
		{Name: "decidedBy", Type: "string", Description: "Id of the user who decided"},
		{Name: "approvalId", Type: "string", Description: "Id of the approval request"},
	},
}

func (RequestApprovalNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	text := func(name string) string { return strings.TrimSpace(nodes.CoerceString(nc.Inputs[name])) }
	ask := nodes.ApprovalAsk{Title: text(approvalTitleInput), Message: text(approvalNoticeInput)}
	if ask.Title == "" {
		return nodes.NodeResult{Error: "title is required: say what the approver is asked to approve"}, nil
	}
	switch kind := text(approverTypeInput); kind {
	case "", nodes.ApproverRole:
		ask.ApproverType, ask.Approver = nodes.ApproverRole, strings.ToLower(text(approverRoleInput))
		if ask.Approver == "" {
			return nodes.NodeResult{Error: "approverRole is required: name the role that decides"}, nil
		}
	case nodes.ApproverUser:
		ask.ApproverType, ask.Approver = nodes.ApproverUser, text(approverUserInput)
		if ask.Approver == "" {
			return nodes.NodeResult{Error: "approverUserId is required: name the user who decides"}, nil
		}
	default:
		return nodes.NodeResult{Error: `approverType must be "role" or "user"`}, nil
	}
	if hours := nodes.CoerceFloat64(nc.Inputs[escalateHoursInput]); hours > 0 {
		role := strings.ToLower(text(escalateRoleInput))
		if role == "" {
			return nodes.NodeResult{Error: "escalateToRole is required with escalateAfterHours: name the role an overdue request goes to"}, nil
		}
		ask.EscalateAfterHours, ask.EscalateToRole = int(math.Ceil(hours)), role
	}
	// Whoever caused the event the run is about may not approve it.
	if env, ok := nc.Env.(nodes.Env); ok && env.ERPTrigger != nil {
		ask.RequesterIDs = []string{env.ERPTrigger.ActorID}
	}
	return nodes.NodeResult{Outputs: nodes.ParkForDecision(ask)}, nil
}

// Unfinished names who is still to be chosen to decide.
func (RequestApprovalNode) Unfinished(settings nodes.Settings) []string {
	var missing []string
	need := func(name string) {
		if settings.Missing(name) {
			missing = append(missing, name)
		}
	}
	switch {
	case settings.Later[approverTypeInput]:
	case strings.TrimSpace(settings.Known[approverTypeInput]) == nodes.ApproverUser:
		need(approverUserInput)
	default:
		need(approverRoleInput)
	}
	if nodes.CoerceFloat64(settings.Known[escalateHoursInput]) > 0 {
		need(escalateRoleInput)
	}
	return missing
}

// ApprovalDecisionOutputs is what a request-approval step continues with once
// its request is decided.
func ApprovalDecisionOutputs(decision, reason, decidedBy, approvalID string) map[string]any {
	out := map[string]any{"decision": decision, "approvalId": approvalID}
	if decision == ApprovedOutput {
		out[ApprovedOutput] = true
	} else {
		out[RejectedOutput] = true
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		out["reason"] = reason
	}
	if decidedBy != "" {
		out["decidedBy"] = decidedBy
	}
	return out
}

func init() {
	nodes.Register[RequestApprovalNode](requestApprovalType)
}
