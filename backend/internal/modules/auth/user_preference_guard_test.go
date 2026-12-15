package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// user_preferences is account data: auth declares it (the kernel keeps it when
// no CRM suite is built), read-only, with no status and no pref_key filter.
func TestAuthManifest_UserPreferenceIsReadOnly(t *testing.T) {
	t.Parallel()
	for _, entity := range authManifest.Entities {
		if entity.Name != "userpreference" {
			continue
		}
		if entity.Table != "user_preferences" {
			t.Fatalf("userpreference table = %q", entity.Table)
		}
		if !entity.ReadOnly {
			t.Fatal("user preference must be read-only")
		}
		if entity.PolicyFlags != pluginkit.FlagTenantScoped {
			t.Fatalf("userpreference policy flags = %v, want tenant scope", entity.PolicyFlags)
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("user preference must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		for _, field := range entity.AllowedFilterFields {
			if field == "pref_key" {
				t.Fatal("pref_key is not a column")
			}
		}
		return
	}
	t.Fatal("userpreference entity missing from auth manifest")
}

func TestUserPreferenceGenericWriteIsRefused(t *testing.T) {
	svc := newUserPreferenceService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository())}))
	ctx := context.Background()
	if _, err := svc.Create(ctx, map[string]any{"user_id": "u1", "status": "active"}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.Update(ctx, "p1", map[string]any{"layout_settings": map[string]any{"theme": "dark"}}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.Delete(ctx, "p1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	if _, err := svc.Archive(ctx, "p1"); err == nil {
		t.Fatal("a generic archive must be refused")
	}
}
