package service

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNormalizeMemberDatesPreservesTimeValues(t *testing.T) {
	joined := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	expires := time.Date(2027, 5, 1, 10, 0, 0, 0, time.UTC)

	createData := map[string]any{
		"customer_id": "cu-1",
		"joined_at":   joined,
		"expires_at":  &expires,
	}
	if err := NormalizeMemberCreate(context.Background(), createData); err != nil {
		t.Fatalf("NormalizeMemberCreate: %v", err)
	}
	if createData["joined_at"] != joined || createData["expires_at"] != expires {
		t.Fatalf("time values wiped on create: %#v", createData)
	}

	updateData := map[string]any{
		"joined_at":  &joined,
		"expires_at": expires,
	}
	if err := NormalizeMemberUpdate(context.Background(), updateData); err != nil {
		t.Fatalf("NormalizeMemberUpdate: %v", err)
	}
	if updateData["joined_at"] != joined || updateData["expires_at"] != expires {
		t.Fatalf("time values wiped on update: %#v", updateData)
	}

	zeroUpdate := map[string]any{"joined_at": time.Time{}, "expires_at": (*time.Time)(nil)}
	if err := NormalizeMemberUpdate(context.Background(), zeroUpdate); err != nil {
		t.Fatalf("NormalizeMemberUpdate zero time: %v", err)
	}
	if zeroUpdate["joined_at"] != nil || zeroUpdate["expires_at"] != nil {
		t.Fatalf("zero/nil times should normalize to nil: %#v", zeroUpdate)
	}
}

func TestCheckMemberDatesRejectsInvertedTimeValues(t *testing.T) {
	joined := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	before := joined.Add(-24 * time.Hour)
	err := CheckMemberDates(context.Background(), map[string]any{
		"joined_at":  joined,
		"expires_at": &before,
	})
	if err == nil || !strings.Contains(err.Error(), "expires_at") {
		t.Fatalf("expected expires_at order error for time.Time inputs, got %v", err)
	}
}
