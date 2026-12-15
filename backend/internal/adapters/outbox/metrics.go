package outbox

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Outbox observability metrics. The outbox is the only path by which committed
// domain events reach the bus, and its poller is registered as a critical job
// (jobs.go) — if it stalls, events silently stop flowing. These metrics make a
// growing or stuck backlog, delivery throughput, and dead-letter escalations
// visible to operators. They follow the same promauto pattern used by
// internal/platform/observability/metrics.go.
var (
	// outboxDeliveredTotal counts events successfully delivered (published + marked).
	outboxDeliveredTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "linearbits_outbox_delivered_total",
		Help: "Total outbox events successfully delivered to the event bus.",
	})

	// outboxDeadLetteredTotal counts events escalated to the dead-letter table.
	outboxDeadLetteredTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_outbox_dead_lettered_total",
		Help: "Total outbox events moved to the dead-letter table (poison events).",
	}, []string{"event_type"})

	// outboxBacklogSize is the number of undelivered rows in event_outbox.
	outboxBacklogSize = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_outbox_backlog_size",
		Help: "Current number of undelivered rows in event_outbox.",
	})

	// outboxBacklogOldestSeconds is the age (in seconds) of the oldest undelivered row.
	outboxBacklogOldestSeconds = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_outbox_backlog_oldest_seconds",
		Help: "Age in seconds of the oldest undelivered event_outbox row (0 when empty).",
	})

	// outboxDeadLetterSize is the number of rows currently in event_outbox_dead.
	outboxDeadLetterSize = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_outbox_dead_letter_size",
		Help: "Current number of rows in the dead-letter table (event_outbox_dead).",
	})
)

// recordDelivered increments the delivered-events counter.
func recordDelivered() {
	outboxDeliveredTotal.Inc()
}

// recordDeadLettered increments the dead-letter counter for the given event type.
func recordDeadLettered(eventType string) {
	if eventType == "" {
		eventType = "unknown"
	}
	outboxDeadLetteredTotal.WithLabelValues(eventType).Inc()
}

// setBacklogGauges publishes the current backlog depth and oldest-row age.
func setBacklogGauges(count int64, oldestSeconds float64) {
	outboxBacklogSize.Set(float64(count))
	outboxBacklogOldestSeconds.Set(oldestSeconds)
}

// setDeadLetterSize publishes the current dead-letter row count.
func setDeadLetterSize(count int64) {
	outboxDeadLetterSize.Set(float64(count))
}
