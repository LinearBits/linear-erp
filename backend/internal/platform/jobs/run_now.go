package jobs

import (
	"sync"
	"time"
)

// runnableJob is a job of this process an operator can start by hand.
type runnableJob struct {
	// at is the daily UTC run time; nil for a job on its own interval.
	at   *time.Duration
	wake chan struct{}
}

var runnableJobs = struct {
	sync.Mutex
	byKey map[string]*runnableJob
}{byKey: map[string]*runnableJob{}}

// registerRunnable offers a job to operators until the returned function runs.
func registerRunnable(jobKey string, at *time.Duration) (wake <-chan struct{}, unregister func()) {
	job := &runnableJob{at: at, wake: make(chan struct{}, 1)}
	runnableJobs.Lock()
	defer runnableJobs.Unlock()
	runnableJobs.byKey[jobKey] = job
	return job.wake, func() {
		runnableJobs.Lock()
		defer runnableJobs.Unlock()
		if runnableJobs.byKey[jobKey] == job {
			delete(runnableJobs.byKey, jobKey)
		}
	}
}

func runnable(jobKey string) *runnableJob {
	runnableJobs.Lock()
	defer runnableJobs.Unlock()
	return runnableJobs.byKey[jobKey]
}

// CanRunNow reports whether jobKey runs in this process and takes RunNow.
func CanRunNow(jobKey string) bool { return runnable(jobKey) != nil }

// RunNow asks a job of this process to run at once, in its own goroutine and
// under its usual lock. It returns false for a job that is not here.
func RunNow(jobKey string) bool {
	job := runnable(jobKey)
	if job == nil {
		return false
	}
	select {
	case job.wake <- struct{}{}:
	default: // a request is already waiting
	}
	return true
}

// NextDailyRun returns when a daily job runs next, its next try after a failed
// run included; ok is false for a job without a daily time and for one on hold.
func NextDailyRun(jobKey string, last *JobRun, now time.Time) (next time.Time, ok bool) {
	job := runnable(jobKey)
	if job == nil || job.at == nil || OnHold(jobKey) {
		return time.Time{}, false
	}
	slot := latestDailyRun(now, *job.at)
	if last != nil && !last.ScheduledFor.Equal(slot) {
		last = nil
	}
	move := nextMove(now, slot, last)
	if move.run {
		return now, true
	}
	return move.wait, true
}
