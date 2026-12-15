package service

import (
	"testing"
	"time"
)

func TestOutlookPeriodsSetPredictionsAgainstDemand(t *testing.T) {
	predictions := []storedPrediction{
		{start: date("2026-09-01"), end: date("2026-09-30"), value: 20, lower: ptr(12), upper: ptr(28)},
		{start: date("2026-10-01"), end: date("2026-10-31"), value: 22, lower: ptr(10), upper: ptr(34)},
		{start: date("2026-11-01"), end: date("2026-11-30"), value: 24},
	}
	daily := map[time.Time]float64{
		date("2026-08-31"): 99, // before the first prediction
		date("2026-09-01"): 10,
		date("2026-09-30"): 15,
		date("2026-10-05"): 6,
		date("2026-10-06"): -9, // returns outweigh the sales so far
	}
	got := outlookPeriods(predictions, daily, PeriodMonth, date("2026-10-06"))
	if len(got) != 3 {
		t.Fatalf("periods = %d", len(got))
	}
	sep, oct, nov := got[0], got[1], got[2]
	if sep.Label != "2026-09" || !sep.Closed || sep.Actual == nil || *sep.Actual != 25 {
		t.Fatalf("September = %+v (actual %v), want closed with 25", sep, derefOr(sep.Actual))
	}
	if oct.Closed || oct.Actual == nil || *oct.Actual != 0 {
		t.Fatalf("October = %+v (actual %v), want open with demand floored at 0", oct, derefOr(oct.Actual))
	}
	if nov.Closed || nov.Actual != nil || nov.Lower != nil || nov.Upper != nil {
		t.Fatalf("November = %+v, want a future period with no actual and no range", nov)
	}
	// The last day of a period is still inside it.
	if last := outlookPeriods(predictions[:1], daily, PeriodMonth, date("2026-09-30")); last[0].Closed {
		t.Fatal("a period is open on its last day")
	}
}

func TestTrack(t *testing.T) {
	closed := func(predicted, actual float64, lower, upper *float64) OutlookPeriod {
		return OutlookPeriod{Predicted: predicted, Actual: &actual, Lower: lower, Upper: upper, Closed: true}
	}
	if Track(nil) != nil || Track([]OutlookPeriod{{Predicted: 5, Actual: ptr(3)}}) != nil {
		t.Fatal("nothing has closed: no tracking")
	}

	// Over by 4, under by 2, exact: errors +4, −2, 0.
	got := Track([]OutlookPeriod{
		closed(14, 10, ptr(8), ptr(20)),
		closed(10, 12, ptr(11), ptr(13)),
		closed(7, 7, nil, nil),
		{Predicted: 50, Actual: ptr(1)}, // still open
	})
	if got == nil || got.Periods != 3 || got.MAE != 2 || got.Bias != 0.6667 || got.WithinRange != 2 {
		t.Fatalf("tracking = %+v", got)
	}
	if got.Signal == nil || *got.Signal != 1 {
		t.Fatalf("signal = %v, want 1 (errors sum to 2 over a mean miss of 2)", derefOr(got.Signal))
	}

	// Every period over-forecast: the signal equals the number of periods.
	drifting := Track([]OutlookPeriod{closed(10, 5, nil, nil), closed(10, 6, nil, nil), closed(10, 4, nil, nil),
		closed(10, 5, nil, nil), closed(10, 5, nil, nil)})
	if drifting.Signal == nil || *drifting.Signal != 5 || *drifting.Signal <= DriftSignal {
		t.Fatalf("signal = %v, want 5 (past the drift threshold)", derefOr(drifting.Signal))
	}

	exact := Track([]OutlookPeriod{closed(5, 5, ptr(4), ptr(6))})
	if exact.Signal != nil || exact.WithinRange != 1 {
		t.Fatalf("exact forecast = %+v, want no signal", exact)
	}
}
