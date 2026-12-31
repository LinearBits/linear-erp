package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

// withTelemetry wraps a function handler to log invocation and duration metrics.
func withTelemetry[T any, R any](name string, fn func(ctx context.Context, req T) (R, error)) func(ctx context.Context, req T) (R, error) {
	return func(ctx context.Context, req T) (R, error) {
		start := time.Now()
		result, err := fn(ctx, req)
		duration := time.Since(start)
		if err != nil {
			level := slog.LevelError
			if logging.IsContextCanceled(err) {
				level = slog.LevelInfo
			}
			logging.InfraEvent(ctx, level, "system.function.failed",
				logging.ErrorAttr(err),
				slog.String("module", "system"),
				slog.String("operation", name),
				slog.String("error_kind", string(logging.ClassifyDBError(err))),
				slog.Int64("duration_ms", duration.Milliseconds()),
			)
			return result, err
		}
		logging.InfraEvent(ctx, slog.LevelInfo, "system.function.completed",
			slog.String("module", "system"),
			slog.String("operation", name),
			slog.Int64("duration_ms", duration.Milliseconds()),
		)
		return result, err
	}
}

// RegisterFunctions registers all system-level function handlers into the registry.
func RegisterFunctions(registry *functions.Registry, svc types.Service) {

	functions.RegisterTyped(registry, "publicRegisterCustomer", svc.PublicRegisterCustomer, functions.WithAllowAll())

	registerApprovalDecision(registry, func() crud.Service { return crud.Get(approvalWorkflowEntity) })
	registerMyApprovalRequests(registry, func() crud.Service { return crud.Get(approvalWorkflowEntity) }, func() db.Pool {
		if ds, ok := svc.(*DefaultService); ok {
			return ds.dbPool
		}
		return nil
	})

	// Only knowledge articles (Document) are lockable: whoever may save one
	// (document:edit, the entity route's check) may lock it.
	functions.RegisterTyped(registry, "documentLocking", svc.DocumentLocking, functions.WithPermission("document", plugincaps.ActionEdit))

	functions.RegisterTyped(registry, "provisionNewTenant", withTelemetry("provisionNewTenant", svc.ProvisionTenant), functions.WithPermission("tenant", plugincaps.ActionAdmin))

	// Workspace settings
	functions.RegisterTyped(registry, "getTenantWorkspacePolicies", svc.GetTenantWorkspacePolicies, functions.WithPermission("settings", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "updateTenantWorkspacePolicies", svc.UpdateTenantWorkspacePolicies, functions.WithPermission("settings", plugincaps.ActionConfigure))
	functions.RegisterTyped(registry, "deleteTenantWorkspace", svc.DeleteTenantWorkspace, functions.WithPermission("settings", plugincaps.ActionConfigure))
	functions.RegisterTyped(registry, "getTenantSsoConfig", svc.GetTenantSsoConfig, functions.WithPermission("settings", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "updateTenantSsoConfig", svc.UpdateTenantSsoConfig, functions.WithPermission("settings", plugincaps.ActionConfigure))
	functions.RegisterTyped(registry, "deleteTenantSsoConfig", svc.DeleteTenantSsoConfig, functions.WithPermission("settings", plugincaps.ActionConfigure))
	functions.RegisterTyped(registry, "checkTenantHostAvailability", func(ctx context.Context, req struct {
		Host string `json:"host"`
	}) (any, error) {
		return svc.CheckTenantHostAvailability(ctx, types.CheckTenantHostAvailabilityRequest{Host: req.Host})
	}, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getWorkspaceUsage", svc.GetWorkspaceUsage, functions.WithPermission("accesscontrol", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getPlatformIntegrationStatus", svc.GetPlatformIntegrationStatus, functions.WithPermission("settings", plugincaps.ActionView), functions.WithReadOnly())
}
