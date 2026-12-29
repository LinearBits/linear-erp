package observability

import (
	"math"
	"sort"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// RouteLatencySummary captures aggregate latency and count for one route pattern.
type RouteLatencySummary struct {
	Method   string  `json:"method"`
	Path     string  `json:"path"`
	Count    uint64  `json:"count"`
	AvgMs    float64 `json:"avg_ms"`
	P95Ms    float64 `json:"p95_ms"`
	Errors5x uint64  `json:"errors_5xx"`
}

// MetricsSummary is a JSON snapshot of the ERP Prometheus registry for the
// platform operator console (/admin/erp). It exposes aggregate SLO counters
// and latency estimates without requiring raw /metrics access from browsers.
type MetricsSummary struct {
	CollectedAt time.Time `json:"collected_at"`

	HTTPRequestsTotal   uint64                `json:"http_requests_total"`
	HTTP5xxTotal        uint64                `json:"http_5xx_total"`
	HTTP4xxTotal        uint64                `json:"http_4xx_total"`
	HTTPInFlight        float64               `json:"http_in_flight"`
	HTTPP95Ms           float64               `json:"http_p95_ms"`
	HTTPP99Ms           float64               `json:"http_p99_ms"`
	TopSlowRoutes       []RouteLatencySummary `json:"top_slow_routes"`
	DBQueriesTotal      uint64                `json:"db_queries_total"`
	DBQueryErrorsTotal  uint64                `json:"db_query_errors_total"`
	DBP95Ms             float64               `json:"db_p95_ms"`
	AuditSubmitted      uint64                `json:"audit_submitted"`
	AuditDropped        uint64                `json:"audit_dropped"`
	AuditWritten        uint64                `json:"audit_written"`
	AuditFailed         uint64                `json:"audit_failed"`
	AuditQueueDepth     float64               `json:"audit_queue_depth"`
	AuditQueueCapacity  float64               `json:"audit_queue_capacity"`
	JobFailuresTotal    uint64                `json:"job_failures_total"`
	JobFailuresByName   map[string]uint64     `json:"job_failures_by_name"`
	WorkflowFailures    uint64                `json:"workflow_failures_total"`
	WebhookFailures     uint64                `json:"webhook_failures_total"`
	DomainEventsTotal   uint64                `json:"domain_events_total"`
	WSClients           float64               `json:"ws_clients"`
	EventBackpressure   float64               `json:"event_bus_backpressure"`
	RedisReady          bool                  `json:"redis_ready"`
	SalesTotal          uint64                `json:"business_sales_total"`
	ReturnsTotal        uint64                `json:"business_returns_total"`
	PaymentsTotal       uint64                `json:"business_payments_received_total"`
	Goroutines          float64               `json:"goroutines"`
	ResidentMemoryBytes float64               `json:"resident_memory_bytes"`
}

// GatherSummary snapshots Prometheus metrics registered on the default gatherer.
func GatherSummary() MetricsSummary {
	families, _ := prometheus.DefaultGatherer.Gather()
	return summarizeMetricFamilies(families, time.Now().UTC())
}

type routeAgg struct {
	method string
	path   string
	hist   *dto.Histogram
	count  uint64
	err5xx uint64
}

func summarizeMetricFamilies(families []*dto.MetricFamily, now time.Time) MetricsSummary {
	out := MetricsSummary{
		CollectedAt:       now,
		TopSlowRoutes:     []RouteLatencySummary{},
		JobFailuresByName: map[string]uint64{},
	}
	routes := map[string]*routeAgg{}
	var httpAllBuckets, dbAllBuckets []*dto.Bucket
	var httpAllCount, dbAllCount uint64

	for _, mf := range families {
		name := mf.GetName()
		for _, m := range mf.GetMetric() {
			switch name {
			case "http_requests_total":
				val := uint64(math.Round(m.GetCounter().GetValue()))
				out.HTTPRequestsTotal += val
				status := labelVal(m, "status")
				if len(status) > 0 && status[0] == '5' {
					out.HTTP5xxTotal += val
					key := labelVal(m, "method") + " " + labelVal(m, "path")
					agg := getRouteAgg(routes, key, labelVal(m, "method"), labelVal(m, "path"))
					agg.err5xx += val
				} else if len(status) > 0 && status[0] == '4' {
					out.HTTP4xxTotal += val
				}
			case "http_request_duration_seconds":
				h := m.GetHistogram()
				if h == nil {
					continue
				}
				key := labelVal(m, "method") + " " + labelVal(m, "path")
				agg := getRouteAgg(routes, key, labelVal(m, "method"), labelVal(m, "path"))
				agg.hist = h
				agg.count = h.GetSampleCount()
				httpAllCount += h.GetSampleCount()
				httpAllBuckets = mergeBuckets(httpAllBuckets, h.GetBucket())
			case "http_requests_in_flight":
				out.HTTPInFlight = m.GetGauge().GetValue()
			case "db_queries_total":
				val := uint64(math.Round(m.GetCounter().GetValue()))
				out.DBQueriesTotal += val
				if status := labelVal(m, "status"); status == "error" || status == "err" {
					out.DBQueryErrorsTotal += val
				}
			case "db_query_duration_seconds":
				if h := m.GetHistogram(); h != nil {
					dbAllCount += h.GetSampleCount()
					dbAllBuckets = mergeBuckets(dbAllBuckets, h.GetBucket())
				}
			case "linearbits_audit_events_total":
				val := uint64(math.Round(m.GetCounter().GetValue()))
				switch labelVal(m, "outcome") {
				case "submitted":
					out.AuditSubmitted += val
				case "dropped":
					out.AuditDropped += val
				case "written":
					out.AuditWritten += val
				case "failed":
					out.AuditFailed += val
				}
			case "linearbits_audit_queue_depth":
				out.AuditQueueDepth = m.GetGauge().GetValue()
			case "linearbits_audit_queue_capacity":
				out.AuditQueueCapacity = m.GetGauge().GetValue()
			case "background_job_failures_total":
				val := uint64(math.Round(m.GetCounter().GetValue()))
				out.JobFailuresTotal += val
				if job := labelVal(m, "job"); job != "" && val > 0 {
					out.JobFailuresByName[job] += val
				}
			case "linearbits_workflow_run_failures_total":
				out.WorkflowFailures += uint64(math.Round(m.GetCounter().GetValue()))
			case "linearbits_webhook_delivery_failures_total":
				out.WebhookFailures += uint64(math.Round(m.GetCounter().GetValue()))
			case "domain_events_total":
				out.DomainEventsTotal += uint64(math.Round(m.GetCounter().GetValue()))
			case "linearbits_ws_clients_total":
				out.WSClients = m.GetGauge().GetValue()
			case "linearbits_event_bus_backpressure":
				out.EventBackpressure = m.GetGauge().GetValue()
			case "linearbits_readyz_redis_status":
				out.RedisReady = m.GetGauge().GetValue() >= 1
			case "linearbits_business_sales_total":
				out.SalesTotal += uint64(math.Round(m.GetCounter().GetValue()))
			case "linearbits_business_returns_total":
				out.ReturnsTotal += uint64(math.Round(m.GetCounter().GetValue()))
			case "linearbits_business_payments_received_total":
				out.PaymentsTotal += uint64(math.Round(m.GetCounter().GetValue()))
			case "go_goroutines":
				out.Goroutines = m.GetGauge().GetValue()
			case "process_resident_memory_bytes":
				out.ResidentMemoryBytes = m.GetGauge().GetValue()
			}
		}
	}

	out.HTTPP95Ms = histogramQuantileMs(httpAllBuckets, httpAllCount, 0.95)
	out.HTTPP99Ms = histogramQuantileMs(httpAllBuckets, httpAllCount, 0.99)
	out.DBP95Ms = histogramQuantileMs(dbAllBuckets, dbAllCount, 0.95)

	list := make([]RouteLatencySummary, 0, len(routes))
	for _, r := range routes {
		if r.hist == nil || r.hist.GetSampleCount() == 0 {
			continue
		}
		avg := (r.hist.GetSampleSum() / float64(r.hist.GetSampleCount())) * 1000
		p95 := histogramQuantileMs(r.hist.GetBucket(), r.hist.GetSampleCount(), 0.95)
		list = append(list, RouteLatencySummary{
			Method:   r.method,
			Path:     r.path,
			Count:    r.hist.GetSampleCount(),
			AvgMs:    round2(avg),
			P95Ms:    round2(p95),
			Errors5x: r.err5xx,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].P95Ms != list[j].P95Ms {
			return list[i].P95Ms > list[j].P95Ms
		}
		return list[i].Count > list[j].Count
	})
	if len(list) > 10 {
		list = list[:10]
	}
	out.TopSlowRoutes = list
	return out
}

func getRouteAgg(m map[string]*routeAgg, key, method, path string) *routeAgg {
	agg, ok := m[key]
	if !ok {
		agg = &routeAgg{method: method, path: path}
		m[key] = agg
	}
	return agg
}

func labelVal(m *dto.Metric, name string) string {
	for _, lp := range m.GetLabel() {
		if lp.GetName() == name {
			return lp.GetValue()
		}
	}
	return ""
}

func mergeBuckets(dst, src []*dto.Bucket) []*dto.Bucket {
	if len(src) == 0 {
		return dst
	}
	byBound := make(map[float64]uint64, len(dst)+len(src))
	for _, b := range dst {
		byBound[b.GetUpperBound()] += b.GetCumulativeCount()
	}
	for _, b := range src {
		byBound[b.GetUpperBound()] += b.GetCumulativeCount()
	}
	bounds := make([]float64, 0, len(byBound))
	for ub := range byBound {
		bounds = append(bounds, ub)
	}
	sort.Float64s(bounds)
	out := make([]*dto.Bucket, 0, len(bounds))
	for _, ub := range bounds {
		cnt := byBound[ub]
		bound := ub
		out = append(out, &dto.Bucket{UpperBound: &bound, CumulativeCount: &cnt})
	}
	return out
}

func histogramQuantileMs(buckets []*dto.Bucket, total uint64, q float64) float64 {
	if total == 0 || len(buckets) == 0 {
		return 0
	}
	target := q * float64(total)
	var prevBound float64
	var prevCount uint64
	for _, b := range buckets {
		cnt := b.GetCumulativeCount()
		bound := b.GetUpperBound()
		if float64(cnt) >= target {
			if math.IsInf(bound, 1) {
				return round2(prevBound * 1000)
			}
			span := float64(cnt - prevCount)
			if span <= 0 {
				return round2(bound * 1000)
			}
			frac := (target - float64(prevCount)) / span
			return round2((prevBound + (bound-prevBound)*frac) * 1000)
		}
		prevBound = bound
		prevCount = cnt
	}
	return round2(prevBound * 1000)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
