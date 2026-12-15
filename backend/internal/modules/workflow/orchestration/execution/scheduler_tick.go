package execution

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (sch *Scheduler) runLoop(ctx context.Context, job *scheduledJob) {
	defer func() {
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			logging.InfraEvent(
				ctx, slog.LevelError, "workflow.scheduler.panic_recovered",
				slog.String("panic", fmt.Sprintf("%v", r)),
				slog.String("stack", stack),
				logging.ErrorAttr(fmt.Errorf("workflow scheduler panic")),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
				slog.String(logging.FieldFailureLocation, "workflow.scheduler.runLoop"),
			)
			sch.removeJobIfGen(job.workflowID, job.generation)
		}
	}()
	if job.catchUp {
		if missed, ok := job.missedTick(time.Now()); ok {
			logging.InfraEvent(ctx, slog.LevelWarn, "workflow.scheduler.missed_tick_caught_up",
				slog.String("workflow_id", job.workflowID),
				slog.String("cron_expression", job.cronExpr),
				slog.Time("scheduled_at", missed),
			)
			sch.startTick(ctx, job, missed)
		}
	}
	for {
		next, err := job.schedule.nextRun(time.Now().In(job.loc))
		if err != nil {
			// The job stays registered but idle, so reconcile does not
			// restart (and re-log) it every minute; a changed schedule
			// replaces it.
			logging.InfraEvent(
				ctx, slog.LevelError, "workflow.scheduler.next_run_failed",
				slog.String("workflow_id", job.workflowID),
				slog.String("cron_expression", job.cronExpr),
				logging.ErrorAttr(err),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
				slog.String(logging.FieldFailureLocation, "workflow.scheduler.runLoop"),
			)
			return
		}
		// NewTimer (not time.After) so the timer is released as soon as the
		// job is cancelled.
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-sch.stopCh:
			timer.Stop()
			return
		case <-timer.C:
			sch.startTick(ctx, job, next)
		}
	}
}

// startTick runs one tick beside the job's loop, so the next tick is still
// evaluated (and skipped, with a trace) while this one's run is in flight.
func (sch *Scheduler) startTick(ctx context.Context, job *scheduledJob, fireAt time.Time) {
	sch.wg.Add(1)
	go func() {
		defer sch.wg.Done()
		defer sch.recoverTick(ctx, job)
		sch.execute(job, fireAt)
	}()
}

func (sch *Scheduler) recoverTick(ctx context.Context, job *scheduledJob) {
	if r := recover(); r != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.scheduler.panic_recovered",
			slog.String("workflow_id", job.workflowID),
			slog.String("panic", fmt.Sprintf("%v", r)),
			slog.String("stack", string(debug.Stack())),
			logging.ErrorAttr(fmt.Errorf("workflow scheduler tick panic")),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
		)
	}
}

// execute runs one tick: the replica that claims it starts the workflow,
// unless the previous scheduled run is still in progress, and waits for the
// run. The run is bounded by the workflow service's run timeout and does not
// stop when the job is cancelled or the scheduler stops; only the wait ends
// with the scheduler.
func (sch *Scheduler) execute(job *scheduledJob, fireAt time.Time) {
	ctx := tenant.WithScope(sch.baseCtx, tenant.Scope{TenantID: job.tenantID, CompanyID: job.companyID})
	wf, err := sch.host.GetWorkflow(ctx, job.workflowID)
	if err != nil {
		if apperr.IsNotFound(workflowrepo.MapRepoError(err)) {
			// Deleted workflow: drop the job instead of failing every tick.
			sch.removeJobIfGen(job.workflowID, job.generation)
			return
		}
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.scheduler.get_workflow_failed",
			slog.String("workflow_id", job.workflowID),
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
		)
		return
	}
	if !wf.Enabled {
		sch.removeJobIfGen(job.workflowID, job.generation)
		return
	}
	// Every replica runs this loop; only the one that claims the tick runs it.
	claimed, err := sch.host.ClaimScheduledRun(ctx, job.workflowID, job.tenantID, job.companyID, fireAt)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.scheduler.claim_tick_failed",
			slog.String("workflow_id", job.workflowID),
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
		)
		return
	}
	if !claimed {
		return
	}
	running, err := sch.host.ScheduledRunInFlight(ctx, job.workflowID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.scheduler.overlap_check_failed",
			slog.String("workflow_id", job.workflowID),
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
		)
		// The tick is claimed: it will not be tried again, so it leaves a trace.
		sch.recordUnstarted(ctx, job, fireAt, time.Now(), err)
		return
	}
	if running {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "workflow.scheduler.tick_skipped",
			slog.String("workflow_id", job.workflowID),
			slog.String("cron_expression", job.cronExpr),
			slog.Time("scheduled_at", fireAt),
			slog.String(logging.FieldFailureReason, "previous_run_still_in_progress"),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
		)
		if err := sch.host.RecordSkippedScheduledRun(ctx, job.workflowID, fireAt, skippedTickReason(fireAt)); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "workflow.scheduler.record_skipped_failed",
				slog.String("workflow_id", job.workflowID),
				logging.ErrorAttr(err),
				slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
				slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
			)
		}
		return
	}
	env := sch.host.EnvForContext(ctx)
	env.CronTrigger = &nodes.CronTriggerData{
		ScheduledAt: fireAt.Format(time.RFC3339),
		Expression:  job.cronExpr,
		Timezone:    fireAt.Location().String(),
	}
	attemptedAt := time.Now()
	_, err = sch.host.ExecuteTrigger(ctx, job.workflowID, env)
	if err != nil && sch.baseCtx.Err() == nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.scheduler.execute_trigger_failed",
			slog.String("workflow_id", job.workflowID),
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
		)
		sch.recordUnstarted(ctx, job, fireAt, attemptedAt, err)
	}
}

// recordUnstarted leaves a skipped run for a claimed tick whose start failed.
// The host decides whether one is needed (a run that started and then failed
// already has its record).
func (sch *Scheduler) recordUnstarted(ctx context.Context, job *scheduledJob, fireAt, since time.Time, cause error) {
	if err := sch.host.RecordUnstartedScheduledRun(ctx, job.workflowID, fireAt, since, cause); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.scheduler.record_unstarted_failed",
			slog.String("workflow_id", job.workflowID),
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.execute"),
		)
	}
}

// skippedTickReason is the error text of the skipped run a missed tick leaves
// behind, in the schedule's own timezone.
func skippedTickReason(fireAt time.Time) string {
	return fmt.Sprintf("Skipped: the run due at %s did not start because the previous scheduled run was still in progress. Shorten the work, or schedule it less often.",
		fireAt.Format("15:04 on Mon 2 Jan (MST)"))
}
