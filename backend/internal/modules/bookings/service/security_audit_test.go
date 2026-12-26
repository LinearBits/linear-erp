package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type denyInvoiceCreateAuthz struct{ allowInvoiceAuthz }

func (denyInvoiceCreateAuthz) CheckPermission(_ context.Context, resource, action string) error {
	if resource == "invoice" && action == plugincaps.ActionCreate {
		return apperr.Forbidden("no invoice:create")
	}
	return nil
}

type limitedBranchAuthz struct{ allowInvoiceAuthz }

func (limitedBranchAuthz) BranchLimit(context.Context, string, string) ([]string, bool) {
	return []string{"wh-other"}, true
}

func withAuthz(svc *Service, authz plugincaps.AuthorizationPort) {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authz)
	svc.deps.Registry = reg
}

func TestBookingRaiseInvoiceAuthzAndWarehouseScope(t *testing.T) {
	t.Run("denies missing invoice:create", func(t *testing.T) {
		svc, repo, _ := bookingFixture(t)
		withAuthz(svc, denyInvoiceCreateAuthz{})
		if _, err := svc.raiseInvoice(txContext(), appointment(t, repo, "ap-1"), bookingLine{label: "Cut", price: 40}); !apperr.IsForbidden(err) {
			t.Fatalf("got %v, want forbidden", err)
		}
	})

	t.Run("denies out-of-scope warehouse", func(t *testing.T) {
		svc, repo, _ := bookingFixture(t)
		withAuthz(svc, limitedBranchAuthz{})
		if _, err := svc.raiseInvoice(txContext(), appointment(t, repo, "ap-1"), bookingLine{
			label: "Cut", price: 40, units: plugincaps.UnitPick{WarehouseID: "wh-main"},
		}); !apperr.IsForbidden(err) {
			t.Fatalf("got %v, want forbidden", err)
		}
	})

	t.Run("no-show leaves fee open when caller lacks invoice:create", func(t *testing.T) {
		svc, repo, invoices, ctx := noShowFixture(t, "25")
		withAuthz(svc, denyInvoiceCreateAuthz{})
		data := appointment(t, repo, "ap-1")
		if err := svc.MarkNoShow(ctx, data); err != nil {
			t.Fatalf("MarkNoShow: %v", err)
		}
		if invoices.calls != 0 || data["cancellation_status"] != cancellationOpen {
			t.Fatalf("calls=%d status=%v, want 0 and open", invoices.calls, data["cancellation_status"])
		}
	})
}
