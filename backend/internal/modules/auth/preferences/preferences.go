// Package preferences loads and saves users' UI preferences.
package preferences

import (
	"context"
	"strings"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var errPreferencesTenantRequired = apperr.Validation("tenant_id is required to save user preferences")

// PlatformOperatorTenantID stores layout/theme prefs for cross-tenant
// platform admins whose JWT and user row carry no tenant_id. Not a real tenants row;
// user_preferences has no FK on tenant_id (000112).
// Matches the UUID conversion of __platform__ in migration 000241.
const PlatformOperatorTenantID = "8b266b9b-dc99-5dfe-941b-9d5564a15a09"

// Service reads and writes user_preferences rows.
type Service struct {
	users authrepo.UserRepository
}

// NewService returns a preferences Service over the user store.
func NewService(users authrepo.UserRepository) *Service {
	return &Service{users: users}
}

// TenantID resolves the tenant a user's preferences are stored under.
func (s *Service) TenantID(ctx context.Context, user *types.User) string {
	if user == nil {
		return ""
	}
	if tid := strings.TrimSpace(user.TenantID); tid != "" {
		return tid
	}
	if tid := strings.TrimSpace(user.DefaultTenantID); tid != "" {
		return tid
	}
	if tid := strings.TrimSpace(tenant.FromContext(ctx).TenantID); tid != "" {
		return tid
	}
	if tid, _ := s.users.ResolveTenantForUser(ctx, user.ID); tid != "" {
		return strings.TrimSpace(tid)
	}
	if tenant.FromContext(ctx).IsPlatformSuperUser() {
		return PlatformOperatorTenantID
	}
	return ""
}

// Hydrate copies the user's stored preferences onto user.
func (s *Service) Hydrate(ctx context.Context, user *types.User) {
	if user == nil {
		return
	}
	tenantID := s.TenantID(ctx, user)
	if tenantID == "" {
		return
	}
	prefs, err := s.users.GetUserPreferences(ctx, tenantID, user.ID)
	if err != nil || prefs == nil {
		return
	}
	prefs.ApplyToUser(user)
}

// PatchFromRequest collects the preference fields set on a profile update.
func PatchFromRequest(req types.UpdateCurrentUserRequest) types.UserPreferencesPatch {
	var patch types.UserPreferencesPatch
	if req.ThemePreferences != nil {
		raw := req.ThemePreferences
		patch.ThemePreferences = &raw
	}
	if req.LayoutSettings != nil {
		raw := req.LayoutSettings
		patch.LayoutSettings = &raw
	}
	if req.TableColumns != nil {
		raw := req.TableColumns
		patch.TableColumns = &raw
	}
	if req.PageVisits != nil {
		raw := req.PageVisits
		patch.PageVisits = &raw
	}
	if req.ViewPreferences != nil {
		raw := req.ViewPreferences
		patch.ViewPreferences = &raw
	}
	if req.AppSettings != nil {
		raw := req.AppSettings
		patch.AppSettings = &raw
	}
	if req.NotificationPreferences != nil {
		raw := req.NotificationPreferences
		patch.NotificationPreferences = &raw
	}
	if req.SecuritySettings != nil {
		raw := req.SecuritySettings
		patch.SecuritySettings = &raw
	}
	if req.ProfileSettings != nil {
		raw := req.ProfileSettings
		patch.ProfileSettings = &raw
	}
	if req.CurrentSession != nil {
		raw := req.CurrentSession
		patch.CurrentSession = &raw
	}
	if req.PosConfig != nil {
		raw := req.PosConfig
		patch.PosConfig = &raw
	}
	return patch
}

func patchHasContent(patch types.UserPreferencesPatch) bool {
	return patch.ThemePreferences != nil ||
		patch.LayoutSettings != nil ||
		patch.TableColumns != nil ||
		patch.PageVisits != nil ||
		patch.ViewPreferences != nil ||
		patch.AppSettings != nil ||
		patch.NotificationPreferences != nil ||
		patch.SecuritySettings != nil ||
		patch.ProfileSettings != nil ||
		patch.CurrentSession != nil ||
		patch.PosConfig != nil
}

// Sync merges patch into the user's stored preferences.
func (s *Service) Sync(ctx context.Context, user *types.User, patch types.UserPreferencesPatch) error {
	if user == nil || !patchHasContent(patch) {
		return nil
	}
	tenantID := s.TenantID(ctx, user)
	if tenantID == "" {
		return errPreferencesTenantRequired
	}
	existing, err := s.users.GetUserPreferences(ctx, tenantID, user.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		if err := s.users.SeedUserPreferencesFromUser(ctx, tenantID, user.ID, user); err != nil {
			return err
		}
	}
	_, err = s.users.MergeUserPreferences(ctx, tenantID, user.ID, patch)
	return err
}
