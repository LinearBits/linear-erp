package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// AdvisoryLockKeyPOSReconciliation gates the daily POS reconciliation job.
const AdvisoryLockKeyPOSReconciliation int64 = 0x6c62_6a6f_6206

// AdvisoryLockKeyRecurringJournals gates the daily recurring-journal generation job.
const AdvisoryLockKeyRecurringJournals int64 = 0x6c62_6a6f_6207

// AdvisoryLockKeyExchangeRates gates the daily company exchange rate import.
const AdvisoryLockKeyExchangeRates int64 = 0x6c62_6a6f_631a

// AdvisoryLockKeySubscriptionRenewals gates the daily subscription renewal job.
const AdvisoryLockKeySubscriptionRenewals int64 = 0x6c62_6a6f_620b

// AdvisoryLockKeyDepreciation gates the daily period-end depreciation run.
const AdvisoryLockKeyDepreciation int64 = 0x6c62_6a6f_620c

// AdvisoryLockKeyCollectionReminders gates the hourly run of reminders to late
// payers.
const AdvisoryLockKeyCollectionReminders int64 = 0x6c62_6a6f_6218

// AdvisoryLockKeyRevenueRecognition gates the daily recognition of deferred
// revenue schedule lines.
const AdvisoryLockKeyRevenueRecognition int64 = 0x6c62_6a6f_6211

// AdvisoryLockKeyReorderDrafts gates the daily drafting of purchase orders for
// what is running low.
const AdvisoryLockKeyReorderDrafts int64 = 0x6c62_6a6f_6230

// AdvisoryLockKeyAttachmentPurge gates the daily deletion of the bytes of files
// removed from records a while ago.
const AdvisoryLockKeyAttachmentPurge int64 = 0x6c62_6a6f_6280

// AdvisoryLockKeyStaffDateReminders gates the daily reminders of employees'
// documents, contracts, probation periods and training that run out.
const AdvisoryLockKeyStaffDateReminders int64 = 0x6c62_6a6f_6281

// AdvisoryLockKeyRecurringInvoices gates the daily creation of the invoices
// that repeat.
const AdvisoryLockKeyRecurringInvoices int64 = 0x6c62_6a6f_6282

// AdvisoryLockKeyInvoiceEmails gates sending the invoices queued for email.
const AdvisoryLockKeyInvoiceEmails int64 = 0x6c62_6a6f_6283

// dailyLockHold is how long the replica that ran a periodic job keeps its
// advisory lock after the tick (holdTickLock), so the others skip that tick.
const dailyLockHold = 10 * time.Minute

// dailyRetryDelays are the waits before a failed daily run is tried again. After
// the last one it waits for the next day.
var dailyRetryDelays = []time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour}

const (
	// dailyLookInterval bounds one sleep: a timer does not count the hours a
	// computer was suspended, so the wall clock is read again this often.
	dailyLookInterval = time.Minute
	// dailyLateAfter is when a run counts as caught up instead of on time.
	dailyLateAfter = 10 * time.Minute
	// dailyStartDelay spreads the first look after a start, so the jobs do not
	// compete with a server that is still warming up.
	dailyStartDelayMin = 5 * time.Second
	dailyStartDelayMax = 30 * time.Second
)

// nextDailyRun returns the first instant strictly after now at the UTC
// time-of-day offset at (e.g. 2h30m → 02:30 UTC).
func nextDailyRun(now time.Time, at time.Duration) time.Time {
	now = now.UTC()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	next := midnight.Add(at)
	if !next.After(now) {
		next = midnight.AddDate(0, 0, 1).Add(at)
	}
	return next
}

// latestDailyRun returns the last scheduled instant at or before now.
func latestDailyRun(now time.Time, at time.Duration) time.Time {
	return nextDailyRun(now, at).AddDate(0, 0, -1)
}

// dailyMove is what a daily job does next: run now, or look again at wait.
type dailyMove struct {
	run  bool
	by   RunStarter
	wait time.Time
}

// nextMove decides from the recorded run of the latest scheduled time. The
// caller holds the job's lock, so a run still marked running has died.
func nextMove(now, slot time.Time, last *JobRun) dailyMove {
	next := slot.AddDate(0, 0, 1)
	switch {
	case last == nil && now.Sub(slot) > dailyLateAfter:
		return dailyMove{run: true, by: StartedByCatchUp}
	case last == nil:
		return dailyMove{run: true, by: StartedBySchedule}
	case last.Status == RunOK:
		return dailyMove{wait: next}
	case last.Status == RunInterrupted:
		return dailyMove{run: true, by: StartedByRetry}
	case last.Attempts > len(dailyRetryDelays):
		return dailyMove{wait: next}
	}
	ended := last.StartedAt
	if last.FinishedAt != nil {
		ended = *last.FinishedAt
	}
	retry := ended.Add(dailyRetryDelays[max(last.Attempts, 1)-1])
	if !now.Before(retry) {
		return dailyMove{run: true, by: StartedByRetry}
	}
	if retry.After(next) {
		retry = next
	}
	return dailyMove{wait: retry}
}

// dailyJob is one daily job of this process.
type dailyJob struct {
	db      dbpkg.Pool
	ledger  runLedger
	key     string
	lockKey int64
	at      time.Duration
	job     func(context.Context) error
	now     func() time.Time
	lock    jobLockRunner
	// resume is when the ledger is worth reading again.
	resume time.Time
}

// RunDailyAt runs job once per day at the UTC time-of-day offset at, on exactly
// one replica: a run is recorded per scheduled time (job_runs) under a Postgres
// advisory lock. A run that is missing when the server starts, because it was off
// at that time, is done then; a failed one is tried again after
// dailyRetryDelays. The job must therefore cover everything due so far and be
// safe to repeat. A job on hold (Hold) runs only when an operator starts it.
// Blocks until ctx is cancelled.
//
// With a nil db (tests) there is no record and no lock: the job only runs at its
// next scheduled time.
func RunDailyAt(
	ctx context.Context,
	db dbpkg.Pool,
	jobKey string,
	lockKey int64,
	at time.Duration,
	job func(context.Context) error,
) {
	d := &dailyJob{db: db, key: jobKey, lockKey: lockKey, at: at, job: job, now: time.Now, lock: withJobLock}
	if db == nil {
		d.resume = nextDailyRun(time.Now(), at)
	} else {
		d.ledger = pgRunLedger{db: db}
		//nolint:gosec // G404: non-security startup jitter.
		d.resume = time.Now().Add(dailyStartDelayMin + rand.N(dailyStartDelayMax-dailyStartDelayMin))
	}
	wake, unregister := registerRunnable(jobKey, &at)
	defer unregister()
	if OnHold(jobKey) {
		logging.InfraEvent(ctx, slog.LevelWarn, "job.daily.on_hold", slog.String("job_key", jobKey))
	}
	for {
		timer := time.NewTimer(min(dailyLookInterval, time.Until(d.resume.Round(0))))
		manual := false
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-wake:
			timer.Stop()
			manual = true
		case <-timer.C:
		}
		d.look(ctx, manual)
	}
}

// look runs the job when a run is due or asked for, and sets when to look again.
func (d *dailyJob) look(ctx context.Context, manual bool) {
	now := d.now().UTC().Round(0)
	if !manual && (now.Before(d.resume) || OnHold(d.key)) {
		return
	}
	// Another replica runs the job, or the database is away: look again soon.
	d.resume = now.Add(dailyLookInterval)
	slot := latestDailyRun(now, d.at)
	if d.ledger == nil {
		if err := d.runJob(ctx); err != nil {
			recordJobLockFailure(ctx, d.key, err, nil)
		}
		d.resume = slot.AddDate(0, 0, 1)
		return
	}
	var recordErr error
	_, err := d.lock(ctx, d.db, d.key, d.lockKey, func(lockCtx context.Context) {
		if err := d.runDue(lockCtx, now, slot, manual); err != nil {
			recordErr = fmt.Errorf("job run record: %w", err)
		}
	})
	if err = errors.Join(err, recordErr); err != nil {
		recordJobLockFailure(ctx, d.key, err, nil)
		d.resume = now.Add(dailyRetryDelays[0])
	}
}

func (d *dailyJob) runDue(ctx context.Context, now, slot time.Time, manual bool) error {
	last, err := d.ledger.find(ctx, d.key, slot)
	if err != nil {
		return err
	}
	move := nextMove(now, slot, last)
	if manual {
		move = dailyMove{run: true, by: StartedByOperator}
	}
	if !move.run {
		d.resume = move.wait
		return nil
	}
	run, err := d.ledger.start(ctx, d.key, slot, now, move.by)
	if err != nil {
		return err
	}
	jobErr := d.runJob(ctx)
	ended := d.now().UTC().Round(0)
	if err := d.ledger.finish(ctx, run, runOutcome(ctx, jobErr), ended, jobErr); err != nil {
		return err
	}
	if after := nextMove(ended, slot, run); !after.run {
		d.resume = after.wait
	}
	return nil
}

// runJob runs the job once and reports its failure; a panic is one.
func (d *dailyJob) runJob(ctx context.Context) (err error) {
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(ctx, "job."+d.key+".tick", p)
			observability.RecordBackgroundJobFailure(d.key)
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	if err := d.job(ctx); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "job.daily.failed",
			slog.String("job_key", d.key),
			logging.ErrorAttr(err),
		)
		observability.RecordBackgroundJobFailure(d.key)
		return err
	}
	return nil
}
