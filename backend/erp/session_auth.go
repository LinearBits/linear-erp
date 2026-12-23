package erp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// isPlatformAuthSurface reports a request from the platform console, which
// marks its calls with X-Auth-Surface: platform.
func isPlatformAuthSurface(req *http.Request) bool {
	if req == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(req.Header.Get("X-Auth-Surface")), "platform")
}

// platformPathPrefixes are the ERP routes anyone with platform access (the
// LinearBits platform owner or an erp-platform grant) reaches as the ERP
// platform operator. Add a prefix here when ERP mounts another operator
// surface.
var platformPathPrefixes = []string{
	"/api/platform",
	"/api/v1/platform",
	"/api/v1/observability",
	"/api/v1/entities/Platform",
	"/api/v1/entities/SystemSetting",
	"/api/v1/workflow/platform",
	"/api/v1/functions/platform",
	"/api/v1/functions/getPlatform",
	"/api/v1/functions/getSystemHealth",
	"/api/v1/functions/assignTenantAdmin",
	"/api/v1/functions/assignSuperAdmin",
	"/api/v1/functions/provisionNewTenant",
	"/api/v1/functions/checkTenantHostAvailability",
}

func isPlatformPath(path string) bool {
	return slices.ContainsFunc(platformPathPrefixes, func(prefix string) bool {
		return strings.HasPrefix(path, prefix)
	})
}

// consoleOperatorFunctions are workspace functions the platform console's
// Users tab calls as the operator, by exact name (updateUser must not admit
// updateUserPreferences).
var consoleOperatorFunctions = []string{"resetusermfa", "updateuser", "deleteuser"}

// isConsoleOperatorPath reports a route outside platformPathPrefixes that the
// platform console (web/erpPlatform/api/platformApi.ts) calls with
// X-Auth-Surface: platform: its Users tab functions, module toggles, and a
// workspace's feature-flag revisions. Anything else under that header, such
// as browsing or exporting a workspace's records, acts as the operator only
// for the platform owner.
func isConsoleOperatorPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	p := strings.ToLower(trimmed)
	if fn, ok := strings.CutPrefix(trimmed, "/api/v1/functions/"); ok {
		return platformhttp.IsValidFunctionName(fn) && slices.Contains(consoleOperatorFunctions, strings.ToLower(fn))
	}
	if strings.HasPrefix(p, "/api/v1/plugins/toggle/") {
		return true
	}
	if rest, ok := strings.CutPrefix(p, "/api/v1/workflow/tenants/"); ok {
		_, after, found := strings.Cut(rest, "/")
		return found && (after == "feature-flags" || strings.HasPrefix(after, "feature-flags/"))
	}
	return false
}

// ownerOnlyPlatformFunctions change what every workspace is billed, delete or
// restore a workspace, decide when its data is erased, or elevate a user to workspace administrator: the LinearBits
// platform owner's call, never a delegate's.
var ownerOnlyPlatformFunctions = []string{
	"platformsaveplan",
	"platformdeletetenant",
	"platformrestoretenant",
	"platformholdworkspaceerasure",
	"assigntenantadmin",
	"assignsuperadmin",
}

func isOwnerOnlyPlatformPath(path string) bool {
	p := strings.ToLower(strings.TrimSuffix(path, "/"))
	if p == "/api/v1/entities/systemsetting" || strings.HasPrefix(p, "/api/v1/entities/systemsetting/") {
		return true
	}
	fn, ok := strings.CutPrefix(p, "/api/v1/functions/")
	return ok && slices.Contains(ownerOnlyPlatformFunctions, strings.TrimSpace(fn))
}

// actsAsPlatformOperator reports whether a request signs in as the ERP
// platform operator rather than as the member's own account. Anyone with
// platform access does on operator routes (and when asking who they are with
// no workspace named). X-Auth-Surface: platform widens that to every route
// for the platform owner, but for a delegate holding an erp-platform grant
// only to the console's operator routes, so the grant never opens a
// workspace's own records across tenants.
func actsAsPlatformOperator(identity *PadIdentity, req *http.Request, tenantID string) bool {
	if !identity.HasPlatformAccess() {
		return false
	}
	path := req.URL.Path
	if isPlatformPath(path) || (tenantID == "" && strings.HasPrefix(path, "/api/v1/auth/me")) {
		return true
	}
	if !isPlatformAuthSurface(req) {
		return false
	}
	return identity.IsPlatformOwner || isConsoleOperatorPath(path)
}

// requestScope reads the workspace (and optional company) a request names:
// the X-Tenant-ID / X-Company-ID headers, or the tenant_id / company_id query
// parameters a WebSocket upgrade carries.
func requestScope(req *http.Request) (tenantID, companyID string, err error) {
	pick := func(header, param string) string {
		if v := tenant.SanitizeID(strings.TrimSpace(req.Header.Get(header))); v != "" {
			return v
		}
		return tenant.SanitizeID(strings.TrimSpace(req.URL.Query().Get(param)))
	}
	tenantID = pick("X-Tenant-ID", "tenant_id")
	companyID = pick("X-Company-ID", "company_id")
	if tenantID != "" {
		if _, err := uuid.Parse(tenantID); err != nil {
			return "", "", apperr.BadRequest("invalid X-Tenant-ID")
		}
	}
	return tenantID, companyID, nil
}

// resolveRequestSessionClaims signs an ERP request in from the LinearBits
// session alone: no handoff code and no ERP token. It returns nil claims for a
// request without a session, which ERP's middleware answers with 401.
//
// A request reaches ERP one of three ways:
//   - a platform owner on an operator route (or asking who they are with no
//     workspace named) acts as the ERP platform operator;
//   - a request naming a workspace acts as the member's account there;
//   - any other request acts as the member's account that is in no workspace
//     yet, if they have one.
func (r *Runtime) resolveRequestSessionClaims(req *http.Request) (*claims.Claims, error) {
	if r == nil || r.app == nil || r.padSessionResolver == nil || req == nil {
		return nil, nil
	}
	identity, status, msg := r.padSessionResolver(req.Context(), req)
	if identity == nil || identity.IsAnonymous || status == http.StatusUnauthorized {
		return nil, nil
	}
	if status != 0 && status != http.StatusOK {
		if status != http.StatusForbidden {
			return nil, nil
		}
		if msg == "" {
			msg = "access denied"
		}
		return nil, apperr.Forbidden(msg)
	}
	if denied := identity.AccessError(); denied != nil {
		return nil, apperr.Forbidden(denied.Message)
	}
	email := normalizeEmail(identity.Email)

	tenantID, companyID, err := requestScope(req)
	if err != nil {
		return nil, err
	}
	hostTenantID := tenant.SanitizeID(tenant.FromContext(req.Context()).TenantID)
	if !actsAsPlatformOperator(identity, req, tenantID) && hostTenantID != "" {
		if tenantID == "" {
			tenantID = hostTenantID
		} else if tenantID != hostTenantID {
			return nil, apperr.Forbidden("workspace header does not match subdomain")
		}
	}
	if actsAsPlatformOperator(identity, req, tenantID) {
		if err := platformOperatorRefusal(identity, req); err != nil {
			return nil, err
		}
		cl, err := r.resolvePlatformAdminClaims(req.Context(), identity.ProfileID, email, identity.DisplayName, !identity.IsPlatformOwner)
		if err != nil || cl == nil {
			return cl, err
		}
		return operatorClaimsIssuedAtSignIn(cl, identity.SignedInAt), nil
	}
	// Platform access opens the operator routes without a verified email
	// (AccessError), but a member's own accounts are found by that email.
	if !identity.EmailVerified {
		return nil, apperr.Forbidden("verify your email address before opening ERP workspaces")
	}
	signedIn := withHostSignIn(identity)
	if tenantID != "" {
		return signedIn(r.resolveTenantSessionClaims(req.Context(), identity.ProfileID, email, tenantID, companyID, identity.SignedInAt))
	}
	return signedIn(r.resolveUnscopedSessionClaims(req.Context(), identity.ProfileID, email))
}

// platformOperatorRefusal says why a platform-operator request is refused:
// an owner-only action from a delegate, or a write from a view-only grant.
func platformOperatorRefusal(identity *PadIdentity, req *http.Request) error {
	if !identity.IsPlatformOwner && isOwnerOnlyPlatformPath(req.URL.Path) {
		return apperr.Forbidden("Only the LinearBits platform owner can change plans or delete workspaces")
	}
	if !identity.HasPlatformManageAccess() && isPlatformWriteRequest(req) {
		return apperr.Forbidden("ERP Platform Console manage permission is required for write actions")
	}
	return nil
}

func isPlatformWriteRequest(req *http.Request) bool {
	if req == nil {
		return false
	}
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	case http.MethodPost:
		path := strings.ToLower(strings.TrimSpace(req.URL.Path))
		if strings.HasSuffix(path, "/filter") {
			return false
		}
		if strings.HasPrefix(path, "/api/v1/functions/") {
			rawFn := strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/api/v1/functions/"), "/")
			if !platformhttp.IsValidFunctionName(rawFn) {
				return true
			}
			fn := strings.ToLower(rawFn)
			if strings.HasPrefix(fn, "get") ||
				strings.HasPrefix(fn, "platformlist") ||
				strings.HasPrefix(fn, "check") {
				return false
			}
		}
	}
	return true
}

// InvalidateSessionForEmail drops cached session claims for email so
// membership or role changes take effect on the next request.
func (r *Runtime) InvalidateSessionForEmail(email string) {
	if r == nil || r.sessionCache == nil {
		return
	}
	r.sessionCache.forget(normalizeEmail(email))
}

// SyncPadProfile links and synchronizes non-destructive Pad identity attributes
// (pad_profile_id, full_name) across ERP member/operator rows for email, and
// invalidates cached session claims immediately.
func (r *Runtime) SyncPadProfile(ctx context.Context, profileID, email, displayName string) {
	if r == nil {
		return
	}
	normalized := normalizeEmail(email)
	if normalized == "" {
		return
	}
	r.InvalidateSessionForEmail(normalized)
	if r.app == nil || r.app.PrimaryDB() == nil {
		return
	}
	padProfile := nullableUUID(profileID)
	name := strings.TrimSpace(displayName)
	if padProfile == nil && name == "" {
		return
	}
	err := r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(txCtx, `
			UPDATE users
			   SET pad_profile_id = COALESCE(pad_profile_id, $2::uuid),
			       full_name = CASE
			           WHEN $3 <> '' AND (linearbits_member OR pad_profile_id = $2::uuid OR is_platform_operator)
			           THEN $3
			           ELSE full_name
			       END,
			       updated_at = $4
			 WHERE deleted_at IS NULL
			   AND (
			       ($2::uuid IS NOT NULL AND pad_profile_id = $2::uuid)
			       OR (lower(email) = $1 AND COALESCE(is_verified, true) = true AND (linearbits_member OR is_platform_operator) AND pad_profile_id IS NULL)
			   )`,
			normalized, padProfile, name, time.Now().UTC())
		return err
	})
	if err != nil {
		logging.LogInfraWarning(ctx, "erp.sync_pad_profile_failed", "erp.Runtime.SyncPadProfile", "update_users", err)
	}
}

// cachedClaims returns the cached session under key, or resolves, caches and
// returns it. A nil result (no account) is not cached.
func (r *Runtime) cachedClaims(key sessionKey, resolve func(now time.Time) (*claims.Claims, error)) (*claims.Claims, error) {
	now := time.Now().UTC()
	cached, generation := r.sessionCache.get(key, now)
	if cached != nil {
		return cached, nil
	}
	cl, err := resolve(now)
	if err != nil || cl == nil {
		return cl, err
	}
	r.sessionCache.set(key, cl, now, generation)
	return cl, nil
}

func companyScopeMismatch() error {
	return tenant.CompanyScopeMismatchError("company scope mismatch: no access to the requested company")
}

const padSessionClaimsTTL = 15 * time.Minute

// sessionClaims completes claims for a session resolved at now: a built-in
// role is its own base role, and the permissions hash follows the role.
// Pad-resolved claims always carry a finite ExpiresAt so WebSocket connections
// opened under a Pad session cookie are bounded and forced to re-authenticate.
func sessionClaims(cl claims.Claims, now time.Time) *claims.Claims {
	if cl.BaseRoleType == "" {
		cl.BaseRoleType = cl.Role
	}
	cl.PermissionsHash = shortPermissionsHash(&cl)
	cl.IssuedAt = jwt.NewNumericDate(now)
	if cl.ExpiresAt == nil {
		cl.ExpiresAt = jwt.NewNumericDate(now.Add(padSessionClaimsTTL))
	}
	return &cl
}

// operatorClaimsIssuedAtSignIn dates a platform operator's claims from their
// LinearBits sign-in rather than from this request: the claims are rebuilt on
// every request, so "now" would never let the impersonation window
// (maxImpersonationTokenAge) run out. An unknown sign-in time leaves them
// undated, which the tenant scope middleware refuses for impersonation.
func operatorClaimsIssuedAtSignIn(cl *claims.Claims, signedInAt time.Time) *claims.Claims {
	if signedInAt.IsZero() {
		cl.IssuedAt = nil
	} else {
		cl.IssuedAt = jwt.NewNumericDate(signedInAt)
	}
	return cl
}

func (r *Runtime) resolvePlatformAdminClaims(ctx context.Context, profileID, email, displayName string, delegated bool) (*claims.Claims, error) {
	return r.cachedClaims(sessionKey{kind: sessionPlatform, email: email, profileID: profileID, delegated: delegated}, func(now time.Time) (*claims.Claims, error) {
		userID, operatorEmail, err := r.ensurePlatformAdminUser(ctx, profileID, email, displayName)
		if err != nil {
			return nil, apperr.Internal("failed to resolve platform operator identity", err)
		}
		return sessionClaims(claims.Claims{
			UserID:                    userID,
			Email:                     operatorEmail,
			Role:                      "platform_admin",
			DelegatedPlatformOperator: delegated,
		}, now), nil
	})
}

func (r *Runtime) resolveTenantSessionClaims(ctx context.Context, profileID, email, tenantID, companyID string, signedInAt time.Time) (*claims.Claims, error) {
	key := sessionKey{kind: sessionWorkspace, email: email, profileID: profileID, tenantID: tenantID, companyID: companyID}
	return r.cachedClaims(key, func(now time.Time) (*claims.Claims, error) {
		accounts, err := r.workspaceAccounts(ctx, email, tenantID, &profileID)
		if err != nil {
			return nil, apperr.Internal("failed to load ERP workspaces", err)
		}
		if len(accounts) == 0 {
			return nil, apperr.Forbidden("no active membership in requested ERP workspace")
		}
		acct := accounts[0]
		ri, err := r.workspaceRole(ctx, acct.ERPUserID, acct.TenantID, companyID)
		if err != nil {
			return nil, apperr.Internal("failed to resolve ERP role", err)
		}
		if ri == nil {
			if companyID != "" {
				return nil, companyScopeMismatch()
			}
			return nil, apperr.Forbidden("no active role in requested ERP workspace")
		}
		companies, err := r.listTenantCompaniesForUser(tenant.BypassContext(ctx), acct.TenantID, acct.ERPUserID, ri.RoleType, seesEveryCompany(ri))
		if err != nil {
			return nil, apperr.Internal("failed to load ERP companies", err)
		}
		listed := func(id string) bool {
			return slices.ContainsFunc(companies, func(c CompanySummary) bool { return c.ID == id })
		}
		// As ERP's sign-in does, a request naming no company works in the
		// company the role landed in.
		selected := companyID
		if selected == "" && listed(ri.CompanyID) {
			selected = ri.CompanyID
		}
		if selected != "" && !listed(selected) {
			return nil, companyScopeMismatch()
		}
		employeeID, err := r.companyEmployeeID(ctx, acct.TenantID, selected, acct.ERPUserID, acct.EmployeeID)
		if err != nil {
			return nil, apperr.Internal("failed to resolve ERP employee", err)
		}
		if !acct.ProfileLinked {
			r.linkProfile(ctx, acct.ERPUserID, profileID, email)
		}
		r.keepSignInTime(ctx, acct.TenantID, acct.ERPUserID, signedInAt)
		companyClaims := make([]claims.CompanyClaim, 0, len(companies))
		for _, c := range companies {
			companyClaims = append(companyClaims, claims.CompanyClaim{ID: c.ID, Name: c.Name, TenantID: acct.TenantID, Role: c.Role})
		}
		return sessionClaims(claims.Claims{
			UserID:       acct.ERPUserID,
			TenantID:     acct.TenantID,
			CompanyID:    selected,
			Email:        acct.Email,
			Role:         ri.RoleType,
			BaseRoleType: ri.BaseRoleType,
			EmployeeID:   employeeID,
			RoleID:       ri.RoleID,
			WarehouseIDs: ri.WarehouseIDs,
			OtherRoles:   ri.Others,
			Companies:    companyClaims,
		}, now), nil
	})
}

// resolveUnscopedSessionClaims finds the member's account for a request that
// names no workspace. It can act only as an account that is in none: a token
// without a tenant passes the per-request check for tenant-less accounts
// only, and a workspace account's roles apply in its workspace alone. An ERP
// platform operator's account is never reached this way.
func (r *Runtime) resolveUnscopedSessionClaims(ctx context.Context, profileID, email string) (*claims.Claims, error) {
	return r.cachedClaims(sessionKey{kind: sessionUnscoped, email: email, profileID: profileID}, func(now time.Time) (*claims.Claims, error) {
		var userID, role string
		err := r.app.DBPool().QueryRow(tenant.BypassContext(ctx), `
			SELECT u.id,
			       COALESCE((
			           SELECT NULLIF(ur.role_type, '') FROM user_roles ur
			            WHERE ur.auth_user_id = u.id
			              AND ur.tenant_id IS NULL
			              AND ur.deleted_at IS NULL
			              AND COALESCE(ur.is_active, true) = true
			            ORDER BY ur.is_default DESC NULLS LAST, ur.created_at ASC
			            LIMIT 1
			       ), 'member')
			  FROM users u
			 WHERE (u.pad_profile_id = $2::uuid OR (u.pad_profile_id IS NULL AND lower(u.email) = $1 AND COALESCE(u.is_verified, true) = true))
			   AND u.tenant_id IS NULL
			   AND u.deleted_at IS NULL
			   AND `+identity.UsableAccountSQL("u")+`
			   AND NOT `+operatorAccountSQL+`
			 ORDER BY (u.pad_profile_id IS NOT NULL) DESC, u.created_at ASC
			 LIMIT 1`, email, nullableUUID(profileID)).Scan(&userID, &role)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, apperr.Internal("failed to resolve ERP user", err)
		}
		return sessionClaims(claims.Claims{UserID: userID, Email: email, Role: role}, now), nil
	})
}

// ensurePlatformAdminUser returns the ERP platform operator account of the
// LinearBits platform owner with this email, creating it on first use with their
// real email and Pad profile ID (no synthetic address or dummy password hash).
func (r *Runtime) ensurePlatformAdminUser(ctx context.Context, profileID, email, displayName string) (userID, operatorEmail string, err error) {
	derivedID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.pad_owner_erp_operator.user:"+email)).String()
	roleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.pad_owner_erp_operator.role:"+email)).String()
	padProfile := nullableUUID(profileID)
	err = r.inBypassTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('erp:platform_admin:' || lower($1), 0))`, email); err != nil {
			return fmt.Errorf("lock platform operator sync: %w", err)
		}
		err := tx.QueryRow(ctx, `
			SELECT u.id, u.email
			  FROM users u
			 WHERE (u.id = $1 OR (lower(u.email) = $2 AND u.is_platform_operator))
			   AND u.tenant_id IS NULL
			   AND u.deleted_at IS NULL
			   AND `+operatorAccountSQL+`
			 ORDER BY (u.id = $1) DESC
			 LIMIT 1`, derivedID, email).Scan(&userID, &operatorEmail)
		if err == nil {
			if operatorEmail != email || padProfile != nil {
				if _, err := tx.Exec(ctx, `
					UPDATE users
					   SET email = $2,
					       pad_profile_id = COALESCE($3::uuid, pad_profile_id),
					       is_platform_operator = true,
					       linearbits_member = true,
					       password_hash = NULL,
					       updated_at = $4
					 WHERE id = $1`, userID, email, padProfile, time.Now().UTC()); err != nil {
					return fmt.Errorf("sync platform operator account: %w", err)
				}
				operatorEmail = email
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		operatorEmail = email
		userID = derivedID
		name := strings.TrimSpace(displayName)
		if name == "" {
			name = "Platform Owner"
		}
		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (
				id, tenant_id, email, password_hash, full_name, status,
				linearbits_member, is_platform_operator, pad_profile_id, created_at, updated_at
			) VALUES ($1, NULL, $2, NULL, $3, 'active', true, true, $4::uuid, $5, $5)
			ON CONFLICT (id) DO UPDATE SET
				email = EXCLUDED.email,
				password_hash = NULL,
				full_name = EXCLUDED.full_name,
				status = 'active',
				linearbits_member = true,
				is_platform_operator = true,
				pad_profile_id = COALESCE(EXCLUDED.pad_profile_id, users.pad_profile_id),
				deleted_at = NULL,
				updated_at = EXCLUDED.updated_at`,
			userID, operatorEmail, name, padProfile, now); err != nil {
			return fmt.Errorf("erp ensure platform admin user: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_roles (
				id, auth_user_id, tenant_id, company_id, role_type, is_default, is_active, status, created_at, updated_at
			) VALUES ($1, $2, NULL, NULL, 'platform_admin', true, true, 'active', $3, $3)
			ON CONFLICT (id) DO UPDATE SET
				role_type = 'platform_admin',
				is_active = true,
				is_default = true,
				status = 'active',
				deleted_at = NULL,
				updated_at = EXCLUDED.updated_at`,
			roleID, userID, now); err != nil {
			return fmt.Errorf("erp ensure platform admin role: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	return userID, operatorEmail, nil
}

// shortPermissionsHash changes whenever any of the member's roles does.
func shortPermissionsHash(cl *claims.Claims) string {
	key := strings.Join([]string{cl.Role, cl.BaseRoleType, cl.RoleID}, ":")
	if held := tenant.Held(cl.WarehouseIDs, cl.OtherRoles); held != nil {
		key += "|" + strings.Join(held.WarehouseIDs, ",") + "|" + tenant.GrantsKey(held.Others)
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:4])
}

// companyEmployeeID is the member's employee record in companyID, as ERP's
// sign-in aligns it (alignCompanyEmployee): an employee belongs to one
// company, so the account's employee_id names another company's record once
// the member works in a second one, and the till, cash movements and "own
// records" filters must not use it there. It is "" when the member has no
// record in the company, or when no company is selected.
func (r *Runtime) companyEmployeeID(ctx context.Context, tenantID, companyID, userID, linked string) (string, error) {
	if strings.TrimSpace(companyID) == "" || strings.TrimSpace(tenantID) == "" {
		return "", nil
	}
	var id string
	err := r.app.DBPool().QueryRow(tenant.BypassContext(ctx), `
		SELECT e.id::text
		  FROM employees e
		 WHERE e.tenant_id = $1::uuid
		   AND e.company_id = $2
		   AND e.deleted_at IS NULL
		   AND (e.user_id::text = $3 OR e.id::text = NULLIF($4, ''))
		 ORDER BY (e.user_id::text = $3) DESC NULLS LAST, e.created_at ASC
		 LIMIT 1`, tenantID, companyID, userID, strings.TrimSpace(linked)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}
