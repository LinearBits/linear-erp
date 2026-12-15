package auth

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type benchmarkUserRepo struct {
	stubUserRepo
	access []types.UserCompanyAccess
}

func (r *benchmarkUserRepo) GetCompanyAccess(ctx context.Context, userID string) ([]types.UserCompanyAccess, error) {
	return r.access, nil
}

func BenchmarkGetUserCompanies_Batched(b *testing.B) {
	entityRepo := newStubEntityRepo()
	entityRepo.data["Company"] = map[string]map[string]any{}
	access := make([]types.UserCompanyAccess, 0, 250)
	for i := 0; i < 250; i++ {
		id := fmt.Sprintf("c-%d", i)
		entityRepo.data["Company"][id] = map[string]any{"id": id, "name": "Company " + id}
		access = append(access, types.UserCompanyAccess{UserID: "u-1", CompanyID: id})
	}
	userRepo := &benchmarkUserRepo{access: access}
	svc := NewServices(testDeps(entityRepo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:   "u-1",
		TenantID: "t-1",
		Role:     "admin",
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = svc.Users.GetUserCompanies(ctx, "u-1")
	}
}
