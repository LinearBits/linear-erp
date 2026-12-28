package observability

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/LinearBits/linear-erp/internal/platform/buildinfo"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

var (
	tracer     trace.Tracer
	tracerOnce sync.Once
)

const (
	otlpTracesPath = "v1/traces"
	otlpLogsPath   = "v1/logs"
)

type otlpHTTPEndpoint struct {
	value    string
	isURL    bool
	insecure bool
}

func InitTracer(
	ctx context.Context,
	serviceName, otlpEndpoint string,
	isDevelopment bool,
	sampleRatio float64,
	deploymentEnvironment string,
) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	if strings.TrimSpace(otlpEndpoint) == "" {
		tracer = otel.Tracer(serviceName)
		return func(context.Context) error { return nil }, nil
	}

	normalizedEndpoint, err := normalizeOTLPEndpoint(otlpEndpoint, otlpTracesPath)
	if err != nil {
		return nil, err
	}
	var opts []otlptracehttp.Option
	if normalizedEndpoint.isURL {
		opts = append(opts, otlptracehttp.WithEndpointURL(normalizedEndpoint.value))
	} else {
		opts = append(opts, otlptracehttp.WithEndpoint(normalizedEndpoint.value))
	}
	// Leave headers to the SDK so standard OTEL_EXPORTER_OTLP_HEADERS precedence applies.
	if normalizedEndpoint.insecure || (isDevelopment && !normalizedEndpoint.isURL) {
		opts = append(opts, otlptracehttp.WithInsecure())
	}

	exporter, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, err
	}

	res, err := resource.New(ctx, otelResourceOptions(serviceName, deploymentEnvironment)...)
	if err != nil {
		return nil, err
	}

	var sampler sdktrace.Sampler
	if isDevelopment {
		sampler = sdktrace.AlwaysSample()
	} else {
		if sampleRatio <= 0 {
			sampleRatio = 0.1
		}
		sampler = sdktrace.ParentBased(sdktrace.TraceIDRatioBased(sampleRatio))
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
	)
	otel.SetTracerProvider(tp)
	tracer = tp.Tracer(serviceName)

	samplerDesc := fmt.Sprintf("ratio(%.3f)", sampleRatio)
	if isDevelopment {
		samplerDesc = "always"
	}
	tctx := logging.WithOperation(ctx, "observability", "otel")
	logging.InfraEvent(
		tctx, slog.LevelInfo, "observability.otel.initialized",
		slog.String("endpoint", normalizedEndpoint.value),
		slog.String("sampler", samplerDesc),
	)

	return tp.Shutdown, nil
}

func otelResourceOptions(serviceName, deploymentEnvironment string) []resource.Option {
	attrs := []attribute.KeyValue{semconv.ServiceName(serviceName)}
	if v := buildinfo.CommitSHA(); v != "" {
		attrs = append(attrs, semconv.ServiceVersion(v))
	}
	if env := strings.TrimSpace(deploymentEnvironment); env != "" {
		attrs = append(attrs, semconv.DeploymentEnvironment(env))
	}
	return []resource.Option{
		resource.WithAttributes(attrs...),
		resource.WithProcess(),
		resource.WithHost(),
	}
}

func normalizeOTLPEndpoint(raw, signalPath string) (otlpHTTPEndpoint, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return otlpHTTPEndpoint{}, fmt.Errorf("OTLP endpoint cannot be empty")
	}
	if !strings.Contains(trimmed, "://") {
		return otlpHTTPEndpoint{value: trimmed}, nil
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return otlpHTTPEndpoint{}, fmt.Errorf("parse OTLP endpoint: %w", err)
	}
	if strings.TrimSpace(u.Host) == "" {
		return otlpHTTPEndpoint{}, fmt.Errorf("OTLP endpoint missing host: %q", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return otlpHTTPEndpoint{}, fmt.Errorf("OTLP endpoint scheme must be http or https: %q", raw)
	}
	//nolint:gosec // G125: signalPath is an internal OTLP constant path segment.
	endpointURL, err := url.JoinPath(trimmed, signalPath)
	if err != nil {
		return otlpHTTPEndpoint{}, fmt.Errorf("append OTLP signal path: %w", err)
	}
	return otlpHTTPEndpoint{
		value:    endpointURL,
		isURL:    true,
		insecure: u.Scheme == "http",
	}, nil
}

func Tracer() trace.Tracer {
	tracerOnce.Do(func() {
		if tracer == nil {
			tracer = otel.Tracer("linearbits-go-backend")
		}
	})
	return tracer
}

func StartSpan(ctx context.Context, name string) (context.Context, trace.Span) {
	return Tracer().Start(ctx, name)
}

// StartServiceSpan begins a business-logic span with a stable service-layer name.
func StartServiceSpan(ctx context.Context, name string) (context.Context, trace.Span) {
	return StartSpan(ctx, name)
}

// RecordSpanError marks a span as failed when err is non-nil.
func RecordSpanError(span trace.Span, err error) {
	if span == nil || err == nil {
		return
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}

func ExtractTraceContext(ctx context.Context, headers http.Header) context.Context {
	return otel.GetTextMapPropagator().Extract(ctx, propagation.HeaderCarrier(headers))
}

func StartHTTPSpan(ctx context.Context, name string, r *http.Request) (context.Context, trace.Span) {
	ctx2, span := Tracer().Start(ctx, name)
	route := r.URL.Path
	if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
		route = rc.RoutePattern()
	}
	span.SetAttributes(
		attribute.String("http.method", r.Method),
		attribute.String("http.route", route),
		attribute.String("http.target", r.URL.Path),
	)
	return ctx2, span
}

func EndHTTPSpan(span trace.Span, status int, startedAt time.Time) {
	if status == 0 {
		status = http.StatusOK
	}
	span.SetAttributes(
		attribute.Int("http.status_code", status),
		attribute.Int64("http.duration_ms", time.Since(startedAt).Milliseconds()),
	)
	if status >= 500 {
		span.SetStatus(codes.Error, http.StatusText(status))
	}
	span.End()
}
