package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) applyTimesheetTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "timesheet"
	transition.RequiredMessage = "timesheet is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeTimesheetUpdate,
	})
}

// SubmitTimesheet transitions a draft (or rejected, after the owner fixed it)
// timesheet to submitted, and routes it to whoever a chain or a rule of the
// company asks about its hours, if one does. When the company's approval rule
// asks nobody it is approved.
func (s *Service) SubmitTimesheet(ctx context.Context, data map[string]any) error {
	if err := s.applyTimesheetTransition(ctx, "SubmitTimesheet", data, entityplugin.LifecycleTransition{
		From:           []string{"draft", "rejected"},
		To:             "submitted",
		TimestampField: "submitted_at",
		DefaultFrom:    "draft",
		FromMessage:    "only draft or rejected timesheets can be submitted",
	}); err != nil {
		return err
	}
	entries, err := s.timesheetEntries(ctx, data)
	if err != nil {
		return err
	}
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	overtime, err := s.decideOvertime(policyCtx, data, entries)
	if err != nil {
		return err
	}
	keepOvertimeDecision(data, overtime.kept)
	if _, ok := data["rejection_reason"]; ok {
		data["rejection_reason"] = nil
	}
	approved, err := s.routeApproval(policyCtx, data, entries, overtime)
	if err != nil {
		return err
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
		data["raw_payload"] = raw
	}
	if !approved {
		return nil
	}
	return s.applyTimesheetTransition(ctx, "ApproveTimesheet", data, submittedToApproved)
}

// keepOvertimeDecision writes on a timesheet what the overtime rule decided
// this time, in place of what it decided when the timesheet was last sent. It
// writes to a copy: the stored row shares the payload, and a change made in
// place would not be seen as one.
func keepOvertimeDecision(data map[string]any, kept map[string]any) {
	before, _ := conv.JSONObject(data["raw_payload"])
	if _, had := before["overtime_policy"]; !had && kept == nil {
		return
	}
	payload := make(map[string]any, len(before)+1)
	maps.Copy(payload, before)
	delete(payload, "overtime_policy")
	if kept != nil {
		payload["overtime_policy"] = kept
	}
	data["raw_payload"] = payload
}

// submittedToApproved approves a timesheet.
var submittedToApproved = entityplugin.LifecycleTransition{
	From:        []string{"submitted"},
	To:          "approved",
	FromMessage: "only submitted timesheets can be approved",
}

// ApproveTimesheet transitions a submitted timesheet to approved.
func (s *Service) ApproveTimesheet(ctx context.Context, data map[string]any) error {
	if err := entityplugin.RejectSelfApprovalOfStored(ctx, s.reviewers(), "Timesheet", data, "timesheet"); err != nil {
		return err
	}
	if err := s.rejectOwnEmployeeUser(ctx, data, "approve"); err != nil {
		return err
	}
	if err := s.refuseChainedDecision(ctx, data); err != nil {
		return err
	}
	return s.applyTimesheetTransition(ctx, "ApproveTimesheet", data, submittedToApproved)
}

// RejectTimesheet sends a submitted timesheet back to its owner with the
// reviewer's reason.
func (s *Service) RejectTimesheet(ctx context.Context, req entityplugin.RejectionRequest) (map[string]any, error) {
	id, reason, err := req.Parse()
	if err != nil {
		return nil, err
	}
	return s.applyAndSync(ctx, crud.ApplyActionConfig{
		EntityName:    "Timesheet",
		DefaultAction: "reject",
		Actions: map[string]crud.ActionFunc{
			"reject": func(ctx context.Context, data map[string]any) error {
				if err := entityplugin.RejectSelfRejectionOfStored(ctx, s.reviewers(), "Timesheet", data, "timesheet"); err != nil {
					return err
				}
				if err := s.rejectOwnEmployeeUser(ctx, data, "reject"); err != nil {
					return err
				}
				if err := s.refuseChainedDecision(ctx, data); err != nil {
					return err
				}
				if err := s.applyTimesheetTransition(ctx, "RejectTimesheet", data, entityplugin.LifecycleTransition{
					From:        []string{"submitted"},
					To:          "rejected",
					FromMessage: "only submitted timesheets can be rejected",
				}); err != nil {
					return err
				}
				data["rejection_reason"] = reason
				return nil
			},
		},
	}, id, "reject")
}

// rejectOwnEmployeeUser refuses a review by the user linked to the
// timesheet's employee: the session may not carry that employee (e.g. the
// link was made after sign-in). data's employee_id is the stored one.
func (s *Service) rejectOwnEmployeeUser(ctx context.Context, data map[string]any, verb string) error {
	scope := tenant.FromContext(ctx)
	employeeID := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if scope.IsSuperAdmin() || employeeID == "" || strings.TrimSpace(scope.UserID) == "" {
		return nil
	}
	emp, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if strings.TrimSpace(conv.AsString(emp["user_id"])) != strings.TrimSpace(scope.UserID) {
		return nil
	}
	alone, err := entityplugin.SoleReviewer(ctx, s.reviewers())
	if err != nil {
		return err
	}
	if alone {
		return nil
	}
	return apperr.Forbidden("you cannot " + verb + " your own timesheet")
}

func (s *Service) reviewers() entityplugin.Reviewers {
	return entityplugin.Reviewers{Authz: s.authz, Resource: "timesheet", Action: plugincaps.ActionApprove}
}
