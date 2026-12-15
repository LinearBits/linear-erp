package session

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxSessionRevocations = 100

type revokedSessionMutation struct {
	previous map[string]any
	updated  map[string]any
}

// RevokeUserSessions closes an explicit set of sessions atomically and signs
// each of them out: only the chosen sessions end, never the users' others.
// Access-control managers may end anyone's session; everyone may end their own.
func (s *Service) RevokeUserSessions(
	ctx context.Context,
	req types.RevokeUserSessionsRequest,
) (types.AuthActionResponse, error) {
	ids, err := normalizeExplicitIDs(req.SessionIDs, maxSessionRevocations, "session_ids")
	if err != nil {
		return types.AuthActionResponse{}, err
	}
	resolved, accessErr := platformauth.VerifyAccess(ctx, "accesscontrol", platformauth.ActionManage, "", "")
	ownOnly := accessErr != nil
	if ownOnly {
		own, err := tenant.ResolveScope(ctx, "", "")
		if err != nil || strings.TrimSpace(own.UserID) == "" {
			return types.AuthActionResponse{}, accessErr
		}
		resolved = own
	}

	items := make([]map[string]any, len(ids))
	mutations := make([]revokedSessionMutation, 0, len(ids))
	signIns := map[string]struct{}{}
	revokedUsers := map[string]struct{}{}
	// A row that names no sign-in (tracked for another user, or reported by a
	// token from before sessions were tracked) can only be ended by signing
	// its user out everywhere.
	unnamedUsers := map[string]struct{}{}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		lookupCtx := sessionLookupContext(txCtx, resolved)
		rows := make([]map[string]any, len(ids))
		for i, id := range ids {
			found, _, listErr := s.crud.ListForUpdate(
				lookupCtx,
				"UserSession",
				map[string]any{"id": id},
				1,
				0,
			)
			if listErr != nil {
				return listErr
			}
			if len(found) != 1 {
				return apperr.NotFound("user session", id)
			}
			if scopeErr := validateManagedSessionScope(resolved, found[0]); scopeErr != nil {
				return scopeErr
			}
			if ownOnly && sessionAuthUserID(lookupCtx, found[0]) != resolved.UserID {
				return accessErr
			}
			if rankErr := s.assertOutranksSessionUser(txCtx, resolved, sessionAuthUserID(lookupCtx, found[0])); rankErr != nil {
				return rankErr
			}
			rows[i] = found[0]
		}

		now := time.Now().UTC()
		for _, row := range rows {
			if uid := sessionAuthUserID(lookupCtx, row); uid != "" {
				revokedUsers[uid] = struct{}{}
			}
			if sid := sessionSignInID(lookupCtx, row); sid != "" {
				signIns[sid] = struct{}{}
			} else if uid := sessionAuthUserID(lookupCtx, row); uid != "" {
				unnamedUsers[uid] = struct{}{}
			}
		}
		for i, row := range rows {
			if userSessionEnded(row) {
				items[i] = sessionMutationResponse(row)
				continue
			}
			rowCtx := tenant.WithRowScope(txCtx, row)
			updated, updateErr := s.crud.Update(rowCtx, "UserSession", ids[i], map[string]any{
				"status": "logged_out", "is_active": false,
				"ended_at": now, "logout_date": now, "updated_at": now,
			})
			if updateErr != nil {
				return updateErr
			}
			items[i] = sessionMutationResponse(updated)
			mutations = append(mutations, revokedSessionMutation{previous: row, updated: updated})
		}
		return nil
	})
	if err != nil {
		return types.AuthActionResponse{}, err
	}

	for _, mutation := range mutations {
		sideEffectCtx := tenant.WithRowScope(ctx, mutation.updated)
		s.audit.Write(sideEffectCtx, "UserSession", conv.AsString(mutation.updated["id"]), "user_session.revoked", map[string]any{
			"session":  sessionMutationResponse(mutation.updated),
			"previous": sessionMutationResponse(mutation.previous),
		})
		s.events.SessionClosed(
			sideEffectCtx,
			conv.AsString(mutation.updated["tenant_id"]),
			conv.AsString(mutation.updated["company_id"]),
			conv.AsString(mutation.updated["id"]),
			sessionAuthUserID(sideEffectCtx, mutation.updated),
			map[string]any{"revoked_by": tenant.FromContext(ctx).UserID},
		)
		s.revokePersistedSessionToken(sideEffectCtx, mutation.updated)
	}
	// Sessions that were already ended are included: a retry must still
	// invalidate tokens when the previous attempt logged the sessions out
	// and then failed to revoke them.
	for sid := range signIns {
		if err := s.revokeSession(ctx, sid); err != nil {
			return types.AuthActionResponse{}, apperr.Internal("revoke session", err)
		}
	}
	for userID := range unnamedUsers {
		if err := s.RevokeAllUserCredentials(ctx, userID); err != nil {
			return types.AuthActionResponse{}, err
		}
	}
	for userID := range revokedUsers {
		platformauth.DisconnectUserWS(userID)
	}

	return types.AuthActionResponse{Success: true, Data: map[string]any{
		"items": items,
		"count": len(mutations),
	}}, nil
}

// assertOutranksSessionUser refuses ending the session of someone the caller
// does not rank above. Ending a session signs its user out (and, for a row
// without a sign-in id, out of everything), so it follows the rule for
// managing an account's credentials: a manager who holds accesscontrol:manage
// must not be able to keep signing the owner out. Everyone ends their own.
func (s *Service) assertOutranksSessionUser(ctx context.Context, resolved tenant.ResolvedScope, targetUserID string) error {
	targetUserID = strings.TrimSpace(targetUserID)
	if targetUserID == "" || targetUserID == strings.TrimSpace(resolved.UserID) {
		return nil
	}
	if resolved.IsPlatformSuperUser() || tenant.IsPlatformAdminRole(resolved.Role) || s.userRepo == nil {
		return nil
	}
	roleCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: resolved.TenantID, UserID: resolved.UserID, Role: resolved.Role})
	identity, err := s.userRepo.GetResolvedRoleIdentity(roleCtx, targetUserID)
	if err != nil {
		return apperr.Internal("resolve the session user's role", err)
	}
	if identity == nil {
		return nil
	}
	targetRank := access.RoleRank(identity.RoleType, identity.BaseRoleType)
	if targetRank < 999 && targetRank <= access.RoleRank(resolved.Role, resolved.BaseRoleType) {
		return apperr.Forbidden("you cannot end the session of a user with equal or higher privileges")
	}
	return nil
}

func normalizeExplicitIDs(values []string, max int, field string) ([]string, error) {
	if len(values) == 0 {
		return nil, apperr.Validation(field + " is required")
	}
	if len(values) > max {
		return nil, apperr.Validation(field + " cannot exceed 100 items")
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, apperr.Validation(field + " cannot contain empty IDs")
		}
		if _, exists := seen[id]; exists {
			return nil, apperr.Validation(field + " must contain distinct IDs")
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}

// sessionLookupContext scopes the session lookup. UserSession is a
// company-scoped entity (entityaccess.CheckScope refuses a read without a
// company), so a tenant admin ends the sessions of the company it acts in,
// which is what the Sessions page lists; blanking the company was a 400, not a
// tenant-wide search.
func sessionLookupContext(ctx context.Context, resolved tenant.ResolvedScope) context.Context {
	scope := resolved.Scope
	if tenant.IsPlatformAdminRole(scope.Role) || scope.IsSetupAdmin() {
		scope.CompanyID = ""
	}
	return tenant.WithScope(ctx, scope)
}

func validateManagedSessionScope(resolved tenant.ResolvedScope, row map[string]any) error {
	rowTenantID := strings.TrimSpace(conv.AsString(row["tenant_id"]))
	rowCompanyID := strings.TrimSpace(conv.AsString(row["company_id"]))
	if tenant.IsPlatformAdminRole(resolved.Role) || resolved.IsSetupAdmin() {
		if rowTenantID == "" {
			return apperr.NotFoundMsg("user session not found")
		}
		return nil
	}
	if rowTenantID == "" || rowTenantID != strings.TrimSpace(resolved.TenantID) {
		return apperr.NotFoundMsg("user session not found")
	}
	if tenant.IsTenantAdminRole(resolved.Role) {
		return nil
	}
	if rowCompanyID == "" || rowCompanyID != strings.TrimSpace(resolved.CompanyID) {
		return apperr.NotFoundMsg("user session not found")
	}
	return nil
}

func userSessionEnded(row map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))) {
	case "logged_out", "closed", "expired", "revoked", "terminated":
		return true
	}
	if value, exists := row["is_active"]; exists && value != nil && !conv.ToBool(value) {
		return true
	}
	return row["ended_at"] != nil || row["logout_date"] != nil || row["deleted_at"] != nil
}

func sessionMutationResponse(row map[string]any) map[string]any {
	response := make(map[string]any, 18)
	for _, key := range []string{
		"id", "tenant_id", "company_id", "user_id", "started_at", "ended_at", "status",
		"created_at", "updated_at", "is_active", "os", "login_date", "device_type",
		"ip_address", "logout_date", "last_activity", "browser", "location", "user_agent", "version",
	} {
		if value, ok := row[key]; ok {
			response[key] = value
		}
	}
	return response
}

func sessionAuthUserID(ctx context.Context, row map[string]any) string {
	if id := strings.TrimSpace(conv.AsString(row["auth_user_id"])); id != "" {
		return id
	}
	return strings.TrimSpace(conv.AsString(sessionPayload(ctx, row)["auth_user_id"]))
}

// sessionSignInID is the sign-in (refresh-token family) a tracked session
// row belongs to, or "" for a row from before sessions were tracked.
func sessionSignInID(ctx context.Context, row map[string]any) string {
	return strings.TrimSpace(conv.AsString(sessionPayload(ctx, row)["sid"]))
}

func sessionPayload(ctx context.Context, row map[string]any) map[string]any {
	payload, rawErr := conv.JSONObject(row["raw_payload"])
	if rawErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "auth.session.raw_payload_corrupt",
			slog.String("session_id", conv.AsString(row["id"])),
			logging.ErrorAttr(rawErr),
		)
		return nil
	}
	return payload
}

func (s *Service) revokePersistedSessionToken(ctx context.Context, row map[string]any) {
	token := strings.TrimSpace(conv.AsString(row["session_token"]))
	if token == "" {
		return
	}
	revoker, ok := s.jwtMgr.(interface {
		RevokeToken(context.Context, string) error
	})
	if !ok || revoker == nil {
		return
	}
	if err := revoker.RevokeToken(ctx, token); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"auth.session.revoke_token_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "auth.session.RevokeUserSessions"),
		)
	}
}
