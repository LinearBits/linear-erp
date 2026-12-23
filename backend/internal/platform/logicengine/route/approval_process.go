package route

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Keys of ApprovalWorkflow.raw_payload that tie an approval request to the
// approval.route process run waiting for its decision, and that record what
// became of the run when the request was closed.
const (
	approvalRunIDKey      = "process_run_id"
	approvalWaitNodeKey   = "process_wait_node_id"
	approvalWaitSignalKey = "process_wait_signal"
	approvalDeliveryKey   = "process_delivery"
	// approvalRequesters lists the users who may not decide the request: who
	// submitted it and who entered the record.
	approvalRequesters = approvalchain.RuleRequestersKey
)

// ApprovalProcess is the wait step of an approval.route process run: the step
// the decision of an approval request answers.
type ApprovalProcess struct {
	RunID      string
	WaitNodeID string
	SignalName string
}

// AddTo records the link on the raw_payload of the approval request created
// for the run. A nil link records nothing.
func (p *ApprovalProcess) AddTo(rawPayload map[string]any) {
	if p == nil {
		return
	}
	rawPayload[approvalRunIDKey] = p.RunID
	rawPayload[approvalWaitNodeKey] = p.WaitNodeID
	rawPayload[approvalWaitSignalKey] = p.SignalName
}

// Release cancels a run that no approval request will answer: the caller
// started it through EvaluateApprovalRoute and then did not create a request
// for it. A run that is gone or has already finished needs no release.
func (p *ApprovalProcess) Release(ctx context.Context) error {
	if p == nil {
		return nil
	}
	if _, err := process.Cancel(ctx, p.RunID); err != nil && !apperr.IsNotFound(err) && !apperr.IsConflict(err) {
		return fmt.Errorf("release approval process run %s: %w", p.RunID, err)
	}
	return nil
}

// ApprovalProcessOf reads the link from an approval request row. It is nil
// when the request is not waited for by a process run.
func ApprovalProcessOf(approval map[string]any) *ApprovalProcess {
	raw := approvalRawPayload(approval)
	runID := payloadString(raw, approvalRunIDKey)
	if runID == "" {
		return nil
	}
	return &ApprovalProcess{
		RunID:      runID,
		WaitNodeID: payloadString(raw, approvalWaitNodeKey),
		SignalName: payloadString(raw, approvalWaitSignalKey),
	}
}

// KeepApprovalProcessLink makes a client's create or update of an approval
// request leave the request's process link alone. Deciding a request signals
// the run its link names, so the link and the delivery record are written by
// the server only: in a raw_payload the client supplied they are reset to
// what stored (the request's current row; nil for a new request) holds. The
// requesters the server recorded are kept the same way.
func KeepApprovalProcessLink(stored, payload map[string]any) {
	if _, supplied := payload["raw_payload"]; !supplied {
		return
	}
	rawPayload := maps.Clone(approvalRawPayload(payload))
	if rawPayload == nil {
		rawPayload = map[string]any{}
	}
	current := approvalRawPayload(stored)
	for _, key := range []string{approvalRunIDKey, approvalWaitNodeKey, approvalWaitSignalKey, approvalDeliveryKey, approvalRequesters} {
		if value, held := current[key]; held {
			rawPayload[key] = value
		} else {
			delete(rawPayload, key)
		}
	}
	payload["raw_payload"] = rawPayload
}

// Statuses that close an approval request.
const (
	ApprovalApproved  = "approved"
	ApprovalRejected  = "rejected"
	ApprovalCancelled = "cancelled"
)

// ApprovalDecision is how an approval request was closed.
type ApprovalDecision struct {
	// Status is ApprovalApproved, ApprovalRejected or ApprovalCancelled.
	Status string
	// Reason is the approver's reason, when one was given.
	Reason string
	// DecidedBy is the id of the user who closed the request and
	// DecidedByRole the role they acted in; both are empty when the system
	// closed it.
	DecidedBy     string
	DecidedByRole string
	// SelfApproved marks a decision the requester made because nobody else
	// could decide the request (CanSelfApprove).
	SelfApproved bool
	// OnBehalfOf is the absent approver the decider stood in for (StandInFor).
	OnBehalfOf string
}

// What became of the process run when its approval request was closed.
const (
	// DeliveryResumed: the run received the decision and continues.
	DeliveryResumed = "resumed"
	// DeliveryCancelled: the run was cancelled with the request.
	DeliveryCancelled = "cancelled"
	// DeliveryNotWaiting: the run had already left the wait step the request
	// stood for (answered or cancelled elsewhere, failed, or finished).
	DeliveryNotWaiting = "not_waiting"
	// DeliveryNotFound: the run does not exist in the request's tenant and company.
	DeliveryNotFound = "not_found"
)

// ApprovalDelivery records what became of the process run linked to an
// approval request when the request was closed.
type ApprovalDelivery struct {
	Outcome  string
	Decision string
	At       time.Time
}

// RawPayload returns the raw_payload of approval with the delivery recorded
// in it, for the caller to store on the request.
func (d *ApprovalDelivery) RawPayload(approval map[string]any) map[string]any {
	raw := maps.Clone(approvalRawPayload(approval))
	if raw == nil {
		raw = map[string]any{}
	}
	raw[approvalDeliveryKey] = map[string]any{
		"outcome":  d.Outcome,
		"decision": d.Decision,
		"at":       d.At.UTC().Format(time.RFC3339),
	}
	return raw
}

// DeliverApprovalDecision tells the process run that waits for approval how
// the request was closed: an approval or rejection answers the run's wait step
// with {decision, reason?, decided_by?, approval_id, entity_type, entity_id},
// and a cancellation cancels the run. It returns nil when the request is not
// linked to a run.
//
// The delivery takes part in the transaction of ctx, so the run moves if and
// only if the request's new status commits. A run that cannot take the
// decision any more is an outcome, not an error: the request is closed either
// way. An error means the delivery could not be attempted and the caller must
// not commit the decision without it.
func DeliverApprovalDecision(ctx context.Context, approval map[string]any, decision ApprovalDecision) (*ApprovalDelivery, error) {
	link := ApprovalProcessOf(approval)
	if link == nil {
		return nil, nil
	}
	delivery := &ApprovalDelivery{Decision: decision.Status, At: time.Now()}
	var err error
	switch decision.Status {
	case ApprovalApproved, ApprovalRejected:
		delivery.Outcome = DeliveryResumed
		_, err = process.Signal(ctx, link.RunID, process.Answer{
			SignalName: link.SignalName,
			WaitNodeID: link.WaitNodeID,
			Payload:    approvalDecisionPayload(approval, decision),
		})
	case ApprovalCancelled:
		delivery.Outcome = DeliveryCancelled
		_, err = process.Cancel(ctx, link.RunID)
	default:
		return nil, fmt.Errorf("approval status %q is not a decision a process run can take", decision.Status)
	}
	switch {
	case err == nil:
	case apperr.IsNotFound(err):
		delivery.Outcome = DeliveryNotFound
	case apperr.IsConflict(err):
		delivery.Outcome = DeliveryNotWaiting
	default:
		return nil, fmt.Errorf("deliver approval decision to process run %s: %w", link.RunID, err)
	}
	logApprovalDelivery(ctx, approval, link, delivery, err)
	return delivery, nil
}

// approvalDecisionPayload is the answer a waiting approval.route run receives.
// Its keys are snake_case like the rest of the rule's context, which the
// steps behind the wait read it from.
func approvalDecisionPayload(approval map[string]any, decision ApprovalDecision) map[string]any {
	payload := map[string]any{
		"decision":    decision.Status,
		"approval_id": payloadString(approval, "id"),
		"entity_type": payloadString(approval, "entity_type"),
		"entity_id":   payloadString(approval, "entity_id"),
	}
	if reason := strings.TrimSpace(decision.Reason); reason != "" {
		payload["reason"] = reason
	}
	if decision.DecidedBy != "" {
		payload["decided_by"] = decision.DecidedBy
	}
	return payload
}

// IsRequester reports whether userID submitted the request or entered its
// record (the requesters SubmitEntityApproval recorded): they may not decide it.
func IsRequester(approval map[string]any, userID string) bool {
	userID = strings.TrimSpace(userID)
	return userID != "" && slices.Contains(approvalchain.RuleRequesters(approval), userID)
}

// CanSelfApprove reports whether the user of ctx, a requester of the
// approval.route request approval, may decide it anyway: they administer the
// company, one of their roles is among the request's approvers, and no other
// user can decide it. It reads the company's role assignments in ctx's
// transaction.
func CanSelfApprove(ctx context.Context, approval map[string]any) (bool, error) {
	if !workflowsettings.Current(ctx).AllowAdminSelfApproval {
		return false, nil
	}
	scope := tenant.FromContext(ctx)
	if !IsRequester(approval, scope.UserID) || !scope.HasRole(approvalchain.IsAdminRole) {
		return false, nil
	}
	approvers := RequiredApproverRoles(approval)
	if !slices.ContainsFunc(approvers, func(required string) bool {
		return approvalchain.RoleSatisfies(required, scope.RoleNames()...)
	}) {
		return false, nil
	}
	others, err := approvalchain.OtherApproverExists(ctx, approvers, approvalchain.RuleRequesters(approval))
	return !others, err
}

// DecidesByRole reports whether one of the scope's own roles decides the
// approval.route request approval: a role it waits for or one above it, or,
// when it names none, a workspace administrator.
func DecidesByRole(approval map[string]any, scope tenant.Scope) bool {
	required := RequiredApproverRoles(approval)
	if len(required) == 0 {
		role := strings.ToLower(strings.TrimSpace(scope.Role))
		return role == "tenant_admin" || role == "admin"
	}
	return slices.ContainsFunc(required, func(role string) bool {
		return approvalchain.RoleSatisfies(role, scope.RoleNames()...)
	})
}

// StandInFor is the absent approver the caller of ctx may decide the
// approval.route request approval for, nil when there is none. It reads in ctx's
// transaction.
func StandInFor(ctx context.Context, approval map[string]any) (*approvalchain.StandIn, error) {
	return approvalchain.RoleStandIn(ctx, approval, RequiredApproverRoles(approval))
}

// RequiredApproverRoles reads the approver roles of an approval.route
// request (its required_approvers).
func RequiredApproverRoles(approval map[string]any) []string {
	var out []string
	for _, role := range storedJSON[[]any](approval["required_approvers"]) {
		if text, _ := role.(string); strings.TrimSpace(text) != "" {
			out = append(out, strings.ToLower(strings.TrimSpace(text)))
		}
	}
	return out
}

// approvalRawPayload reads the raw_payload of an approval request row.
func approvalRawPayload(approval map[string]any) map[string]any {
	return storedJSON[map[string]any](approval["raw_payload"])
}

func payloadString(payload map[string]any, key string) string {
	text, _ := payload[key].(string)
	return strings.TrimSpace(text)
}

func logApprovalDelivery(ctx context.Context, approval map[string]any, link *ApprovalProcess, delivery *ApprovalDelivery, cause error) {
	scope := tenant.FromContext(ctx)
	level := slog.LevelInfo
	if cause != nil {
		level = slog.LevelWarn
	}
	attrs := []slog.Attr{
		slog.String("module", "logicengine"),
		slog.String("operation", "approval_decision_delivered"),
		slog.String("approval_id", payloadString(approval, "id")),
		slog.String("process_run_id", link.RunID),
		slog.String("decision", delivery.Decision),
		slog.String("outcome", delivery.Outcome),
		slog.String("tenant_id", scope.TenantID),
		slog.String("company_id", scope.CompanyID),
	}
	if cause != nil {
		attrs = append(attrs, logging.ErrorAttr(cause))
	}
	logging.InfraEvent(ctx, level, "logicengine.approval_route.decision_delivered", attrs...)
}
