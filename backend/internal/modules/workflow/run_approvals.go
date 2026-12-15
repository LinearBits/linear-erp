package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RunApprovalRecordType is ApprovalWorkflow.entity_type of the approval
// request a workflow run's "Request approval" step waits for; entity_id is
// the run's execution id.
const RunApprovalRecordType = "workflow_run"

// runApprovals creates the approval requests parked runs wait for. Such a
// request is a one-stage chain request: the chain rules decide who may act on
// it (the role or the user the step names, never the requesters), the
// Approvals inbox shows it like any other, and its decision moves the run
// through the outcome registered for RunApprovalRecordType.
type runApprovals struct {
	crud plugincaps.CRUDPort
}

func (a runApprovals) RequestApproval(ctx context.Context, req workflowsvc.RunApprovalRequest) (string, error) {
	roles, err := approvalchain.LoadRoles(ctx, a.crud)
	if err != nil {
		return "", err
	}
	approver := approvalchain.Approver{Type: approvalchain.ApproverUser, UserID: req.Ask.Approver}
	if req.Ask.ApproverType == nodes.ApproverUser {
		// The step names one person. Someone who left the company (or an id
		// that never was a user of it), or whose role has no right to decide
		// approval requests, could not decide, and the run would wait until
		// the request expired: fail at the step instead.
		if tx := db.TxFromContext(ctx); tx != nil {
			problem, err := approvalchain.CheckNamedApprover(ctx, tx, req.Ask.Approver)
			if err != nil {
				return "", err
			}
			if problem != "" {
				return "", apperr.Validation("the user this step asks for approval " + problem + "; choose another approver in the step")
			}
		}
	}
	if req.Ask.ApproverType != nodes.ApproverUser {
		// The step names a role: a built-in approver role, or one of the
		// company's custom roles based on one.
		if approver, err = approvalchain.ResolveApproverRole(req.Ask.Approver, roles); err != nil {
			return "", err
		}
	}
	name := strings.TrimSpace(req.WorkflowName)
	if name == "" {
		name = "Workflow"
	}
	chain := approvalchain.Chain{
		ID:         "workflow:" + req.WorkflowID,
		Name:       name,
		RecordType: RunApprovalRecordType,
		Active:     true,
		Stages:     []approvalchain.Stage{{Name: req.Ask.Title, Approver: approver, RequiredApprovals: 1}},
	}
	if req.Ask.EscalateAfterHours > 0 && req.Ask.EscalateToRole != "" {
		escalateTo, err := approvalchain.ResolveApproverRole(req.Ask.EscalateToRole, roles)
		if err != nil {
			return "", err
		}
		chain.Stages[0].SLAHours = req.Ask.EscalateAfterHours
		chain.Stages[0].EscalateTo = &escalateTo
	}
	record, err := approvalchain.NewRequest(chain, RunApprovalRecordType, req.ExecutionID, req.Ask.RequesterIDs, time.Now())
	if err != nil {
		return "", err
	}
	payload := record["raw_payload"].(map[string]any)
	payload["reference"] = req.Ask.Title
	payload["title"] = req.Ask.Title
	if req.Ask.Message != "" {
		payload["message"] = req.Ask.Message
	}
	payload["workflow_id"] = req.WorkflowID
	if req.RecordType != "" && req.RecordID != "" {
		payload["record_type"], payload["record_id"] = req.RecordType, req.RecordID
	}
	scope := tenant.FromContext(ctx)
	record["tenant_id"], record["company_id"] = scope.TenantID, scope.CompanyID
	// The run acts as the system: the request is the doing of whoever caused
	// the event the run is about, and the inbox shows them as "Requested by".
	if len(req.Ask.RequesterIDs) > 0 {
		record["created_by_id"] = req.Ask.RequesterIDs[0]
	}
	created, err := a.crud.Create(ctx, approvalchain.RequestEntity, record)
	if err != nil {
		return "", fmt.Errorf("create approval request for run %s: %w", req.ExecutionID, err)
	}
	// approval.requested goes out for a run's request as for any other.
	if err := approvalchain.PublishRequested(ctx, created); err != nil {
		return "", err
	}
	return conv.AsString(created["id"]), nil
}

// CancelApproval closes a request whose run no longer waits for it (the run
// was cancelled, or stopped because nobody decided in time), if it is still
// pending, recording who closed it and why.
func (a runApprovals) CancelApproval(ctx context.Context, approvalID, reason string) error {
	// The request is read under its row lock, the one a decision takes: a
	// decision made at this moment either lands first (the request is then
	// no longer pending and is left as decided) or waits for the cancellation
	// and is refused. Read without it, a decision that landed in between
	// would be overwritten with "cancelled". Outside a transaction the lock
	// lasts for the statement only.
	rows, _, err := a.crud.ListForUpdate(ctx, approvalchain.RequestEntity, map[string]any{"id": approvalID, "__skip_total": true}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	row := rows[0]
	if conv.AsString(row["status"]) != approvalchain.StatusPending {
		return nil
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		reason = "The workflow run was cancelled."
	}
	scope := tenant.FromContext(ctx)
	history, err := json.Marshal(append(approvalchain.History(row), map[string]any{
		approvalchain.HistoryDecisionKey: approvalchain.StatusCancelled,
		approvalchain.HistoryUserKey:     scope.UserID,
		approvalchain.HistoryRoleKey:     scope.Role,
		approvalchain.HistoryAtKey:       time.Now().UTC().Format(time.RFC3339),
		approvalchain.HistoryReasonKey:   reason,
	}))
	if err != nil {
		return err
	}
	updated, err := a.crud.Update(ctx, approvalchain.RequestEntity, approvalID, map[string]any{
		"status": approvalchain.StatusCancelled, approvalchain.HistoryField: json.RawMessage(history),
	})
	if err != nil {
		return err
	}
	return approvalchain.PublishDecided(ctx, updated)
}

// cancellationMessage is why a run stops when the caller of ctx cancelled
// its approval request: who did it, in their own words when they gave any.
func (a runApprovals) cancellationMessage(ctx context.Context, reason string) string {
	message := "The approval request was cancelled by " + a.actorName(ctx) + "."
	if reason = strings.TrimRight(strings.TrimSpace(reason), ". "); reason != "" {
		message += " Reason: " + reason + "."
	}
	return message
}

// actorName names the caller of ctx for people: their full name, else their
// email, else their role.
func (a runApprovals) actorName(ctx context.Context) string {
	scope := tenant.FromContext(ctx)
	if scope.UserID != "" {
		if user, err := a.crud.Get(ctx, "User", scope.UserID); err == nil && user != nil {
			for _, key := range []string{"full_name", "name", "email"} {
				if value := strings.TrimSpace(conv.AsString(user[key])); value != "" {
					return value
				}
			}
		}
	}
	if role := strings.TrimSpace(scope.Role); role != "" {
		return "a " + strings.ReplaceAll(role, "_", " ")
	}
	return "an administrator"
}

// wireRunApprovals lets workflow runs ask for approval: the service creates
// the requests, deciding one continues the run that waits for it, and
// cancelling one stops the run.
func (s *Service) wireRunApprovals(crud plugincaps.CRUDPort) {
	if crud == nil {
		return
	}
	approvals := runApprovals{crud: crud}
	s.runApprovals = approvals
	approvalchain.RegisterOutcome(RunApprovalRecordType, func(ctx context.Context, executionID, decision, reason string) error {
		if decision == approvalchain.StatusCancelled {
			return s.workflowSvc().AbandonApproval(ctx, executionID, approvals.cancellationMessage(ctx, reason))
		}
		return s.workflowSvc().DecideApproval(ctx, executionID, decision, reason)
	}, approvalchain.HandlesCancellation())
}
