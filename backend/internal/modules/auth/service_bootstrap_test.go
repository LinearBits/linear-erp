package auth

import (
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBootstrapService(t *testing.T) {
	deps := testDeps(
		crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		&stubUserRepo{},
		platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0),
	)
	svc := BootstrapService(deps, &stubUserRepo{})
	if svc == nil {
		t.Fatal("expected service")
	}
}

func TestRegisterGlobalCRUDEntities(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{}
	svc := NewServices(
		testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)),
		userRepo,
	)
	RegisterGlobalCRUDEntities(testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)), svc)
}
