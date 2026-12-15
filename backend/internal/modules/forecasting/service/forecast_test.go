package service

import (
	"reflect"
	"testing"
	"time"
)

func ptr(v float64) *float64 { return &v }

func TestForecast(t *testing.T) {
	cases := []struct {
		name     string
		history  []float64
		params   ForecastParams
		value    float64
		accuracy *float64
	}{
		{"moving average of the last window", []float64{10, 20, 30, 40},
			ForecastParams{ModelType: ModelMovingAverage, Window: 3}, 30, ptr(50)},
		{"moving average window longer than history", []float64{4, 8},
			ForecastParams{ModelType: ModelMovingAverage, Window: 5}, 6, ptr(50)},
		{"exponential smoothing level", []float64{10, 20, 30, 40},
			ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: 0.5}, 31.25, ptr(52.08)},
		{"alpha 1 repeats the last period", []float64{3, 9, 6},
			ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: 1}, 6, ptr(41.67)},
		{"constant demand is exact", []float64{5, 5, 5},
			ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: 0.3}, 5, ptr(100)},
		{"one period with demand has no accuracy", []float64{0, 0, 7},
			ForecastParams{ModelType: ModelMovingAverage, Window: 2}, 3.5, nil},
		{"no demand forecasts zero", []float64{0, 0, 0},
			ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: 0.3}, 0, nil},
		{"empty history", nil,
			ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: 0.3}, 0, nil},
		{"accuracy floors at zero", []float64{1, 100, 1},
			ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: 0.3}, 21.79, ptr(0)},
		{"periods without demand are skipped by MAPE", []float64{10, 0, 10},
			ForecastParams{ModelType: ModelMovingAverage, Window: 2}, 5, ptr(50)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Forecast(tc.history, tc.params)
			if got.Value != tc.value {
				t.Fatalf("value = %v, want %v", got.Value, tc.value)
			}
			switch {
			case tc.accuracy == nil && got.Accuracy != nil:
				t.Fatalf("accuracy = %v, want nil", *got.Accuracy)
			case tc.accuracy != nil && (got.Accuracy == nil || *got.Accuracy != *tc.accuracy):
				t.Fatalf("accuracy = %v, want %v", derefOr(got.Accuracy), *tc.accuracy)
			}
		})
	}
}

func date(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestPeriodStartAndLabel(t *testing.T) {
	cases := []struct {
		day, period, start, label string
	}{
		{"2026-09-25", PeriodMonth, "2026-09-01", "2026-09"},
		{"2026-09-01", PeriodMonth, "2026-09-01", "2026-09"},
		{"2026-12-31", PeriodMonth, "2026-12-01", "2026-12"},
		{"2026-09-25", PeriodWeek, "2026-09-21", "2026-W39"}, // Friday
		{"2026-09-27", PeriodWeek, "2026-09-21", "2026-W39"}, // Sunday closes the week
		{"2026-09-21", PeriodWeek, "2026-09-21", "2026-W39"}, // Monday opens it
		{"2026-01-01", PeriodWeek, "2025-12-29", "2026-W01"}, // ISO week of the next year
	}
	for _, tc := range cases {
		start := PeriodStart(date(tc.day), tc.period)
		if got := start.Format("2006-01-02"); got != tc.start {
			t.Errorf("PeriodStart(%s, %s) = %s, want %s", tc.day, tc.period, got, tc.start)
		}
		if got := PeriodLabel(start, tc.period); got != tc.label {
			t.Errorf("PeriodLabel(%s, %s) = %s, want %s", tc.start, tc.period, got, tc.label)
		}
	}
	// Local time keeps the local calendar day.
	late := time.Date(2026, 9, 30, 23, 30, 0, 0, time.FixedZone("UTC+3", 3*3600))
	if got := PeriodStart(late, PeriodMonth).Format("2006-01-02"); got != "2026-09-01" {
		t.Errorf("PeriodStart(local month end) = %s", got)
	}
}

func TestAddPeriods(t *testing.T) {
	if got := AddPeriods(date("2026-01-01"), PeriodMonth, -1).Format("2006-01-02"); got != "2025-12-01" {
		t.Errorf("month back = %s", got)
	}
	if got := AddPeriods(date("2026-11-01"), PeriodMonth, 3).Format("2006-01-02"); got != "2027-02-01" {
		t.Errorf("month forward = %s", got)
	}
	if got := AddPeriods(date("2026-09-21"), PeriodWeek, -2).Format("2006-01-02"); got != "2026-09-07" {
		t.Errorf("week back = %s", got)
	}
}

func TestDemandHistory(t *testing.T) {
	cases := []struct {
		name    string
		daily   map[time.Time]float64
		first   string
		period  string
		periods int
		want    []float64
	}{
		{
			name: "monthly buckets with window edges and net returns",
			daily: map[time.Time]float64{
				date("2026-05-31"): 99, // before the window
				date("2026-06-01"): 10,
				date("2026-06-30"): 5,
				date("2026-07-15"): 2,
				date("2026-07-20"): -5, // returns exceed demand: zero, not negative
				date("2026-08-31"): 4,
				date("2026-09-01"): 99, // current period, not complete
			},
			first: "2026-06-01", period: PeriodMonth, periods: 3,
			want: []float64{15, 0, 4},
		},
		{
			name: "weekly buckets run Monday to Sunday",
			daily: map[time.Time]float64{
				date("2026-09-06"): 99, // Sunday before
				date("2026-09-07"): 1,
				date("2026-09-13"): 2,
				date("2026-09-14"): 3,
				date("2026-09-21"): 99,
			},
			first: "2026-09-07", period: PeriodWeek, periods: 2,
			want: []float64{3, 3},
		},
		{
			name:  "monthly across a year boundary",
			daily: map[time.Time]float64{date("2025-12-31"): 1.5, date("2026-01-01"): 2.25},
			first: "2025-11-01", period: PeriodMonth, periods: 3,
			want: []float64{0, 1.5, 2.25},
		},
		{
			name:  "no movements",
			daily: nil,
			first: "2026-06-01", period: PeriodMonth, periods: 3,
			want: []float64{0, 0, 0},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DemandHistory(tc.daily, date(tc.first), tc.period, tc.periods)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("DemandHistory = %v, want %v", got, tc.want)
			}
		})
	}
}

func derefOr(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}
