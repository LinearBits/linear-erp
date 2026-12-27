package execution

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// scheduledJob is one registered schedule. A job whose expression cannot be
// scheduled is kept parked (schedule == nil, no loop) so the problem is logged
// once instead of on every reconcile.
type scheduledJob struct {
	workflowID string
	tenantID   string
	companyID  string
	cronExpr   string
	timezone   string
	loc        *time.Location
	schedule   *cronSchedule
	cancel     context.CancelFunc
	generation uint64
	// catchUp makes the job's loop first run a tick that fell due while no
	// server was running (see missedTick); lastFiredAt and changedAt bound it.
	catchUp     bool
	lastFiredAt time.Time
	changedAt   time.Time
}

// scheduleCatchUpWindow is how far back a starting scheduler looks for a tick
// nobody ran: a restart or a deploy across midnight must not cost a shop its
// nightly or weekly job, while a server that was down for a day does not
// replay yesterday.
const scheduleCatchUpWindow = 6 * time.Hour

// maxCatchUpTicks bounds the walk over the ticks of the catch-up window (a
// schedule fires at most once a minute).
const maxCatchUpTicks = int(scheduleCatchUpWindow/time.Minute) + 1

// missedTick returns the latest tick of the job that fell due within the
// catch-up window and was not run: after the last tick a replica claimed and
// after the workflow was last saved or switched on (a schedule that was off,
// or different, at that time missed nothing). Of several missed ticks only
// the latest is run, once: the claim of it moves last_fired_at past the
// others, on every replica.
func (job *scheduledJob) missedTick(now time.Time) (time.Time, bool) {
	from := now.Add(-scheduleCatchUpWindow)
	if job.lastFiredAt.After(from) {
		from = job.lastFiredAt
	}
	if job.changedAt.After(from) {
		from = job.changedAt
	}
	var missed time.Time
	for i := 0; i < maxCatchUpTicks; i++ {
		next, err := job.schedule.nextRun(from.In(job.loc))
		if err != nil || next.After(now) {
			break
		}
		missed, from = next, next
	}
	return missed, !missed.IsZero()
}

// scheduleReconcileInterval is how often each replica re-reads
// workflow_scheduled_triggers, so schedule edits and deletions made through
// another replica take effect here too.
const scheduleReconcileInterval = time.Minute

// Scheduler runs workflow_scheduled_triggers on their cron expressions.
//
// Each schedule is evaluated in its own timezone: the trigger node's, else the
// company's, else UTC. Scheduled runs of one workflow never overlap, on this
// replica or another: a tick that falls due while the previous scheduled run
// is still in progress is skipped, not queued, and recorded as a skipped run
// so the owner sees it on the runs page. Disabling, deleting
// or rescheduling a workflow stops its future ticks; a run already in flight
// is a recorded execution and finishes (or is cancelled through the
// executions API). Stop does not wait for such a run either: the run belongs
// to the workflow service, whose shutdown drains or interrupts it.
type Scheduler struct {
	host       SchedulerHost
	mu         sync.Mutex
	jobs       map[string]*scheduledJob
	stopCh     chan struct{}
	stopOnce   sync.Once
	stopped    bool
	wg         sync.WaitGroup
	nextGen    uint64
	baseCtx    context.Context
	baseCancel context.CancelFunc
}

// NewScheduler wires a scheduler over the workflow service host.
func NewScheduler(host SchedulerHost) *Scheduler {
	if host == nil {
		panic(fmt.Errorf("workflow.scheduler: host must not be nil"))
	}
	baseCtx, baseCancel := context.WithCancel(logging.RootContext("workflow", "scheduler"))
	return &Scheduler{host: host, jobs: make(map[string]*scheduledJob), stopCh: make(chan struct{}), baseCtx: baseCtx, baseCancel: baseCancel}
}

// stopWait bounds how long Stop blocks waiting for the scheduler's loops and
// for ticks that are starting a run before returning anyway. A run already
// started is not waited for.
const stopWait = 10 * time.Second

// Start loads active cron triggers and begins background scheduling loops.
func (sch *Scheduler) Start(ctx context.Context) {
	logging.InfraEvent(ctx, slog.LevelInfo, "workflow.scheduler.started")
	sysCtx := tenant.BypassContext(ctx)
	if err := sch.host.SyncAllWorkflowsTriggers(sysCtx); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "workflow.scheduler.sync_triggers_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.Start"),
		)
		// Intentional: continue with whatever is persisted in DB
	}
	// Only this first pass catches up on ticks missed while no server ran; a
	// schedule registered later (a save, another replica's edit) starts at
	// its next tick.
	count := sch.reconcile(sysCtx, true)
	logging.InfraEvent(
		ctx, slog.LevelInfo, "workflow.scheduler.jobs_loaded",
		slog.Int("count", count),
	)
	safe.GoWG(sch.baseCtx, &sch.wg, "erp.workflow.scheduler.reconcile", func(context.Context) {
		ticker := time.NewTicker(scheduleReconcileInterval)
		defer ticker.Stop()
		for {
			select {
			case <-sch.stopCh:
				return
			case <-sch.baseCtx.Done():
				return
			case <-ticker.C:
				sch.reconcile(tenant.BypassContext(sch.baseCtx), false)
			}
		}
	})
}

// reconcile makes the in-memory jobs match the persisted active triggers:
// new or changed schedules are (re)registered and removed ones are cancelled.
// Returns the number of active triggers, or -1 when they could not be loaded.
func (sch *Scheduler) reconcile(sysCtx context.Context, catchUp bool) int {
	jobs, err := sch.host.ListActiveScheduledTriggers(sysCtx)
	if err != nil {
		logging.InfraEvent(
			sysCtx, slog.LevelError, "workflow.scheduler.load_triggers_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.reconcile"),
		)
		return -1
	}
	want := make(map[string]struct{}, len(jobs))
	for _, j := range jobs {
		want[j.WorkflowID] = struct{}{}
		sch.mu.Lock()
		cur, ok := sch.jobs[j.WorkflowID]
		same := ok && cur.cronExpr == j.ScheduleExpression && cur.timezone == j.Timezone &&
			cur.tenantID == j.TenantID && cur.companyID == j.CompanyID
		sch.mu.Unlock()
		if !same {
			sch.addJob(j, catchUp)
		}
	}
	sch.mu.Lock()
	for id, job := range sch.jobs {
		if _, ok := want[id]; !ok {
			job.cancel()
			delete(sch.jobs, id)
		}
	}
	sch.mu.Unlock()
	return len(jobs)
}

// Stop cancels all scheduler loops and waits for them to drain. Cancelling the
// base context also ends each tick's wait for the run it started, so Stop
// returns promptly while scheduled runs are in flight.
func (sch *Scheduler) Stop() {
	sch.stopOnce.Do(func() {
		sch.mu.Lock()
		sch.stopped = true
		close(sch.stopCh)
		for id, job := range sch.jobs {
			job.cancel()
			delete(sch.jobs, id)
		}
		sch.mu.Unlock()
		sch.baseCancel()
	})

	done := make(chan struct{})
	safe.GoFunc("erp.workflow.scheduler.stop_wait", func() {
		defer close(done)
		sch.wg.Wait()
	})
	timer := time.NewTimer(stopWait)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		logging.InfraEvent(
			sch.baseCtx, slog.LevelWarn, "workflow.scheduler.stop_timeout",
			slog.Duration("timeout", stopWait),
		)
	}
}

// AddJob registers or replaces a cron-bound workflow job, evaluated in the
// workflow's schedule timezone (its trigger node's, else the company's).
func (sch *Scheduler) AddJob(workflowID, tenantID, companyID, cronExpr string) {
	tz, err := sch.host.ScheduleTimezone(tenant.WithScope(sch.baseCtx, tenant.Scope{TenantID: tenantID, CompanyID: companyID}), workflowID, tenantID, companyID)
	if err != nil {
		logging.InfraEvent(sch.baseCtx, slog.LevelWarn, "workflow.scheduler.timezone_lookup_failed",
			slog.String("workflow_id", workflowID), logging.ErrorAttr(err))
	}
	sch.addJob(ScheduledJob{WorkflowID: workflowID, TenantID: tenantID, CompanyID: companyID, ScheduleExpression: cronExpr, Timezone: tz}, false)
}

func (sch *Scheduler) addJob(j ScheduledJob, catchUp bool) {
	job := &scheduledJob{
		workflowID: j.WorkflowID, tenantID: j.TenantID, companyID: j.CompanyID,
		cronExpr: j.ScheduleExpression, timezone: j.Timezone,
		catchUp: catchUp, lastFiredAt: j.LastFiredAt, changedAt: j.ChangedAt,
	}
	// Save validation rejects both problems below; a row can still carry one
	// when it was written before the rule existed, or when the company's own
	// timezone setting is not an IANA name.
	loc, err := ScheduleLocation(j.Timezone)
	if err != nil {
		logging.InfraEvent(
			sch.baseCtx, slog.LevelWarn, "workflow.scheduler.unknown_timezone",
			slog.String("workflow_id", j.WorkflowID),
			slog.String("timezone", j.Timezone),
			slog.String(logging.FieldFailureReason, "schedule_runs_in_utc"),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.AddJob"),
		)
		loc = time.UTC
	}
	job.loc = loc
	job.schedule, err = parseCron(j.ScheduleExpression)
	if err != nil {
		logging.InfraEvent(
			sch.baseCtx, slog.LevelError, "workflow.scheduler.invalid_cron",
			slog.String("workflow_id", j.WorkflowID),
			slog.String("cron_expression", j.ScheduleExpression),
			logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String(logging.FieldFailureLocation, "workflow.scheduler.AddJob"),
		)
	}

	sch.mu.Lock()
	if sch.stopped {
		sch.mu.Unlock()
		return
	}
	if existing, ok := sch.jobs[job.workflowID]; ok {
		existing.cancel()
	}
	sch.nextGen++
	job.generation = sch.nextGen
	ctx, cancel := context.WithCancel(sch.baseCtx)
	job.cancel = cancel
	sch.jobs[job.workflowID] = job
	if job.schedule == nil {
		sch.mu.Unlock()
		return
	}
	sch.wg.Add(1)
	sch.mu.Unlock()
	safe.Go(ctx, "erp.workflow.scheduler.job", func(ctx context.Context) {
		defer sch.wg.Done()
		sch.runLoop(ctx, job)
	})
}

// RemoveJob cancels and drops a scheduled workflow job.
func (sch *Scheduler) RemoveJob(workflowID string) {
	sch.mu.Lock()
	defer sch.mu.Unlock()
	if job, ok := sch.jobs[workflowID]; ok {
		job.cancel()
		delete(sch.jobs, workflowID)
	}
}

// removeJobIfGen removes a job only if its generation matches, preventing a
// stale goroutine from evicting a newly-registered replacement.
func (sch *Scheduler) removeJobIfGen(workflowID string, gen uint64) {
	sch.mu.Lock()
	defer sch.mu.Unlock()
	if job, ok := sch.jobs[workflowID]; ok && job.generation == gen {
		job.cancel()
		delete(sch.jobs, workflowID)
	}
}
