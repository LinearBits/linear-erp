package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// Whoever reads a trace must not be able to use the address it names, any more
// than whoever reads the request log.
func TestTraceHidesSecretsInAddresses(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	before := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(before)
		_ = provider.Shutdown(context.Background())
	})

	router := chi.NewRouter()
	router.Use(TracingMiddleware)
	router.Get("/campaign-mail/l/{link}/{token}", func(http.ResponseWriter, *http.Request) {})
	router.Get("/orders/{id}", func(http.ResponseWriter, *http.Request) {})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/campaign-mail/l/link-7/s3cr3tvalue", nil))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders/order-7", nil))

	var seen []string
	for _, span := range spans.GetSpans() {
		seen = append(seen, span.Name)
		for _, attr := range span.Attributes {
			seen = append(seen, string(attr.Key)+"="+attr.Value.String())
		}
	}
	all := strings.Join(seen, "\n")
	if strings.Contains(all, "s3cr3tvalue") || !strings.Contains(all, "http.target=/campaign-mail/l/link-7/[redacted]") || !strings.Contains(all, "http.target=/orders/order-7") {
		t.Fatalf("spans:\n%s", all)
	}
}
