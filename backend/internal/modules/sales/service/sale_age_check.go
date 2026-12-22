package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// checkSaleAge refuses a sale with a product that needs an age check unless
// the cashier checked the buyer to be old enough. A sale an offline till
// already handed over is booked anyway and marked as not checked: refusing it
// would only lose the record of it.
func checkSaleAge(p saleParams) (saleParams, error) {
	check := types.SaleAgeCheck{VerifiedAge: p.VerifiedAge, CashierID: p.CashierID, CashierName: p.CashierName}
	seen := map[string]bool{}
	var productIDs []string
	for _, item := range p.Items {
		product := p.ProductByID[item.ProductID]
		if product == nil || product.RequiredAge() == 0 || seen[product.ID] {
			continue
		}
		seen[product.ID] = true
		check.MinAge = max(check.MinAge, product.RequiredAge())
		check.Products = append(check.Products, product.Name)
		productIDs = append(productIDs, product.ID)
	}
	if check.MinAge == 0 {
		return p, nil
	}
	check.Verified = p.VerifiedAge >= check.MinAge
	if !check.Verified && p.QueuedAt == nil {
		return p, apperr.Validation(fmt.Sprintf("%s may only be sold to buyers of %d or older: check the buyer's ID",
			strings.Join(check.Products, ", "), check.MinAge)).
			WithDetails(map[string]any{"reason": "age_verification_required", "min_age": check.MinAge, "product_ids": productIDs})
	}
	p.AgeCheck = &check
	return p, nil
}

// auditSaleAge records who checked the buyer's age for a sale that needed it,
// or that nobody did. The birth date is never known to the server.
func (s *DefaultService) auditSaleAge(ctx context.Context, p saleParams) {
	if p.AgeCheck == nil {
		return
	}
	action := "sale_age_checked"
	if !p.AgeCheck.Verified {
		action = "sale_age_not_checked"
	}
	s.WriteAudit(ctx, action, p.SaleID, map[string]any{
		"tenant_id": p.TenantID, "company_id": p.CompanyID, "register_id": p.RegisterID, "session_id": p.SessionID,
		"user_id": tenant.FromContext(ctx).UserID, "cashier_id": p.CashierID, "cashier_name": p.CashierName,
		"min_age": p.AgeCheck.MinAge, "verified_age": p.AgeCheck.VerifiedAge, "products": p.AgeCheck.Products,
		"checked_at": p.Now, "queued_at": p.QueuedAt,
	})
}
