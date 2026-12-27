package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// payrollPolicyApprover is approved_by of a run the approval rules approved
// without asking anyone.
const payrollPolicyApprover = "policy:" + route.ApprovalRouteLogicKey

// SubmitPayrollRun asks for a calculated run's approval through the workflow.
// An active approval chain covering the run's net pay routes it through the
// chain's stages; otherwise the published approval.route rules name its
// approvers, or approve it outright. The approval request is created with
// the submission; its approvers decide it in the Approvals inbox, and the
// decision that closes it approves the run or sends it back
// (applyApprovalOutcome). Submitting a run that already waits returns its
// pending request.
func (p *payrollRunPort) SubmitPayrollRun(ctx context.Context, req payrolltypes.PayrollRunRequest) (payrolltypes.PayrollRunResult, error) {
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	var result payrolltypes.PayrollRunResult
	err := p.inTx(ctx, func(txCtx context.Context) error {
		run, status, err := lockRun(txCtx, p.crud, req.TenantID, req.CompanyID, req.PayrollRunID)
		if err != nil {
			return err
		}
		if status != runCalculated {
			return apperr.Validation(fmt.Sprintf("payroll run status %q cannot be submitted for approval; only calculated runs can be", status))
		}
		slips, err := runPayslips(txCtx, p.crud, req.CompanyID, req.PayrollRunID)
		if err != nil {
			return err
		}
		excluded := make([]string, 0, len(slips)+1)
		if creator := strings.TrimSpace(conv.FirstString(run, "created_by_id")); creator != "" {
			excluded = append(excluded, creator)
		}
		seenEmp := make(map[string]bool, len(slips))
		for _, slip := range slips {
			empID := strings.TrimSpace(conv.FirstString(slip, "employee_id"))
			if empID == "" || seenEmp[empID] {
				continue
			}
			seenEmp[empID] = true
			if emp, empErr := p.crud.Get(txCtx, "Employee", empID); empErr == nil && emp != nil {
				if uid := strings.TrimSpace(conv.FirstString(emp, "user_id")); uid != "" {
					excluded = append(excluded, uid)
				}
			}
		}
		decimals := runDecimals(run)
		net, _ := conv.AsFloat64(run["total_net"])
		scope := tenant.FromContext(txCtx)
		routed, err := route.SubmitEntityApproval(txCtx, p.crud, approvalchain.RecordPayrollRun, req.PayrollRunID,
			conv.FirstString(run, "run_number"), money.Round(net, decimals), scope.Role, excluded...)
		if err != nil {
			return err
		}
		if conv.AsString(routed["status"]) == approvalchain.StatusApproved {
			// The rules approve the run outright: nobody is asked, and the
			// policy is recorded as its approver.
			result, err = p.finalizeApproval(txCtx, req, run, slips, payrollPolicyApprover)
			return err
		}
		result = payrolltypes.PayrollRunResult{Status: approvalchain.StatusPending, ApprovalChain: conv.AsString(routed["approval_chain"])}
		if request, ok := routed["approval_workflow"].(map[string]any); ok {
			result.ApprovalRequestID = conv.FirstString(request, "id")
		}
		if existing, _ := routed["existing_workflow"].(bool); existing {
			result.AlreadyRequested = true
			return nil
		}
		return publishRunMove(txCtx, p.outbox, events.PayrollRunSubmitted, req.TenantID, req.CompanyID, req.PayrollRunID, run, runCalculated, runCalculated,
			map[string]any{"approval_request_id": result.ApprovalRequestID, "approval_chain": result.ApprovalChain})
	})
	if err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	return result, nil
}

// applyApprovalOutcome moves a run whose approval request just closed: the
// approval posts it (finalizeApproval), a rejection cancels it with the
// approver's reason so the period can be run again. It runs in the
// transaction that records the decision; the request's approvers are the
// authority, so no payroll permission is asked.
func (p *payrollRunPort) applyApprovalOutcome(ctx context.Context, runID, decision, reason string) error {
	scope := tenant.FromContext(ctx)
	run, status, err := lockRun(ctx, p.crud, scope.TenantID, scope.CompanyID, runID)
	if err != nil {
		return err
	}
	if status != runCalculated {
		return apperr.Conflict(fmt.Sprintf("payroll run status %q can no longer be decided", status))
	}
	req := payrolltypes.PayrollRunRequest{TenantID: conv.FirstString(run, "tenant_id"), CompanyID: conv.FirstString(run, "company_id"), PayrollRunID: runID}
	if decision == approvalchain.StatusApproved {
		slips, err := runPayslips(ctx, p.crud, req.CompanyID, runID)
		if err != nil {
			return err
		}
		approver := strings.TrimSpace(scope.UserID)
		if approver == "" {
			approver = payrollPolicyApprover
		}
		selfApproved := false
		if approver != payrollPolicyApprover {
			paid, err := p.approverIsPaidOnRun(ctx, req.CompanyID, approver, slips)
			if err != nil {
				return err
			}
			if paid {
				if err := p.soleApproverError(ctx); err != nil {
					return apperr.Forbidden("you are paid on this payroll run; someone else must approve it")
				}
				selfApproved = true
			}
		}
		if _, err := p.finalizeApproval(ctx, req, run, slips, approver); err != nil {
			return err
		}
		if selfApproved {
			p.auditSelfApproval(ctx, runID)
		}
		return nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "rejected in the approval request"
	}
	return p.cancelLockedRun(ctx, req, run, status, "Sent back: "+reason)
}

// refuseWorkflowDecidedRun refuses a direct approval of a run that waits for
// its approval request, that an active approval chain covers (it must be
// submitted to the chain), or that the company's own approval rule sends to
// somebody else.
func (p *payrollRunPort) refuseWorkflowDecidedRun(ctx context.Context, run map[string]any) error {
	id := conv.FirstString(run, "id")
	pending, err := route.LockedPendingApprovalWorkflow(ctx, p.crud, approvalchain.RecordPayrollRun, id)
	if err != nil {
		return err
	}
	if pending != nil {
		return apperr.Conflict("This payroll run is waiting for approval. Its approvers decide it in the Approvals inbox.")
	}
	net, _ := conv.AsFloat64(run["total_net"])
	chain, err := approvalchain.Match(ctx, p.crud, approvalchain.RecordPayrollRun, money.Round(net, runDecimals(run)))
	if err != nil {
		return err
	}
	if chain != nil {
		return apperr.Conflict("Request approval for this payroll run: the " + chain.Name + " approval chain decides payroll runs of this amount.")
	}
	ruled, err := (route.CompanyRule{}).Names(ctx, approvalchain.RecordPayrollRun)
	if err != nil || !ruled {
		return err
	}
	scope := tenant.FromContext(ctx)
	decided := route.PreviewApprovalRoute(ctx, approvalchain.RecordPayrollRun, id, money.Round(net, runDecimals(run)), scope.Role)
	approvers := approvalchain.WithAdminApprover(decided.ApproverChain)
	if decided.AutoApprove || slices.ContainsFunc(approvers, func(role string) bool {
		return approvalchain.RoleSatisfies(role, scope.RoleNames()...)
	}) {
		return nil
	}
	return apperr.Conflict("Request approval for this payroll run: the approval rule of your company sends payroll runs of this amount to a " +
		strings.ReplaceAll(strings.Join(approvers, " or "), "_", " ") + ".")
}

// publishRunMove publishes a run's move from one status to another as its
// payroll_run event, marked as the run's record change so a workflow on any
// PayrollRun status change starts on it too.
func publishRunMove(ctx context.Context, outbox events.OutboxWriter, eventType events.Type, tenantID, companyID, runID string, run map[string]any, from, to string, extra map[string]any) error {
	payload := map[string]any{"status": to}
	for _, field := range []string{"run_number", "run_type", "period_start", "period_end", "pay_date", "currency", "total_gross", "total_deductions", "total_tax", "total_net", "employee_count", "created_by_id", "notes"} {
		if v, ok := run[field]; ok && v != nil {
			payload[field] = v
		}
	}
	maps.Copy(payload, extra)
	if err := events.PublishDomainEvent(ctx, nil, outbox, eventType, tenantID, companyID, runID, "PayrollRun",
		events.MarkRecordChange(payload, events.RecordUpdated, from, to)); err != nil {
		return fmt.Errorf("enqueue %s: %w", eventType, err)
	}
	return nil
}

// mergeRow is base with the fields of patch (nil patch: base).
func mergeRow(base, patch map[string]any) map[string]any {
	out := maps.Clone(base)
	if out == nil {
		out = map[string]any{}
	}
	maps.Copy(out, patch)
	return out
}
