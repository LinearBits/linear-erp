package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// Backoff bounds for self-healing critical-job restarts. A critical job that
// panics or returns while its context is still alive is restarted with capped
// exponential backoff; a job that stays up for stableRunReset resets the delay.
const (
	restartBackoffMin = 1 * time.Second
	restartBackoffMax = 30 * time.Second
	stableRunReset    = 60 * time.Second
)

// JobStatus represents the current state of a background job.
type JobStatus string

const (
	StatusRunning JobStatus = "running"
	StatusStopped JobStatus = "stopped"
	StatusFailed  JobStatus = "failed"
)

// JobInfo provides metadata and current status for a registered job.
type JobInfo struct {
	Name      string    `json:"name"`
	Status    JobStatus `json:"status"`
	LastRun   time.Time `json:"last_run,omitempty"`
	LastError string    `json:"last_error,omitempty"`
	StartedAt time.Time `json:"started_at,omitempty"`
	// Critical marks jobs whose failure should make the process report unhealthy.
	// A panic in a critical job is logged with a prominent marker so it cannot be
	// lost in the noise; non-critical jobs are still recovered but treated as soft.
	Critical bool `json:"critical,omitempty"`
	// Panicked is true when the job's last termination was a panic (as opposed to a
	// clean return). This distinguishes a hard crash from an ordinary stop/failure.
	Panicked bool `json:"panicked,omitempty"`
}

type jobSpec struct {
	name     string
	run      func(context.Context)
	critical bool
}

// Runner manages the lifecycle of multiple background jobs.
type Runner struct {
	jobs    map[string]jobSpec
	stats   map[string]*JobInfo
	mu      sync.RWMutex
	wg      sync.WaitGroup
	cancel  context.CancelFunc
	stopped chan struct{}
	running bool
	config  RunnerConfig
}

// NewRunner creates a new standardized job runner.
func NewRunner() *Runner {
	return NewRunnerWithConfig(RunnerConfig{})
}

// NewRunnerWithConfig creates a runner with an explicit supervision policy.
func NewRunnerWithConfig(cfg RunnerConfig) *Runner {
	cfg = normalizeRunnerConfig(cfg)
	return &Runner{
		jobs:   make(map[string]jobSpec),
		stats:  make(map[string]*JobInfo),
		config: cfg,
	}
}

// Register adds a new non-critical job to the runner. It cannot be called after Start.
func (r *Runner) Register(name string, fn func(context.Context)) {
	r.register(name, fn, false)
}

// RegisterCritical adds a job whose failure (panic or otherwise) marks the process
// unhealthy via HealthStatus and is logged with a prominent marker. Use for jobs the
// application cannot run correctly without (e.g. the outbox poller).
func (r *Runner) RegisterCritical(name string, fn func(context.Context)) {
	r.register(name, fn, true)
}

func (r *Runner) register(name string, fn func(context.Context), critical bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		panic("cannot register job after runner has started: " + name)
	}
	r.jobs[name] = jobSpec{name: name, run: fn, critical: critical}
	r.stats[name] = &JobInfo{Name: name, Status: StatusStopped, Critical: critical}
	logging.InfraEvent(
		logging.RootContext("jobs", "register"),
		slog.LevelInfo, "jobs.registered",
		slog.String("job_key", name),
		slog.Bool("critical", critical),
		slog.Int("job_count", len(r.jobs)),
	)
}

// Start launches all registered jobs in separate goroutines.
func (r *Runner) Start(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return
	}
	r.running = true

	// Create a master context for all jobs linked to parent context lifecycle
	jobCtx, cancel := context.WithCancel(ctx)
	r.cancel = cancel
	logging.InfraEvent(
		logging.WithOperation(jobCtx, "jobs", "start"),
		slog.LevelInfo, "jobs.runner.starting",
		slog.Int("job_count", len(r.jobs)),
		slog.Duration("launch_stagger", r.config.LaunchStagger),
	)

	safe.GoWG(jobCtx, &r.wg, "erp.jobs.runner.start", func(jobCtx context.Context) {
		for _, spec := range r.orderedJobSpecs() {
			select {
			case <-jobCtx.Done():
				logging.InfraEvent(
					logging.WithOperation(jobCtx, "jobs", "start"),
					slog.LevelInfo, "jobs.runner.start_cancelled",
					logging.ErrorAttr(jobCtx.Err()),
				)
				return
			default:
				r.launch(jobCtx, spec)
			}

			// Small stagger to prevent all jobs from hitting the DB/Memory at the same millisecond
			if err := safe.SleepContext(jobCtx, r.config.LaunchStagger); err != nil {
				logging.InfraEvent(
					logging.WithOperation(jobCtx, "jobs", "start"),
					slog.LevelInfo, "jobs.runner.start_cancelled",
					logging.ErrorAttr(err),
				)
				return
			}
		}
		logging.InfraEvent(
			logging.WithOperation(jobCtx, "jobs", "start"),
			slog.LevelInfo, "jobs.runner.started",
			slog.Int("job_count", len(r.jobs)),
		)
	})
}

func (r *Runner) orderedJobSpecs() []jobSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()

	specs := make([]jobSpec, 0, len(r.jobs))
	for _, spec := range r.jobs {
		specs = append(specs, spec)
	}
	sortJobSpecs(specs)
	return specs
}

func (r *Runner) launch(ctx context.Context, spec jobSpec) {
	jobCtx := logging.PropagateAuditScope(
		logging.WithOperation(ctx, "jobs", spec.name),
		ctx,
	)

	safe.GoWG(jobCtx, &r.wg, "erp.jobs."+spec.name, func(jobCtx context.Context) {
		if spec.critical {
			// Critical jobs self-heal: a panic or a premature clean return (while the
			// job context is still alive) is treated as a fault and the job is
			// restarted with capped exponential backoff until the context is cancelled.
			r.supervise(jobCtx, spec)
		} else {
			// Non-critical jobs keep the original single-shot behavior.
			r.runOnce(jobCtx, spec)
		}
	})
}

// supervise runs a critical job in a restart loop. Each attempt is wrapped in
// panic recovery; on panic OR on a clean return while ctx is still alive the job
// is restarted after a backoff that grows exponentially (capped) and resets once
// an attempt has stayed up long enough to be considered stable. The loop always
// honors ctx.Done between restarts so it can never busy-loop and always returns
// when Stop cancels the context.
func (r *Runner) supervise(ctx context.Context, spec jobSpec) {
	backoff := r.config.RestartBackoffMin
	for {
		if ctx.Err() != nil {
			return
		}

		start := time.Now()
		r.runOnce(ctx, spec)

		// If the context is done, this was an orderly shutdown — do not restart.
		if ctx.Err() != nil {
			return
		}

		// A stable run (it stayed up past stableRunReset) earns a fresh backoff so a
		// job that crashes once after running fine for a long time is not penalized.
		if time.Since(start) >= r.config.StableRunReset {
			backoff = nextRestartBackoff(backoff, r.config.RestartBackoffMin, true)
		}

		logging.InfraEvent(
			ctx, slog.LevelWarn, "jobs.restart.critical",
			slog.String("job_key", spec.name),
			slog.Duration("backoff", backoff),
		)

		// Wait for the backoff or for shutdown, whichever comes first. This is the
		// only place restarts pause, so the loop can never spin hot.
		if !waitForRestartBackoff(ctx, backoff) {
			return
		}

		// Only apply exponential backoff increase if the backoff timer actually fired
		// (not if context was cancelled).
		if backoff < r.config.RestartBackoffMax {
			backoff = cappedDoubleBackoff(backoff, r.config.RestartBackoffMax)
		}
	}
}

// runOnce executes a single attempt of a job with panic recovery. It records the
// panic distinctly (StatusFailed + Panicked) so HealthStatus can surface it;
// critical jobs are additionally flagged with a loud, greppable marker because
// the process cannot be considered healthy without them. A crashing job can never
// take down its goroutine silently.
func (r *Runner) runOnce(ctx context.Context, spec jobSpec) {
	r.updateStatus(spec.name, StatusRunning, "")

	defer func() {
		if p := recover(); p != nil {
			stack := truncateDebugStack(string(debug.Stack()))

			errStr := fmt.Sprintf("panic: %v", p)
			r.recordPanic(spec.name, errStr)

			eventID := logging.EventID("jobs.panic", spec.name)
			marker := panicEventMarker(spec.critical)
			logging.InfraEvent(
				ctx, slog.LevelError, marker,
				slog.String("job_key", spec.name),
				slog.Bool("critical", spec.critical),
				slog.String("event_id", eventID),
				slog.String("error_kind", string(logging.ErrorKindFatal)),
				slog.Any("panic", p),
				slog.String("stack", stack),
			)

			observability.ReportPanic(ctx, p, map[string]string{
				"event":    marker,
				"job":      spec.name,
				"critical": fmt.Sprintf("%t", spec.critical),
				"event_id": eventID,
			})
		} else {
			r.updateStatus(spec.name, StatusStopped, "")
		}

		logging.InfraEvent(
			ctx, slog.LevelInfo, "jobs.stopped",
			slog.String("job_key", spec.name),
		)
	}()

	logging.InfraEvent(
		ctx, slog.LevelInfo, "jobs.started",
		slog.String("job_key", spec.name),
	)

	spec.run(ctx)
}

// Stop signals all jobs to shut down and waits for them to exit.
func (r *Runner) Stop(ctx context.Context) error {
	r.mu.Lock()
	cancel := r.cancel
	if cancel == nil {
		r.mu.Unlock()
		return nil
	}
	// Start has enrolled the launcher by now. All callers share its drain,
	// even when one caller times out before the workers finish.
	if r.stopped == nil {
		r.stopped = make(chan struct{})
		safe.GoFunc("erp.jobs.runner.stop_wait", func() {
			defer close(r.stopped)
			r.wg.Wait()
		})
	}
	done := r.stopped
	r.mu.Unlock()

	logging.InfraEvent(
		logging.WithOperation(ctx, "jobs", "stop"),
		slog.LevelInfo, "jobs.runner.stopping",
		slog.Int("job_count", len(r.Status())),
	)
	cancel()

	select {
	case <-done:
		logging.InfraEvent(
			logging.WithOperation(ctx, "jobs", "stop"),
			slog.LevelInfo, "jobs.runner.stopped",
		)
		return nil
	case <-ctx.Done():
		logging.InfraEvent(
			logging.WithOperation(ctx, "jobs", "stop"),
			slog.LevelWarn, "jobs.runner.stop_timeout",
			logging.ErrorAttr(ctx.Err()),
		)
		return ctx.Err()
	}
}

// Status returns a snapshot of the current state of all jobs.
func (r *Runner) Status() []JobInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	res := make([]JobInfo, 0, len(r.stats))
	for _, info := range r.stats {
		res = append(res, *info)
	}
	return res
}

// HealthStatus returns a map of job name to "ok" or "failed" for health checks.
func (r *Runner) HealthStatus() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	res := make(map[string]string, len(r.stats))
	for name, info := range r.stats {
		res[name] = jobHealthLabel(info.Status)
	}
	return res
}

func (r *Runner) updateStatus(name string, status JobStatus, err string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	info, ok := r.stats[name]
	if !ok || info == nil {
		return
	}
	info.Status = status
	if status == StatusRunning {
		info.StartedAt = time.Now()
		info.Panicked = false
	} else {
		info.LastRun = time.Now()
	}
	if err != "" {
		info.LastError = err
	}
}

// recordPanic records a panic distinctly from an ordinary failure/stop so health
// checks and operators can tell a hard crash apart from a clean exit.
func (r *Runner) recordPanic(name, err string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	info, ok := r.stats[name]
	if !ok || info == nil {
		return
	}
	info.Status = StatusFailed
	info.Panicked = true
	info.LastRun = time.Now()
	if err != "" {
		info.LastError = err
	}
}
