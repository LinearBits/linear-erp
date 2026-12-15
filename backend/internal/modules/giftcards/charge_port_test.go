package giftcards

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scopeCaptureGiftCardService struct {
	types.Service
	called   bool
	tenantID string
	scope    tenant.Scope
}

func (s *scopeCaptureGiftCardService) ChargeCardByID(ctx context.Context, tenantID, _, _ string, _ float64, _, _ string) error {
	s.called = true
	s.tenantID = tenantID
	s.scope = tenant.FromContext(ctx)
	return nil
}

func (s *scopeCaptureGiftCardService) RefundCharges(context.Context, string, string, string) (float64, error) {
	s.called = true
	return 0, nil
}

func TestGiftCardPortChecksCompanyAdoptionAndResolvedTenant(t *testing.T) {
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
		svc := &scopeCaptureGiftCardService{}
		err := NewGiftCardPort(svc).ChargeByID(ctx, "", "c1", "card-1", "token", 10, "SALE", "sale-1")
		if !checked {
			t.Fatal("company membership was not checked")
		}
		if allowed {
			if err != nil || !svc.called || svc.tenantID != "t1" || svc.scope.TenantID != "t1" || svc.scope.CompanyID != "c1" {
				t.Fatalf("allowed adoption err=%v called=%v tenant=%q scope=%+v", err, svc.called, svc.tenantID, svc.scope)
			}
		} else if !apperr.IsForbidden(err) || svc.called {
			t.Fatalf("denied adoption err=%v called=%v", err, svc.called)
		}
	}
}

func (s *scopeCaptureGiftCardService) IssueForReference(context.Context, string, types.IssueRequest) (*types.IssueResult, error) {
	s.called = true
	return &types.IssueResult{Card: &types.GiftCard{}}, nil
}

func (s *scopeCaptureGiftCardService) VoidIssue(context.Context, string, string, string) (float64, error) {
	s.called = true
	return 0, nil
}

func TestGiftCardPortRejectsScopeMismatch(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, method := range []string{"charge", "refund", "issue", "void"} {
		for _, requested := range []struct{ tenantID, companyID string }{{"t2", "c1"}, {"t1", "c2"}} {
			t.Run(method+"/"+requested.tenantID+"/"+requested.companyID, func(t *testing.T) {
				svc := &scopeCaptureGiftCardService{}
				port := NewGiftCardPort(svc)
				var err error
				switch method {
				case "charge":
					err = port.ChargeByID(ctx, requested.tenantID, requested.companyID, "card-1", "token", 10, "SALE", "sale-1")
				case "refund":
					_, err = port.RefundCharges(ctx, requested.tenantID, requested.companyID, "SALE", "sale-1")
				case "issue":
					_, err = port.IssueCard(ctx, plugincaps.GiftCardIssueRequest{TenantID: requested.tenantID, CompanyID: requested.companyID})
				case "void":
					_, err = port.VoidIssue(ctx, requested.tenantID, requested.companyID, "SALE", "sale-1")
				}
				if !apperr.IsForbidden(err) || svc.called {
					t.Fatalf("scope mismatch err=%v service called=%v", err, svc.called)
				}
			})
		}
	}
}
