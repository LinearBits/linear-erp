package session

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"go.opentelemetry.io/otel/codes"
)

// RevokeAllUserCredentials invalidates refresh tokens and the user's
// access-token epoch so outstanding JWTs cannot keep working after a password
// change, reset, deactivation, or delete.
func (s *Service) RevokeAllUserCredentials(ctx context.Context, userID string) error {
	if err := s.refreshStore.RevokeUser(ctx, userID); err != nil {
		return apperr.Internal("revoke refresh tokens", err)
	}
	if err := s.jwtMgr.RevokeUserTokens(ctx, userID); err != nil {
		return apperr.Internal("revoke access tokens", err)
	}
	return nil
}

// trackedSessionRowID is the user_sessions row of a sign-in.
func trackedSessionRowID(sessionID string) string {
	return "sess-" + sessionID
}

// LogoutWithRefreshToken ends the session identified by an HttpOnly refresh cookie
// (or body refresh_token) without requiring a valid access JWT.
func (s *Service) LogoutWithRefreshToken(ctx context.Context, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil
	}
	rec, err := s.refreshStore.Get(ctx, refreshToken)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.logout.refresh_token_lookup_failed",
			slog.String(logging.FieldFailureLocation, "auth.session.LogoutWithRefreshToken"),
			logging.ErrorAttr(err),
		)
		return nil
	}
	if rec == nil || strings.TrimSpace(rec.UserID) == "" {
		return nil
	}
	if tenant.FromContext(ctx).TenantID == "" && rec.TenantID != "" {
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: rec.TenantID, UserID: rec.UserID})
	}
	return s.Logout(ctx, rec.UserID, rec.FamilyID, "")
}

// Logout ends one sign-in of the user: the refresh-token family sessionID,
// the access tokens issued in it and its tracked session row. The user's
// other devices stay signed in. A token without a session id (issued before
// sessions were tracked) names its sign-in through refreshToken.
func (s *Service) Logout(ctx context.Context, userID, sessionID, refreshToken string) (err error) {
	ctx, span := observability.StartSpan(ctx, "auth.Logout")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	ctx = logging.WithOperation(ctx, "auth", "Logout")
	if userID == "" {
		return apperr.Validation("user_id is required for logout")
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" && strings.TrimSpace(refreshToken) != "" {
		rec, getErr := s.refreshStore.Get(ctx, refreshToken)
		if getErr != nil {
			return s.logInfraError(ctx, "find.Session", getErr)
		}
		if rec != nil && rec.UserID == userID {
			sessionID = rec.FamilyID
		}
	}
	if sessionID != "" {
		if err := s.revokeSession(ctx, sessionID); err != nil {
			return s.logInfraError(ctx, "revoke.Session", err)
		}
	}

	user, userLookupErr := s.userRepo.FindByIDForAuth(ctx, userID)
	if userLookupErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.logout.user_lookup_failed",
			slog.String("user_id", userID),
			logging.ErrorAttr(userLookupErr),
		)
	} else if user != nil {
		s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "logout", nil)
	}

	scope := tenant.FromContext(ctx)
	var closed []string
	companyID := scope.CompanyID
	// Platform and pre-workspace accounts have no tenant-scoped tracking rows.
	if scope.TenantID != "" && sessionID != "" {
		if closedCompany, ok := s.endTrackedSession(ctx, sessionID, "logged_out"); ok {
			closed = []string{trackedSessionRowID(sessionID)}
			if closedCompany != "" {
				companyID = closedCompany
			}
		}
	}
	s.publishLogoutEvents(ctx, scope.TenantID, companyID, userID, closed)
	return nil
}

// revokeSession ends the sign-in sessionID: its refresh tokens and the access
// tokens issued in it.
func (s *Service) revokeSession(ctx context.Context, sessionID string) error {
	if err := s.refreshStore.RevokeFamily(ctx, sessionID); err != nil {
		return err
	}
	if revoker, ok := s.jwtMgr.(interface {
		RevokeSession(context.Context, string) error
	}); ok {
		return revoker.RevokeSession(ctx, sessionID)
	}
	return nil
}

// endTrackedSession closes the tracked row of sessionID with status. It
// returns the owning company ID and whether an open row was closed.
func (s *Service) endTrackedSession(ctx context.Context, sessionID, status string) (string, bool) {
	now := time.Now().UTC()
	companyID, err := s.updateTrackedSessionAcrossCompanies(ctx, trackedSessionRowID(sessionID), map[string]any{
		"status": status, "is_active": false, "ended_at": now, "logout_date": now, "updated_at": now,
	})
	if err != nil {
		if !apperr.IsNotFound(err) && !errors.Is(err, pgx.ErrNoRows) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "auth.session.end_tracked_failed",
				slog.String("session_id", sessionID),
				logging.ErrorAttr(err),
			)
		}
		return "", false
	}
	return companyID, true
}

// updateTrackedSessionAcrossCompanies updates rowID under the caller's company
// first, and when not found (e.g. switched companies or logout via refresh
// token without company header) resolves the owning company in the tenant.
func (s *Service) updateTrackedSessionAcrossCompanies(
	ctx context.Context,
	rowID string,
	data map[string]any,
) (string, error) {
	if s.crud == nil {
		return "", apperr.NotFound("UserSession", rowID)
	}
	scope := tenant.FromContext(ctx)
	if scope.CompanyID != "" {
		if _, err := s.crud.Update(ctx, "UserSession", rowID, data); err == nil {
			return scope.CompanyID, nil
		} else if !apperr.IsNotFound(err) && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	if scope.TenantID == "" {
		return "", apperr.NotFound("UserSession", rowID)
	}
	if s.directory.HasPool() {
		ownerCompanyID, err := s.directory.FindSessionCompany(ctx, scope.TenantID, rowID)
		if err != nil {
			return "", err
		}
		if ownerCompanyID != "" && ownerCompanyID != scope.CompanyID {
			targetScope := scope
			targetScope.CompanyID = ownerCompanyID
			if _, err := s.crud.Update(tenant.WithScope(ctx, targetScope), "UserSession", rowID, data); err != nil {
				return "", err
			}
			return ownerCompanyID, nil
		}
		return "", apperr.NotFound("UserSession", rowID)
	}
	if s.tenants != nil {
		companies, _, err := s.tenants.ListCompanies(ctx, scope.TenantID, 100, 0)
		if err != nil {
			return "", err
		}
		for _, company := range companies {
			cid, _ := company["id"].(string)
			cid = strings.TrimSpace(cid)
			if cid == "" || cid == scope.CompanyID {
				continue
			}
			targetScope := scope
			targetScope.CompanyID = cid
			if _, updErr := s.crud.Update(tenant.WithScope(ctx, targetScope), "UserSession", rowID, data); updErr == nil {
				return cid, nil
			} else if !apperr.IsNotFound(updErr) && !errors.Is(updErr, pgx.ErrNoRows) {
				return "", updErr
			}
		}
	}
	if scope.CompanyID == "" {
		if _, err := s.crud.Update(ctx, "UserSession", rowID, data); err == nil {
			return "", nil
		} else {
			return "", err
		}
	}
	return "", apperr.NotFound("UserSession", rowID)
}

// touchTrackedSession records activity on the tracked row of the sign-in a
// refresh continues, so a session still in use never reads as stale.
func (s *Service) touchTrackedSession(ctx context.Context, user *authtypes.User, identity *Identity) {
	if s.crud == nil || identity == nil || identity.SessionID == "" || identity.TenantID == "" {
		return
	}
	rowCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID: identity.TenantID, CompanyID: identity.CompanyID, UserID: user.ID, Role: identity.Role,
	})
	now := time.Now().UTC()
	if _, err := s.updateTrackedSessionAcrossCompanies(rowCtx, trackedSessionRowID(identity.SessionID), map[string]any{
		"last_activity": now, "updated_at": now,
	}); err != nil && !apperr.IsNotFound(err) && !errors.Is(err, pgx.ErrNoRows) {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.session.touch_failed",
			slog.String("session_id", identity.SessionID), logging.ErrorAttr(err))
	}
}

func (s *Service) publishLogoutEvents(
	ctx context.Context,
	tenantID, companyID, userID string,
	sessionIDs []string,
) {
	s.events.Publish(ctx, events.AuthLogout, tenantID, companyID, userID, map[string]any{
		"session_count": len(sessionIDs),
	})
	for _, sid := range sessionIDs {
		s.events.SessionClosed(ctx, tenantID, companyID, sid, userID, nil)
	}
}
