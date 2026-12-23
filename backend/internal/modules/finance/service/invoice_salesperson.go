package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// checkInvoiceSalesperson checks who a sales invoice says sold it. doc is the
// invoice as it will be, patch what is written. A credit note names nobody: it
// takes back what the invoice it credits earned. Nor does a supplier's bill.
func (s *DefaultService) checkInvoiceSalesperson(ctx context.Context, doc, patch map[string]any, kind invoicekind.Kind) error {
	raw, sent := patch[salesperson.Field]
	id := strings.TrimSpace(conv.AsString(doc[salesperson.Field]))
	if kind != invoicekind.Sales {
		if sent && strings.TrimSpace(conv.AsString(raw)) != "" {
			return apperr.Validation("only a sales invoice names a salesperson")
		}
		if sent || id != "" {
			patch[salesperson.Field], doc[salesperson.Field] = nil, nil
		}
		return nil
	}
	if !sent {
		return nil
	}
	if id == "" {
		patch[salesperson.Field], doc[salesperson.Field] = nil, nil
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(doc["tenant_id"]), conv.AsString(doc["company_id"]))
	if err != nil {
		return err
	}
	_, err = salesperson.Check(ctx, s.Repo(), resolved.TenantID, resolved.CompanyID, id)
	return err
}
