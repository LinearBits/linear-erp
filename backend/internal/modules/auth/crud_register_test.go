package auth

import (
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{}
	svc := NewServices(
		testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)),
		userRepo,
	)
	RegisterCRUDServices(reg.Binder(), svc)

	for _, name := range []string{"User", "Role", "UserRole", "RoleTemplate", "UserPreference"} {
		if got := reg.Get(name); got == nil {
			t.Fatalf("expected %q registered on injected binder", name)
		}
		if crud.DefaultRegistry().Get(name) != nil {
			t.Fatalf("%q leaked onto process-wide DefaultRegistry", name)
		}
	}
}
