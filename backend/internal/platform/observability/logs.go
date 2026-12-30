package observability

import (
	"context"
	"log/slog"
	"strings"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
)

func InitOTLPLogHandler(
	ctx context.Context,
	serviceName, otlpEndpoint string,
	isDevelopment bool,
	deploymentEnvironment string,
) (slog.Handler, func(context.Context) error, error) {
	raw := strings.TrimSpace(otlpEndpoint)
	if raw == "" {
		return nil, func(context.Context) error { return nil }, nil
	}

	var normalizedEndpoint otlpHTTPEndpoint
	var err error
	// Accept full signal URLs (e.g. VictoriaLogs .../insert/opentelemetry/v1/logs) verbatim.
	if strings.HasSuffix(strings.TrimRight(raw, "/"), "/"+otlpLogsPath) && strings.Contains(raw, "://") {
		normalizedEndpoint = otlpHTTPEndpoint{
			value:    strings.TrimRight(raw, "/"),
			isURL:    true,
			insecure: strings.HasPrefix(strings.ToLower(raw), "http://"),
		}
	} else {
		normalizedEndpoint, err = normalizeOTLPEndpoint(raw, otlpLogsPath)
		if err != nil {
			return nil, nil, err
		}
	}

	var opts []otlploghttp.Option
	if normalizedEndpoint.isURL {
		opts = append(opts, otlploghttp.WithEndpointURL(normalizedEndpoint.value))
	} else {
		opts = append(opts, otlploghttp.WithEndpoint(normalizedEndpoint.value))
	}
	// Leave headers to the SDK so standard OTEL_EXPORTER_OTLP_HEADERS precedence applies.
	if normalizedEndpoint.insecure || (isDevelopment && !normalizedEndpoint.isURL) {
		opts = append(opts, otlploghttp.WithInsecure())
	}

	exporter, err := otlploghttp.New(ctx, opts...)
	if err != nil {
		return nil, nil, err
	}

	res, err := resource.New(ctx, otelResourceOptions(serviceName, deploymentEnvironment)...)
	if err != nil {
		return nil, nil, err
	}

	provider := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
		sdklog.WithResource(res),
	)

	handler := otelslog.NewHandler(serviceName, otelslog.WithLoggerProvider(provider))
	return handler, provider.Shutdown, nil
}
