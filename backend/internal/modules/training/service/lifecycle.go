package service

import (
	"context"
	"maps"
	"math"
	"strings"
	"time"

	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const enrollmentResource = "trainingenrollment"

// RegisterFunctions wires the training enrolment lifecycle functions.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	step := []functions.RegistryOption{
		functions.WithPermission(enrollmentResource, plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "trainingEnrollment"}),
	}
	functions.RegisterTyped(registry, trainingtypes.FnStartTrainingEnrollment, func(ctx context.Context, req functions.LifecycleRequest) (any, error) {
		return svc.StartEnrollment(ctx, map[string]any{"id": req.ID})
	}, step...)
	functions.RegisterTyped(registry, trainingtypes.FnCompleteTrainingEnrollment, func(ctx context.Context, req trainingtypes.CompleteEnrollmentRequest) (any, error) {
		payload := map[string]any{"id": req.ID, "completed_at": req.CompletedAt}
		if req.Score != nil {
			payload["score"] = req.Score.InexactFloat64()
		}
		return svc.CompleteEnrollment(ctx, payload)
	}, step...)
	functions.RegisterTyped(registry, trainingtypes.FnCancelTrainingEnrollment, func(ctx context.Context, req functions.LifecycleRequest) (any, error) {
		return svc.CancelEnrollment(ctx, map[string]any{"id": req.ID})
	}, step...)
	functions.RegisterTyped(registry, trainingtypes.FnGetMyTraining, svc.GetMyTraining,
		functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, trainingtypes.FnStartMyTrainingEnrollment, svc.StartMyEnrollment,
		functions.WithAllowAll(), functions.WithRecord(trainingtypes.EntityTrainingEnrollment, "id"))
}

// StartEnrollment marks an assigned enrolment as in progress.
// Payload: {id}.
func (s *Service) StartEnrollment(ctx context.Context, payload map[string]any) (any, error) {
	return s.transition(ctx, payload, s.startPatch)
}

func (s *Service) startPatch(ctx context.Context, _ plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
	if conv.AsString(row["status"]) != "assigned" {
		return nil, apperr.Validation("only an assigned enrollment can be started")
	}
	enrolled, err := entityplugin.ParseDateOnly(row["enrolled_at"], "enrolled_at")
	if err != nil {
		return nil, err
	}
	today := s.today(ctx)
	if today.Before(enrolled) {
		return nil, apperr.Validation("training cannot start before the enrollment date")
	}
	return map[string]any{"status": "in_progress", "started_at": today.Format(time.DateOnly)}, nil
}

// CompleteEnrollment records completion on completed_at (default today; not
// in the future, not before enrolment) with an optional score of 0..100. When
// the course needs renewal, expires_at is completed_at plus renewal_months.
// Payload: {id, completed_at?, score?}.
func (s *Service) CompleteEnrollment(ctx context.Context, payload map[string]any) (any, error) {
	today := s.today(ctx)
	completed := today
	if !entityplugin.IsBlank(payload["completed_at"]) {
		d, err := entityplugin.ParseDateOnly(payload["completed_at"], "completed_at")
		if err != nil {
			return nil, err
		}
		if d.After(today) {
			return nil, apperr.Validation("completed_at cannot be in the future")
		}
		completed = d
	}
	var score any
	if raw := payload["score"]; !entityplugin.IsBlank(raw) {
		v, ok := conv.AsFloat64(raw)
		if !ok || math.IsNaN(v) || v < 0 || v > 100 {
			return nil, apperr.Validation("score must be between 0 and 100")
		}
		score = math.Round(v*100) / 100
	}
	return s.transition(ctx, payload, func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
		return completionPatch(ctx, port, row, completed, score)
	})
}

// completionPatch completes an assigned or in-progress enrolment on
// completed (not before it was enrolled), stamping expires_at when the course
// needs renewal.
func completionPatch(ctx context.Context, port plugincaps.CRUDPort, row map[string]any, completed time.Time, score any) (map[string]any, error) {
	if st := conv.AsString(row["status"]); st != "assigned" && st != "in_progress" {
		return nil, apperr.Validation("only an assigned or in-progress enrollment can be completed")
	}
	enrolled, err := entityplugin.ParseDateOnly(row["enrolled_at"], "enrolled_at")
	if err != nil {
		return nil, err
	}
	if completed.Before(enrolled) {
		return nil, apperr.Validation("completed_at cannot be before the enrollment date")
	}

	course, err := port.Get(ctx, trainingtypes.EntityTrainingCourse, conv.AsString(row["course_id"]))
	if err != nil {
		return nil, err
	}
	patch := map[string]any{
		"status":       "completed",
		"completed_at": completed.Format(entityplugin.DateOnlyLayout),
		"score":        score,
		"expires_at":   nil,
	}
	if months, ok := conv.AsWholeInt(course["renewal_months"]); ok && months > 0 {
		patch["expires_at"] = renewalDate(completed, months).Format(time.DateOnly)
	}
	if row["started_at"] == nil {
		patch["started_at"] = patch["completed_at"]
	} else {
		started, err := entityplugin.ParseDateOnly(row["started_at"], "started_at")
		if err != nil {
			return nil, err
		}
		// An administrator can record a verified completion that predates the system's start marker.
		if completed.Before(started) {
			patch["started_at"] = patch["completed_at"]
		}
	}
	return patch, nil
}

// When the renewal month is shorter, use its last day instead of rolling into the next month.
func renewalDate(completed time.Time, months int) time.Time {
	month := time.Date(completed.Year(), completed.Month()+time.Month(months), 1, 0, 0, 0, 0, completed.Location())
	lastDay := month.AddDate(0, 1, -1).Day()
	return month.AddDate(0, 0, min(completed.Day(), lastDay)-1)
}

// CancelEnrollment cancels an assigned or in-progress enrolment.
// Payload: {id}.
func (s *Service) CancelEnrollment(ctx context.Context, payload map[string]any) (any, error) {
	return s.transition(ctx, payload, func(_ context.Context, _ plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
		if st := conv.AsString(row["status"]); st != "assigned" && st != "in_progress" {
			return nil, apperr.Validation("only an assigned or in-progress enrollment can be cancelled")
		}
		return map[string]any{"status": "cancelled"}, nil
	})
}

func (s *Service) transition(
	ctx context.Context,
	payload map[string]any,
	next func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error),
) (any, error) {
	id := strings.TrimSpace(conv.AsString(payload["id"]))
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	var out map[string]any
	err := entityplugin.WithLockedRow(ctx, s.deps, trainingtypes.EntityTrainingEnrollment, id, func(ctx context.Context, row map[string]any) error {
		port := s.deps.CRUD
		patch, err := next(ctx, port, row)
		if err != nil {
			return err
		}
		before := maps.Clone(row)
		out, err = port.Update(ctx, trainingtypes.EntityTrainingEnrollment, id, patch)
		if err != nil {
			return err
		}
		// The raw port publishes nothing: the status move is the record change
		// (entity.status_changed) a workflow starts on.
		return crud.PublishStatusChange(ctx, trainingtypes.EntityTrainingEnrollment, id, before, statusWritten(out, patch))
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// statusWritten is the row as written: what the port handed back, or the
// patch when it handed back nothing.
func statusWritten(written, patch map[string]any) map[string]any {
	if written != nil {
		return written
	}
	return patch
}
