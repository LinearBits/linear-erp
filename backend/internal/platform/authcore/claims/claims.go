package claims

import (
	"errors"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ErrAuthInfraFailure marks a token validation failure caused by auth
// infrastructure unavailability (revocation/key store error) rather than an
// invalid or expired credential.
var ErrAuthInfraFailure = errors.New("auth infrastructure unavailable")

// ContextKey is the context key storing JWT *Claims so middleware and
// downstream checks share one key without importing the outer authcore package.
type ContextKey string

// ClaimsContextKey is the canonical context key for *Claims.
const ClaimsContextKey = ContextKey("auth_claims")

// CompanyClaim represents a single company the user has access to.
type CompanyClaim struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TenantID string `json:"tenant_id"`
	Role     string `json:"role,omitempty"`
}

// Claims extends [jwt.RegisteredClaims] with application-specific fields
// embedded in every JWT token: identity, scope, and role context.
//
// Fields added in the RBAC enrichment (Phase 0):
//   - CompanyID:       trusted company scope (replaces X-Company-ID header)
//   - BaseRoleType:    for custom role inheritance resolution
//   - EmployeeID:      POS/HR identity without extra DB lookup
//   - RoleID:          links to custom role record in roles table
//   - PermissionsHash: cache-invalidation key when role permissions change
type Claims struct {
	UserID          string         `json:"user_id"`
	TenantID        string         `json:"tenant_id"`
	CompanyID       string         `json:"company_id,omitempty"`
	Email           string         `json:"email"`
	Role            string         `json:"role,omitempty"`
	BaseRoleType    string         `json:"base_role_type,omitempty"`
	EmployeeID      string         `json:"employee_id,omitempty"`
	CustomerID      string         `json:"customer_id,omitempty"`
	RoleID          string         `json:"role_id,omitempty"`
	PermissionsHash string         `json:"ph,omitempty"`
	APIScopes       []string       `json:"api_scopes,omitempty"`
	Companies       []CompanyClaim `json:"companies,omitempty"`
	// Role, BaseRoleType and RoleID are the strongest role held in CompanyID.
	// WarehouseIDs limits that role to these branches; OtherRoles are the
	// further roles held there (see tenant.RoleGrant).
	WarehouseIDs []string           `json:"wh,omitempty"`
	OtherRoles   []tenant.RoleGrant `json:"roles,omitempty"`
	// Person is set on a till sign-in: see tenant.HeldRoles.
	Person []tenant.RoleGrant `json:"person,omitempty"`
	// DeviceID and DeviceEpoch are set on POS device JWTs. DeviceEpoch is
	// checked against Redis on every validation; bumping the epoch revokes all
	// outstanding device tokens for that terminal without unbinding it.
	DeviceID    string `json:"device_id,omitempty"`
	DeviceEpoch uint64 `json:"device_epoch,omitempty"`
	// RegisterID is the register a till sign-in's device is bound to: that
	// till may open a session on no other register.
	RegisterID string `json:"register_id,omitempty"`
	// SessionID is the sign-in this token belongs to: the refresh-token
	// family every token of one sign-in shares. Ending a session revokes it.
	SessionID string `json:"sid,omitempty"`
	// DelegatedPlatformOperator is an in-process marker set when the host
	// resolves a non-owner erp-platform delegate into platform_admin claims.
	// It is never serialized into JWTs.
	DelegatedPlatformOperator bool `json:"-"`
	// PlatformOwner is an in-process marker set when the signed-in LinearBits
	// Platform Owner acts inside an ERP workspace via their host session,
	// bypassing workspace plan/module/subscription restrictions without lifting
	// tenant isolation. Never serialized into JWTs.
	PlatformOwner bool `json:"-"`
	// SignInMethod and SignedInAt are how and when the person signed in to the
	// host. They describe this request's session and are never in a JWT, so a
	// token says neither.
	SignInMethod string    `json:"-"`
	SignedInAt   time.Time `json:"-"`
	jwt.RegisteredClaims
}

// MainGrant is the token's strongest role on its own.
func (c *Claims) MainGrant() tenant.RoleGrant {
	return tenant.RoleGrant{Role: c.Role, RoleID: c.RoleID, BaseRoleType: c.BaseRoleType, WarehouseIDs: c.WarehouseIDs}
}

// Clone copies the claims with their own slices, so a cached token's roles
// cannot be changed through a request's copy.
func (c *Claims) Clone() *Claims {
	cp := *c
	cp.APIScopes = slices.Clone(c.APIScopes)
	cp.Companies = slices.Clone(c.Companies)
	cp.WarehouseIDs = slices.Clone(c.WarehouseIDs)
	cp.OtherRoles = tenant.CloneGrants(c.OtherRoles)
	cp.Person = tenant.CloneGrants(c.Person)
	return &cp
}
