package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// packReceiptTemplateNamespace derives the id a company's copy of a pack's
// receipt template has, so applying the pack again finds the one it made.
var packReceiptTemplateNamespace = uuid.MustParse("5d0b52a4-0d0e-5f1c-9a37-3c1f1c8e2b61")

// InstallPackReceiptTemplate creates an industry pack's receipt template in
// the caller's company, through the receipt template service. It becomes the
// company's default receipt when the company has none.
func InstallPackReceiptTemplate(ctx context.Context, templates crud.Service, repo plugincaps.CRUDPort, b industrypacks.Bundle) (industrypacks.Outcome, error) {
	if b.Kind != industrypacks.KindReceiptTemplate || b.Receipt == nil {
		return industrypacks.Outcome{}, fmt.Errorf("bundle %s is not a receipt template", b.ID)
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return industrypacks.Outcome{}, apperr.Validation("select a company to add receipt templates to")
	}
	id := uuid.NewSHA1(packReceiptTemplateNamespace, []byte(scope.CompanyID+":"+b.ID)).String()
	existing, err := repo.Get(ctx, "ReceiptTemplate", id)
	if err != nil && !apperr.IsNotFound(err) {
		return industrypacks.Outcome{}, err
	}
	if existing != nil {
		return industrypacks.Outcome{Status: industrypacks.StatusAlreadyPresent}, nil
	}
	defaults, _, err := repo.List(ctx, "ReceiptTemplate", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"is_default": true, "is_active": true, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return industrypacks.Outcome{}, err
	}
	r := b.Receipt
	if _, err := templates.Create(ctx, map[string]any{
		"id":                  id,
		"tenant_id":           scope.TenantID,
		"company_id":          scope.CompanyID,
		"name":                b.Name,
		"paper_size":          r.PaperSize,
		"font_size":           r.FontSize,
		"header_text":         optionalText(r.HeaderText),
		"footer_text":         optionalText(r.FooterText),
		"promotional_message": optionalText(r.PromotionalMessage),
		"show_company_logo":   r.ShowCompanyLogo,
		"show_barcode":        r.ShowBarcode,
		"show_customer_info":  r.ShowCustomerInfo,
		"show_cashier_name":   r.ShowCashierName,
		"is_default":          len(defaults) == 0,
		"is_active":           true,
	}); err != nil {
		// Another apply created the company's copy first.
		if pgerr.IsUniqueConflict(err) {
			if row, getErr := repo.Get(ctx, "ReceiptTemplate", id); getErr == nil && row != nil {
				return industrypacks.Outcome{Status: industrypacks.StatusAlreadyPresent}, nil
			}
		}
		return industrypacks.Outcome{}, err
	}
	if len(defaults) > 0 {
		return industrypacks.Outcome{Status: industrypacks.StatusApplied, Reason: "your current default receipt stays the default"}, nil
	}
	return industrypacks.Outcome{Status: industrypacks.StatusApplied, Reason: "now the company's default receipt"}, nil
}

func optionalText(text *string) any {
	if text == nil {
		return nil
	}
	return *text
}
