package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		},
		[]string{"method", "path", "status"},
	)

	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: []float64{0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 1.5, 2.0, 3.0, 5.0, 10.0},
		},
		[]string{"method", "path"},
	)

	httpRequestsInFlight = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "http_requests_in_flight",
			Help: "Current number of HTTP requests being served.",
		},
	)
	httpServerErrorsByRouteGroup = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_server_errors_total",
			Help: "Total number of HTTP 5xx responses by route group.",
		},
		[]string{"route_group"},
	)

	dbQueryDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "db_query_duration_seconds",
			Help:    "Database query duration in seconds.",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5},
		},
		[]string{"query"},
	)

	dbQueriesTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "db_queries_total",
			Help: "Total database queries executed.",
		},
		[]string{"query", "status"},
	)

	businessSaleCount = promauto.NewCounter(prometheus.CounterOpts{
		Name: "linearbits_business_sales_total",
		Help: "Total number of sales processed",
	})

	businessReturnCount = promauto.NewCounter(prometheus.CounterOpts{
		Name: "linearbits_business_returns_total",
		Help: "Total number of returns processed",
	})

	businessStockMovementCount = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_business_stock_movements_total",
		Help: "Total stock movements",
	}, []string{"movement_type"})

	businessPaymentsReceived = promauto.NewCounter(prometheus.CounterOpts{
		Name: "linearbits_business_payments_received_total",
		Help: "Total payments received (from payment.received events)",
	})

	businessPosSessions = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_business_pos_sessions_total",
		Help: "POS cashier session lifecycle events (opened/closed)",
	}, []string{"action"})

	// Background job metrics for alerting on failures.
	backgroundJobFailuresTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "background_job_failures_total",
			Help: "Total number of background job failures (for alerting).",
		},
		[]string{"job"},
	)

	// Function dispatch latency per function name (for performance monitoring).
	functionDispatchDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "linearbits_function_dispatch_duration_seconds",
			Help:    "Function dispatch latency in seconds by function name.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
		},
		[]string{"function"},
	)

	wsClientsGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_ws_clients_total",
		Help: "Current number of connected WebSocket clients.",
	})
	eventBusBackpressureGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_event_bus_backpressure",
		Help: "Synthetic event bus backpressure gauge (0 healthy, >0 pressure).",
	})
	dbEntityQueryDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "db_entity_query_duration_seconds",
		Help:    "Per-entity database query latency in seconds.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5},
	}, []string{"entity", "operation"})

	domainEventsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "domain_events_total",
		Help: "Total domain events published by event type.",
	}, []string{"event_type"})

	eventHandlerDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "linearbits_event_handler_duration_seconds",
		Help:    "Event bus handler execution latency in seconds by event type and handler kind (sync/async).",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
	}, []string{"event_type", "handler_kind"})

	eventHandlerTimeoutsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_event_handler_timeouts_total",
		Help: "Total event bus handler timeouts by event type and handler kind.",
	}, []string{"event_type", "handler_kind"})

	eventHandlerPanicsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_event_handler_panics_total",
		Help: "Total event bus handler panics by event type and handler kind.",
	}, []string{"event_type", "handler_kind"})

	crudOpsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_crud_ops_total",
		Help: "Total generic CRUD service operations by entity, operation, and outcome (ok/error).",
	}, []string{"entity", "op", "outcome"})

	workflowExecutionsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_workflow_executions_total",
		Help: "Total workflow executions by terminal status.",
	}, []string{"status"})

	workflowRunFailures = promauto.NewCounter(prometheus.CounterOpts{
		Name: "linearbits_workflow_run_failures_total",
		Help: "Workflow runs that finished in error.",
	})

	webhookDeliveryFailures = promauto.NewCounter(prometheus.CounterOpts{
		Name: "linearbits_webhook_delivery_failures_total",
		Help: "Webhook delivery attempts that did not succeed.",
	})

	posSecurityDenials = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_pos_security_denials_total",
		Help: "POS security policy denials by reason.",
	}, []string{"reason"})

	workflowNodeDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "linearbits_workflow_node_duration_seconds",
		Help:    "Per-node workflow execution latency in seconds by node type.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
	}, []string{"node_type"})

	auditEventsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_audit_events_total",
		Help: "Audit worker-pool event counts by outcome (submitted/dropped/written/failed).",
	}, []string{"outcome"})

	auditQueueDepth = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_audit_queue_depth",
		Help: "Current depth of the audit worker-pool queue.",
	})

	auditQueueCapacity = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_audit_queue_capacity",
		Help: "Configured capacity of the audit worker-pool queue.",
	})

	readyzRedisStatus = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_readyz_redis_status",
		Help: "Redis readiness probe status (1=ok, 0=degraded or unavailable).",
	})

	// be-no-gate-metrics: plugin gating decision counters.
	pluginGateTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_plugin_gate_total",
		Help: "Total PluginGatingMiddleware decisions by plugin and outcome (allowed/denied).",
	}, []string{"plugin", "outcome"})

	// be-enablement-cache-no-metrics: enablement cache hit/miss counters.
	enablementCacheTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_enablement_cache_total",
		Help: "Enablement cache lookups by outcome (hit/miss).",
	}, []string{"outcome"})
)

// RecordCRUDOp records a generic CRUD service operation outcome.
func init() {
	prometheus.MustRegister(
		httpRequestsTotal,
		httpRequestDuration,
		httpRequestsInFlight,
		httpServerErrorsByRouteGroup,
		dbQueryDuration,
		dbQueriesTotal,
		backgroundJobFailuresTotal,
		functionDispatchDuration,
		wsClientsGauge,
		eventBusBackpressureGauge,
		readyzRedisStatus,
	)
}

// SetReadyzRedisStatus publishes the Redis readiness gauge (1=ok, 0=degraded/unavailable).
func SetReadyzRedisStatus(ok bool) {
	if ok {
		readyzRedisStatus.Set(1)
	} else {
		readyzRedisStatus.Set(0)
	}
}

// SetWebSocketClientCount sets the WebSocket client count gauge (call from WSHub on connect/disconnect).
func SetWebSocketClientCount(n int) {
	wsClientsGauge.Set(float64(n))
}

// RecordFunctionDispatchDuration records the duration of a function dispatch for the given function name.
func RecordFunctionDispatchDuration(functionName string, duration time.Duration) {
	functionDispatchDuration.WithLabelValues(functionName).Observe(duration.Seconds())
}

// RecordBackgroundJobFailure increments the failure counter for the named job (e.g. "backup", "retention", "matview").
// Use in Prometheus alerting rules to alert on job failures.
func RecordBackgroundJobFailure(job string) {
	backgroundJobFailuresTotal.WithLabelValues(job).Inc()
}

func MetricsHandler() http.Handler {
	return promhttp.Handler()
}

func MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		httpRequestsInFlight.Inc()

		defer func() {
			httpRequestsInFlight.Dec()
			duration := time.Since(start).Seconds()

			routePath := ""
			if rc := chi.RouteContext(r.Context()); rc != nil {
				routePath = rc.RoutePattern()
			}
			if routePath == "" {
				routePath = "unmatched"
			}
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}

			method := metricMethod(r.Method)
			httpRequestsTotal.WithLabelValues(method, routePath, strconv.Itoa(status)).Inc()
			httpRequestDuration.WithLabelValues(method, routePath).Observe(duration)
		}()

		next.ServeHTTP(ww, r)
	})
}

// metricMethod is the method label of a request: the method itself for the
// ones the API serves, "other" for the rest. A client may send any token as
// its method, and every new label value is a series kept for the process's life.
func metricMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	}
	return "other"
}
