package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// pageStore tells whether the company's customer page is open.
type pageStore interface {
	CustomerPageOpen(ctx context.Context) (bool, error)
}

// guardPageAddress refuses a new email address on a customer's card from a
// caller who may not see what it opens: on an open customer page that address
// is sent a link to the customer's invoices, orders and purchases.
func (s *DefaultService) guardPageAddress(ctx context.Context, id string, data map[string]any) error {
	raw, sent := data["email"]
	address := strings.TrimSpace(conv.AsString(raw))
	pages, ok := s.custRepo.(pageStore)
	if !sent || address == "" || !ok {
		return nil
	}
	scope := tenant.FromContext(ctx)
	rows, _, err := s.crud.List(ctx, "Customer", map[string]any{
		"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		"__fields": []string{"id", "email"},
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return apperr.NotFound("Customer", id)
	}
	if strings.EqualFold(strings.TrimSpace(conv.AsString(rows[0]["email"])), address) {
		return nil
	}
	return mayGiveCustomerPage(ctx, s.authz, pages)
}

// mayGiveCustomerPage refuses a caller who may not see everything an open
// customer page shows, and who would decide which address opens it.
func mayGiveCustomerPage(ctx context.Context, authz plugincaps.AuthorizationPort, pages pageStore) error {
	open, err := pages.CustomerPageOpen(ctx)
	if err != nil || !open {
		return err
	}
	silent := plugincaps.WithSilentPermissionCheck(ctx)
	for _, papers := range []string{"invoice", "salesorder", "sale"} {
		if authz.CheckPermission(silent, papers, plugincaps.ActionView) != nil {
			return apperr.Forbidden("The email address on this card opens the customer's own page, with their invoices, orders and purchases. Your role does not show you those, so somebody who may see them has to do this.")
		}
	}
	return nil
}
