package service

import (
	"context"
	"testing"
)

func TestNormalizeEventCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects non-draft status on create", func(t *testing.T) {
		data := map[string]any{
			"name":      "Tech Conference 2026",
			"starts_at": "2026-09-10T09:00:00Z",
			"ends_at":   "2026-09-12T17:00:00Z",
			"status":    "ACTIVE",
		}
		err := NormalizeEventCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for active status on create, got nil")
		}
	})

	t.Run("valid draft event", func(t *testing.T) {
		data := map[string]any{
			"name":         "Tech Conference 2026",
			"starts_at":    "2026-09-10T09:00:00Z",
			"ends_at":      " 2026-09-12T17:00:00Z ",
			"event_code":   " TECH26 ",
			"venue":        " Convention Center ",
			"description":  " Annual tech summit ",
			"organizer_id": " org-123 ",
			"capacity":     500,
			"status":       "draft",
		}
		err := NormalizeEventCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["name"] != "Tech Conference 2026" {
			t.Errorf("expected name to be Tech Conference 2026, got %v", data["name"])
		}
		if data["starts_at"] != "2026-09-10T09:00:00Z" {
			t.Errorf("expected starts_at to be normalized/trimmed, got %v", data["starts_at"])
		}
		if data["ends_at"] != "2026-09-12T17:00:00Z" {
			t.Errorf("expected ends_at to be normalized/trimmed, got %v", data["ends_at"])
		}
		if data["event_code"] != "TECH26" {
			t.Errorf("expected event_code to be TECH26, got %v", data["event_code"])
		}
		if data["venue"] != "Convention Center" {
			t.Errorf("expected venue to be Convention Center, got %v", data["venue"])
		}
		if data["description"] != "Annual tech summit" {
			t.Errorf("expected description to be Annual tech summit, got %v", data["description"])
		}
		if data["organizer_id"] != "org-123" {
			t.Errorf("expected organizer_id to be org-123, got %v", data["organizer_id"])
		}
		if data["capacity"] != int64(500) {
			t.Errorf("expected capacity to be 500, got %v", data["capacity"])
		}
		if data["status"] != "draft" {
			t.Errorf("expected status to be draft, got %v", data["status"])
		}
	})

	t.Run("defaults", func(t *testing.T) {
		data := map[string]any{
			"name":      "Simple Event",
			"starts_at": "2026-09-10T09:00:00Z",
		}
		err := NormalizeEventCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "draft" {
			t.Errorf("expected default status to be draft, got %v", data["status"])
		}
	})

	t.Run("missing name", func(t *testing.T) {
		data := map[string]any{
			"starts_at": "2026-09-10T09:00:00Z",
		}
		err := NormalizeEventCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing name, got nil")
		}
	})

	t.Run("missing starts_at", func(t *testing.T) {
		data := map[string]any{
			"name": "Simple Event",
		}
		err := NormalizeEventCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing starts_at, got nil")
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		data := map[string]any{
			"name":      "Simple Event",
			"starts_at": "2026-09-10T09:00:00Z",
			"status":    "unknown",
		}
		err := NormalizeEventCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for invalid status, got nil")
		}
	})

	t.Run("negative capacity", func(t *testing.T) {
		data := map[string]any{
			"name":      "Simple Event",
			"starts_at": "2026-09-10T09:00:00Z",
			"capacity":  -10,
		}
		err := NormalizeEventCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for negative capacity, got nil")
		}
	})

	t.Run("normalize optional empty fields to nil", func(t *testing.T) {
		data := map[string]any{
			"name":         "Simple Event",
			"starts_at":    "2026-09-10T09:00:00Z",
			"ends_at":      "   ",
			"event_code":   " \t ",
			"venue":        " \n ",
			"description":  "  ",
			"organizer_id": " ",
		}
		err := NormalizeEventCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["ends_at"] != nil {
			t.Errorf("expected ends_at to be nil, got %v", data["ends_at"])
		}
		if data["event_code"] != nil {
			t.Errorf("expected event_code to be nil, got %v", data["event_code"])
		}
		if data["venue"] != nil {
			t.Errorf("expected venue to be nil, got %v", data["venue"])
		}
		if data["description"] != nil {
			t.Errorf("expected description to be nil, got %v", data["description"])
		}
		if data["organizer_id"] != nil {
			t.Errorf("expected organizer_id to be nil, got %v", data["organizer_id"])
		}
	})
}

func TestNormalizeEventUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"capacity": 25.0}
	err := NormalizeEventUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["capacity"] != int64(25) {
		t.Fatalf("expected capacity normalized, got %T:%v", data["capacity"], data["capacity"])
	}
	if _, ok := data["starts_at"]; ok {
		t.Fatal("expected starts_at not to be injected")
	}

	fractional := map[string]any{"capacity": 1.5}
	if err := NormalizeEventUpdate(ctx, fractional); err == nil {
		t.Fatal("expected fractional capacity to fail")
	}

	advanced := map[string]any{"status": "Scheduled"}
	if err := NormalizeEventUpdate(ctx, advanced); err != nil {
		t.Fatalf("lifecycle status on the patch: %v", err)
	}
	if advanced["status"] != "scheduled" {
		t.Fatalf("status = %v, want scheduled", advanced["status"])
	}
	if err := NormalizeEventUpdate(ctx, map[string]any{"status": "nope"}); err == nil {
		t.Fatal("expected unknown status to fail")
	}
	if err := NormalizeEventUpdate(ctx, map[string]any{
		"starts_at": "2026-09-12T17:00:00Z",
		"ends_at":   "2026-09-10T09:00:00Z",
	}); err == nil {
		t.Fatal("expected ends_at before starts_at to fail")
	}
	if err := NormalizeEventUpdate(ctx, map[string]any{"starts_at": "next tuesday"}); err == nil {
		t.Fatal("expected unparseable starts_at to fail")
	}
}

func TestNormalizeEventSessionCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid session", func(t *testing.T) {
		data := map[string]any{
			"event_id":     "event-123",
			"starts_at":    "2026-09-10T10:00:00Z",
			"ends_at":      " 2026-09-10T11:00:00Z ",
			"session_code": " SESS01 ",
			"room":         " Room A ",
			"name":         " Opening Keynote ",
			"speaker_id":   " speaker-789 ",
			"capacity":     100,
			"status":       "scheduled",
		}
		err := NormalizeEventSessionCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["event_id"] != "event-123" {
			t.Errorf("expected event_id to be event-123, got %v", data["event_id"])
		}
		if data["starts_at"] != "2026-09-10T10:00:00Z" {
			t.Errorf("expected starts_at to be normalized/trimmed, got %v", data["starts_at"])
		}
		if data["ends_at"] != "2026-09-10T11:00:00Z" {
			t.Errorf("expected ends_at to be normalized/trimmed, got %v", data["ends_at"])
		}
		if data["session_code"] != "SESS01" {
			t.Errorf("expected session_code to be SESS01, got %v", data["session_code"])
		}
		if data["room"] != "Room A" {
			t.Errorf("expected room to be Room A, got %v", data["room"])
		}
		if data["name"] != "Opening Keynote" {
			t.Errorf("expected name to be Opening Keynote, got %v", data["name"])
		}
		if data["speaker_id"] != "speaker-789" {
			t.Errorf("expected speaker_id to be speaker-789, got %v", data["speaker_id"])
		}
		if data["capacity"] != int64(100) {
			t.Errorf("expected capacity to be 100, got %v", data["capacity"])
		}
		if data["status"] != "scheduled" {
			t.Errorf("expected status to be scheduled, got %v", data["status"])
		}
	})

	t.Run("rejects non-scheduled status on create", func(t *testing.T) {
		data := map[string]any{
			"event_id":  "event-123",
			"starts_at": "2026-09-10T10:00:00Z",
			"status":    "COMPLETED",
		}
		if err := NormalizeEventSessionCreate(ctx, data); err == nil {
			t.Fatal("expected non-scheduled status on create to fail")
		}
	})

	t.Run("defaults", func(t *testing.T) {
		data := map[string]any{
			"event_id":  "event-123",
			"starts_at": "2026-09-10T10:00:00Z",
		}
		err := NormalizeEventSessionCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "scheduled" {
			t.Errorf("expected default status to be scheduled, got %v", data["status"])
		}
	})

	t.Run("missing event_id", func(t *testing.T) {
		data := map[string]any{
			"starts_at": "2026-09-10T10:00:00Z",
		}
		err := NormalizeEventSessionCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing event_id, got nil")
		}
	})

	t.Run("missing starts_at", func(t *testing.T) {
		data := map[string]any{
			"event_id": "event-123",
		}
		err := NormalizeEventSessionCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing starts_at, got nil")
		}
	})

	t.Run("negative capacity", func(t *testing.T) {
		data := map[string]any{
			"event_id":  "event-123",
			"starts_at": "2026-09-10T10:00:00Z",
			"capacity":  -5,
		}
		err := NormalizeEventSessionCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for negative capacity, got nil")
		}
	})

	t.Run("normalize optional empty fields to nil", func(t *testing.T) {
		data := map[string]any{
			"event_id":     "event-123",
			"starts_at":    "2026-09-10T10:00:00Z",
			"ends_at":      "   ",
			"session_code": " \t ",
			"room":         " \n ",
			"name":         "  ",
			"speaker_id":   " ",
		}
		err := NormalizeEventSessionCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["ends_at"] != nil {
			t.Errorf("expected ends_at to be nil, got %v", data["ends_at"])
		}
		if data["session_code"] != nil {
			t.Errorf("expected session_code to be nil, got %v", data["session_code"])
		}
		if data["room"] != nil {
			t.Errorf("expected room to be nil, got %v", data["room"])
		}
		if data["name"] != nil {
			t.Errorf("expected name to be nil, got %v", data["name"])
		}
		if data["speaker_id"] != nil {
			t.Errorf("expected speaker_id to be nil, got %v", data["speaker_id"])
		}
	})
}

func TestNormalizeEventSessionUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"capacity": 10.0}
	err := NormalizeEventSessionUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["capacity"] != int64(10) {
		t.Fatalf("expected capacity normalized, got %T:%v", data["capacity"], data["capacity"])
	}
	if _, ok := data["event_id"]; ok {
		t.Fatal("expected event_id not to be injected")
	}
	completed := map[string]any{"status": "Completed"}
	if err := NormalizeEventSessionUpdate(ctx, completed); err != nil {
		t.Fatalf("session status update: %v", err)
	}
	if completed["status"] != "completed" {
		t.Fatalf("status = %v, want completed", completed["status"])
	}
	if err := NormalizeEventSessionUpdate(ctx, map[string]any{"status": "nope"}); err == nil {
		t.Fatal("expected unknown session status to fail")
	}
	if err := NormalizeEventSessionCreate(ctx, map[string]any{
		"event_id":  "event-123",
		"starts_at": "2026-09-10T12:00:00Z",
		"ends_at":   "not-a-time",
	}); err == nil {
		t.Fatal("expected unparseable session ends_at to fail")
	}
}
