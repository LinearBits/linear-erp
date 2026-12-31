package mfa

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Keys of the security_settings JSON that only this package writes.
const (
	keyTwoFactor    = "two_factor_enabled"
	keyTOTPSecret   = "totp_secret"
	keyTOTPPending  = "totp_secret_pending"
	keyTOTPLastStep = "totp_last_step"
)

// serverManagedKeys are written only by the enrollment and verify paths. A
// client write of security_settings replaces the whole column, so without
// this the settings page wiped the TOTP secret right after enrollment
// (locking the user out) and any session could switch MFA off without a code.
var serverManagedKeys = map[string]bool{
	keyTwoFactor:     true,
	keyTOTPSecret:    true,
	keyTOTPPending:   true,
	keyTOTPLastStep:  true,
	keyRecoveryCodes: true,
}

func parseSettings(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil
	}
	return settings
}

func twoFactorOn(settings map[string]any) bool {
	enabled, _ := settings[keyTwoFactor].(bool)
	return enabled
}

func loginTenantID(user *types.User, expectedTenantID string) string {
	if tenantID := strings.TrimSpace(expectedTenantID); tenantID != "" {
		return tenantID
	}
	return strings.TrimSpace(user.TenantID)
}

// preferenceSettings reads the security settings stored in the user's
// preferences for tenantID; lookup failures read as none.
func (s *Service) preferenceSettings(ctx context.Context, user *types.User, tenantID string) map[string]any {
	if tenantID == "" {
		return nil
	}
	prefs, err := s.users.GetUserPreferences(ctx, tenantID, user.ID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.mfa.preference_settings_load_failed",
			slog.String("user_id", user.ID),
			slog.String("tenant_id", tenantID),
			logging.ErrorAttr(err),
		)
		return nil
	}
	if prefs == nil {
		return nil
	}
	return parseSettings(prefs.SecuritySettings)
}

// settingsTenantIDs lists the tenants whose preferences may hold the user's
// authenticator, in lookup order. Enrollment stores it under
// preferences.TenantID, which is not always the tenant being signed in to: an
// account invited into another tenant's company keeps it under its own
// tenant, and a tenant-less platform operator under the platform pseudo-tenant
// (the sign-in context carries no role yet, so preferences.TenantID cannot
// name it there).
func (s *Service) settingsTenantIDs(ctx context.Context, user *types.User, expectedTenantID string) []string {
	ids := []string{s.prefs.TenantID(ctx, user), loginTenantID(user, expectedTenantID)}
	if strings.TrimSpace(user.TenantID) == "" {
		ids = append(ids, preferences.PlatformOperatorTenantID)
	}
	return ids
}

// TwoFactorEnabled reports whether the user has turned on an authenticator,
// either on the account row or in their stored preferences.
func (s *Service) TwoFactorEnabled(ctx context.Context, user *types.User, expectedTenantID string) bool {
	if user == nil {
		return false
	}
	return twoFactorOn(s.resolveLoginSettings(ctx, user, expectedTenantID))
}

// resolveLoginSettings returns the settings a login-time code check reads:
// the first that have an authenticator turned on, else the first found.
func (s *Service) resolveLoginSettings(ctx context.Context, user *types.User, expectedTenantID string) map[string]any {
	_, settings := s.resolveLoginSettingsSource(ctx, user, expectedTenantID)
	return settings
}

// resolveLoginSettingsSource is resolveLoginSettings that also names the
// tenant whose preferences hold the settings ("" for the ones hydrated onto
// the user, which live under the user's own preference tenant).
func (s *Service) resolveLoginSettingsSource(ctx context.Context, user *types.User, expectedTenantID string) (string, map[string]any) {
	found := parseSettings(user.SecuritySettings)
	if twoFactorOn(found) {
		return "", found
	}
	foundTenant := ""
	seen := map[string]bool{"": true}
	for _, tenantID := range s.settingsTenantIDs(ctx, user, expectedTenantID) {
		if seen[tenantID] {
			continue
		}
		seen[tenantID] = true
		settings := s.preferenceSettings(ctx, user, tenantID)
		if twoFactorOn(settings) {
			return tenantID, settings
		}
		if len(found) == 0 {
			found, foundTenant = settings, tenantID
		}
	}
	return foundTenant, found
}

// loadSettings returns the user's stored security settings.
func (s *Service) loadSettings(ctx context.Context, user *types.User) (map[string]any, error) {
	if user == nil {
		return nil, apperr.Validation("user is required")
	}
	s.prefs.Hydrate(ctx, user)
	if settings := parseSettings(user.SecuritySettings); len(settings) > 0 {
		return settings, nil
	}
	tenantID := s.prefs.TenantID(ctx, user)
	if tenantID == "" {
		return map[string]any{}, nil
	}
	prefs, err := s.users.GetUserPreferences(ctx, tenantID, user.ID)
	if err != nil {
		return nil, err
	}
	if prefs == nil {
		return map[string]any{}, nil
	}
	return parseSettings(prefs.SecuritySettings), nil
}

// mergeSettings applies updates to the stored settings; a nil value deletes
// the key.
func (s *Service) mergeSettings(ctx context.Context, user *types.User, updates map[string]any) error {
	return s.mergeSettingsForTenant(ctx, user, "", updates)
}

// mergeSettingsForTenant applies updates to the stored settings held under
// sourceTenant (or the user's own preference tenant when empty).
func (s *Service) mergeSettingsForTenant(ctx context.Context, user *types.User, sourceTenant string, updates map[string]any) error {
	sourceTenant = strings.TrimSpace(sourceTenant)
	if sourceTenant != "" && sourceTenant != s.prefs.TenantID(ctx, user) {
		var current map[string]any
		prefs, err := s.users.GetUserPreferences(ctx, sourceTenant, user.ID)
		if err != nil {
			return err
		}
		if prefs != nil {
			current = parseSettings(prefs.SecuritySettings)
		}
		raw, err := overlay(current, updates, nil)
		if err != nil {
			return err
		}
		writeCtx := ctx
		if scope := tenant.FromContext(ctx); scope.TenantID == "" && !scope.IsSuperAdmin() {
			writeCtx = tenant.WithScope(ctx, tenant.Scope{TenantID: sourceTenant, UserID: user.ID})
		}
		_, err = s.users.MergeUserPreferences(writeCtx, sourceTenant, user.ID, types.UserPreferencesPatch{SecuritySettings: &raw})
		return err
	}
	current, err := s.loadSettings(ctx, user)
	if err != nil {
		return err
	}
	raw, err := overlay(current, updates, nil)
	if err != nil {
		return err
	}
	if err := s.prefs.Sync(ctx, user, types.UserPreferencesPatch{SecuritySettings: &raw}); err != nil {
		return err
	}
	// Keep the loaded user in step with what was stored: later checks in the
	// same request read user.SecuritySettings first.
	user.SecuritySettings = raw
	return nil
}

// MergeClientSettings overlays the client's security_settings keys on the
// stored ones, ignoring the keys this package manages.
func (s *Service) MergeClientSettings(ctx context.Context, user *types.User, raw json.RawMessage) (json.RawMessage, error) {
	var incoming map[string]any
	if err := json.Unmarshal(raw, &incoming); err != nil {
		return nil, apperr.Validation("security_settings must be an object")
	}
	current, err := s.loadSettings(ctx, user)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.user.security_settings_load_failed", "auth.mfa", "load_security_settings", err,
		)
	}
	return overlay(current, incoming, serverManagedKeys)
}

func overlay(current, updates map[string]any, skip map[string]bool) (json.RawMessage, error) {
	merged := make(map[string]any, len(current)+len(updates))
	for k, v := range current {
		merged[k] = v
	}
	for k, v := range updates {
		if skip[k] {
			continue
		}
		if v == nil {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return nil, apperr.Internal("encode security settings", err)
	}
	return raw, nil
}
