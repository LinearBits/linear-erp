package service_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/service"
)

func TestNormalizeJobPostingCreate(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		data    map[string]any
		wantErr bool
		verify  func(*testing.T, map[string]any)
	}{
		{
			name: "valid name",
			data: map[string]any{
				"name": "Software Engineer",
			},
			wantErr: false,
			verify: func(t *testing.T, data map[string]any) {
				if data["name"] != "Software Engineer" {
					t.Errorf("expected name to be Software Engineer, got %v", data["name"])
				}
			},
		},
		{
			name: "valid name with whitespace trimming",
			data: map[string]any{
				"name": "  Product Manager  ",
			},
			wantErr: false,
			verify: func(t *testing.T, data map[string]any) {
				if data["name"] != "Product Manager" {
					t.Errorf("expected name to be Product Manager, got %q", data["name"])
				}
			},
		},
		{
			name: "valid employment_type",
			data: map[string]any{
				"name":            "Software Engineer",
				"employment_type": "Full_Time",
			},
			wantErr: false,
			verify: func(t *testing.T, data map[string]any) {
				if data["employment_type"] != "full_time" {
					t.Errorf("expected employment_type full_time, got %v", data["employment_type"])
				}
			},
		},
		{
			name: "invalid employment_type",
			data: map[string]any{
				"name":            "Software Engineer",
				"employment_type": "freelancer",
			},
			wantErr: true,
		},
		{
			name:    "nil data map",
			data:    nil,
			wantErr: true,
		},
		{
			name: "missing name",
			data: map[string]any{
				"description": "Some description",
			},
			wantErr: true,
		},
		{
			name: "empty name",
			data: map[string]any{
				"name": "   ",
			},
			wantErr: true,
		},
		{
			name: "non-string name",
			data: map[string]any{
				"name": 12345,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := service.NormalizeJobPostingCreate(ctx, tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NormalizeJobPostingCreate() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && tt.verify != nil {
				tt.verify(t, tt.data)
			}
		})
	}
}

func TestNormalizeJobPostingUpdate(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		data    map[string]any
		wantErr bool
		verify  func(*testing.T, map[string]any)
	}{
		{
			name: "valid name update",
			data: map[string]any{
				"name": "Staff Engineer",
			},
			wantErr: false,
			verify: func(t *testing.T, data map[string]any) {
				if data["name"] != "Staff Engineer" {
					t.Errorf("expected name to be Staff Engineer, got %v", data["name"])
				}
			},
		},
		{
			name: "valid name update with whitespace trimming",
			data: map[string]any{
				"name": "   Staff Engineer   ",
			},
			wantErr: false,
			verify: func(t *testing.T, data map[string]any) {
				if data["name"] != "Staff Engineer" {
					t.Errorf("expected name to be Staff Engineer, got %v", data["name"])
				}
			},
		},
		{
			name: "no name field is safe",
			data: map[string]any{
				"description": "New description",
			},
			wantErr: false,
			verify: func(t *testing.T, data map[string]any) {
				if data["name"] != nil {
					t.Errorf("expected name to remain absent, got %v", data["name"])
				}
			},
		},
		{
			name:    "nil data map update",
			data:    nil,
			wantErr: true,
		},
		{
			name: "empty name update",
			data: map[string]any{
				"name": " ",
			},
			wantErr: true,
		},
		{
			name: "non-string name update",
			data: map[string]any{
				"name": true,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := service.NormalizeJobPostingUpdate(ctx, tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NormalizeJobPostingUpdate() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && tt.verify != nil {
				tt.verify(t, tt.data)
			}
		})
	}
}

func TestNormalizeJobPostingStatusAndFields(t *testing.T) {
	ctx := context.Background()
	data := map[string]any{"name": "Cashier", "employment_type": "", "salary_min": "", "currency": "egp"}
	if err := service.NormalizeJobPostingCreate(ctx, data); err != nil {
		t.Fatalf("create: %v", err)
	}
	if data["status"] != "draft" || data["employment_type"] != nil || data["salary_min"] != nil || data["currency"] != "EGP" {
		t.Fatalf("unexpected normalization: %v", data)
	}
	for name, bad := range map[string]map[string]any{
		"unknown status":   {"name": "x", "status": "open"},
		"negative salary":  {"name": "x", "salary_max": -1},
		"bad closing date": {"name": "x", "closing_date": "31/12/2026"},
		"temporary type":   {"name": "x", "employment_type": "temporary"},
	} {
		if err := service.NormalizeJobPostingCreate(ctx, bad); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
	patch := map[string]any{"status": "inactive"}
	if err := service.NormalizeJobPostingUpdate(ctx, patch); err != nil || patch["status"] != "inactive" {
		t.Fatalf("closing a posting: %v %v", err, patch)
	}
}

func TestNormalizeJobApplication(t *testing.T) {
	ctx := context.Background()
	valid := func() map[string]any {
		return map[string]any{
			"candidate_name": "  Mona Adel ", "candidate_email": " Mona@Example.com ", "job_posting_id": "post-1",
			"applied_date": "2026-09-01", "resume_url": "https://files.example.com/cv.pdf",
		}
	}
	data := valid()
	if err := service.NormalizeJobApplicationCreate(ctx, data); err != nil {
		t.Fatalf("create: %v", err)
	}
	if data["candidate_name"] != "Mona Adel" || data["candidate_email"] != "mona@example.com" || data["status"] != "applied" {
		t.Fatalf("unexpected normalization: %v", data)
	}
	for name, mutate := range map[string]func(map[string]any){
		"missing posting":  func(d map[string]any) { delete(d, "job_posting_id") },
		"missing name":     func(d map[string]any) { d["candidate_name"] = " " },
		"bad email":        func(d map[string]any) { d["candidate_email"] = "mona at example" },
		"script resume":    func(d map[string]any) { d["resume_url"] = "javascript:alert(1)" },
		"bad applied date": func(d map[string]any) { d["applied_date"] = "yesterday" },
		"unknown status":   func(d map[string]any) { d["status"] = "active" },
		"created hired":    func(d map[string]any) { d["status"] = "hired" },
		"created as offer": func(d map[string]any) { d["status"] = "offer" },
	} {
		d := valid()
		mutate(d)
		if err := service.NormalizeJobApplicationCreate(ctx, d); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
	patch := map[string]any{"status": "Interview"}
	if err := service.NormalizeJobApplicationUpdate(ctx, patch); err != nil || patch["status"] != "interview" {
		t.Fatalf("stage move: %v %v", err, patch)
	}
}
