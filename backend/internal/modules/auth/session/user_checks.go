package session

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"golang.org/x/crypto/bcrypt"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) checkLockout(ctx context.Context, email string) error {
	if s.lockout != nil {
		if err := s.lockout.Check(ctx, email); err != nil {
			logging.LogSecurityEvent(
				ctx,
				slog.LevelWarn,
				"auth.login.lockout",
				"account_locked",
				slog.String("email_hash", logging.EventID(email)),
			)
			return logging.LogDomainErrorAndReturn(
				ctx,
				"auth.login.lockout_check_failed",
				"auth.service",
				"lockout_check",
				err,
			)
		}
	}
	return nil
}

func checkUserStatus(ctx context.Context, user *authtypes.User, s *Service) error {
	if user == nil {
		return authtypes.ErrInvalidCredentials
	}
	if user.PosOnly {
		return apperr.Forbidden("POS-only staff accounts can sign in on paired POS terminals only")
	}
	if user.IsActive != nil && !*user.IsActive {
		return authtypes.ErrUserDeactivated
	}
	// The per-request check, refresh, the till and API keys refuse the same
	// accounts (identity.AccountUsable); the status only picks the answer.
	if identity.AccountStatusUsable(user.Status) {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(user.Status)) {
	case "suspended":
		return logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.suspended",
			"auth.service",
			"status_check",
			authtypes.ErrUserSuspended,
		)
	case "deleted", "banned":
		return logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.deleted",
			"auth.service",
			"status_check",
			authtypes.ErrInvalidCredentials,
		)
	}
	return logging.LogDomainErrorAndReturn(
		ctx,
		"auth.login.inactive",
		"auth.service",
		"status_check",
		authtypes.ErrUserDeactivated,
	)
}

func checkSessionUser(ctx context.Context, user *authtypes.User, s *Service) error {
	if err := checkUserStatus(ctx, user, s); err != nil {
		return err
	}
	if user.IsVerified != nil && !*user.IsVerified {
		return authtypes.ErrEmailNotVerified
	}
	return nil
}

func (s *Service) verifyPassword(
	ctx context.Context,
	user *authtypes.User,
	password, email string,
) error {
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		if s.lockout != nil {
			s.lockout.RecordFailure(ctx, email)
		}
		logging.LogSecurityEvent(
			ctx,
			slog.LevelWarn,
			"auth.login.failed",
			"invalid_password",
			slog.String("user_id", user.ID),
		)
		return logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.password_check_failed",
			"auth.service",
			"password_check",
			authtypes.ErrInvalidCredentials,
		)
	}
	return nil
}

// SwitchActiveRole reissues a JWT scoped to a role the authenticated user
// already holds, so backend permission checks match the role the user selected
// in the UI (least-privilege). Unlike login/refresh — which always pick the
// user's highest assigned role — this honors the explicitly requested role.
//
// It fails closed: if the user does not hold an active assignment for the
// requested role in their tenant, it returns 403 and does not reissue a token.
// The selected role is also persisted to current_session so the choice is
// remembered for the session.
func (s *Service) SwitchActiveRole(ctx context.Context, roleType string) (*authtypes.LoginResult, error) {
	ctx = logging.WithOperation(ctx, "auth", "Service.SwitchActiveRole")

	scope := tenant.FromContext(ctx)
	if scope.UserID == "" {
		return nil, apperr.Unauthorized("switch role requires authentication")
	}
	roleType = strings.TrimSpace(roleType)
	if roleType == "" {
		return nil, apperr.Validation("role_type is required")
	}

	// Resolve the caller's own principal cross-tenant (FORCE RLS would hide the
	// row of a caller — e.g. a platform operator — whose user record is not in
	// the current tenant scope), matching SwitchCompany and refresh/logout.
	user, err := s.userRepo.FindByIDForAuth(ctx, scope.UserID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.switch_role.user_not_found",
			"auth.service",
			"find_user",
			err,
		)
	}
	if err := checkSessionUser(ctx, user, s); err != nil {
		return nil, err
	}

	// Verify the user actually holds the requested role. We look only at the
	// caller's own assignments (auth_user_id / user_id), scoped to the tenant,
	// so this cannot be used to assume a role the user was never granted.
	// A role switch stays in the token's company: moving company is
	// switch-company's job, and a role of the same name in another company
	// must not drag the session there.
	matched, err := s.roles.FindActiveUserRole(
		tenant.ContextForOwnRoleRowsLookup(ctx, tenant.FromContext(ctx)),
		user.ID, scope.TenantID, scope.CompanyID, roleType,
	)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.switch_role.find_role_failed",
			"auth.service",
			"find_active_user_role",
			err,
		)
	}
	if matched == nil {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "auth.switch_role.denied", "role_not_assigned",
			slog.String("user_id", user.ID),
			slog.String("requested_role", roleType),
		)
		return nil, apperr.Forbidden("user does not hold the requested role")
	}

	identity := &Identity{
		TenantID:     scope.TenantID,
		CompanyID:    conv.AsString(matched["company_id"]),
		Role:         roleType,
		BaseRoleType: conv.AsString(matched["base_role_type"]),
		EmployeeID:   user.EmployeeID,
		RoleID:       conv.AsString(matched["role_id"]),
		SessionID:    requestSessionID(ctx),
	}
	if identity.TenantID == "" {
		identity.TenantID = conv.AsString(matched["tenant_id"])
	}

	accessToken, refreshToken, err := s.generateTokens(ctx, user, identity)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.switch_role.token_generation_failed",
			"auth.service",
			"generate_tokens",
			err,
		)
	}

	// Persist the selected role so the session remembers it. Best-effort: a
	// failure here must not block reissuing the (already generated) token.
	s.persistCurrentSessionRole(ctx, user, identity)

	logging.DomainEvent(
		ctx, "auth.switch_role.succeeded",
		slog.String("user_id", user.ID),
		slog.String("new_role", roleType),
	)

	return s.buildLoginResult(ctx, user, accessToken, refreshToken, identity.TenantID, identity), nil
}

// persistCurrentSessionRole stores the selected role in the user's
// current_session preference so the choice survives reloads.
func (s *Service) persistCurrentSessionRole(ctx context.Context, user *authtypes.User, identity *Identity) {
	if user == nil || identity == nil || strings.TrimSpace(identity.TenantID) == "" {
		return
	}
	cs := authtypes.CurrentSession{
		TenantID:  identity.TenantID,
		CompanyID: identity.CompanyID,
		RoleType:  identity.Role,
	}
	raw, err := json.Marshal(cs)
	if err != nil {
		return
	}
	patch := authtypes.UserPreferencesPatch{CurrentSession: (*json.RawMessage)(&raw)}
	// A sign-in runs before the request has a workspace scope; the row is the
	// user's own, in the workspace the token names.
	scoped := tenant.WithScope(ctx, tenant.Scope{
		TenantID: identity.TenantID, CompanyID: identity.CompanyID, UserID: user.ID, Role: identity.Role,
	})
	if err := s.preferences.Sync(scoped, user, patch); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.switch_role.persist_session_failed",
			slog.String("user_id", user.ID),
			logging.ErrorAttr(err),
		)
	}
}
