package platformadmin

import (
	"sort"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/jobs"
)

// BackgroundJobSnapshot is one background worker: the runner's current status in
// this process and, for a job that records its runs, the last run on any server.
type BackgroundJobSnapshot struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	LastRun   string `json:"lastRun,omitempty"`
	LastError string `json:"lastError,omitempty"`
	StartedAt string `json:"startedAt,omitempty"`
	Critical  bool   `json:"critical,omitempty"`
	Panicked  bool   `json:"panicked,omitempty"`
	Health    string `json:"health,omitempty"`

	// LastResult is how the last recorded run ended: running, ok, failed or
	// interrupted.
	LastResult  string `json:"lastResult,omitempty"`
	LastSuccess string `json:"lastSuccess,omitempty"`
	NextRun     string `json:"nextRun,omitempty"`
	Attempts    int    `json:"attempts,omitempty"`
	CanRun      bool   `json:"canRun,omitempty"`
	// OnHold is a job that waits for an operator to start it (JOBS_ON_HOLD).
	OnHold bool `json:"onHold,omitempty"`
}

var backgroundJobsLister atomic.Value // func() []BackgroundJobSnapshot

// SetBackgroundJobsLister publishes the process job snapshot used by getSystemHealth.
// The app calls this after the job runner starts; before that the list is empty.
func SetBackgroundJobsLister(fn func() []BackgroundJobSnapshot) {
	if fn == nil {
		return
	}
	backgroundJobsLister.Store(fn)
}

func listBackgroundJobs() []BackgroundJobSnapshot {
	fn, _ := backgroundJobsLister.Load().(func() []BackgroundJobSnapshot)
	if fn == nil {
		return []BackgroundJobSnapshot{}
	}
	jobs := fn()
	if len(jobs) == 0 {
		return []BackgroundJobSnapshot{}
	}
	out := append([]BackgroundJobSnapshot(nil), jobs...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// withRecordedRuns adds each job's last recorded run and its next one.
func withRecordedRuns(list []BackgroundJobSnapshot, runs map[string]jobs.LatestRun, now time.Time) []BackgroundJobSnapshot {
	for i := range list {
		job := &list[i]
		job.CanRun = jobs.CanRunNow(job.Name)
		job.OnHold = jobs.OnHold(job.Name)
		var last *jobs.JobRun
		if run, ok := runs[job.Name]; ok {
			last = &run.JobRun
			job.LastResult, job.LastError, job.Attempts = string(run.Status), run.Error, run.Attempts
			job.LastRun = formatJobTime(run.StartedAt)
			if run.FinishedAt != nil {
				job.LastRun = formatJobTime(*run.FinishedAt)
			}
			if run.LastSuccess != nil {
				job.LastSuccess = formatJobTime(*run.LastSuccess)
			}
			switch run.Status {
			case jobs.RunFailed:
				job.Health = "recent_failure"
			case jobs.RunOK:
				job.Health = "ok"
			case jobs.RunRunning, jobs.RunInterrupted:
			}
		}
		if next, ok := jobs.NextDailyRun(job.Name, last, now); ok {
			job.NextRun = formatJobTime(next)
		}
	}
	return list
}

// Snapshots maps runner status and the job-health store into the admin payload.
func Snapshots(infos []jobs.JobInfo, health map[string]string) []BackgroundJobSnapshot {
	seen := make(map[string]struct{}, len(infos))
	out := make([]BackgroundJobSnapshot, 0, len(infos)+len(health))
	for _, info := range infos {
		if info.Name == "" {
			continue
		}
		seen[info.Name] = struct{}{}
		out = append(out, BackgroundJobSnapshot{
			Name:      info.Name,
			Status:    string(info.Status),
			LastRun:   formatJobTime(info.LastRun),
			LastError: info.LastError,
			StartedAt: formatJobTime(info.StartedAt),
			Critical:  info.Critical,
			Panicked:  info.Panicked,
			Health:    health[info.Name],
		})
	}
	for name, label := range health {
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		out = append(out, BackgroundJobSnapshot{
			Name:   name,
			Status: string(jobs.StatusRunning),
			Health: label,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func formatJobTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
