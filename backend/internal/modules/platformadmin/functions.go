package platformadmin

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/modules/platformadmin/repository"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	appdb "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// platformOnly wraps a handler with a hard platform-operator gate. The
// platform_admin permission alone is not enough: tenant admins carry a "*"
// wildcard that satisfies any resource.
func platformOnly[T any](fn func(context.Context, T) (any, error)) func(context.Context, T) (any, error) {
	return func(ctx context.Context, req T) (any, error) {
		if !tenant.FromContext(ctx).IsSuperAdmin() {
			return nil, apperr.Forbidden("platform operator access required")
		}
		return fn(ctx, req)
	}
}

// tenantIDParam returns the tenant id of an operator action, refusing a
// missing or malformed one before it reaches the database.
//
// The console sends the action scoped to its target (X-Tenant-ID), and the
// action is audited under that scope: a scope naming another tenant would
// change one workspace and record it against a different one.
func tenantIDParam(ctx context.Context, raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", apperr.Validation("tenant_id is required")
	}
	var parsed pgtype.UUID
	if err := parsed.Scan(id); err != nil {
		return "", apperr.Validation("tenant_id is not a valid id")
	}
	if scoped := tenant.FromContext(ctx).TenantID; scoped != "" && !strings.EqualFold(scoped, id) {
		return "", apperr.Validation("tenant_id does not match the tenant the request is scoped to")
	}
	return id, nil
}

type deleteTenantRequest struct {
	TenantID         string `json:"tenant_id"`
	ConfirmationName string `json:"confirmation_name"`
}

type setTenantActiveRequest struct {
	TenantID string `json:"tenant_id"`
	Active   *bool  `json:"active"`
}

// auditLogsRequest reads audit events newest first. Since bounds the period.
// Before and BeforeID continue after the last row of the previous page (its
// created_at and id), so a period with more events than one page can be read
// to its end instead of being cut at the page size.
type auditLogsRequest struct {
	Limit    int        `json:"limit"`
	Actions  []string   `json:"actions"`
	Since    *time.Time `json:"since"`
	Before   *time.Time `json:"before"`
	BeforeID string     `json:"before_id"`
}

type runJobRequest struct {
	Job string `json:"job"`
}

type accessRowsRequest struct {
	Entity string `json:"entity"`
	Limit  int    `json:"limit"`
}

// activeEmployeeCounts asks HR (hr.accounts) for every tenant's active
// employees. Without HR every tenant counts none.
func activeEmployeeCounts(ctx context.Context, capabilities pluginkit.ServiceRegistry) (map[string]int64, error) {
	if capabilities == nil {
		return nil, nil
	}
	hr, ok, err := pluginkit.ResolveOptional(ctx, capabilities, pluginkit.HRAccountsCapability)
	if err != nil || !ok {
		return nil, err
	}
	return hr.ActiveEmployeeCounts(appdb.WithReadOnly(ctx))
}

// RegisterFunctions registers the platform operator functions. capabilities
// resolves the optional ports the tenant list reads (nil: none).
func RegisterFunctions(registry *functions.Registry, db appdb.Pool, auditWriter audit.Writer, capabilities pluginkit.ServiceRegistry, workspaces *workspacedata.Service) {
	repo := repository.NewRepository(db)

	functions.RegisterTyped(registry, "getPlatformAccessRows",
		platformOnly(func(ctx context.Context, req accessRowsRequest) (any, error) {
			if req.Entity != "Role" && req.Entity != "UserRole" {
				return nil, apperr.Validation("only Role and UserRole access rows can be read")
			}
			if req.Limit < 0 || req.Limit > 500 {
				return nil, apperr.Validation("access query limit must be between 0 and 500")
			}
			limit := req.Limit
			if limit == 0 {
				limit = 200
			}
			scope := tenant.FromContext(ctx)
			return repo.AccessRows(tenant.BypassContext(ctx), scope.TenantID, req.Entity, limit)
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(registry, "getPlatformAuditLogs",
		platformOnly(func(ctx context.Context, req auditLogsRequest) (any, error) {
			if req.Limit < 0 || req.Limit > 500 || len(req.Actions) > 20 {
				return nil, apperr.Validation("audit query limit must be between 0 and 500 with at most 20 actions")
			}
			limit := req.Limit
			if limit == 0 {
				limit = 200
			}
			beforeID := strings.TrimSpace(req.BeforeID)
			if (req.Before == nil) != (beforeID == "") {
				return nil, apperr.Validation("before and before_id are sent together: the created_at and id of the last row of the previous page")
			}
			scope := tenant.FromContext(ctx)
			return repo.AuditLogs(tenant.BypassContext(ctx), scope.TenantID, req.Actions, req.Since, req.Before, beforeID, limit)
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(registry, "getPlatformMetricsSummary",
		platformOnly(func(ctx context.Context, _ struct{}) (any, error) {
			return observability.GatherSummary(), nil
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(registry, "getSystemHealth",
		platformOnly(func(ctx context.Context, _ struct{}) (any, error) {
			health, err := repo.SystemHealth(ctx)
			if err != nil {
				return nil, err
			}
			// A database that cannot answer already shows above; the workers of
			// this process are still worth showing.
			runs, err := jobs.LatestRuns(ctx, db)
			if err != nil {
				logging.InfraEvent(ctx, slog.LevelError, "platformadmin.system_health.job_runs_failed", logging.ErrorAttr(err))
			}
			health["jobs"] = withRecordedRuns(listBackgroundJobs(), runs, time.Now())
			addProbes(ctx, health)
			return health, nil
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	// platformRunJob starts a scheduled job now, for a run that failed or that the
	// server missed. It answers at once; the job's row shows how the run ends.
	functions.RegisterTyped(registry, "platformRunJob",
		platformOnly(func(ctx context.Context, req runJobRequest) (any, error) {
			key := strings.TrimSpace(req.Job)
			if key == "" {
				return nil, apperr.Validation("job is required")
			}
			if !jobs.RunNow(key) {
				return nil, apperr.NotFound("BackgroundJob", key)
			}
			if auditWriter != nil {
				auditWriter.Write(tenant.OrSystem(ctx), "BackgroundJob", key, "job_run_requested", map[string]any{
					"requested_by": tenant.FromContext(ctx).UserID,
				})
			}
			return map[string]any{"success": true, "job": key}, nil
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionAdmin),
	)

	// companies/users force RLS; the operator gate makes the bypass safe.
	functions.RegisterTyped(registry, "getPlatformTenants",
		platformOnly(func(ctx context.Context, _ struct{}) (any, error) {
			ctx = tenant.BypassContext(ctx)
			counts, err := activeEmployeeCounts(ctx, capabilities)
			if err != nil {
				return nil, err
			}
			return repo.TenantSummaries(ctx, counts)
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	// platformSetTenantActive suspends or reactivates a workspace: a suspended
	// tenant's users are refused on their next request; nothing is deleted.
	functions.RegisterTyped(registry, "platformSetTenantActive",
		platformOnly(func(ctx context.Context, req setTenantActiveRequest) (any, error) {
			tenantID, err := tenantIDParam(ctx, req.TenantID)
			if err != nil {
				return nil, err
			}
			if req.Active == nil {
				return nil, apperr.Validation("active is required")
			}
			name, err := repo.SetTenantActive(tenant.BypassContext(ctx), tenantID, *req.Active)
			if err != nil {
				return nil, err
			}
			platformhttp.InvalidateTenantCache(tenantID)
			// Applies on the users' next request, not after the status cache TTL:
			// a reactivated workspace can sign straight back in.
			authcore.ForgetTenantUserStatus(tenantID)
			if !*req.Active {
				authcore.DisconnectTenantWS(tenantID)
			}
			scope := tenant.FromContext(ctx)
			scope.TenantID = tenantID
			auditCtx := tenant.WithScope(ctx, scope)
			authcore.PublishRBACPolicyInvalidation(auditCtx, "")
			if auditWriter != nil {
				action := "tenant_suspended"
				if *req.Active {
					action = "tenant_reactivated"
				}
				auditWriter.Write(auditCtx, "Tenant", tenantID, action, map[string]any{
					"name":       name,
					"changed_by": tenant.FromContext(ctx).UserID,
				})
			}
			return map[string]any{"success": true, "is_active": *req.Active}, nil
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionAdmin),
	)

	// platformDeleteTenant soft-deletes a workspace: its users are refused on
	// their next request. Its owner, or an operator, can bring it back; what
	// happens to its data after that time is in deleted_workspaces.go.
	functions.RegisterTyped(registry, "platformDeleteTenant",
		platformOnly(func(ctx context.Context, req deleteTenantRequest) (any, error) {
			tenantID, err := tenantIDParam(ctx, req.TenantID)
			if err != nil {
				return nil, err
			}
			// The typed name is the operator's confirmation: without one the
			// request is not a confirmed delete, whatever the tenant is called.
			if strings.TrimSpace(req.ConfirmationName) == "" {
				return nil, apperr.Validation("type the tenant's name to confirm the delete")
			}
			_, restoreUntil, err := workspaces.Delete(tenant.BypassContext(ctx), tenantID, req.ConfirmationName, tenant.FromContext(ctx).UserID)
			if err != nil {
				return nil, err
			}
			workspacedata.ApplyToSessions(ctx, tenantID, true)
			return map[string]any{"success": true, "restore_until": restoreUntil}, nil
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionAdmin),
	)

	registerDeletedWorkspaces(registry, workspaces)
}
