package service

import (
	"context"
	"testing"
)

func TestNormalizeTimesheetCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid fields", func(t *testing.T) {
		data := map[string]any{
			"name":         "Week 12",
			"period_start": "2026-03-01",
			"period_end":   "2026-03-07",
		}
		if err := NormalizeTimesheetCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "draft" {
			t.Fatalf("expected default status draft, got %v", data["status"])
		}
	})

	t.Run("create as submitted", func(t *testing.T) {
		if err := NormalizeTimesheetCreate(ctx, map[string]any{"name": "Week 12", "status": "submitted"}); err == nil {
			t.Fatal("expected a timesheet created as submitted to fail")
		}
	})

	t.Run("missing name", func(t *testing.T) {
		if err := NormalizeTimesheetCreate(ctx, map[string]any{}); err == nil {
			t.Fatal("expected error for missing name")
		}
	})

	t.Run("period_end before period_start", func(t *testing.T) {
		data := map[string]any{
			"name":         "Bad period",
			"period_start": "2026-03-07",
			"period_end":   "2026-03-01",
		}
		if err := NormalizeTimesheetCreate(ctx, data); err == nil {
			t.Fatal("expected validation error for inverted period")
		}
	})
}

func TestNormalizeTimesheetEntryCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("the employee comes from the timesheet", func(t *testing.T) {
		if err := NormalizeTimesheetEntryCreate(ctx, map[string]any{"timesheet_id": "ts-1", "work_date": "2026-03-01"}); err != nil {
			t.Fatalf("an entry without employee_id was refused: %v", err)
		}
	})

	t.Run("missing work_date", func(t *testing.T) {
		if err := NormalizeTimesheetEntryCreate(ctx, map[string]any{"employee_id": "emp-1"}); err == nil {
			t.Fatal("expected error for missing work_date")
		}
	})

	t.Run("defaults status to active", func(t *testing.T) {
		data := map[string]any{"employee_id": "emp-1", "work_date": "2026-03-01"}
		if err := NormalizeTimesheetEntryCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "active" {
			t.Fatalf("expected default status active, got %v", data["status"])
		}
		if err := NormalizeTimesheetEntryCreate(ctx, map[string]any{"employee_id": "emp-1", "work_date": "2026-03-01", "status": "draft"}); err == nil {
			t.Fatal("an entry status other than active/voided was accepted")
		}
	})

	t.Run("negative hours rejected", func(t *testing.T) {
		data := map[string]any{"employee_id": "emp-1", "work_date": "2026-03-01", "hours": -1.0}
		if err := NormalizeTimesheetEntryCreate(ctx, data); err == nil {
			t.Fatal("expected validation error for negative hours")
		}
	})
}
