package auth

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type memoryUserPreferencesRepo struct {
	byKey map[string]*types.UserPreferences
}

func prefKey(tenantID, userID string) string {
	return tenantID + ":" + userID
}

func (r *memoryUserPreferencesRepo) seed(_ context.Context, tenantID, userID string, u *types.User) error {
	key := prefKey(tenantID, userID)
	if _, ok := r.byKey[key]; ok {
		return nil
	}
	r.byKey[key] = &types.UserPreferences{
		TenantID:                tenantID,
		UserID:                  userID,
		ThemePreferences:        u.ThemePreferences,
		LayoutSettings:          u.LayoutSettings,
		NotificationPreferences: u.NotificationPreferences,
	}
	return nil
}

func (r *memoryUserPreferencesRepo) get(_ context.Context, tenantID, userID string) (*types.UserPreferences, error) {
	p, ok := r.byKey[prefKey(tenantID, userID)]
	if !ok {
		return nil, nil
	}
	cp := *p
	return &cp, nil
}

func (r *memoryUserPreferencesRepo) merge(
	_ context.Context,
	tenantID, userID string,
	patch types.UserPreferencesPatch,
) (*types.UserPreferences, error) {
	key := prefKey(tenantID, userID)
	p := r.byKey[key]
	if p == nil {
		p = &types.UserPreferences{TenantID: tenantID, UserID: userID}
		r.byKey[key] = p
	}
	if patch.LayoutSettings != nil {
		p.LayoutSettings = *patch.LayoutSettings
	}
	return p, nil
}

type prefsTestUserRepo struct {
	stubUserRepo
	prefs *memoryUserPreferencesRepo
	user  *types.User
}

func (r *prefsTestUserRepo) FindByIDForAuth(_ context.Context, id string) (*types.User, error) {
	if r.user != nil && r.user.ID == id {
		cp := *r.user
		return &cp, nil
	}
	return nil, types.ErrUserNotFound
}

func (r *prefsTestUserRepo) GetUserPreferences(
	ctx context.Context,
	tenantID, userID string,
) (*types.UserPreferences, error) {
	return r.prefs.get(ctx, tenantID, userID)
}

func (r *prefsTestUserRepo) SeedUserPreferencesFromUser(
	ctx context.Context,
	tenantID, userID string,
	u *types.User,
) error {
	return r.prefs.seed(ctx, tenantID, userID, u)
}

func (r *prefsTestUserRepo) MergeUserPreferences(
	ctx context.Context,
	tenantID, userID string,
	patch types.UserPreferencesPatch,
) (*types.UserPreferences, error) {
	return r.prefs.merge(ctx, tenantID, userID, patch)
}

func (r *prefsTestUserRepo) UpdateMeProfile(context.Context, string, string, *bool, *bool, *bool, *bool) error {
	return nil
}

func TestUpdateCurrentUser_PreservesThemeOnFirstLayoutPatch(t *testing.T) {
	user := &types.User{
		ID:               "u1",
		TenantID:         "tenant-1",
		ThemePreferences: json.RawMessage(`{"theme":"dark"}`),
	}
	repo := &prefsTestUserRepo{
		prefs: &memoryUserPreferencesRepo{byKey: map[string]*types.UserPreferences{}},
		user:  user,
	}
	svc := NewServices(testDeps(newStubEntityRepo(), repo, nil), repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "u1"})

	layout := json.RawMessage(`{"sidebar_collapsed":true}`)
	updated, err := svc.Users.UpdateCurrentUser(ctx, "u1", types.UpdateCurrentUserRequest{LayoutSettings: layout})
	if err != nil {
		t.Fatalf("UpdateCurrentUser: %v", err)
	}
	if string(updated.ThemePreferences) != `{"theme":"dark"}` {
		t.Fatalf("theme wiped: %s", updated.ThemePreferences)
	}
	if string(updated.LayoutSettings) != string(layout) {
		t.Fatalf("layout not applied: %s", updated.LayoutSettings)
	}
}

func TestUpdateCurrentUser_RequiresTenantForPreferencePatch(t *testing.T) {
	user := &types.User{
		ID:       "u1",
		TenantID: "",
	}
	repo := &prefsTestUserRepo{
		prefs: &memoryUserPreferencesRepo{byKey: map[string]*types.UserPreferences{}},
		user:  user,
	}
	svc := NewServices(testDeps(newStubEntityRepo(), repo, nil), repo)

	layout := json.RawMessage(`{"sidebar_collapsed":true}`)
	_, err := svc.Users.UpdateCurrentUser(context.Background(), "u1", types.UpdateCurrentUserRequest{LayoutSettings: layout})
	if err == nil {
		t.Fatal("expected error when saving preferences without tenant")
	}
}

func TestUpdateCurrentUser_PlatformSuperUserSavesPreferencesWithoutTenant(t *testing.T) {
	user := &types.User{
		ID:       "u1",
		TenantID: "",
	}
	repo := &prefsTestUserRepo{
		prefs: &memoryUserPreferencesRepo{byKey: map[string]*types.UserPreferences{}},
		user:  user,
	}
	svc := NewServices(testDeps(newStubEntityRepo(), repo, nil), repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "u1",
		Role:   "platform_admin",
	})

	layout := json.RawMessage(`{"sidebar_collapsed":true}`)
	updated, err := svc.Users.UpdateCurrentUser(ctx, "u1", types.UpdateCurrentUserRequest{LayoutSettings: layout})
	if err != nil {
		t.Fatalf("UpdateCurrentUser: %v", err)
	}
	if string(updated.LayoutSettings) != string(layout) {
		t.Fatalf("layout not applied: %s", updated.LayoutSettings)
	}
	key := preferences.PlatformOperatorTenantID + ":u1"
	if repo.prefs.byKey[key] == nil {
		t.Fatal("expected preferences row under platform operator tenant bucket")
	}
}
