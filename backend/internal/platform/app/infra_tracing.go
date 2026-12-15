package app

import (
	"context"
	"fmt"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func initTracerShutdown(ctx context.Context, cfg platformcfg.Config) (func(context.Context) error, error) {
	shutdown, err := observability.InitTracer(
		ctx,
		cfg.AppName,
		cfg.OTLPEndpoint,
		cfg.AppEnv.IsDevelopment(),
		cfg.TraceSampleRatio,
		string(cfg.AppEnv),
	)
	if err != nil {
		return nil, fmt.Errorf("init tracer: %w", err)
	}
	return shutdown, nil
}
