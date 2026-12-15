package jobs

import (
	"testing"
)

func TestBWC409_JobIdempotencyKey(t *testing.T) {
	keys := []int64{
		advisoryLockKeyBackup,
		advisoryLockKeyRetention,
		advisoryLockKeyArchival,
		advisoryLockKeyCleanup,
		AdvisoryLockKeyPOSReconciliation,
		AdvisoryLockKeyRecurringJournals,
	}
	seen := make(map[int64]string, len(keys))
	for i, key := range keys {
		if prev, ok := seen[key]; ok {
			t.Fatalf("duplicate advisory lock key %d shared by %s and index %d", key, prev, i)
		}
		seen[key] = "job-key"
	}
	if len(seen) != len(keys) {
		t.Fatalf("expected %d distinct keys, got %d", len(keys), len(seen))
	}
}
