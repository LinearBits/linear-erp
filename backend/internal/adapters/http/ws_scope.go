package http

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"log/slog"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// WSScopeResolver answers tenant and company access questions for the
// WebSocket handshake. The HTTP handler does not call sqlc itself.
type WSScopeResolver interface {
	TenantExists(ctx context.Context, tenantID string) error
	UserCanAccessTenant(ctx context.Context, userID, tenantID string) (bool, error)
	UserCanAccessCompany(ctx context.Context, userID, companyID, tenantID string) (bool, error)
}

type queryWSScope struct {
	q *dbgen.Queries
}

func newQueryWSScope(q *dbgen.Queries) WSScopeResolver {
	if q == nil {
		return nil
	}
	return queryWSScope{q: q}
}

func (s queryWSScope) TenantExists(ctx context.Context, tenantID string) error {
	var tid pgtype.UUID
	if err := tid.Scan(tenantID); err != nil {
		return err
	}
	_, err := s.q.GetTenantByID(ctx, tid)
	return err
}

func (s queryWSScope) UserCanAccessTenant(ctx context.Context, userID, tenantID string) (bool, error) {
	return s.q.CheckUserTenantAccess(ctx, userID, tenantID)
}

func (s queryWSScope) UserCanAccessCompany(ctx context.Context, userID, companyID, tenantID string) (bool, error) {
	return s.q.CheckUserCompanyAccess(ctx, userID, companyID, tenantID)
}

func ensureWSCompanyAccess(
	ctx context.Context,
	scope WSScopeResolver,
	userID, tenantID, companyID string,
) error {
	if companyID == "" {
		return nil
	}
	if scope == nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "ws.company_access.unavailable",
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String("user_id", userID),
		)
		return tenant.CompanyAccessDeniedError()
	}
	allowed, accessErr := scope.UserCanAccessCompany(ctx, userID, companyID, tenantID)
	if accessErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "ws.company_access.check_failed",
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String("user_id", userID),
			logging.ErrorAttr(accessErr),
		)
		return apperr.Internal("failed to validate company access", accessErr)
	}
	if !allowed {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "ws.company_access.denied",
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String("user_id", userID),
		)
		return tenant.CompanyAccessDeniedError()
	}
	return nil
}

func lookupInjectedTenant(ctx context.Context, scope WSScopeResolver, candidate, userID, role string) string {
	if scope == nil || candidate == "" {
		return ""
	}
	if err := scope.TenantExists(ctx, candidate); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "ws.tenant_scope.lookup_failed",
				slog.String("tenant_id", candidate),
				slog.String("user_id", userID),
				logging.ErrorAttr(err),
			)
		}
		return ""
	}
	if tenant.IsPlatformAdminRole(role) {
		return candidate
	}
	allowed, err := scope.UserCanAccessTenant(ctx, userID, candidate)
	if err != nil || !allowed {
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "ws.tenant_scope.access_check_failed",
				slog.String("tenant_id", candidate),
				slog.String("user_id", userID),
				logging.ErrorAttr(err),
			)
		}
		return ""
	}
	return candidate
}
