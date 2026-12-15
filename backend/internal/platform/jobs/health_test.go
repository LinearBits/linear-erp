package jobs

import "testing"

func TestJobHealthStore_RecordSuccessAndStatuses(t *testing.T) {
	t.Parallel()
	s := NewJobHealthStore()
	s.RecordSuccess("j1")
	s.RecordFailure("j2")
	st := s.Statuses()
	if st["j1"] != "ok" || st["j2"] != "recent_failure" {
		t.Fatalf("%#v", st)
	}
}
