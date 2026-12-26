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

func TestBillBoxOfficeTicketAuthzAndWarehouseScope(t *testing.T) {
	t.Run("denies missing invoice:create", func(t *testing.T) {
		svc, repo, _ := billingFixture(t)
		withAuthz(svc, denyInvoiceCreateAuthz{})
		svc.invoices = &recordingInvoices{svc: svc, repo: repo}
		if _, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-1", "customer_id": "cu-1"}); !apperr.IsForbidden(err) {
			t.Fatalf("got %v, want forbidden", err)
		}
	})

	t.Run("denies out-of-scope warehouse", func(t *testing.T) {
		svc, repo, _ := billingFixture(t)
		withAuthz(svc, limitedBranchAuthz{})
		svc.invoices = &recordingInvoices{svc: svc, repo: repo}
		if _, err := svc.IssueNewTicket(txContext(), map[string]any{
			"ticket_type_id": "tt-1", "customer_id": "cu-1", "warehouse_id": "wh-main",
		}); !apperr.IsForbidden(err) {
			t.Fatalf("got %v, want forbidden", err)
		}
	})
}
