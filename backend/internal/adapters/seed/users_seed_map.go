package seed

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

type seedUser struct {
	ID                  string
	TenantID            string
	Email               string
	PasswordHash        string
	FullName            string
	Status              string
	DefaultTenantID     string
	DefaultCompanyID    string
	EmployeeID          string
	Position            string
	DepartmentName      string
	EmployeeNumber      string
	BadgeID             string
	Barcode             string
	Mobile              string
	AvatarURL           string
	CurrentSession      json.RawMessage
	LinearBitsMember    bool
	HireDate            *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	OnboardingCompleted *bool
	IsVerified          *bool
}

// ValidateUsersJSON checks required fields (id, email), email format, and seed metadata.
// Role assignments belong in user_roles.json — users.json must not carry role_type or role.
func ValidateUsersJSON(raw []map[string]any) error {
	for i, r := range raw {
		id := strVal(r["id"])
		email := normalizeEmail(strVal(r["email"]))
		if isLinearBitsMemberRecord(r) {
			if strVal(r["password"]) != "" || strVal(r["seed_role"]) != "" {
				return fmt.Errorf(
					"users seed: user %q (index %d): a linearbits_member account signs in through LinearBits; remove its password and seed_role",
					id,
					i,
				)
			}
		}
		if pw := strVal(r["password"]); pw == "REPLACE_ME" {
			if strings.ToLower(strings.TrimSpace(strVal(r["seed_role"]))) != "tenant_demo" {
				return fmt.Errorf(
					"users seed: user %q (index %d): password must not be REPLACE_ME; set a real password in users.json",
					id,
					i,
				)
			}
		}
		if sr := strings.ToLower(strings.TrimSpace(strVal(r["seed_role"]))); sr != "" {
			validSeedRoles := map[string]struct{}{
				"platform_bootstrap": {}, "tenant_demo": {},
			}
			if _, ok := validSeedRoles[sr]; !ok {
				return fmt.Errorf(
					"users seed: user %q (index %d): unknown seed_role %q (valid: platform_bootstrap, tenant_demo, or omit)",
					id,
					i,
					sr,
				)
			}
		}
		if id == "" {
			return fmt.Errorf("users seed: user at index %d: missing or empty required field %q", i, "id")
		}
		if email == "" {
			return fmt.Errorf("users seed: user %q (index %d): missing or empty required field %q", id, i, "email")
		}
		if !validation.EmailRegexp.MatchString(email) {
			return fmt.Errorf("users seed: user %q (index %d): invalid email format %q", id, i, email)
		}
		tenantID := strVal(r["tenant_id"])
		if legacyRole := strVal(r["role_type"]); legacyRole != "" {
			return fmt.Errorf(
				"users seed: user %q (index %d): role_type is not allowed in users.json; assign roles via user_roles.json",
				id,
				i,
			)
		}
		if legacyRole := strVal(r["role"]); legacyRole != "" {
			return fmt.Errorf(
				"users seed: user %q (index %d): role is not allowed in users.json; assign roles via user_roles.json",
				id,
				i,
			)
		}
		// Platform bootstrap users may legitimately have no tenant_id (cross-tenant operators).
		isPlatformBootstrap := strings.EqualFold(strings.TrimSpace(strVal(r["seed_role"])), "platform_bootstrap")
		if tenantID == "" && !isPlatformBootstrap {
			return fmt.Errorf(
				"users seed: user %q (index %d): missing or empty required field %q (set seed_role=platform_bootstrap for cross-tenant platform admins)",
				id,
				i,
				"tenant_id",
			)
		}
	}
	return nil
}

func mapRawUserToModel(r map[string]any, overrideDemo, overrideDevPassword string, strict bool) (*seedUser, error) {
	id, _ := r["id"].(string)
	tenantID, _ := r["tenant_id"].(string)
	email := normalizeEmail(strVal(r["email"]))
	fullName, _ := r["full_name"].(string)
	password := strVal(r["password"])
	seedRole := strings.ToLower(strings.TrimSpace(strVal(r["seed_role"])))
	member := isLinearBitsMemberRecord(r)

	if overrideDevPassword != "" {
		password = overrideDevPassword
	}
	if seedRole == "tenant_demo" && overrideDemo != "" {
		password = overrideDemo
	}
	if member {
		password = ""
	} else if password == "" || password == "REPLACE_ME" {
		if seedRole == "tenant_demo" {
			return nil, fmt.Errorf(
				"password must be set via SEED_DEMO_USER_PASSWORD for seed_role=tenant_demo; cannot use placeholder",
			)
		}
		return nil, fmt.Errorf(
			"password must be set via SEED_DEV_USER_PASSWORD, or in users.json; built-in defaults are not used",
		)
	}
	if SecretsRequired() && isKnownDevSeedPassword(password) {
		return nil, fmt.Errorf("refusing known development seed password outside local development")
	}

	var hash []byte
	var err error
	if !member {
		hash, err = bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("hash password: %w", err)
		}
	}

	status := strVal(r["status"])
	if status == "" {
		status = "active"
	}

	var currentSessionJSON json.RawMessage
	if cs, ok := r["current_session"]; ok && cs != nil {
		if b, jErr := json.Marshal(cs); jErr == nil {
			currentSessionJSON = b
		}
	}

	u := &seedUser{
		ID:               id,
		TenantID:         tenantID,
		Email:            email,
		PasswordHash:     string(hash),
		FullName:         fullName,
		Status:           status,
		DefaultTenantID:  strVal(r["default_tenant_id"]),
		DefaultCompanyID: strVal(r["default_company_id"]),
		EmployeeID:       strVal(r["employee_id"]),
		Position:         strVal(r["position"]),
		DepartmentName:   strVal(r["department_name"]),
		EmployeeNumber:   strVal(r["employee_number"]),
		BadgeID:          strVal(r["badge_id"]),
		Barcode:          strVal(r["barcode"]),
		Mobile:           strVal(r["mobile"]),
		AvatarURL:        strVal(r["avatar_url"]),
		CurrentSession:   currentSessionJSON,
		LinearBitsMember: member,
	}

	if hd := strVal(r["hire_date"]); hd != "" {
		if t, tErr := time.Parse("2006-01-02", hd); tErr == nil {
			u.HireDate = &t
		}
	}

	u.CreatedAt, err = parseTimeWithPolicy(strVal(r["created_date"]), time.Now(), strict, "created_date")
	if err != nil {
		return nil, err
	}
	u.UpdatedAt, err = parseTimeWithPolicy(strVal(r["updated_date"]), time.Now(), strict, "updated_date")
	if err != nil {
		return nil, err
	}

	u.OnboardingCompleted = boolPtr(r["onboarding_completed"])
	u.IsVerified = boolPtr(r["is_verified"])

	return u, nil
}

// isLinearBitsMemberRecord is a users.json row of a LinearBits member: an
// account without a password, linked to the member's verified identity when
// they sign in through LinearBits.
func isLinearBitsMemberRecord(r map[string]any) bool {
	member, _ := r["linearbits_member"].(bool)
	return member
}

func hasTenantDemoSeedUser(raw []map[string]any) bool {
	for _, r := range raw {
		if strings.ToLower(strings.TrimSpace(strVal(r["seed_role"]))) == "tenant_demo" {
			return true
		}
	}
	return false
}

func boolPtr(v any) *bool {
	if v == nil {
		return nil
	}
	b, ok := v.(bool)
	if !ok {
		return nil
	}
	return &b
}

func parseTimeWithPolicy(s string, def time.Time, strict bool, field string) (time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return def, nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	if strict {
		return time.Time{}, fmt.Errorf("invalid datetime for %s: %q", field, s)
	}
	return def, nil
}

func nullableString(s string) any {
	return conv.NullIfEmpty(s)
}

func nullableJSON(b json.RawMessage) any {
	return conv.NullIfEmptyBytes(b)
}

func normalizeEmail(v string) string {
	return strings.ToLower(strings.TrimSpace(v))
}

func choosePreferredUserRecord(existing, candidate map[string]any) map[string]any {
	existingScope := 0
	if strVal(existing["tenant_id"]) != "" {
		existingScope++
	}
	if strVal(existing["default_company_id"]) != "" {
		existingScope++
	}
	candidateScope := 0
	if strVal(candidate["tenant_id"]) != "" {
		candidateScope++
	}
	if strVal(candidate["default_company_id"]) != "" {
		candidateScope++
	}
	if candidateScope > existingScope {
		return candidate
	}
	return existing
}

// knownDevSeedPasswordSHA256 is SHA-256 of the historic local-dev seed password.
// The plaintext is not compiled into this package.
//
//nolint:gosec // G101: SHA-256 digest constant for dev seed check.
const knownDevSeedPasswordSHA256 = "7303ffa034ba22ee4c6140bdb795855fd9f0a2105decd03da3060872e321a786"

func isKnownDevSeedPassword(password string) bool {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:]) == knownDevSeedPasswordSHA256
}
