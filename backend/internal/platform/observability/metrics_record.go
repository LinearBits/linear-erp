package observability

import (
	"time"
)

func RecordCRUDOp(entity, op, outcome string) {
	if entity == "" {
		entity = "unknown"
	}
	if op == "" {
		op = "unknown"
	}
	if outcome == "" {
		outcome = "unknown"
	}
	crudOpsTotal.WithLabelValues(entity, op, outcome).Inc()
}

// RecordWorkflowExecution increments the workflow execution counter for a terminal status.
func RecordWorkflowExecution(status string) {
	if status == "" {
		status = "unknown"
	}
	workflowExecutionsTotal.WithLabelValues(status).Inc()
	if status == "error" || status == "failed" {
		workflowRunFailures.Inc()
	}
}

// RecordWebhookDeliveryFailure counts one unsuccessful webhook delivery attempt.
func RecordWebhookDeliveryFailure() {
	webhookDeliveryFailures.Inc()
}

// RecordPOSSecurityDenial counts a POS policy denial. reason is a short label such as "ip".
func RecordPOSSecurityDenial(reason string) {
	if reason == "" {
		reason = "unknown"
	}
	posSecurityDenials.WithLabelValues(reason).Inc()
}

// RecordWorkflowNodeDuration records per-node workflow execution latency.
func RecordWorkflowNodeDuration(nodeType string, d time.Duration) {
	if nodeType == "" {
		nodeType = "unknown"
	}
	workflowNodeDuration.WithLabelValues(nodeType).Observe(d.Seconds())
}

// RecordAuditEvent increments the audit worker-pool counter for the given outcome
// ("submitted", "dropped", "written", "failed").
func RecordAuditEvent(outcome string) {
	if outcome == "" {
		outcome = "unknown"
	}
	auditEventsTotal.WithLabelValues(outcome).Inc()
}

// SetAuditQueueStats publishes the current audit queue depth and capacity gauges.
func SetAuditQueueStats(depth, capacity int) {
	auditQueueDepth.Set(float64(depth))
	auditQueueCapacity.Set(float64(capacity))
}

func RecordDBQuery(query string, duration time.Duration, err error) {
	status := "ok"
	if err != nil {
		status = "error"
	}
	dbQueryDuration.WithLabelValues(query).Observe(duration.Seconds())
	dbQueriesTotal.WithLabelValues(query, status).Inc()
}

func RecordSale(_ string)   { businessSaleCount.Inc() }
func RecordReturn(_ string) { businessReturnCount.Inc() }
func RecordStockMovement(_ string, movementType string) {
	if movementType == "" {
		movementType = "unknown"
	}
	businessStockMovementCount.WithLabelValues(movementType).Inc()
}

// RecordPaymentReceived increments payment counters.
func RecordPaymentReceived(_ string) {
	businessPaymentsReceived.Inc()
}

// RecordPosSessionEvent records session opened/closed for POS observability.
func RecordPosSessionEvent(_ string, action string) {
	if action == "" {
		action = "unknown"
	}
	businessPosSessions.WithLabelValues(action).Inc()
}

// RecordEntityQueryDuration records per-entity per-operation query latency.
func RecordEntityQueryDuration(entity, operation string, duration time.Duration) {
	dbEntityQueryDuration.WithLabelValues(entity, operation).Observe(duration.Seconds())
}

// RecordDomainEvent increments the domain_events_total counter for the given event type.
// All event bus publishes should use this single path (replaces former business_events_total
// and linearbits_event_bus_published_total duplicates).
func RecordDomainEvent(eventType string) {
	if eventType == "" {
		eventType = "unknown"
	}
	domainEventsTotal.WithLabelValues(eventType).Inc()
}

// RecordEventHandlerDuration records event bus handler latency by event type and handler kind ("sync"/"async").
func RecordEventHandlerDuration(eventType, handlerKind string, duration time.Duration) {
	if eventType == "" {
		eventType = "unknown"
	}
	if handlerKind == "" {
		handlerKind = "unknown"
	}
	eventHandlerDuration.WithLabelValues(eventType, handlerKind).Observe(duration.Seconds())
}

// RecordEventHandlerTimeout increments the event bus handler timeout counter.
func RecordEventHandlerTimeout(eventType, handlerKind string) {
	if eventType == "" {
		eventType = "unknown"
	}
	if handlerKind == "" {
		handlerKind = "unknown"
	}
	eventHandlerTimeoutsTotal.WithLabelValues(eventType, handlerKind).Inc()
}

// RecordEventHandlerPanic increments the event bus handler panic counter.
func RecordEventHandlerPanic(eventType, handlerKind string) {
	if eventType == "" {
		eventType = "unknown"
	}
	if handlerKind == "" {
		handlerKind = "unknown"
	}
	eventHandlerPanicsTotal.WithLabelValues(eventType, handlerKind).Inc()
}

func RecordHTTPServerError(routePath string) {
	httpServerErrorsByRouteGroup.WithLabelValues(routeGroup(routePath)).Inc()
}

// RecordPluginGate increments the plugin gating decision counter.
// outcome is "allowed" or "denied".
func RecordPluginGate(pluginID, outcome string) {
	if pluginID == "" {
		pluginID = "unknown"
	}
	if outcome == "" {
		outcome = "unknown"
	}
	pluginGateTotal.WithLabelValues(pluginID, outcome).Inc()
}

// RecordEnablementCacheHit increments the enablement cache hit counter.
func RecordEnablementCacheHit() {
	enablementCacheTotal.WithLabelValues("hit").Inc()
}

// RecordEnablementCacheMiss increments the enablement cache miss counter.
func RecordEnablementCacheMiss() {
	enablementCacheTotal.WithLabelValues("miss").Inc()
}

func routeGroup(path string) string {
	switch {
	case path == "/healthz" || path == "/health" || path == "/api/health" ||
		path == "/readyz" || path == "/startupz" || path == "/metrics":
		return "platform"
	case len(path) >= 6 && path[:6] == "/auth/":
		return "auth"
	case len(path) >= 8 && path[:8] == "/api/v1/":
		return "api_v1"
	case len(path) >= 14 && path[:14] == "/api/platform/":
		return "api_platform"
	default:
		return "other"
	}
}
