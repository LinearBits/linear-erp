package platformadmin

import (
	"sort"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/jobs"
)

// BackgroundJobSnapshot is the live, in-process view of one background worker.
// History is not stored; this is the runner's current status plus the last
// recorded run result.
type BackgroundJobSnapshot struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	LastRun   string `json:"lastRun,omitempty"`
	LastError string `json:"lastError,omitempty"`
	StartedAt string `json:"startedAt,omitempty"`
	Critical  bool   `json:"critical,omitempty"`
	Panicked  bool   `json:"panicked,omitempty"`
	Health    string `json:"health,omitempty"`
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
