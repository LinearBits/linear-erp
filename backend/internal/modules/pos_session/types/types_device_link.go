package types

import "time"

// DeviceLinkMethod specifies the route used to establish a terminal pairing.
type DeviceLinkMethod string

const (
	DeviceLinkMethodQR      DeviceLinkMethod = "qr"
	DeviceLinkMethodNumeric DeviceLinkMethod = "numeric"
	DeviceLinkMethodNFC     DeviceLinkMethod = "nfc"

	LinkMethodQR          DeviceLinkMethod = "qr"
	LinkMethodAdminLogin  DeviceLinkMethod = "admin_login"
	LinkMethodPairingCode DeviceLinkMethod = "pairing_code"
)

// DeviceLinkStatus represents the lifecycle of a pairing claim.
type DeviceLinkStatus string

const (
	DeviceLinkStatusUnknown DeviceLinkStatus = "unknown"
	DeviceLinkStatusPending DeviceLinkStatus = "pending"
	DeviceLinkStatusClaimed DeviceLinkStatus = "claimed"
	DeviceLinkStatusExpired DeviceLinkStatus = "expired"
	DeviceLinkStatusRevoked DeviceLinkStatus = "revoked"

	LinkStatusPending DeviceLinkStatus = "pending"
	LinkStatusClaimed DeviceLinkStatus = "claimed"
	LinkStatusExpired DeviceLinkStatus = "expired"
	LinkStatusRevoked DeviceLinkStatus = "revoked"
)

type DeviceLinkGenerateRequest struct {
	RegisterID   string             `json:"register_id"`
	RegisterName string             `json:"register_name,omitempty"`
	CompanyID    string             `json:"company_id,omitempty"`
	SiteID       string             `json:"site_id,omitempty"`
	Label        string             `json:"label,omitempty"`
	Method       DeviceLinkMethod   `json:"method"`
	IPAddress    string             `json:"ip_address,omitempty"`
	UserAgent    string             `json:"user_agent,omitempty"`
	BrowserFP    *DeviceFingerprint `json:"browser_fp,omitempty"`
}

type DeviceLinkGenerateResponse struct {
	LinkID       string            `json:"link_id"`
	NumericCode  string            `json:"numeric_code,omitempty"`
	PairingToken string            `json:"pairing_token"`
	QRCodeData   string            `json:"qrcode_data,omitempty"`
	Display      DeviceLinkDisplay `json:"display"`
	ExpiresAt    int64             `json:"expires_at"`
	// ExpiresInSeconds is the lifetime left when the response was built: a
	// countdown from it does not depend on the client's clock, as one from
	// ExpiresAt does.
	ExpiresInSeconds int64 `json:"expires_in_seconds"`
}

// DeviceLinkDisplay returns matching details to the terminal during pairing checks.
type DeviceLinkDisplay struct {
	LinkID      string `json:"link_id,omitempty"`
	RegisterID  string `json:"register_id,omitempty"`
	Label       string `json:"label,omitempty"`
	TenantHost  string `json:"tenant_host,omitempty"`
	QrURL       string `json:"qr_url,omitempty"`
	NumericCode string `json:"numeric_code,omitempty"`
	NfcPayload  string `json:"nfc_payload,omitempty"`
}

type DeviceLinkClaimRequest struct {
	PairingToken string             `json:"pairing_token"`
	Fingerprint  *DeviceFingerprint `json:"fingerprint,omitempty"`
}

type DeviceLinkClaimResponse struct {
	DeviceID     string `json:"device_id"`
	DeviceToken  string `json:"-"`
	RegisterID   string `json:"register_id"`
	RegisterName string `json:"register_name,omitempty"`
	TenantID     string `json:"tenant_id"`
	TenantSlug   string `json:"tenant_slug,omitempty"`
	CompanyID    string `json:"company_id,omitempty"`
	Label        string `json:"label,omitempty"`
	// ExpiresAt is when the device token expires (epoch seconds).
	ExpiresAt int64 `json:"expires_at"`
}

type DeviceLinkRevokeRequest struct {
	LinkID string `json:"link_id"`
}

type DeviceLinkStatusResponse struct {
	LinkID     string           `json:"link_id"`
	RegisterID string           `json:"register_id,omitempty"`
	Status     DeviceLinkStatus `json:"status"`
	DeviceID   string           `json:"device_id,omitempty"`
	ExpiresAt  int64            `json:"expires_at,omitempty"`
	ClaimedAt  int64            `json:"claimed_at,omitempty"`
}

// PendingLink represents a pairing transaction pending a terminal claim.
type PendingLink struct {
	LinkID          string             `json:"link_id"`
	TenantID        string             `json:"tenant_id"`
	CompanyID       string             `json:"company_id,omitempty"`
	RegisterID      string             `json:"register_id"`
	RegisterName    string             `json:"register_name,omitempty"`
	SiteID          string             `json:"site_id,omitempty"`
	Label           string             `json:"label,omitempty"`
	Method          DeviceLinkMethod   `json:"method"`
	PairingToken    string             `json:"pairing_token"`
	NumericCode     string             `json:"numeric_code,omitempty"`
	CreatedAt       time.Time          `json:"created_at,omitempty"`
	ExpiresAt       time.Time          `json:"expires_at"`
	Claimed         bool               `json:"claimed"`
	ClaimedAt       string             `json:"claimed_at,omitempty"`
	ClaimedBy       string             `json:"claimed_by,omitempty"`
	ClaimAttempts   int                `json:"claim_attempts"`
	ClientIP        string             `json:"client_ip,omitempty"`
	BrowserFP       *DeviceFingerprint `json:"browser_fp,omitempty"`
	FingerprintHash string             `json:"fingerprint_hash,omitempty"`
}
