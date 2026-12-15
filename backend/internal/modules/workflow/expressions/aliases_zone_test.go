package expressions

import "testing"

func TestInZoneReadsDateAndTimeOnTheCompanyClock(t *testing.T) {
	ctx := BuildEvalContext(nil, nil, nil).WithTrigger(map[string]any{"timestamp": "2026-10-09T22:30:00Z"})
	if ctx.Date != "2026-10-09" || ctx.Time != "22:30:00" {
		t.Fatalf("UTC alias = %s %s", ctx.Date, ctx.Time)
	}
	cairo := ctx.InZone("Africa/Cairo")
	if cairo.Date != "2026-10-10" || cairo.Time != "01:30:00" {
		t.Fatalf("Cairo alias = %s %s, want 2026-10-10 01:30:00", cairo.Date, cairo.Time)
	}
	for _, zone := range []string{"", "Not/AZone"} {
		if got := ctx.InZone(zone); got.Date != ctx.Date || got.Time != ctx.Time {
			t.Fatalf("zone %q changed the alias to %s %s", zone, got.Date, got.Time)
		}
	}
}
