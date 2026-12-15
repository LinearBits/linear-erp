package service

import (
	"context"
	"testing"
)

func TestNormalizePayrollTaxBracket(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name    string
		update  bool
		data    map[string]any
		wantErr bool
		check   func(t *testing.T, data map[string]any)
	}{
		{name: "valid band", data: map[string]any{"name": "Band 2", "rate": "10", "up_to": "30000"}, check: func(t *testing.T, d map[string]any) {
			if d["rate"] != float64(10) || d["up_to"] != float64(30000) {
				t.Fatalf("not normalized: %#v", d)
			}
		}},
		{name: "zero rate allowed", data: map[string]any{"name": "Tax free", "rate": float64(0), "up_to": float64(15000)}},
		{name: "blank up_to is open top band", data: map[string]any{"name": "Top", "rate": 25, "up_to": ""}, check: func(t *testing.T, d map[string]any) {
			if v, ok := d["up_to"]; !ok || v != nil {
				t.Fatalf("blank up_to must become NULL, got %#v", v)
			}
		}},
		{name: "missing up_to allowed", data: map[string]any{"name": "Top", "rate": 25}},
		{name: "rate 100 allowed", data: map[string]any{"name": "Max", "rate": 100}},
		{name: "missing name", data: map[string]any{"rate": 10}, wantErr: true},
		{name: "missing rate", data: map[string]any{"name": "Band"}, wantErr: true},
		{name: "blank rate", data: map[string]any{"name": "Band", "rate": ""}, wantErr: true},
		{name: "rate above 100", data: map[string]any{"name": "Band", "rate": 101}, wantErr: true},
		{name: "fraction-style negative rate", data: map[string]any{"name": "Band", "rate": -0.1}, wantErr: true},
		{name: "non-numeric rate", data: map[string]any{"name": "Band", "rate": "ten"}, wantErr: true},
		{name: "zero up_to", data: map[string]any{"name": "Band", "rate": 10, "up_to": 0}, wantErr: true},
		{name: "negative up_to", data: map[string]any{"name": "Band", "rate": 10, "up_to": -5}, wantErr: true},
		{name: "fractional sort_order", data: map[string]any{"name": "Band", "rate": 10, "sort_order": 1.5}, wantErr: true},
		{name: "update without rate", update: true, data: map[string]any{"up_to": 50000}},
		{name: "update clears rate", update: true, data: map[string]any{"rate": nil}, wantErr: true},
		{name: "update rate out of range", update: true, data: map[string]any{"rate": 150}, wantErr: true},
		{name: "update blank name", update: true, data: map[string]any{"name": "  "}, wantErr: true},
		{name: "update up_to to open", update: true, data: map[string]any{"up_to": nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.update {
				err = NormalizePayrollTaxBracketUpdate(ctx, tc.data)
			} else {
				err = NormalizePayrollTaxBracketCreate(ctx, tc.data)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v, wantErr=%v", err, tc.wantErr)
			}
			if err == nil && tc.check != nil {
				tc.check(t, tc.data)
			}
		})
	}
}
