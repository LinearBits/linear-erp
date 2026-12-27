package workflow

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// defaultSchedulePreviewRuns is how many upcoming runs a preview lists when
// the request does not say.
const defaultSchedulePreviewRuns = 5

// PreviewSchedule evaluates a cron expression the way the scheduler will and
// returns its next run times, so the studio can show them while the schedule
// is being edited. The timezone falls back to the company's, then UTC. An
// expression or timezone the scheduler would reject is a validation error.
func (s *Service) PreviewSchedule(ctx context.Context, req wftypes.SchedulePreviewRequest) (*wftypes.SchedulePreview, error) {
	expr := strings.TrimSpace(req.ScheduleExpression)
	if expr == "" {
		return nil, apperr.Validation("scheduleExpression is required")
	}
	zone := strings.TrimSpace(req.Timezone)
	if zone == "" {
		scope := tenant.FromContext(ctx)
		companyZone, err := s.repo.CompanyTimezone(ctx, scope.TenantID, scope.CompanyID)
		if err != nil {
			return nil, fmt.Errorf("resolve company timezone: %w", err)
		}
		zone = companyZone
	}
	loc, err := wfexec.ScheduleLocation(zone)
	if err != nil {
		return nil, apperr.Validation(err.Error())
	}
	count := req.Count
	if count <= 0 {
		count = defaultSchedulePreviewRuns
	}
	runs, err := wfexec.NextCronRuns(expr, loc, time.Now(), count)
	if err != nil {
		return nil, apperr.Validation(fmt.Sprintf("invalid schedule %q: %v", expr, err))
	}
	return &wftypes.SchedulePreview{ScheduleExpression: expr, Timezone: loc.String(), NextRuns: runs}, nil
}

// GetWorkflowSchedule returns the live schedule of a saved workflow: the
// expression and timezone the scheduler uses, when it last fired and when it
// fires next. NextRunAt is omitted while the schedule is not running (workflow
// disabled) or cannot be evaluated.
func (s *Service) GetWorkflowSchedule(ctx context.Context, workflowID string) (*wftypes.WorkflowSchedule, error) {
	// GetWorkflow applies private visibility before the schedule is read.
	if _, err := s.GetWorkflow(ctx, workflowID); err != nil {
		return nil, err
	}
	state, err := s.repo.GetScheduledTrigger(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	schedule := &wftypes.WorkflowSchedule{
		WorkflowID:         workflowID,
		ScheduleExpression: state.ScheduleExpression,
		Timezone:           state.Timezone,
		Active:             state.Active,
		LastRunAt:          state.LastFiredAt,
	}
	loc, err := wfexec.ScheduleLocation(state.Timezone)
	if err != nil {
		// The scheduler runs such a schedule in UTC; report what it does.
		loc = time.UTC
	}
	schedule.Timezone = loc.String()
	if !state.Active {
		return schedule, nil
	}
	if runs, err := wfexec.NextCronRuns(state.ScheduleExpression, loc, time.Now(), 1); err == nil && len(runs) == 1 {
		schedule.NextRunAt = &runs[0]
	}
	return schedule, nil
}

// startStaleRunReaper runs the stale-run reaper, and the sweeper that resumes
// parked runs whose wait is over, until the returned cancel is called; done
// is closed when both have stopped.
func (s *Service) startStaleRunReaper() (cancel context.CancelFunc, done chan struct{}) {
	ctx, cancel := context.WithCancel(logging.RootContext("workflow", "stale_run_reaper"))
	done = make(chan struct{})
	var loops sync.WaitGroup
	safe.GoWG(ctx, &loops, "erp.workflow.reap_stale_runs", func(ctx context.Context) {
		s.workflowSvc().ReapStaleRuns(ctx)
	})
	safe.GoWG(ctx, &loops, "erp.workflow.resume_due_runs", func(ctx context.Context) {
		s.workflowSvc().ResumeDueRuns(ctx)
	})
	safe.GoFunc("erp.workflow.reaper_done", func() {
		defer close(done)
		loops.Wait()
	})
	return cancel, done
}

// triggerVault is the crypto run trigger payloads are sealed with, or nil when
// the service was built without one.
func (s *Service) triggerVault() workflowsvc.TriggerVault {
	if s.crypto == nil {
		return nil
	}
	return s.crypto
}
