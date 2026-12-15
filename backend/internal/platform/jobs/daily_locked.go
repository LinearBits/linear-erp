package jobs

import (
	"context"
	"log/slog"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// AdvisoryLockKeyPOSReconciliation gates the daily POS reconciliation job.
const AdvisoryLockKeyPOSReconciliation int64 = 0x6c62_6a6f_6206

// AdvisoryLockKeyRecurringJournals gates the daily recurring-journal generation job.
const AdvisoryLockKeyRecurringJournals int64 = 0x6c62_6a6f_6207

// AdvisoryLockKeySubscriptionRenewals gates the daily subscription renewal job.
const AdvisoryLockKeySubscriptionRenewals int64 = 0x6c62_6a6f_620b

// AdvisoryLockKeyDepreciation gates the daily period-end depreciation run.
const AdvisoryLockKeyDepreciation int64 = 0x6c62_6a6f_620c

// AdvisoryLockKeyRevenueRecognition gates the daily recognition of deferred
// revenue schedule lines.
const AdvisoryLockKeyRevenueRecognition int64 = 0x6c62_6a6f_6211

// dailyLockHold is how long the replica that ran a daily job keeps holding its
// advisory lock after the scheduled time. Every replica fires at the same wall
// clock; holding the lock past any realistic clock skew makes the others skip
// instead of running the job again once the leader releases it.
const dailyLockHold = 10 * time.Minute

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

// RunDailyAt runs job once per day at the UTC time-of-day offset at, on exactly
// one replica: each replica waits for the fixed wall-clock time (so restarts
// and deploys do not push the run back, unlike a ticker started at boot) and
// the run is gated by a Postgres advisory lock. Blocks until ctx is cancelled.
// With a nil db (tests) the lock is a no-op.
func RunDailyAt(
	ctx context.Context,
	db dbpkg.Pool,
	jobKey string,
	lockKey int64,
	at time.Duration,
	job func(context.Context) error,
) {
	for {
		fireAt := nextDailyRun(time.Now(), at)
		timer := time.NewTimer(time.Until(fireAt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		runDailyLocked(ctx, db, jobKey, lockKey, fireAt, job)
	}
}

func runDailyLocked(
	ctx context.Context,
	db dbpkg.Pool,
	jobKey string,
	lockKey int64,
	fireAt time.Time,
	job func(context.Context) error,
) {
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(ctx, "job."+jobKey+".tick", p)
		}
	}()
	_, lockErr := withJobLock(ctx, db, jobKey, lockKey, func(lockCtx context.Context) {
		if err := job(lockCtx); err != nil {
			logging.InfraEvent(lockCtx, slog.LevelError, "job.daily.failed",
				slog.String("job_key", jobKey),
				logging.ErrorAttr(err),
			)
		}
		if db == nil {
			return
		}
		hold := time.NewTimer(time.Until(fireAt.Add(dailyLockHold)))
		defer hold.Stop()
		select {
		case <-lockCtx.Done():
		case <-hold.C:
		}
	})
	if lockErr != nil {
		recordJobLockFailure(ctx, jobKey, lockErr, nil)
	}
}
