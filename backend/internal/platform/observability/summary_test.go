package observability

import (
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"
)

func strPtr(s string) *string    { return &s }
func f64Ptr(v float64) *float64  { return &v }
func u64Ptr(v uint64) *uint64    { return &v }

func TestSummarizeMetricFamilies(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	families := []*dto.MetricFamily{
		{
			Name: strPtr("http_requests_total"),
			Metric: []*dto.Metric{
				{
					Label: []*dto.LabelPair{
						{Name: strPtr("method"), Value: strPtr("GET")},
						{Name: strPtr("path"), Value: strPtr("/api/v1/sales")},
						{Name: strPtr("status"), Value: strPtr("200")},
					},
					Counter: &dto.Counter{Value: f64Ptr(95)},
				},
				{
					Label: []*dto.LabelPair{
						{Name: strPtr("method"), Value: strPtr("GET")},
						{Name: strPtr("path"), Value: strPtr("/api/v1/sales")},
						{Name: strPtr("status"), Value: strPtr("500")},
					},
					Counter: &dto.Counter{Value: f64Ptr(5)},
				},
			},
		},
		{
			Name: strPtr("http_request_duration_seconds"),
			Metric: []*dto.Metric{
				{
					Label: []*dto.LabelPair{
						{Name: strPtr("method"), Value: strPtr("GET")},
						{Name: strPtr("path"), Value: strPtr("/api/v1/sales")},
					},
					Histogram: &dto.Histogram{
						SampleCount: u64Ptr(100),
						SampleSum:   f64Ptr(10.0),
						Bucket: []*dto.Bucket{
							{UpperBound: f64Ptr(0.05), CumulativeCount: u64Ptr(50)},
							{UpperBound: f64Ptr(0.2), CumulativeCount: u64Ptr(90)},
							{UpperBound: f64Ptr(1.0), CumulativeCount: u64Ptr(100)},
						},
					},
				},
			},
		},
		{
			Name: strPtr("background_job_failures_total"),
			Metric: []*dto.Metric{
				{
					Label:   []*dto.LabelPair{{Name: strPtr("job"), Value: strPtr("backup")}},
					Counter: &dto.Counter{Value: f64Ptr(2)},
				},
			},
		},
		{
			Name: strPtr("linearbits_audit_events_total"),
			Metric: []*dto.Metric{
				{
					Label:   []*dto.LabelPair{{Name: strPtr("outcome"), Value: strPtr("dropped")}},
					Counter: &dto.Counter{Value: f64Ptr(3)},
				},
			},
		},
	}

	got := summarizeMetricFamilies(families, now)
	if got.HTTPRequestsTotal != 100 || got.HTTP5xxTotal != 5 {
		t.Fatalf("http totals = %d/%d, want 100/5", got.HTTPRequestsTotal, got.HTTP5xxTotal)
	}
	if got.JobFailuresTotal != 2 || got.JobFailuresByName["backup"] != 2 {
		t.Fatalf("job failures = %d %v, want 2 backup", got.JobFailuresTotal, got.JobFailuresByName)
	}
	if got.AuditDropped != 3 {
		t.Fatalf("audit dropped = %d, want 3", got.AuditDropped)
	}
	if len(got.TopSlowRoutes) != 1 || got.TopSlowRoutes[0].Errors5x != 5 {
		t.Fatalf("top slow routes = %#v", got.TopSlowRoutes)
	}
	if got.HTTPP95Ms <= 200 || got.HTTPP95Ms > 1000 {
		t.Fatalf("p95 = %v ms, want in (200, 1000]", got.HTTPP95Ms)
	}
}
