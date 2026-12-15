package service

import (
	"testing"
	"time"
)

func TestParseMovementTime(t *testing.T) {
	fallback := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	if got, err := parseMovementTime("", fallback, nil); err != nil || !got.Equal(fallback) {
		t.Fatalf("fallback: got=%v err=%v", got, err)
	}
	if got, err := parseMovementTime("2024-06-15T10:00:00Z", fallback, nil); err != nil || got.IsZero() {
		t.Fatalf("RFC3339: got=%v err=%v", got, err)
	}
	if got, err := parseMovementTime("2024-06-15", fallback, nil); err != nil || got.IsZero() {
		t.Fatalf("date-only: got=%v err=%v", got, err)
	}
	if _, err := parseMovementTime("bad-date", fallback, nil); err == nil {
		t.Fatal("expected invalid timestamp error")
	}
}

func TestParseMovementTime_DateIsTheCompanyDay(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("no tz database")
	}
	got, err := parseMovementTime("2024-06-15", time.Time{}, cairo)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2024, 6, 15, 0, 0, 0, 0, cairo); !got.Equal(want) {
		t.Fatalf("got %s want %s", got, want)
	}
}
