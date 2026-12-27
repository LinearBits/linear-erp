package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Leave approval: every leave request is routed through an approval chain
// in the Approvals inbox, and the chain's last decision approves or rejects
// it (applyLeaveChainOutcome). An active chain for leave requests whose day
// range covers the request routes it, or the company's own approval rule when
// that names leave; otherwise the default leave chain does
// (defaultLeaveChain): the employee's manager, escalating to the company
// administrators, or the company administrators when the employee has no
// manager with a user account. Either way approval.requested and
// approval.decided go out, so approvers and the requester are notified.
// approveLeaveRequest and rejectLeaveRequest decide only requests filed
// before every request had an approval request.

// registerLeaveApprovalOutcome sets how a closed chain request moves its leave
// request.
func (s *DefaultService) registerLeaveApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordLeaveRequest, s.applyLeaveChainOutcome)
}

// leaveRuleApprover is recorded as the approver of leave the company's approval
// rule asks nobody about.
const leaveRuleApprover = "policy:" + route.ApprovalRouteLogicKey

// routeLeaveApproval creates the chain request for a leave request just
// created, or approves it when the company's approval rule asks nobody about
// it, and returns the request as it now stands. Neither the employee nor
// whoever filed it may decide it. It runs in the creating transaction.
func (s *DefaultService) routeLeaveApproval(ctx context.Context, row map[string]any) (map[string]any, error) {
	id := conv.AsString(row["id"])
	employeeID := strings.TrimSpace(conv.AsString(row["employee_id"]))
	employee, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	requesters := []string{tenant.FromContext(ctx).UserID, conv.AsString(employee["user_id"])}
	reference, days, now := leaveReference(employee, row), conv.ToFloat64(row["days"]), time.Now()
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	routed, err := approvalchain.Route(ctx, s.deps.CRUD, approvalchain.RecordLeaveRequest, id, reference, days, requesters, now)
	if err != nil || routed != nil {
		return row, err
	}
	// Nobody was routed to: either the company's rule names leave and asks
	// nobody, or it has none that does.
	ruled, err := (route.CompanyRule{}).Names(ctx, approvalchain.RecordLeaveRequest)
	if err != nil {
		return nil, err
	}
	if ruled {
		rec, err := leaveRecordOf(row)
		if err != nil {
			return nil, err
		}
		return s.approveLockedLeave(ctx, rec, leaveRuleApprover, decisions.List()...)
	}
	chain, err := s.defaultLeaveChain(ctx, employee, requesters)
	if err != nil {
		return nil, err
	}
	_, err = approvalchain.Open(ctx, s.deps.CRUD, chain, approvalchain.RecordLeaveRequest, id, reference, days, requesters, now)
	return row, err
}

// Default leave chain: who decides a leave request no stored chain covers.
const (
	defaultLeaveChainID   = "default:leave_request"
	defaultLeaveChainName = "Leave approval"
)

// defaultLeaveChain is one stage: the employee's manager, when the manager
// has a user account other than the requesters' and supervises in this
// company (supervisor, manager or administrator role), escalating to the company
// administrators after the company's manager time limit (Settings > HR &
// payroll, 48 hours by default); otherwise the company administrators.
func (s *DefaultService) defaultLeaveChain(ctx context.Context, employee map[string]any, requesters []string) (approvalchain.Chain, error) {
	admins := approvalchain.Approver{Type: approvalchain.ApproverRole, Role: approvalchain.RoleCompanyAdmin}
	stage := approvalchain.Stage{Name: "Company admin", Approver: admins, RequiredApprovals: 1}
	if managerID := strings.TrimSpace(conv.AsString(employee["manager_id"])); managerID != "" {
		manager, err := s.employeeInScope(ctx, managerID)
		if err != nil && !apperr.IsNotFound(err) {
			return approvalchain.Chain{}, err
		}
		userID := strings.TrimSpace(conv.AsString(manager["user_id"]))
		// The manager decides only where they supervise: someone who is a
		// cashier in this company has no Approvals inbox here.
		supervises := false
		if userID != "" && !slices.Contains(requesters, userID) {
			if supervises, err = approvalchain.UserSatisfiesRole(ctx, userID, approvalchain.RoleSupervisor); err != nil {
				return approvalchain.Chain{}, err
			}
		}
		if supervises {
			settings, err := s.hrSettings(ctx, tenant.FromContext(ctx).CompanyID)
			if err != nil {
				return approvalchain.Chain{}, err
			}
			stage = approvalchain.Stage{
				Name:              "Manager",
				Approver:          approvalchain.Approver{Type: approvalchain.ApproverUser, UserID: userID},
				RequiredApprovals: 1,
				SLAHours:          settings.LeaveManagerHours,
				EscalateTo:        &admins,
			}
		}
	}
	return approvalchain.Chain{
		ID:         defaultLeaveChainID,
		Name:       defaultLeaveChainName,
		RecordType: approvalchain.RecordLeaveRequest,
		Active:     true,
		Stages:     []approvalchain.Stage{stage},
	}, nil
}

// leaveReference is how the Approvals inbox names a leave request:
// "Mai Employee, 2026-11-02 – 2026-11-04".
func leaveReference(employee, row map[string]any) string {
	start, _ := mapDate(row, "start_date")
	end, _ := mapDate(row, "end_date")
	dates := start.Format(dateLayout)
	if end.After(start) {
		dates += " – " + end.Format(dateLayout)
	}
	name := strings.TrimSpace(conv.AsString(employee["full_name"]))
	if name == "" {
		return dates
	}
	return name + ", " + dates
}

// refuseChainedLeaveDecision refuses a direct decision on a leave request
// that waits for its approval chain: the chain's approvers decide it in the
// Approvals inbox. The pending request stays locked until the caller's
// transaction ends, so a decision there cannot cross this one.
func (s *DefaultService) refuseChainedLeaveDecision(ctx context.Context, leaveID string) error {
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.deps.CRUD, approvalchain.RecordLeaveRequest, leaveID)
	if err != nil {
		return err
	}
	if pending != nil {
		return apperr.Conflict("This leave request is waiting for approval. Its approvers decide it in the Approvals inbox.")
	}
	return nil
}

// applyLeaveChainOutcome approves or rejects the leave request whose chain
// request just closed, in the transaction that records the decision. The
// chain's approvers are the authority: the manager-or-HR rule of a direct
// decision does not apply, and the approver is recorded as the reviewer.
func (s *DefaultService) applyLeaveChainOutcome(ctx context.Context, leaveID, decision, reason string) error {
	// Joins the decision's transaction.
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rec, err := s.lockLeave(txCtx, leaveID)
		if err != nil {
			return err
		}
		if rec.status != "pending" {
			return apperr.Conflict("the leave request is no longer pending")
		}
		switch decision {
		case approvalchain.StatusApproved:
			_, err = s.approveLockedLeave(txCtx, rec, tenant.FromContext(txCtx).UserID)
		case approvalchain.StatusRejected:
			_, err = s.rejectLockedLeave(txCtx, rec, reason)
		default:
			err = apperr.Validation("unknown approval decision " + decision)
		}
		return err
	})
}

// leaveEventNames puts the employee's and the leave type's names on a leave
// request event, so a workflow can say whose leave it is ("{{entity.employee_name}}").
func (s *DefaultService) leaveEventNames(ctx context.Context, payload map[string]any) {
	if id := strings.TrimSpace(conv.AsString(payload["employee_id"])); id != "" {
		if emp, err := s.employees.Get(ctx, id); err == nil && emp != nil {
			payload["employee_name"] = plugincaps.EmployeeDisplayName(emp)
		}
	}
	if id := strings.TrimSpace(conv.AsString(payload["leave_type_id"])); id != "" {
		if lt, err := s.leaveType(ctx, id); err == nil && lt != nil {
			payload["leave_type_name"] = conv.AsString(lt["name"])
		}
	}
}
