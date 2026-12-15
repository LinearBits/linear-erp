package app

import (
	"testing"
	"time"
)

func TestAnnouncementInputNormalize(t *testing.T) {
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	in := announcementInput{Title: "  Maintenance ", TenantIDs: []string{"3fe04af4-c111-55e1-950d-90b8d9fd3534", "3FE04AF4-C111-55E1-950D-90B8D9FD3534"}}
	if err := in.normalize(now); err != nil {
		t.Fatalf("valid input refused: %v", err)
	}
	if in.Title != "Maintenance" || in.Severity != "info" || !in.StartsAt.Equal(now) || len(in.TenantIDs) != 1 {
		t.Fatalf("normalized = %+v", in)
	}
	before := now.Add(-time.Hour)
	bad := []announcementInput{
		{Title: " "},
		{Title: "x", Severity: "loud"},
		{Title: "x", ActionURL: "javascript:alert(1)"},
		{Title: "x", ActionURL: "//evil.example"},
		{Title: "x", ActionURL: "http://plain.example"},
		{Title: "x", TenantIDs: []string{"not-a-uuid"}},
		{Title: "x", StartsAt: &now, EndsAt: &before},
	}
	for i, b := range bad {
		if err := b.normalize(now); err == nil {
			t.Fatalf("case %d accepted: %+v", i, b)
		}
	}
	ok := announcementInput{Title: "x", ActionURL: "/hr/leave"}
	if err := ok.normalize(now); err != nil {
		t.Fatalf("app path refused: %v", err)
	}
}
