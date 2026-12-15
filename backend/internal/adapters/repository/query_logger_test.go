package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func findEvent(t *testing.T, logs string, event string) map[string]any {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == event {
			return payload
		}
	}
	t.Fatalf("event %q not found in logs: %s", event, logs)
	return nil
}

func resetQueryLoggerTestState() {
	ConfigureSlowQueryThresholds(slowQueryThreshold, slowQueryWarnThreshold)
	ConfigureQueryLogSampling(1)
	atomic.StoreUint64(&queryLogCounter, 0)
}

func setDebugJSONLogger(buf *bytes.Buffer) {
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

func TestTrackQuery_LogsCompletedWithFingerprint(t *testing.T) {
	resetQueryLoggerTestState()
	var buf bytes.Buffer
	setDebugJSONLogger(&buf)
	ConfigureSlowQueryThresholds(100*time.Millisecond, 250*time.Millisecond)
	ConfigureQueryLogSampling(1)

	done := TrackQuery(context.Background(), "List", "Product", time.Now())
	done()

	payload := findEvent(t, buf.String(), "db.query.completed")
	if got := payload["query_fingerprint"]; got != "List:Product" {
		t.Fatalf("expected query fingerprint List:Product, got %v", got)
	}
	if got := payload["operation"]; got != "List" {
		t.Fatalf("expected operation List, got %v", got)
	}
	if got := payload["entity"]; got != "Product" {
		t.Fatalf("expected entity Product, got %v", got)
	}
}

func TestConfigureSlowQueryThresholds_ClampsWarnThresholdToSlow(t *testing.T) {
	resetQueryLoggerTestState()
	var buf bytes.Buffer
	setDebugJSONLogger(&buf)
	ConfigureSlowQueryThresholds(200*time.Millisecond, 10*time.Millisecond)

	start := time.Now().Add(-210 * time.Millisecond)
	TrackQuery(context.Background(), "List", "Product", start)()

	payload := findEvent(t, buf.String(), "db.query.slow")
	if got, _ := payload["severity"].(string); got != "error" {
		t.Fatalf("expected severity=error after threshold clamp, got %q (%v)", got, payload)
	}
}

func TestShouldSampleQueryLog_HonorsSampleEvery(t *testing.T) {
	resetQueryLoggerTestState()
	ConfigureQueryLogSampling(3)
	atomic.StoreUint64(&queryLogCounter, 0)

	if shouldSampleQueryLog() {
		t.Fatal("expected first sample check to skip")
	}
	if shouldSampleQueryLog() {
		t.Fatal("expected second sample check to skip")
	}
	if !shouldSampleQueryLog() {
		t.Fatal("expected third sample check to log")
	}
}

// The entity name is request input on some paths (the entity API passes the
// path segment through to ListForUpdate), so the metric label must not follow
// its spelling.
func TestTrackQuery_MetricLabelIsTheRegisteredEntity(t *testing.T) {
	resetQueryLoggerTestState()
	entityregistry.Register(entityregistry.EntityDefinition{
		Name: "QueryLabelProbe", CanonicalName: "QueryLabelProbe", TableName: "query_label_probes",
	})

	spellings := []string{"QueryLabelProbe", "querylabelprobe", "QUERYLABELPROBE", "query_label_probe", "qUeRy_LaBeL_pRoBe"}
	notEntities := []string{"query_label_probe_x1", "query_label_probe_x2"}
	for _, entity := range append(spellings, notEntities...) {
		TrackQuery(context.Background(), "ListForUpdate", entity, time.Now())()
	}

	entities := gatheredLabelValues(t, "db_entity_query_duration_seconds", "entity")
	queries := gatheredLabelValues(t, "db_queries_total", "query")
	for _, typed := range append(spellings[1:], notEntities...) {
		if entities[typed] {
			t.Errorf("db_entity_query_duration_seconds has a series for the spelling %q", typed)
		}
		if queries["ListForUpdate:"+typed] {
			t.Errorf("db_queries_total has a series for the spelling %q", typed)
		}
	}
	if !entities["QueryLabelProbe"] || !entities["unknown"] {
		t.Errorf("entity labels = %v, want QueryLabelProbe and unknown", entities)
	}
	if !queries["ListForUpdate:QueryLabelProbe"] || !queries["ListForUpdate:unknown"] {
		t.Errorf("query labels = %v, want ListForUpdate:QueryLabelProbe and ListForUpdate:unknown", queries)
	}
}

func gatheredLabelValues(t *testing.T, family, label string) map[string]bool {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]bool{}
	for _, mf := range families {
		if mf.GetName() != family {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, pair := range m.GetLabel() {
				if pair.GetName() == label {
					values[pair.GetValue()] = true
				}
			}
		}
	}
	return values
}
