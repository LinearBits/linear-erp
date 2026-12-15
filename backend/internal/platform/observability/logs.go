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
	if strings.TrimSpace(otlpEndpoint) == "" {
		return nil, func(context.Context) error { return nil }, nil
	}

	normalizedEndpoint, err := normalizeOTLPEndpoint(otlpEndpoint, otlpLogsPath)
	if err != nil {
		return nil, nil, err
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
