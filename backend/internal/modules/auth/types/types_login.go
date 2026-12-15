package types

import "time"

type LoginRequest struct {
	Email           string `json:"email"`
	Password        string `json:"password"`
	TurnstileToken  string `json:"turnstile_token"`
	MFAToken        string `json:"mfa_token"`
	TenantWorkspace string `json:"tenant_workspace"`
}

type MFAEnrollmentConfirmRequest struct {
	Code string `json:"code"`
}

// LoginMFAEnrollmentRequest carries the enrollment token a login returned with
// mfa_enrollment_required; Code is set on confirm.
type LoginMFAEnrollmentRequest struct {
	EnrollmentToken string `json:"enrollment_token"`
	Code            string `json:"code,omitempty"`
}

type LoginResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token,omitempty"`
	RefreshExpiresIn int    `json:"refresh_expires_in,omitempty"` // seconds
	User             *User  `json:"user"`
	TenantHost       string `json:"tenant_host,omitempty"`
	RedirectTo       string `json:"redirect_to,omitempty"`
	Surface          string `json:"surface,omitempty"`
}

type CurrentSession struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	RoleType  string `json:"role_type,omitempty"`
}

// LoginResult is the return value of Login. RefreshToken and RefreshExpiresIn are set only when
// a RefreshTokenStore is configured.
type LoginResult struct {
	AccessToken      string
	RefreshToken     string
	RefreshExpiresIn time.Duration
	User             *User
	TenantHost       string
	RedirectTo       string
	Surface          string
}

// SessionIdlePolicy is the resolved app session idle timeout for the current user.
type SessionIdlePolicy struct {
	IdleTimeoutMinutes int `json:"idle_timeout_minutes"`
}

// MFAEnrollmentBeginResponse is returned when starting authenticator enrollment.
type MFAEnrollmentBeginResponse struct {
	OtpauthURL string `json:"otpauth_url"`
	Issuer     string `json:"issuer"`
	Account    string `json:"account"`
}

// MFAEnrollmentStatus describes whether MFA is active for the current user.
type MFAEnrollmentStatus struct {
	Enrolled bool `json:"enrolled"`
	// RecoveryCodes are set only when they are issued (activation or
	// regeneration): shown once, stored only as hashes.
	RecoveryCodes []string `json:"recovery_codes,omitempty"`
	// RecoveryCodesRemaining counts the unused recovery codes.
	RecoveryCodesRemaining int `json:"recovery_codes_remaining"`
}

// LoginOptions carries channel and MFA context for password login.
type LoginOptions struct {
	Channel  string
	MFAToken string
	// IsAdminSurface reports whether the request arrived on the dedicated
	// platform-admin login surface (admin subdomain). The service uses this to
	// enforce platform-admin surface isolation on the apex/main domain, where the
	// host-derived tenant guard (expectedTenantID) does not fire. Defaults to
	// false (non-admin surface), which fails closed.
	IsAdminSurface bool
	// OIDCEmailVerified reports that the IdP asserted email_verified=true. An
	// existing account is linked to a new SSO identity by email only then.
	OIDCEmailVerified bool
}
