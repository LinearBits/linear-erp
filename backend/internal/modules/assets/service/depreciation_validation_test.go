package service

import (
	"context"
	"testing"
)

func TestNormalizeDepreciationScheduleCreate(t *testing.T) {
	valid := func() map[string]any {
		return map[string]any{"name": "Server", "asset_id": "a1", "useful_life_months": 36.0}
	}
	tests := []struct {
		name    string
		mutate  func(map[string]any)
		wantErr bool
		check   func(t *testing.T, data map[string]any)
	}{
		{name: "defaults", check: func(t *testing.T, data map[string]any) {
			if data["status"] != "draft" || data["method"] != "straight_line" || data["currency"] != nil ||
				data["useful_life_months"] != int64(36) {
				t.Fatalf("defaults = %v", data)
			}
		}},
		{name: "declining balance", mutate: func(d map[string]any) { d["method"] = "Declining_Balance" }},
		{name: "missing asset", mutate: func(d map[string]any) { delete(d, "asset_id") }, wantErr: true},
		{name: "missing useful life", mutate: func(d map[string]any) { delete(d, "useful_life_months") }, wantErr: true},
		{name: "zero useful life", mutate: func(d map[string]any) { d["useful_life_months"] = 0 }, wantErr: true},
		{name: "fractional useful life", mutate: func(d map[string]any) { d["useful_life_months"] = 1.5 }, wantErr: true},
		{name: "negative salvage", mutate: func(d map[string]any) { d["salvage_value"] = -1.0 }, wantErr: true},
		{name: "unknown method", mutate: func(d map[string]any) { d["method"] = "units_of_production" }, wantErr: true},
		{name: "created active", mutate: func(d map[string]any) { d["status"] = "active" }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := valid()
			if tt.mutate != nil {
				tt.mutate(data)
			}
			err := NormalizeDepreciationScheduleCreate(context.Background(), data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && tt.check != nil {
				tt.check(t, data)
			}
		})
	}
}

func TestNormalizeDepreciationScheduleUpdate(t *testing.T) {
	tests := []struct {
		name    string
		data    map[string]any
		wantErr bool
	}{
		{name: "partial update", data: map[string]any{"salvage_value": "25.5"}},
		{name: "clearing the asset", data: map[string]any{"asset_id": " "}, wantErr: true},
		{name: "nulling the useful life", data: map[string]any{"useful_life_months": nil}, wantErr: true},
		{name: "invalid status", data: map[string]any{"status": "closed"}, wantErr: true},
		{name: "invalid start date", data: map[string]any{"start_date": "not-a-date"}, wantErr: true},
		{name: "valid start date normalized", data: map[string]any{"start_date": "2026-03-15T10:00:00Z"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NormalizeDepreciationScheduleUpdate(context.Background(), tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
