package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// RunStatus is what a recorded run ended as.
type RunStatus string

const (
	RunRunning RunStatus = "running"
	RunOK      RunStatus = "ok"
	RunFailed  RunStatus = "failed"
	// RunInterrupted is a run a shutdown stopped: it is not the job's failure,
	// so it does not use up an attempt.
	RunInterrupted RunStatus = "interrupted"
)

// RunStarter is what made a run start.
type RunStarter string

const (
	StartedBySchedule RunStarter = "schedule"
	StartedByCatchUp  RunStarter = "catch_up"
	StartedByRetry    RunStarter = "retry"
	StartedByOperator RunStarter = "manual"
)

// JobRun is one job_runs row: the run of a job for one scheduled time.
type JobRun struct {
	JobKey       string
	ScheduledFor time.Time
	StartedAt    time.Time
	FinishedAt   *time.Time
	Status       RunStatus
	StartedBy    RunStarter
	Attempts     int
	Error        string
}

const (
	jobRunErrorMax      = 2000
	jobRunRetentionDays = 90
	jobRunWriteTimeout  = 10 * time.Second
)

// runLedger keeps what each job last did, so a restart or another replica knows.
type runLedger interface {
	// find returns the run of a scheduled time, or nil.
	find(ctx context.Context, jobKey string, scheduledFor time.Time) (*JobRun, error)
	// start records an attempt and returns the run with its attempt count.
	start(ctx context.Context, jobKey string, scheduledFor, now time.Time, by RunStarter) (*JobRun, error)
	finish(ctx context.Context, run *JobRun, status RunStatus, now time.Time, runErr error) error
}

type pgRunLedger struct{ db dbpkg.Pool }

func (l pgRunLedger) find(ctx context.Context, jobKey string, scheduledFor time.Time) (*JobRun, error) {
	run := &JobRun{JobKey: jobKey, ScheduledFor: scheduledFor}
	err := l.db.QueryRow(ctx, `
		SELECT started_at, finished_at, status, started_by, attempts, COALESCE(error, '')
		FROM job_runs WHERE job_key = $1 AND scheduled_for = $2`, jobKey, scheduledFor).
		Scan(&run.StartedAt, &run.FinishedAt, &run.Status, &run.StartedBy, &run.Attempts, &run.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (l pgRunLedger) start(ctx context.Context, jobKey string, scheduledFor, now time.Time, by RunStarter) (*JobRun, error) {
	run := &JobRun{JobKey: jobKey, ScheduledFor: scheduledFor, StartedAt: now, Status: RunRunning, StartedBy: by}
	err := l.db.QueryRow(ctx, `
		INSERT INTO job_runs (job_key, scheduled_for, started_at, status, started_by)
		VALUES ($1, $2, $3, 'running', $4)
		ON CONFLICT (job_key, scheduled_for) DO UPDATE
		   SET started_at = EXCLUDED.started_at, finished_at = NULL, status = 'running',
		       started_by = EXCLUDED.started_by, error = NULL, attempts = job_runs.attempts + 1
		RETURNING attempts`, jobKey, scheduledFor, now, string(by)).Scan(&run.Attempts)
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (l pgRunLedger) finish(ctx context.Context, run *JobRun, status RunStatus, now time.Time, runErr error) error {
	run.Status, run.FinishedAt = status, &now
	if runErr != nil {
		run.Error = truncateRunes(runErr.Error(), jobRunErrorMax)
	}
	if status == RunInterrupted {
		run.Attempts = max(run.Attempts-1, 0)
	}
	// A shutdown has cancelled ctx by the time an interrupted run is recorded.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), jobRunWriteTimeout)
	defer cancel()
	_, err := l.db.Exec(writeCtx, `
		UPDATE job_runs SET finished_at = $3, status = $4, error = NULLIF($5, ''), attempts = $6
		WHERE job_key = $1 AND scheduled_for = $2`,
		run.JobKey, run.ScheduledFor, now, string(status), run.Error, run.Attempts)
	return err
}

func truncateRunes(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}

// runOutcome is the status of a run that ended with err.
func runOutcome(ctx context.Context, err error) RunStatus {
	switch {
	case err == nil:
		return RunOK
	case ctx.Err() != nil:
		return RunInterrupted
	default:
		return RunFailed
	}
}

// recordRun records a run of a job that keeps its own timer (retention,
// archival). The record is for the operator console only, so a job runs even
// when it cannot be written.
func recordRun(ctx context.Context, db dbpkg.Pool, jobKey string, by RunStarter, run func() error) error {
	if db == nil {
		return run()
	}
	ledger := pgRunLedger{db: db}
	now := time.Now().UTC().Truncate(time.Microsecond)
	row, startErr := ledger.start(ctx, jobKey, now, now, by)
	if startErr != nil {
		logJobRunWarn(ctx, "job.run.record_failed", jobKey, startErr)
	}
	finish := func(status RunStatus, err error) {
		if row == nil {
			return
		}
		if finishErr := ledger.finish(ctx, row, status, time.Now().UTC(), err); finishErr != nil {
			logJobRunWarn(ctx, "job.run.record_failed", jobKey, finishErr)
		}
	}
	defer func() {
		if p := recover(); p != nil {
			finish(RunFailed, fmt.Errorf("panic: %v", p))
			panic(p)
		}
	}()
	err := run()
	finish(runOutcome(ctx, err), err)
	return err
}

func logJobRunWarn(ctx context.Context, event, jobKey string, err error) {
	logging.InfraEvent(ctx, slog.LevelWarn, event, slog.String("job_key", jobKey), logging.ErrorAttr(err))
}

// LatestRun is a job's last recorded run and when it last succeeded.
type LatestRun struct {
	JobRun
	LastSuccess *time.Time
}

// LatestRuns returns the last recorded run of every job, by job key.
func LatestRuns(ctx context.Context, db dbpkg.Pool) (map[string]LatestRun, error) {
	rows, err := db.Query(ctx, `
		SELECT DISTINCT ON (r.job_key) r.job_key, r.scheduled_for, r.started_at, r.finished_at, r.status, r.started_by,
		       r.attempts, COALESCE(r.error, ''),
		       (SELECT max(s.finished_at) FROM job_runs s WHERE s.job_key = r.job_key AND s.status = 'ok')
		FROM job_runs r
		ORDER BY r.job_key, r.started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]LatestRun{}
	for rows.Next() {
		var run LatestRun
		if err := rows.Scan(&run.JobKey, &run.ScheduledFor, &run.StartedAt, &run.FinishedAt, &run.Status, &run.StartedBy,
			&run.Attempts, &run.Error, &run.LastSuccess); err != nil {
			return nil, err
		}
		out[run.JobKey] = run
	}
	return out, rows.Err()
}

// FailedRuns picks the runs an operator should look at, by job key: the last
// run failed, and trying again did not help or is not going to happen.
func FailedRuns(latest map[string]LatestRun) []LatestRun {
	var failed []LatestRun
	for key, run := range latest {
		job := runnable(key)
		retried := job != nil && job.at != nil
		if run.Status == RunFailed && (!retried || run.Attempts > 1) {
			failed = append(failed, run)
		}
	}
	slices.SortFunc(failed, func(a, b LatestRun) int { return strings.Compare(a.JobKey, b.JobKey) })
	return failed
}
