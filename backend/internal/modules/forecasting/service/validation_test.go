package service

import (
	"context"
	"testing"
)

func TestNormalizeForecastModelCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("defaults the forecasting settings", func(t *testing.T) {
		data := map[string]any{"name": " Rice demand ", "product_id": " p1 ", "warehouse_id": ""}
		if err := NormalizeForecastModelCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{
			"name": "Rice demand", "product_id": "p1", "warehouse_id": nil,
			"model_type": ModelExponentialSmoothing, "period": PeriodMonth,
			"history_periods": int64(12), "horizon_periods": int64(3), "smoothing_window": int64(3),
			"smoothing_alpha": 0.3, "smoothing_beta": 0.1, "smoothing_gamma": 0.1,
			"season_length": int64(12), "coverage_percent": int64(80), "status": StatusDraft,
		}
		for k, v := range want {
			if data[k] != v {
				t.Errorf("%s = %#v, want %#v", k, data[k], v)
			}
		}
	})

	t.Run("strips computed fields", func(t *testing.T) {
		data := map[string]any{
			"name": "M", "product_id": "p1", "accuracy": 99.0, "trained_at": "2026-01-01",
			"selected_model_type": ModelCroston, "fit_summary": map[string]any{"method": ModelCroston},
		}
		if err := NormalizeForecastModelCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		for _, computed := range []string{"accuracy", "trained_at", "selected_model_type", "fit_summary"} {
			if _, ok := data[computed]; ok {
				t.Errorf("%s kept", computed)
			}
		}
	})

	t.Run("accepts every method", func(t *testing.T) {
		for _, method := range Methods {
			data := map[string]any{"name": "M", "product_id": "p1", "model_type": method}
			if err := NormalizeForecastModelCreate(ctx, data); err != nil {
				t.Errorf("%s: %v", method, err)
			}
		}
	})

	t.Run("a weekly model's season defaults to a year of weeks", func(t *testing.T) {
		data := map[string]any{"name": "M", "product_id": "p1", "period": "week", "history_periods": 104}
		if err := NormalizeForecastModelCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if data["season_length"] != int64(52) || data["history_periods"] != int64(104) {
			t.Fatalf("season_length = %#v, history_periods = %#v", data["season_length"], data["history_periods"])
		}
	})

	t.Run("accepts valid settings", func(t *testing.T) {
		data := map[string]any{
			"name": "M", "product_id": "p1", "warehouse_id": "w1", "model_type": "Moving_Average",
			"period": "WEEK", "history_periods": 36.0, "horizon_periods": "12", "smoothing_window": 2,
			"smoothing_alpha": "1",
		}
		if err := NormalizeForecastModelCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if data["model_type"] != ModelMovingAverage || data["period"] != PeriodWeek ||
			data["history_periods"] != int64(36) || data["horizon_periods"] != int64(12) ||
			data["smoothing_alpha"] != 1.0 || data["warehouse_id"] != "w1" {
			t.Fatalf("normalized = %#v", data)
		}
	})

	invalid := []struct {
		name  string
		patch map[string]any
	}{
		{"missing name", map[string]any{"name": " "}},
		{"missing product", map[string]any{"product_id": ""}},
		{"unknown model type", map[string]any{"model_type": "time_series"}},
		{"unknown period", map[string]any{"period": "quarter"}},
		{"history too short", map[string]any{"history_periods": 2}},
		{"history too long", map[string]any{"history_periods": 157}},
		{"fractional history", map[string]any{"history_periods": 12.5}},
		{"no horizon", map[string]any{"horizon_periods": 0}},
		{"horizon too long", map[string]any{"horizon_periods": 13}},
		{"window too short", map[string]any{"smoothing_window": 1}},
		{"window too long", map[string]any{"smoothing_window": 13}},
		{"zero alpha", map[string]any{"smoothing_alpha": 0}},
		{"alpha above one", map[string]any{"smoothing_alpha": 1.01}},
		{"alpha not a number", map[string]any{"smoothing_alpha": "abc"}},
		{"zero beta", map[string]any{"smoothing_beta": 0}},
		{"gamma above one", map[string]any{"smoothing_gamma": 1.5}},
		{"season of one period", map[string]any{"season_length": 1}},
		{"season longer than a year of weeks", map[string]any{"season_length": 53}},
		{"coverage below half", map[string]any{"coverage_percent": 49}},
		{"certain coverage", map[string]any{"coverage_percent": 100}},
		{"training status", map[string]any{"status": "training"}},
		{"created trained", map[string]any{"status": "trained"}},
		{"created published", map[string]any{"status": "published"}},
	}
	for _, tc := range invalid {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			data := map[string]any{"name": "M", "product_id": "p1"}
			for k, v := range tc.patch {
				data[k] = v
			}
			if err := NormalizeForecastModelCreate(ctx, data); err == nil {
				t.Fatalf("expected an error for %#v", tc.patch)
			}
		})
	}
}

func TestNormalizeForecastModelUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"horizon_periods": "6", "accuracy": 88.5}
	if err := NormalizeForecastModelUpdate(ctx, data); err != nil {
		t.Fatal(err)
	}
	if data["horizon_periods"] != int64(6) {
		t.Fatalf("horizon_periods = %#v", data["horizon_periods"])
	}
	for _, field := range []string{
		"accuracy", "status", "model_type", "period", "name", "product_id", "smoothing_alpha",
		"smoothing_beta", "smoothing_gamma", "season_length", "coverage_percent",
	} {
		if _, ok := data[field]; ok {
			t.Errorf("%s injected into a sparse patch", field)
		}
	}

	for _, patch := range []map[string]any{
		{"product_id": ""},
		{"model_type": nil},
		{"smoothing_window": nil},
		{"period": "day"},
	} {
		if err := NormalizeForecastModelUpdate(ctx, patch); err == nil {
			t.Errorf("expected %#v to be rejected", patch)
		}
	}
}
