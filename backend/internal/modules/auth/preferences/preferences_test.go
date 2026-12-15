package preferences

import (
	"context"
	"encoding/json"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

func TestPreferencesPatchFromRequest_MapsNotificationPreferences(t *testing.T) {
	notif := json.RawMessage(`{"inApp":{"orders":true}}`)

	fromNotif := PatchFromRequest(types.UpdateCurrentUserRequest{
		NotificationPreferences: notif,
	})
	if fromNotif.NotificationPreferences == nil || string(*fromNotif.NotificationPreferences) != string(notif) {
		t.Fatalf("expected notification_preferences patch, got %#v", fromNotif.NotificationPreferences)
	}
}

func TestPreferencesPatchFromRequest_IncludesLayoutAndSecurity(t *testing.T) {
	layout := json.RawMessage(`{"sidebar_collapsed":true}`)
	security := json.RawMessage(`{"two_factor_enabled":true}`)
	profile := json.RawMessage(`{"timezone":"Africa/Cairo"}`)

	patch := PatchFromRequest(types.UpdateCurrentUserRequest{
		LayoutSettings:   layout,
		SecuritySettings: security,
		ProfileSettings:  profile,
	})

	if patch.LayoutSettings == nil || string(*patch.LayoutSettings) != string(layout) {
		t.Fatalf("layout patch missing: %#v", patch.LayoutSettings)
	}
	if patch.SecuritySettings == nil || string(*patch.SecuritySettings) != string(security) {
		t.Fatalf("security patch missing: %#v", patch.SecuritySettings)
	}
	if patch.ProfileSettings == nil || string(*patch.ProfileSettings) != string(profile) {
		t.Fatalf("profile patch missing: %#v", patch.ProfileSettings)
	}
}

type noTenantUsers struct{ authrepo.UserRepository }

func (noTenantUsers) ResolveTenantForUser(context.Context, string) (string, error) { return "", nil }

func TestUnscopedPlatformPreferencesUseUUIDNamespace(t *testing.T) {
	svc := NewService(noTenantUsers{})
	user := &types.User{ID: "operator"}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "platform_admin"})
	id := svc.TenantID(ctx, user)
	if _, err := uuid.Parse(id); err != nil {
		t.Fatalf("platform preference namespace must fit the tenant_id UUID column: %v", err)
	}
	if svc.TenantID(context.Background(), user) != "" {
		t.Fatal("tenant users must not inherit platform preferences")
	}
}
