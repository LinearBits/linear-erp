package workflow

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// NewScheduler wires a scheduler over the workflow service.
func NewScheduler(svc *Service) *wfexec.Scheduler {
	return wfexec.NewScheduler(svc)
}

func (s *Service) ListActiveScheduledTriggers(ctx context.Context) ([]wfexec.ScheduledJob, error) {
	jobs, err := s.repo.ListActiveScheduledTriggers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]wfexec.ScheduledJob, len(jobs))
	for i, j := range jobs {
		out[i] = wfexec.ScheduledJob{
			WorkflowID:         j.WorkflowID,
			ScheduleExpression: j.ScheduleExpression,
			TenantID:           j.TenantID,
			CompanyID:          j.CompanyID,
			Timezone:           j.Timezone,
			LastFiredAt:        j.LastFiredAt,
			ChangedAt:          j.ChangedAt,
		}
	}
	return out, nil
}

// ScheduleTimezone implements wfexec.SchedulerHost.
func (s *Service) ScheduleTimezone(ctx context.Context, workflowID, tenantID, companyID string) (string, error) {
	return s.repo.ScheduleTimezone(ctx, workflowID, tenantID, companyID)
}

// ScheduledRunInFlight implements wfexec.SchedulerHost.
func (s *Service) ScheduledRunInFlight(ctx context.Context, workflowID string) (bool, error) {
	return s.repo.HasRunningExecution(ctx, workflowID, wftypes.ExecutionModeSchedule)
}

// ClaimScheduledRun implements wfexec.SchedulerHost. A tenant whose workflow
// plugin was switched off claims nothing: its schedules stay stored but start
// no run, as its ERP events start none (the event listener's gate) and its
// webhook URLs answer 403.
func (s *Service) ClaimScheduledRun(ctx context.Context, workflowID, tenantID, companyID string, fireAt time.Time) (bool, error) {
	if s.pluginEnabled != nil {
		enabled, err := s.pluginEnabled(ctx, tenantID, workflowPluginID)
		if err != nil {
			return false, fmt.Errorf("check workflow plugin of tenant %s: %w", tenantID, err)
		}
		if !enabled {
			return false, nil
		}
	}
	return s.repo.ClaimScheduledRun(ctx, workflowID, tenantID, companyID, fireAt)
}

// RecordUnstartedScheduledRun implements wfexec.SchedulerHost. A start the
// workspace's run cap refused has already left its own skipped run, and a run
// recorded since the attempt (it started, then failed) is the tick's record.
func (s *Service) RecordUnstartedScheduledRun(ctx context.Context, workflowID string, fireAt, since time.Time, cause error) error {
	if apperr.ToCode(cause) == apperr.CodeRateLimited {
		return nil
	}
	recorded, err := s.repo.HasExecutionSince(ctx, workflowID, wftypes.ExecutionModeSchedule, since)
	if err != nil || recorded {
		return err
	}
	return s.workflowSvc().RecordSkippedScheduledRun(ctx, workflowID, fireAt, unstartedTickReason(fireAt, cause))
}

// unstartedTickReason is the error text of the skipped run a tick leaves when
// its start failed, in the schedule's own timezone. A refusal meant for a
// person (the workflow has no owner, is switched off) is quoted; a server
// failure is not shown.
func unstartedTickReason(fireAt time.Time, cause error) string {
	why := "the server could not start it"
	var appErr *apperr.AppError
	if errors.As(cause, &appErr) && appErr.Status >= http.StatusBadRequest && appErr.Status < http.StatusInternalServerError {
		why = apperr.ClientMessage(cause)
	}
	return fmt.Sprintf("Skipped: the run due at %s did not start: %s. The schedule continues with its next run.",
		fireAt.Format("15:04 on Mon 2 Jan (MST)"), strings.TrimRight(why, "."))
}

// RecordSkippedScheduledRun implements wfexec.SchedulerHost.
func (s *Service) RecordSkippedScheduledRun(ctx context.Context, workflowID string, fireAt time.Time, reason string) error {
	return s.workflowSvc().RecordSkippedScheduledRun(ctx, workflowID, fireAt, reason)
}

var _ wfexec.SchedulerHost = (*Service)(nil)

// Runtime owns the workflow background workers: the scheduler, the event
// listener that queues ERP event runs, the worker that executes the queue and
// the stale-run reaper for every other run.
type Runtime struct {
	Scheduler     *wfexec.Scheduler
	EventListener *workflowtriggers.EventListener
	EventWorker   *workflowsvc.EventTriggerWorker
	svc           *Service
	stopReaper    context.CancelFunc
	reaperDone    chan struct{}
}

// NewRuntime wires background workers for a workflow service instance.
func NewRuntime(svc *Service, eventBus *events.Bus) *Runtime {
	return &Runtime{
		Scheduler:     NewScheduler(svc),
		EventListener: NewEventListener(svc, eventBus),
		EventWorker:   workflowsvc.NewEventTriggerWorker(svc.workflowSvc()),
		svc:           svc,
	}
}

// Start begins the scheduler, the event-run worker, the event listener and the
// stale-run reaper.
func (rt *Runtime) Start(ctx context.Context) {
	if rt == nil {
		return
	}
	rt.Scheduler.Start(ctx)
	rt.EventWorker.Start(ctx)
	rt.EventListener.Start(ctx)
	rt.stopReaper, rt.reaperDone = rt.svc.startStaleRunReaper()
}

// Stop shuts down the workflow background loops. Runs in flight are not
// waited for here: Service.Shutdown drains or interrupts them.
func (rt *Runtime) Stop() {
	if rt == nil {
		return
	}
	rt.Scheduler.Stop()
	rt.EventListener.Stop()
	rt.EventWorker.Stop()
	if rt.stopReaper != nil {
		rt.stopReaper()
		<-rt.reaperDone
	}
}
