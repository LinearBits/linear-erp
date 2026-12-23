package types

import (
	"context"
	"net/http"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Token role markers used in `claims.Role` so other code paths can distinguish
// POS-issued JWTs from regular user JWTs.
const (
	RoleDevice     = "pos_device"
	RoleCashier    = "pos_cashier"
	RoleSupervisor = "pos_supervisor"
	RolePosAdmin   = "pos_admin"
)

var (
	// ErrInvalidPIN is returned when PIN validation fails (length, format).
	ErrInvalidPIN = apperr.Domain(apperr.CodeValidation, "invalid PIN", http.StatusUnprocessableEntity)
	// ErrPinNotEnrolled is returned when no PIN is enrolled for the user.
	ErrPinNotEnrolled = apperr.Domain(apperr.CodeValidation, "PIN not enrolled", http.StatusBadRequest)
	// ErrDeviceNotFound is returned when the device JWT references a missing device.
	ErrDeviceNotFound = apperr.Domain(apperr.CodeNotFound, "device not bound", http.StatusNotFound)
	// ErrLockedOut is returned when too many failed PIN attempts have happened.
	ErrLockedOut = apperr.Domain(apperr.CodeForbidden, "account temporarily locked", http.StatusForbidden)
)

// Service defines the public surface of the POS session module.
type Service interface {
	BindDevice(
		ctx context.Context,
		tenantID, boundByUserID string,
		req BindDeviceRequest,
		clientIP string,
	) (*BindDeviceResponse, error)
	UnbindDevice(ctx context.Context, tenantID, companyID, deviceID string) error
	CashierLogin(ctx context.Context, req CashierLoginRequest, clientIP string) (*CashierLoginResponse, error)
	CashierLogout(ctx context.Context, req CashierLogoutRequest) error
	// ClockStaff clocks a person in or out at the till, proved as at sign-in,
	// without signing them in there.
	ClockStaff(ctx context.Context, req StaffClockRequest, clientIP string) (*StaffClockResponse, error)
	CashierRefresh(ctx context.Context, req CashierRefreshRequest, clientIP string) (*CashierRefreshResponse, error)

	// Device-link pairing (admin-initiated; terminal-claimed).
	GenerateDeviceLink(
		ctx context.Context,
		tenantID string,
		req DeviceLinkGenerateRequest,
	) (*DeviceLinkGenerateResponse, error)
	ClaimDeviceLink(ctx context.Context, req DeviceLinkClaimRequest, claimIP string) (*DeviceLinkClaimResponse, error)
	RevokeDeviceLink(ctx context.Context, tenantID string, req DeviceLinkRevokeRequest) error
	GetDeviceLinkStatus(ctx context.Context, tenantID, linkID string) (*DeviceLinkStatusResponse, error)

	// Bound device administration.
	ListDevices(ctx context.Context, tenantID, companyID string) ([]DeviceListItem, error)

	// VerifyDevice checks whether the device JWT is still valid (device bound, not revoked).
	// Used by the POS standalone app on every cold start (POST /api/v1/pos/device/verify).
	// fingerprint is the presented client fingerprint (may be nil); when the tenant
	// requires fingerprinting it is re-validated against the bound device.
	VerifyDevice(ctx context.Context, deviceToken string, clientIP string, fingerprint *DeviceFingerprint) (*VerifyDeviceResponse, error)
	CashierBundle(ctx context.Context, deviceToken string, clientIP string, fingerprint *DeviceFingerprint) (*CashierBundleResponse, error)

	// Tenant-level security configuration.
	GetTenantSecurity(ctx context.Context, tenantID string) (*TenantSecurityResponse, error)
	UpdateTenantSecurity(
		ctx context.Context,
		tenantID, updatedBy string,
		req TenantSecurityRequest,
	) (*TenantSecurityResponse, error)

	// DeviceTTL is the device token TTL used for cookie max-age.
	DeviceTTL() time.Duration
}

// DTOs for the POS session HTTP endpoints. Keep them flat and JSON-only so
// they can be consumed unchanged from the React frontend hooks (useDeviceBind,
// useCashierSession).

type BindDeviceRequest struct {
	RegisterID  string             `json:"register_id"`
	CompanyID   string             `json:"company_id,omitempty"`
	SiteID      string             `json:"site_id,omitempty"`
	Label       string             `json:"label,omitempty"`
	Fingerprint *DeviceFingerprint `json:"fingerprint,omitempty"`
}

// Device tokens never appear in a response body: the handler sets them as the
// HttpOnly device cookie.

type BindDeviceResponse struct {
	DeviceID    string `json:"device_id"`
	DeviceToken string `json:"-"`
	// ExpiresAt is when the device token expires (epoch seconds).
	ExpiresAt  int64  `json:"expires_at"`
	TenantSlug string `json:"tenant_slug,omitempty"`
}

// VerifyDeviceResponse is returned by POST /api/v1/pos/device/verify.
type VerifyDeviceResponse struct {
	DeviceID        string `json:"device_id"`
	RegisterID      string `json:"register_id"`
	RegisterName    string `json:"register_name,omitempty"`
	WarehouseID     string `json:"warehouse_id,omitempty"`
	TenantID        string `json:"tenant_id,omitempty"`
	CompanyID       string `json:"company_id,omitempty"`
	Status          string `json:"status"`
	DeviceToken     string `json:"-"`
	DeviceExpiresAt int64  `json:"device_expires_at,omitempty"`
}

type UnbindDeviceRequest struct {
	DeviceID string `json:"device_id"`
}

type CashierLoginRequest struct {
	// DeviceToken is read from the device cookie.
	DeviceToken string `json:"-"`
	// Fingerprint is read from the device fingerprint header.
	Fingerprint *DeviceFingerprint `json:"-"`
	UserID      string             `json:"user_id,omitempty"`
	PIN         string             `json:"pin,omitempty"`
	BadgeID     string             `json:"badge_id,omitempty"`
}

type CashierLoginResponse struct {
	SessionToken    string `json:"session_token"`
	ExpiresAt       int64  `json:"expires_at"`
	UserID          string `json:"user_id"`
	EmployeeID      string `json:"employee_id,omitempty"`
	RoleTier        string `json:"role_tier"`
	RoleName        string `json:"role_name,omitempty"`
	RegisterID      string `json:"register_id,omitempty"`
	CompanyID       string `json:"company_id,omitempty"`
	DeviceID        string `json:"device_id,omitempty"`
	DeviceToken     string `json:"-"`
	DeviceExpiresAt int64  `json:"device_expires_at,omitempty"`
	// EffectivePermissions is the PIN-authenticated cashier's OWN resource→action
	// grant map, so the POS terminal evaluates cashier-scoped permission checks
	// against the cashier rather than the browser session identity.
	EffectivePermissions map[string]map[string]bool `json:"effective_permissions,omitempty"`
}

// StaffClockRequest clocks the person the credentials prove in ("in") or out
// ("out") at the paired till.
type StaffClockRequest struct {
	CashierLoginRequest
	Action string `json:"action"`
}

type StaffClockResponse struct {
	UserID     string     `json:"user_id"`
	EmployeeID string     `json:"employee_id"`
	Action     string     `json:"action"`
	ClockIn    time.Time  `json:"clock_in"`
	ClockOut   *time.Time `json:"clock_out,omitempty"`
}

type CashierLogoutRequest struct {
	SessionToken string `json:"session_token,omitempty"`
}

// CashierRefreshRequest exchanges a live cashier session token for a fresh one
// on the till that holds it (device cookie and fingerprint header).
type CashierRefreshRequest struct {
	DeviceToken  string             `json:"-"`
	Fingerprint  *DeviceFingerprint `json:"-"`
	SessionToken string             `json:"session_token"`
}

type CashierRefreshResponse struct {
	SessionToken string `json:"session_token"`
	ExpiresAt    int64  `json:"expires_at"`
	RoleTier     string `json:"role_tier"`
}

// DeviceListItem is the public projection of a bound POS terminal device.
// Returned by `GET /api/v1/pos/devices` so admins can see and manage every
// terminal that holds a device JWT for the current tenant.
type DeviceListItem struct {
	DeviceID   string `json:"device_id"`
	TenantID   string `json:"tenant_id"`
	CompanyID  string `json:"company_id,omitempty"`
	RegisterID string `json:"register_id"`
	Label      string `json:"label,omitempty"`
	Status     string `json:"status"`
	BoundBy    string `json:"bound_by,omitempty"`
	BoundAt    int64  `json:"bound_at,omitempty"`
	LastSeenAt int64  `json:"last_seen_at,omitempty"`
}

// DeviceListResponse wraps a paged-style list response for `ListDevices`.
type DeviceListResponse struct {
	Devices []DeviceListItem `json:"devices"`
}

type CashierBundleItem struct {
	UserID     string `json:"user_id"`
	EmployeeID string `json:"employee_id,omitempty"`
	FullName   string `json:"full_name"`
	RoleTier   string `json:"role_tier"`
	// Role is the person's account or till role; RoleName the custom role they hold.
	Role      string   `json:"role,omitempty"`
	RoleName  string   `json:"role_name,omitempty"`
	BadgeIDs  []string `json:"badge_ids"`
	UpdatedAt int64    `json:"updated_at,omitempty"`
	// AccessEndsAt (epoch seconds) is when the last working day of somebody
	// who is leaving ends: a till without a connection stops letting them in
	// then. Absent for everyone else.
	AccessEndsAt int64 `json:"access_ends_at,omitempty"`
}

type CashierBundleResponse struct {
	DeviceID        string `json:"device_id"`
	RegisterID      string `json:"register_id"`
	CompanyID       string `json:"company_id,omitempty"`
	TenantID        string `json:"tenant_id"`
	IssuedAt        int64  `json:"issued_at"`
	TTLSeconds      int64  `json:"ttl_seconds"`
	QuickPinEnabled bool   `json:"quick_pin_enabled,omitempty"`
	// ClockEnabled: staff can clock in and out at this till (HR is on).
	ClockEnabled bool                `json:"clock_enabled,omitempty"`
	Cashiers     []CashierBundleItem `json:"cashiers"`
}

// ── Tenant Security DTOs ─────────────────────────────────────────────

type TenantSecurityRequest struct {
	PairingMode         string   `json:"pairing_mode"`
	DeviceTTLDays       int      `json:"device_ttl_days"`
	AllowedCIDRs        []string `json:"allowed_cidrs"`
	FingerprintRequired bool     `json:"fingerprint_required"`
}

type TenantSecurityResponse struct {
	PairingMode         string   `json:"pairing_mode"`
	DeviceTTLDays       int      `json:"device_ttl_days"`
	AllowedCIDRs        []string `json:"allowed_cidrs"`
	FingerprintRequired bool     `json:"fingerprint_required"`
	UpdatedAt           int64    `json:"updated_at,omitempty"`
	UpdatedBy           string   `json:"updated_by,omitempty"`
}

// pinRecord is what we persist for each enrolled cashier. PIN itself is never
// stored — only the bcrypt hash. RoleTier drives downstream authorization
// (cashier | supervisor | pos_admin).
type PinRecord struct {
	UserID string `json:"user_id"`
	// EmployeeID is the employee record the PIN belongs to; the cashier
	// session token carries it as the employee_id claim.
	EmployeeID string `json:"employee_id"`
	TenantID   string `json:"tenant_id"`
	RoleTier   string `json:"role_tier"`
	RoleName   string `json:"role_name,omitempty"`
	// Roles are the roles the person holds in the company, strongest first:
	// what one of them never allows or hides holds at the till too.
	Roles []tenant.RoleGrant `json:"roles,omitempty"`
	// Branches are the branches the role they work this till with is limited
	// to; empty for every branch.
	Branches            []string  `json:"branches,omitempty"`
	PinHash             string    `json:"pin_hash"`
	AllowedWarehouseIDs []string  `json:"allowed_warehouse_ids,omitempty"`
	AllowedRegisterIDs  []string  `json:"allowed_register_ids,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// IsAllowedOn reports whether this cashier may sign into a terminal bound to
// registerID at warehouseID. Empty scope lists allow all locations/registers.
func (p PinRecord) IsAllowedOn(warehouseID, registerID string) bool {
	if len(p.AllowedRegisterIDs) > 0 {
		matched := false
		for _, id := range p.AllowedRegisterIDs {
			if id == registerID && id != "" {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(p.AllowedWarehouseIDs) > 0 {
		matched := false
		for _, id := range p.AllowedWarehouseIDs {
			if id == warehouseID && id != "" {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// deviceRecord is what we persist for each bound POS terminal.
type DeviceRecord struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	CompanyID       string    `json:"company_id,omitempty"`
	RegisterID      string    `json:"register_id"`
	SiteID          string    `json:"site_id,omitempty"`
	Label           string    `json:"label,omitempty"`
	Status          string    `json:"status"`
	BoundBy         string    `json:"bound_by,omitempty"`
	BoundAt         time.Time `json:"bound_at"`
	LastSeenAt      time.Time `json:"last_seen_at,omitempty"`
	FingerprintHash string    `json:"fingerprint_hash,omitempty"`
}

// PosAuditEventType enumerates the auditable actions in the POS session module.
type PosAuditEventType string

const (
	AuditEventBind                 PosAuditEventType = "device.bind"
	AuditEventUnbind               PosAuditEventType = "device.unbind"
	AuditEventVerify               PosAuditEventType = "device.verify"
	AuditEventLinkGenerate         PosAuditEventType = "link.generate"
	AuditEventLinkClaim            PosAuditEventType = "link.claim"
	AuditEventLinkRevoke           PosAuditEventType = "link.revoke"
	AuditEventCashierLogin         PosAuditEventType = "cashier.login"
	AuditEventCashierOut           PosAuditEventType = "cashier.logout"
	AuditEventSecurityConfigUpdate PosAuditEventType = "security.config_update"
)
