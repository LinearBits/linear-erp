package taxreturn

import (
	"testing"
	"time"
)

func day(t *testing.T, v string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, v)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestMergeJoinsTouchingPeriods(t *testing.T) {
	got := Merge([]Period{
		{day(t, "2026-04-01"), day(t, "2026-06-30")},
		{day(t, "2026-01-01"), day(t, "2026-03-31")},
		{day(t, "2026-10-01"), day(t, "2026-12-31")},
		{day(t, "2026-05-01"), day(t, "2026-05-31")},
	})
	want := []Period{
		{day(t, "2026-01-01"), day(t, "2026-06-30")},
		{day(t, "2026-10-01"), day(t, "2026-12-31")},
	}
	if len(got) != len(want) {
		t.Fatalf("Merge = %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].Start.Equal(want[i].Start) || !got[i].End.Equal(want[i].End) {
			t.Errorf("period %d = %v, want %v", i, got[i], want[i])
		}
	}
	if len(Merge(nil)) != 0 {
		t.Error("Merge(nil) is not empty")
	}
}

func TestOverlapsAndSettlementSources(t *testing.T) {
	q1 := Period{day(t, "2026-01-01"), day(t, "2026-03-31")}
	if !q1.Overlaps(Period{day(t, "2026-03-31"), day(t, "2026-04-30")}) || q1.Overlaps(Period{day(t, "2026-04-01"), day(t, "2026-04-30")}) {
		t.Error("periods overlap only when they share a day")
	}
	if !IsSettlement("tax_settlement") || !IsSettlement("Tax_Payment") || IsSettlement("journal") || IsSettlement("") {
		t.Error("only settlement and payment journals settle a return")
	}
}
