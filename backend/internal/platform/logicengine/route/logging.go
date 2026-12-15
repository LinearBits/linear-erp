package route

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logRouteOutcome(ctx context.Context, logicKey, entityType string, usedLogic, fallbackUsed bool, evalErr string, start time.Time) {
	scope := tenant.FromContext(ctx)
	level := slog.LevelDebug
	if evalErr != "" {
		level = slog.LevelWarn
	}
	logging.InfraEvent(ctx, level, "logicengine.approval_route.evaluated",
		slog.String("module", "logicengine"),
		slog.String("operation", "route_evaluated"),
		slog.String("logic_key", logicKey),
		slog.String("entity_type", entityType),
		slog.String("tenant_id", scope.TenantID),
		slog.String("company_id", scope.CompanyID),
		slog.Bool("used_logic", usedLogic),
		slog.Bool("fallback_used", fallbackUsed),
		slog.String("error", evalErr),
		slog.Duration("latency", time.Since(start)),
	)
}

func logUncoercible(ctx context.Context, field string, v any) {
	scope := tenant.FromContext(ctx)
	logging.InfraEvent(ctx, slog.LevelWarn, "logicengine.approval_route.uncoercible_output",
		slog.String("module", "logicengine"),
		slog.String("operation", "route_uncoercible_output"),
		slog.String("field", field),
		slog.String("value_type", fmt.Sprintf("%T", v)),
		slog.String("tenant_id", scope.TenantID),
		slog.String("company_id", scope.CompanyID),
	)
}
