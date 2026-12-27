package service

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// ExternalProgress is what a learner did in a course outside the ERP (Linear
// Learn): when they started it and when they finished it.
type ExternalProgress struct {
	StartedAt   *time.Time
	CompletedAt *time.Time
}

// External progress outcomes.
const (
	ExternalProgressUnchanged = "unchanged"
	ExternalProgressStarted   = "started"
	ExternalProgressCompleted = "completed"
)

var errNoExternalChange = errors.New("training: nothing to record")

// ApplyExternalProgress moves an assigned or in-progress enrolment forward
// from progress recorded outside the ERP, through the same transitions and
// rules as its functions. It never creates an enrolment, never moves one back,
// and leaves completed, cancelled and archived enrolments alone. Days are the
// company's calendar days; an enrolment whose start date has not come yet is
// left for later. Progress made before the enrolment counts from the day it
// was enrolled, and none is dated after today. The learner has done the course
// by then, so no rule of the company refuses the move.
func (s *Service) ApplyExternalProgress(ctx context.Context, enrollmentID string, progress ExternalProgress) (string, error) {
	if progress.StartedAt == nil && progress.CompletedAt == nil {
		return ExternalProgressUnchanged, nil
	}
	outcome := ExternalProgressUnchanged
	_, err := s.transition(rulehooks.Settled(ctx), map[string]any{"id": enrollmentID},
		func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
			status := conv.AsString(row["status"])
			if (status != "assigned" && status != "in_progress") || conv.ToBool(row["archived"]) || conv.ToBool(row["voided"]) {
				return nil, errNoExternalChange
			}
			enrolled, err := entityplugin.ParseDateOnly(row["enrolled_at"], "enrolled_at")
			if err != nil {
				return nil, err
			}
			loc := s.companyLocation(ctx)
			today := calendarDay(s.deps.Now(ctx), loc)
			if today.Before(enrolled) {
				return nil, errNoExternalChange
			}
			if progress.CompletedAt != nil {
				completed := clampDay(calendarDay(*progress.CompletedAt, loc), enrolled, today)
				patch, err := completionPatch(ctx, port, row, completed, nil)
				if err != nil {
					return nil, err
				}
				if progress.StartedAt != nil && entityplugin.IsBlank(row["started_at"]) {
					started := clampDay(calendarDay(*progress.StartedAt, loc), enrolled, completed)
					patch["started_at"] = started.Format(time.DateOnly)
				}
				outcome = ExternalProgressCompleted
				return patch, nil
			}
			if status != "assigned" {
				return nil, errNoExternalChange
			}
			outcome = ExternalProgressStarted
			started := clampDay(calendarDay(*progress.StartedAt, loc), enrolled, today)
			return map[string]any{"status": "in_progress", "started_at": started.Format(time.DateOnly)}, nil
		})
	if errors.Is(err, errNoExternalChange) {
		return ExternalProgressUnchanged, nil
	}
	if err != nil {
		return ExternalProgressUnchanged, err
	}
	return outcome, nil
}

func clampDay(day, earliest, latest time.Time) time.Time {
	if day.Before(earliest) {
		return earliest
	}
	if day.After(latest) {
		return latest
	}
	return day
}
