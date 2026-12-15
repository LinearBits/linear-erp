package jobs

import (
	"testing"
	"time"
)

// Replicas started at different times fire at the same instants.
func TestNextAlignedRunIsTheSameOnEveryReplica(t *testing.T) {
	day := 24 * time.Hour
	a := nextAlignedRun(time.Date(2026, 12, 10, 3, 17, 0, 0, time.UTC), day)
	b := nextAlignedRun(time.Date(2026, 12, 10, 22, 59, 0, 0, time.FixedZone("EET", 2*3600)), day)
	want := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if !a.Equal(want) || !b.Equal(want) {
		t.Fatalf("next runs %v and %v, want both %v", a, b, want)
	}
	if got := nextAlignedRun(want, day); !got.Equal(want.Add(day)) {
		t.Fatalf("at a tick the next run is %v, want the following tick", got)
	}
}
