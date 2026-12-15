package scripting

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

func observeScriptOutcome(label string, start time.Time) {
	scriptExecutionsTotal.WithLabelValues(label).Inc()
	scriptExecutionDuration.Observe(time.Since(start).Seconds())
}

// Observability for the untrusted-code execution path. These are registered on
// the default Prometheus registry (same pattern as internal/platform/observability)
// via promauto so every JSExecutor.Run caller is covered centrally rather than
// relying on each call site to log.
var (
	// scriptExecutionsTotal counts script executions keyed by outcome:
	// success / timeout / memory / stackoverflow / panic / error.
	scriptExecutionsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "scripting_executions_total",
		Help: "Total sandboxed JS executions by outcome.",
	}, []string{"outcome"})

	// scriptExecutionDuration is the wall-clock duration of a script execution.
	scriptExecutionDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "scripting_execution_duration_seconds",
		Help:    "Sandboxed JS execution duration in seconds.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0, 10.0},
	})

	// scriptExecutionsWedged counts executions where RunString never returned
	// after interruption — the caller was unblocked via runCtx.Done() but the
	// underlying goroutine and VM are leaked (goroutines cannot be force-killed
	// in Go). A persistently non-zero rate indicates scripts wedged inside a
	// native (Go) binding, which interrupts cannot reach.
	scriptExecutionsWedged = promauto.NewCounter(prometheus.CounterOpts{
		Name: "scripting_executions_wedged_total",
		Help: "Sandboxed JS executions that leaked a goroutine because RunString never returned after interrupt.",
	})
)
