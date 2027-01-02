package service

import (
	"context"
	"maps"
	"strings"
	"unicode/utf8"

	benefitstypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the benefits lifecycle functions.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, benefitstypes.FnTerminateBenefitEnrollment, func(ctx context.Context, req benefitstypes.TerminateEnrollmentRequest) (any, error) {
		return svc.TerminateEnrollment(ctx, map[string]any{"id": req.ID, "end_date": req.EndDate, "reason": req.Reason})
	}, functions.WithPermission("benefitenrollment", plugincaps.ActionEdit))
}

// ValidatePlanLifecycle refuses archiving a benefit plan while active enrollments
// remain, matching retirement protection so payroll deductions do not linger.
func (s *Service) ValidatePlanLifecycle(ctx context.Context, id string, action string, _ map[string]any) error {
	if action != crud.LifecycleArchive || s.deps.CRUD == nil {
		return nil
	}
	active, err := s.deps.CRUD.Count(ctx, benefitstypes.EntityBenefitEnrollment, map[string]any{
		"benefit_plan_id": id, "status": "active", "include_archived": true,
	})
	if err != nil {
		return err
	}
	if active > 0 {
		return apperr.Conflict("terminate the plan's active enrollments before archiving it")
	}
	return nil
}

func (s *Service) ValidateEnrollmentLifecycle(_ context.Context, _ string, action string, row map[string]any) error {
	if action == crud.LifecycleArchive && conv.AsString(row["status"]) == "active" {
		return apperr.Conflict("end benefit coverage before archiving the enrollment")
	}
	return nil
}

// TerminateEnrollment ends an active enrolment on end_date (not before it
// started). Payload: {id, end_date, reason?}.
func (s *Service) TerminateEnrollment(ctx context.Context, payload map[string]any) (any, error) {
	id := strings.TrimSpace(conv.AsString(payload["id"]))
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	end, err := entityplugin.ParseDateOnly(payload["end_date"], "end_date")
	if err != nil {
		return nil, err
	}
	reason := entityplugin.Trimmed(payload, "reason")
	if utf8.RuneCountInString(reason) > 500 {
		return nil, apperr.Validation("reason must be at most 500 characters")
	}
	var out map[string]any
	err = entityplugin.WithLockedRow(ctx, s.deps, benefitstypes.EntityBenefitEnrollment, id, func(ctx context.Context, row map[string]any) error {
		port := s.deps.CRUD
		if conv.AsString(row["status"]) != "active" {
			return apperr.Validation("only an active enrollment can be terminated")
		}
		start, err := entityplugin.ParseDateOnly(row["enrollment_date"], "enrollment_date")
		if err != nil {
			return err
		}
		if end.Before(start) {
			return apperr.Validation("end_date cannot be before the enrollment started")
		}
		patch := map[string]any{
			"status":             "terminated",
			"end_date":           end.Format(entityplugin.DateOnlyLayout),
			"termination_reason": nil,
		}
		if reason != "" {
			patch["termination_reason"] = reason
		}
		before := maps.Clone(row)
		out, err = port.Update(ctx, benefitstypes.EntityBenefitEnrollment, id, patch)
		if err != nil {
			return err
		}
		// The raw port publishes nothing: the move to terminated is the record
		// change (entity.status_changed) a workflow starts on.
		written := out
		if written == nil {
			written = patch
		}
		return crud.PublishStatusChange(ctx, benefitstypes.EntityBenefitEnrollment, id, before, written)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
