package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant/ipallowlist"
)

// PairingMode controls which pairing paths are available for terminals.
type PairingMode string

const (
	// PairingModeAny allows both admin-login and pairing-code paths (default).
	PairingModeAny PairingMode = "any"
	// PairingModeCodeOnly restricts to pairing-code claims only — admin cannot
	// bind a device directly from the POS terminal.
	PairingModeCodeOnly PairingMode = "code_only"
	// PairingModeAdminOnly restricts to admin-login bind only — no pairing codes.
	PairingModeAdminOnly PairingMode = "admin_only"
)

func (m PairingMode) IsValid() bool {
	return m == PairingModeAny || m == PairingModeCodeOnly || m == PairingModeAdminOnly
}

// TenantSecurityConfig holds per-tenant POS security settings.
type TenantSecurityConfig struct {
	TenantID            string      `json:"tenant_id"`
	PairingMode         PairingMode `json:"pairing_mode"`
	DeviceTTLDays       int         `json:"device_ttl_days"` // 0 = server default
	AllowedCIDRs        []string    `json:"allowed_cidrs"`
	FingerprintRequired bool        `json:"fingerprint_required"`
	UpdatedAt           time.Time   `json:"updated_at"`
	UpdatedBy           string      `json:"updated_by,omitempty"`
}

// DefaultTenantSecurityConfig returns the default config for tenants without explicit settings.
func DefaultTenantSecurityConfig(tenantID string) TenantSecurityConfig {
	return TenantSecurityConfig{
		TenantID:            tenantID,
		PairingMode:         PairingModeAny,
		DeviceTTLDays:       0,
		AllowedCIDRs:        nil,
		FingerprintRequired: false,
	}
}

// EffectiveDeviceTTL returns the configured TTL, or the server default when 0.
func (c TenantSecurityConfig) EffectiveDeviceTTL(serverDefault time.Duration) time.Duration {
	if c.DeviceTTLDays > 0 {
		return time.Duration(c.DeviceTTLDays) * 24 * time.Hour
	}
	return serverDefault
}

// IsIPAllowed checks whether the client IP is within the allowed CIDR ranges.
// Returns true when AllowedCIDRs is empty (no restriction).
func (c TenantSecurityConfig) IsIPAllowed(clientIP string) bool {
	return ipallowlist.IsAllowed(clientIP, c.AllowedCIDRs)
}
