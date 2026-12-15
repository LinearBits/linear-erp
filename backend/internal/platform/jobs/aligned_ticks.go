package jobs

import (
	"context"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

// nextAlignedRun returns the first instant after now on interval's grid. The
// grid is the same on every replica (a 24-hour interval fires at 00:00 UTC),
// so the replicas reach for the job's lock together instead of each on its
// own boot-time ticker.
func nextAlignedRun(now time.Time, interval time.Duration) time.Time {
	return now.UTC().Truncate(interval).Add(interval)
}

// holdTickLock keeps a periodic job's lock until a while after the tick it ran
// for: the other replicas, firing at the same tick, find it taken and skip,
// rather than running the job again once a quick run released it.
func holdTickLock(lockCtx context.Context, db dbpkg.Pool, fireAt time.Time, interval time.Duration) {
	if db == nil {
		return
	}
	hold := min(dailyLockHold, interval/2)
	timer := time.NewTimer(time.Until(fireAt.Add(hold)))
	defer timer.Stop()
	select {
	case <-lockCtx.Done():
	case <-timer.C:
	}
}

// onAlignedTicks calls run at each tick of interval's grid until ctx ends.
func onAlignedTicks(ctx context.Context, interval time.Duration, run func(fireAt time.Time)) {
	for {
		fireAt := nextAlignedRun(time.Now(), interval)
		timer := time.NewTimer(time.Until(fireAt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		run(fireAt)
	}
}
