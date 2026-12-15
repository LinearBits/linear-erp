package auth

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type allowAllLimiter struct{}

func (allowAllLimiter) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return true, nil
}

func TestServices_RBAC_UsesRateLimiterOption(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)), userRepo, WithRateLimiter(allowAllLimiter{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "manager"})
	res, err := svc.RBAC.CheckRoleSwitchRateLimit(ctx, authtypes.CheckRoleSwitchRateLimitRequest{UserID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["allowed"] != true {
		t.Fatalf("res=%+v", res.Data)
	}
}

func TestRequireManagedUserTarget_SelfAccess(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "cashier"})
	got, err := access.RequireManagedUserTarget(ctx, "")
	if err != nil || got != "u1" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}
