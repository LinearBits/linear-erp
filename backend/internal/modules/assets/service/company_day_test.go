package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type companyTZPort struct {
	plugincaps.CRUDPort
	timezone string
}

func (p companyTZPort) Get(_ context.Context, entity, id string) (map[string]any, error) {
	return map[string]any{"id": id, "timezone": p.timezone}, nil
}

// "Today" for an asset posting is the company's day. At 22:30 UTC it is already
// tomorrow in Cairo: disposing "today" there was refused as a future date.
func TestCompanyTodayFollowsTheCompanyCalendar(t *testing.T) {
	if _, err := time.LoadLocation("Africa/Cairo"); err != nil {
		t.Skip("no tz database")
	}
	now := time.Date(2026, 10, 12, 22, 30, 0, 0, time.UTC)
	svc := &Service{crud: companyTZPort{timezone: "Africa/Cairo"}, now: func() time.Time { return now }}
	if got := svc.companyToday(context.Background(), "c1"); !got.Equal(time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("company today = %s, want 2026-10-13 (Cairo)", got.Format(time.DateOnly))
	}
	svc.crud = companyTZPort{timezone: ""}
	if got := svc.companyToday(context.Background(), "c1"); !got.Equal(time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("a company without a timezone reads as UTC, got %s", got.Format(time.DateOnly))
	}
}
