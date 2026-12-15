package service

import (
	"slices"
	"testing"

	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestNormalizeScore(t *testing.T) {
	cases := []struct {
		raw     any
		want    any
		wantErr bool
	}{
		{nil, nil, false},
		{"", nil, false},
		{1, 1.0, false},
		{"4.555", 4.56, false},
		{5, 5.0, false},
		{0.99, nil, true},
		{5.01, nil, true},
		{-3, nil, true},
		{"excellent", nil, true},
	}
	for _, tc := range cases {
		data := map[string]any{"overall_score": tc.raw}
		err := normalizeScore(data)
		if (err != nil) != tc.wantErr {
			t.Errorf("score %#v: err = %v, wantErr %v", tc.raw, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && data["overall_score"] != tc.want {
			t.Errorf("score %#v: got %#v, want %#v", tc.raw, data["overall_score"], tc.want)
		}
	}
}

func TestNormalizeReviewFields(t *testing.T) {
	valid := func() map[string]any {
		return map[string]any{
			"employee_id": "e1", "reviewer_id": "e2",
			"review_period_start": "2026-01-01", "review_period_end": "2026-03-31T00:00:00Z",
		}
	}
	data := valid()
	if err := normalizeReviewFields(data, nil); err != nil {
		t.Fatal(err)
	}
	if data["review_period_end"] != "2026-03-31" || data["name"] != "Review 2026-01-01 to 2026-03-31" {
		t.Fatalf("normalized: %#v", data)
	}

	bad := map[string]func(map[string]any){
		"self review":      func(d map[string]any) { d["reviewer_id"] = "e1" },
		"reversed period":  func(d map[string]any) { d["review_period_end"] = "2025-12-31" },
		"missing start":    func(d map[string]any) { delete(d, "review_period_start") },
		"bad review date":  func(d map[string]any) { d["review_date"] = "yesterday" },
		"missing employee": func(d map[string]any) { d["employee_id"] = " " },
	}
	for name, mutate := range bad {
		d := valid()
		mutate(d)
		if err := normalizeReviewFields(d, nil); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}

	stored := map[string]any{"employee_id": "e1", "reviewer_id": "e2", "review_period_start": "2026-01-01", "review_period_end": "2026-03-31"}
	if err := normalizeReviewFields(map[string]any{"reviewer_id": "e1"}, stored); err == nil {
		t.Error("update making the reviewee the reviewer must fail")
	}
	if err := normalizeReviewFields(map[string]any{"review_period_end": "2025-01-01"}, stored); err == nil {
		t.Error("update reversing the period must fail")
	}
	patch := map[string]any{"overall_score": 3}
	if err := normalizeReviewFields(patch, stored); err != nil || patch["name"] != nil {
		t.Errorf("partial update: %#v %v", patch, err)
	}
}

func TestGoalTransitions(t *testing.T) {
	cases := []struct {
		from, to string
		ok       bool
	}{
		{"draft", "active", true},
		{"draft", "cancelled", true},
		{"active", "completed", true},
		{"active", "cancelled", true},
		{"draft", "completed", false},
		{"completed", "active", false},
		{"cancelled", "draft", false},
	}
	for _, tc := range cases {
		if got := slices.Contains(performancetypes.GoalTransitions, pluginkit.StatusTransition{From: tc.from, To: tc.to}); got != tc.ok {
			t.Errorf("%s -> %s = %v, want %v", tc.from, tc.to, got, tc.ok)
		}
	}
}
