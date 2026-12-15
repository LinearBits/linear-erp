package loyalty

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scopeCaptureLoyaltyService struct {
	types.Service
	called bool
	scope  tenant.Scope
}

func (s *scopeCaptureLoyaltyService) ReverseSale(ctx context.Context, _, _, _ string) error {
	s.called = true
	s.scope = tenant.FromContext(ctx)
	return nil
}

func (s *scopeCaptureLoyaltyService) RestoreReturnPoints(context.Context, string, string, string, string, float64) (float64, error) {
	s.called = true
	return 0, nil
}

func TestLoyaltyPointsPortChecksCompanyAdoption(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
		checked := false
		ctx = tenant.WithCompanyAccessChecker(ctx, func(_ context.Context, companyID string) (bool, error) {
			checked = true
			if companyID != "c1" {
				t.Fatalf("checked company %q", companyID)
			}
			return allowed, nil
		})
		svc := &scopeCaptureLoyaltyService{}
		err := NewLoyaltyPointsPort(svc, nil).ReverseSale(ctx, "t1", "c1", "customer-1", "sale-1")
		if !checked {
			t.Fatal("company membership was not checked")
		}
		if allowed {
			if err != nil || !svc.called || svc.scope.TenantID != "t1" || svc.scope.CompanyID != "c1" {
				t.Fatalf("allowed adoption err=%v called=%v scope=%+v", err, svc.called, svc.scope)
			}
		} else if !apperr.IsForbidden(err) || svc.called {
			t.Fatalf("denied adoption err=%v called=%v", err, svc.called)
		}
	}
}

func TestLoyaltyPointsPortRejectsScopeMismatch(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, method := range []string{"reverse sale", "restore return"} {
		for _, scope := range []struct{ tenantID, companyID string }{{"t2", "c1"}, {"t1", "c2"}} {
			t.Run(method+"/"+scope.tenantID+"/"+scope.companyID, func(t *testing.T) {
				svc := &scopeCaptureLoyaltyService{}
				port := NewLoyaltyPointsPort(svc, nil)
				var err error
				if method == "reverse sale" {
					err = port.ReverseSale(ctx, scope.tenantID, scope.companyID, "customer-1", "sale-1")
				} else {
					_, err = port.RestoreReturnPoints(ctx, scope.tenantID, scope.companyID, "customer-1", "sale-1", "return-1", 10)
				}
				if !apperr.IsForbidden(err) || svc.called {
					t.Fatalf("scope mismatch err=%v service called=%v", err, svc.called)
				}
			})
		}
	}
}
