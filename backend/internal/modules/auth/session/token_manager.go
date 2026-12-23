package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	loginpos "github.com/LinearBits/linear-erp/internal/modules/auth/http/login/pos"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// refreshTokenSFKey returns the singleflight key for a refresh token.
func refreshTokenSFKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

const refreshTokenExpiry = 7 * 24 * time.Hour

// permissionsHash computes a short hash for cache-invalidation of role permissions.
func permissionsHash(ri *Identity) string {
	data := strings.Join([]string{ri.Role, ri.BaseRoleType, ri.RoleID}, ":")
	if held := tenant.Held(ri.WarehouseIDs, ri.Others); held != nil {
		data += "|" + strings.Join(held.WarehouseIDs, ",") + "|" + tenant.GrantsKey(held.Others)
	}
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:4]) // 8 hex chars
}

func (s *Service) buildEnrichedClaims(user *authtypes.User, ri *Identity) *claims.Claims {
	ri.TenantID = tenant.SanitizeID(strings.TrimSpace(ri.TenantID))
	ri.CompanyID = tenant.SanitizeID(strings.TrimSpace(ri.CompanyID))
	for i := range ri.Companies {
		ri.Companies[i].ID = tenant.SanitizeID(strings.TrimSpace(ri.Companies[i].ID))
	}
	return &claims.Claims{
		UserID:          user.ID,
		TenantID:        ri.TenantID,
		CompanyID:       ri.CompanyID,
		Email:           user.Email,
		Role:            ri.Role,
		BaseRoleType:    ri.BaseRoleType,
		EmployeeID:      ri.EmployeeID,
		CustomerID:      strings.TrimSpace(user.CustomerID),
		RoleID:          ri.RoleID,
		WarehouseIDs:    ri.WarehouseIDs,
		OtherRoles:      ri.Others,
		PermissionsHash: permissionsHash(ri),
		Companies:       ri.Companies,
		SessionID:       ri.SessionID,
	}
}

// requestSessionID is the sign-in of the request's access token, or "".
func requestSessionID(ctx context.Context) string {
	if c, ok := ctx.Value(platformauth.ClaimsContextKey).(*platformauth.Claims); ok && c != nil {
		return strings.TrimSpace(c.SessionID)
	}
	return ""
}

func (s *Service) generateTokens(
	ctx context.Context,
	user *authtypes.User,
	identity *Identity,
) (string, string, error) {
	s.enrichIdentityCompanies(ctx, user, identity, "auth.token.companies_enrichment_failed")
	s.alignCompanyEmployee(ctx, user, identity)
	if identity.SessionID == "" {
		identity.SessionID = uuid.New().String()
	}

	c := s.buildEnrichedClaims(user, identity)
	accessToken, err := s.jwtMgr.GenerateTokenFromClaims(c)
	if err != nil {
		return "", "", logging.LogInfraErrorAndReturn(
			ctx,
			"auth.login.token_generation_failed",
			"auth.service",
			"generate_token",
			err,
		)
	}

	refreshToken, err := s.mintRefreshToken(ctx, user.ID, identity.TenantID, identity.CompanyID, identity.SessionID)
	if err != nil {
		return "", "", err
	}
	return accessToken, refreshToken, nil
}

// IssueRefreshSession mints a refresh token for an already-authenticated user
// in the sign-in sessionID (a new one when empty). Used after cross-host
// handoff redeem so the destination host receives a restorable session cookie
// (host-only refresh cookies do not follow subdomain hops).
func (s *Service) IssueRefreshSession(
	ctx context.Context,
	userID, tenantID, companyID, sessionID string,
) (string, time.Duration, error) {
	if sessionID == "" {
		sessionID = uuid.New().String()
	}
	// The access token that asked for the handoff may outlive what it stands
	// for: a refresh token (a week of sign-in) is minted only for an account
	// that may still sign in, in a workspace that is still open.
	if s.userRepo != nil {
		user, err := s.userRepo.FindByIDForAuth(ctx, userID)
		if err != nil || user == nil {
			return "", 0, apperr.Unauthorized("account is not available")
		}
		if err := checkSessionUser(ctx, user, s); err != nil {
			return "", 0, err
		}
		if err := s.checkTenantLive(ctx, tenantID); err != nil {
			return "", 0, err
		}
	}
	refreshToken, err := s.mintRefreshToken(ctx, userID, tenantID, companyID, sessionID)
	if err != nil {
		return "", 0, err
	}
	return refreshToken, refreshTokenExpiry, nil
}

// mintRefreshToken stores a new refresh token in the family of the sign-in
// sessionID: a login starts the family, a company or role switch continues it
// (the store keeps the family's start, so a switch never extends a session).
func (s *Service) mintRefreshToken(ctx context.Context, userID, tenantID, companyID, sessionID string) (string, error) {
	refreshToken, err := newRefreshTokenSecret(ctx, userID, "auth.token.random_failed")
	if err != nil {
		return "", err
	}

	// Rotations in RefreshWithToken extend the family.
	now := s.now(ctx)
	if err := s.refreshStore.Store(ctx, refreshToken, platformauth.RefreshTokenRecord{
		FamilyID:        sessionID,
		UserID:          userID,
		TenantID:        tenantID,
		CompanyID:       companyID,
		FamilyStartedAt: now,
		ExpiresAt:       now.Add(refreshTokenExpiry),
	}); err != nil {
		if errors.Is(err, platformauth.ErrInvalidToken) {
			// The sign-in was revoked or has outlived its absolute lifetime.
			return "", apperr.Unauthorized("your session has ended; sign in again")
		}
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"auth.login.refresh_store_failed",
			logging.ErrorAttr(err),
			slog.String("user_id", userID),
		)
		return "", apperr.Internal("store refresh token", err)
	}

	return refreshToken, nil
}

// issueAccessToken signs an access token for identity.
func (s *Service) issueAccessToken(ctx context.Context, user *authtypes.User, identity *Identity) (string, error) {
	s.enrichIdentityCompanies(ctx, user, identity, "auth.refresh.companies_enrichment_failed")
	s.alignCompanyEmployee(ctx, user, identity)
	accessToken, err := s.jwtMgr.GenerateTokenFromClaims(s.buildEnrichedClaims(user, identity))
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "auth.refresh.token_generation_failed", "auth.service", "generate_token", err)
	}
	return accessToken, nil
}

// rotateRefreshToken mints the successor of parentToken in the same family. It
// expires after refreshTokenExpiry but never past the family's absolute
// lifetime, and is remembered as the parent's successor so a concurrent
// duplicate refresh receives it instead of forking the family.
func (s *Service) rotateRefreshToken(
	ctx context.Context,
	parent *platformauth.RefreshTokenRecord,
	parentToken, tenantID, companyID string,
) (string, error) {
	token, err := newRefreshTokenSecret(ctx, parent.UserID, "auth.refresh.random_failed")
	if err != nil {
		return "", err
	}
	expiresAt := s.now(ctx).Add(refreshTokenExpiry)
	if limit := parent.FamilyStartedAt.Add(platformauth.RefreshSessionMaxLifetime); limit.Before(expiresAt) {
		expiresAt = limit
	}
	if err := s.refreshStore.Store(ctx, token, platformauth.RefreshTokenRecord{
		FamilyID:        parent.FamilyID,
		UserID:          parent.UserID,
		TenantID:        tenantID,
		CompanyID:       companyID,
		FamilyStartedAt: parent.FamilyStartedAt,
		ExpiresAt:       expiresAt,
	}); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "auth.refresh.store_failed",
			logging.ErrorAttr(err),
			slog.String("user_id", parent.UserID),
			slog.String("family_id", parent.FamilyID),
		)
		return "", apperr.Internal("store refresh token", err)
	}
	if err := s.refreshStore.SetSuccessor(ctx, parentToken, token, 2*refreshReuseGrace); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.refresh.successor_store_failed",
			logging.ErrorAttr(err), slog.String("family_id", parent.FamilyID))
	}
	return token, nil
}

func (s *Service) buildLoginResult(
	ctx context.Context,
	user *authtypes.User,
	accessToken, refreshToken, effectiveTenantID string,
	identity *Identity,
	opts ...authtypes.LoginOptions,
) *authtypes.LoginResult {
	out := &authtypes.LoginResult{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User:         user,
	}

	if refreshToken != "" {
		out.RefreshExpiresIn = refreshTokenExpiry
	}

	if effectiveTenantID != "" {
		host, err := s.tenantHost(ctx, effectiveTenantID)
		if err == nil && host != "" {
			out.TenantHost = strings.ToLower(strings.TrimSpace(host))
		}
	}

	s.preferences.Hydrate(ctx, user)
	if identity != nil {
		redirect := s.ResolveLoginRedirect(ctx, identity, user, out.TenantHost)
		if len(opts) > 0 && strings.EqualFold(strings.TrimSpace(opts[0].Channel), "pos") {
			redirect = LoginRedirect{URL: loginpos.POSPath, Surface: loginpos.SurfacePOS}
		}
		out.RedirectTo = redirect.URL
		out.Surface = redirect.Surface
	}
	return out
}

// refreshReuseGrace is how long after a token is rotated a duplicate of the
// same refresh (a retry, a second tab) receives the successor already minted
// instead of being treated as token theft.
const refreshReuseGrace = 5 * time.Second

// validateRefreshToken claims refreshToken for rotation. It returns the token's
// record and, for a duplicate within refreshReuseGrace, the successor minted by
// the first request (which the caller hands back instead of rotating again).
// A token used earlier than that is reuse: the whole family is revoked.
func (s *Service) validateRefreshToken(
	ctx context.Context,
	refreshToken string,
) (rec *platformauth.RefreshTokenRecord, successor string, err error) {
	rec, err = s.refreshStore.Get(ctx, refreshToken)
	if err != nil {
		return nil, "", logging.LogInfraErrorAndReturn(ctx, "auth.refresh.read_failed", "auth.service", "read_token", err)
	}
	if rec == nil {
		return nil, "", logging.LogDomainErrorAndReturn(ctx, "auth.refresh.token_not_found", "auth.service", "read_token", platformauth.ErrInvalidToken)
	}
	if !s.now(ctx).Before(rec.FamilyStartedAt.Add(platformauth.RefreshSessionMaxLifetime)) {
		if revokeErr := s.refreshStore.RevokeFamily(ctx, rec.FamilyID); revokeErr != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "auth.refresh.revoke_family_failed",
				slog.String("family_id", rec.FamilyID), logging.ErrorAttr(revokeErr))
		}
		return nil, "", logging.LogDomainErrorAndReturn(ctx, "auth.refresh.session_expired", "auth.service", "absolute_lifetime", platformauth.ErrInvalidToken)
	}

	successor, err = s.refreshStore.Claim(ctx, refreshToken)
	switch {
	case err == nil:
		return rec, "", nil
	case errors.Is(err, platformauth.ErrRefreshTokenUsed):
		// rec.UsedAt is nil when the token was claimed between Get and Claim.
		if rec.UsedAt == nil || time.Since(*rec.UsedAt) <= refreshReuseGrace {
			if successor != "" {
				logging.InfraEvent(ctx, slog.LevelInfo, "auth.refresh.duplicate_served_successor",
					slog.String("user_id", rec.UserID), slog.String("family_id", rec.FamilyID))
				return rec, successor, nil
			}
			return nil, "", apperr.Conflict("refresh already in progress; retry")
		}
		logging.LogSecurityEvent(ctx, slog.LevelError, "auth.refresh.reuse_detected", "token_reuse_attempt",
			slog.String("user_id", rec.UserID), slog.String("family_id", rec.FamilyID))
		return nil, "", s.handleRefreshRotationConflict(ctx, rec.FamilyID, rec)
	case errors.Is(err, platformauth.ErrInvalidToken):
		return nil, "", logging.LogDomainErrorAndReturn(ctx, "auth.refresh.token_not_found", "auth.service", "claim_token", err)
	default:
		return nil, "", logging.LogInfraErrorAndReturn(ctx, "auth.refresh.claim_failed", "auth.service", "claim_token", err)
	}
}

func (s *Service) handleRefreshRotationConflict(ctx context.Context, familyID string, rec *platformauth.RefreshTokenRecord) error {
	if rec != nil {
		s.events.RefreshReuse(ctx, rec.TenantID, rec.UserID, familyID)
	}
	if revokeErr := s.refreshStore.RevokeFamily(ctx, familyID); revokeErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.refresh.revoke_family_failed",
			slog.String("family_id", familyID),
			logging.ErrorAttr(revokeErr),
		)
	}
	return authtypes.ErrRefreshReuse
}

func (s *Service) enrichIdentityCompanies(ctx context.Context, user *authtypes.User, identity *Identity, failEvent string) {
	if identity.Companies == nil {
		companies, compErr := s.userRepo.GetUserCompaniesForJWT(ctx, user.ID)
		if compErr != nil {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				failEvent,
				slog.String("user_id", user.ID),
				logging.ErrorAttr(compErr),
			)
		} else {
			identity.Companies = companies
		}
	}
	applySingleCompanyFallback(identity)
}

// alignCompanyEmployee sets identity.EmployeeID to the person's employee record
// in the token's company. Employees belong to one company, so the account's
// employee_id (its first link) names another company's record once the person
// works in a second one: "own records" filters (payslips, till sessions) and
// the till's cashier then matched nobody. With no record in the company the
// claim is cleared. A lookup failure keeps the claim as it was.
func (s *Service) alignCompanyEmployee(ctx context.Context, user *authtypes.User, identity *Identity) {
	tenantID := strings.TrimSpace(identity.TenantID)
	companyID := strings.TrimSpace(identity.CompanyID)
	if s.hr == nil || user == nil || tenantID == "" || companyID == "" {
		return
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user.ID, Role: identity.Role})
	emp, err := s.hr.FindEmployeeByUser(scoped, tenantID, companyID, user.ID)
	if err == nil {
		if id := strings.TrimSpace(conv.AsString(emp["id"])); id != "" && employeeInCompany(emp, tenantID, companyID) {
			identity.EmployeeID = id
			return
		}
	} else if !apperr.IsNotFound(err) {
		return
	}
	// The record may be linked from the account only (users.employee_id).
	if linked := strings.TrimSpace(identity.EmployeeID); linked != "" {
		emp, err := s.hr.GetEmployee(scoped, tenantID, companyID, linked)
		if err == nil && employeeInCompany(emp, tenantID, companyID) {
			return
		}
		if err != nil && !apperr.IsNotFound(err) {
			return
		}
	}
	identity.EmployeeID = ""
}

func employeeInCompany(emp map[string]any, tenantID, companyID string) bool {
	if emp == nil {
		return false
	}
	t := strings.TrimSpace(conv.AsString(emp["tenant_id"]))
	c := strings.TrimSpace(conv.AsString(emp["company_id"]))
	return (t == "" || t == tenantID) && c == companyID
}

func newRefreshTokenSecret(ctx context.Context, userID, failEvent string) (string, error) {
	refreshSecret := make([]byte, 32)
	if _, err := rand.Read(refreshSecret); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			failEvent,
			logging.ErrorAttr(err),
			slog.String("user_id", userID),
		)
		return "", apperr.Internal("refresh token", err)
	}
	return hex.EncodeToString(refreshSecret), nil
}

// applySingleCompanyFallback picks the sole accessible company when no default exists.
func applySingleCompanyFallback(identity *Identity) {
	if identity == nil || strings.TrimSpace(identity.CompanyID) != "" {
		return
	}
	if len(identity.Companies) == 1 {
		identity.CompanyID = strings.TrimSpace(identity.Companies[0].ID)
	}
}
