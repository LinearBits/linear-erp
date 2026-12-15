package jobs

import "sync"

// JobHealthStore records the last run result per job for readiness reporting.
// Safe for concurrent use.
type JobHealthStore struct {
	mu   sync.RWMutex
	last map[string]string // "ok" or "recent_failure"
}

// NewJobHealthStore returns a new store. Pass to job starters and to ReadinessHandler.
func NewJobHealthStore() *JobHealthStore {
	return &JobHealthStore{last: make(map[string]string)}
}

// RecordSuccess marks the job as having completed successfully.
func (s *JobHealthStore) RecordSuccess(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last[name] = "ok"
}

// RecordFailure marks the job as having failed on its last run.
func (s *JobHealthStore) RecordFailure(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last[name] = "recent_failure"
}

// Statuses returns a copy of current job statuses for readiness response.
func (s *JobHealthStore) Statuses() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.last))
	for k, v := range s.last {
		out[k] = v
	}
	return out
}
