package observability

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestExtractTraceContext(t *testing.T) {
	_, err := InitTracer(context.Background(), "test-service", "", true, 1.0, "test")
	if err != nil {
		t.Fatalf("InitTracer failed: %v", err)
	}
	h := http.Header{}
	h.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

	ctxOut := ExtractTraceContext(context.Background(), h)
	spanCtx := trace.SpanContextFromContext(ctxOut)
	if !spanCtx.HasTraceID() {
		t.Fatalf("expected extracted trace id")
	}
	if got := spanCtx.TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("unexpected trace id %q", got)
	}
}

func TestNormalizeOTLPEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		in              string
		signalPath      string
		want            otlpHTTPEndpoint
		wantErrContains string
	}{
		{
			name:       "host and port only",
			in:         "otel-collector:4318",
			signalPath: otlpTracesPath,
			want:       otlpHTTPEndpoint{value: "otel-collector:4318"},
		},
		{
			name:       "full http URL",
			in:         "http://otel-collector.railway.internal:4318",
			signalPath: otlpTracesPath,
			want: otlpHTTPEndpoint{
				value:    "http://otel-collector.railway.internal:4318/v1/traces",
				isURL:    true,
				insecure: true,
			},
		},
		{
			name:       "full https URL with base path",
			in:         "https://otel.example.com:4318/tenant/otlp/",
			signalPath: otlpLogsPath,
			want: otlpHTTPEndpoint{
				value: "https://otel.example.com:4318/tenant/otlp/v1/logs",
				isURL: true,
			},
		},
		{
			name:            "invalid scheme",
			in:              "grpc://otel-collector:4318",
			signalPath:      otlpTracesPath,
			wantErrContains: "scheme must be http or https",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeOTLPEndpoint(tt.in, tt.signalPath)
			if tt.wantErrContains != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.wantErrContains)
				}
				if !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Fatalf("expected error containing %q, got %q", tt.wantErrContains, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("endpoint mismatch: got %#v want %#v", got, tt.want)
			}
		})
	}
}
