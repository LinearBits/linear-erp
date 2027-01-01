package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// systemCustomItemSKU identifies the company's system "Custom item" service
// product that ad-hoc non-inventory POS lines (alterations, delivery fees,
// unlisted misc items) record against so sale_items.product_id stays valid for
// receipts, returns, and reports without deducting stock.
const systemCustomItemSKU = "SYS-CUSTOM-ITEM"

const (
	maxCustomItemNameLen     = 200
	maxTaxExemptReasonLen    = 500
	maxTaxExemptCertLen      = 120
)

// validateCustomSaleItem checks that an ad-hoc custom line carries a name and
// a positive finite price and does not mix catalog-only fields.
func validateCustomSaleItem(index int, item types.ProcessSaleItem) error {
	name := strings.TrimSpace(item.ProductName)
	if name == "" {
		return apperr.Validation(fmt.Sprintf("line %d: custom item needs a description", index+1))
	}
	if len(name) > maxCustomItemNameLen {
		return apperr.Validation(fmt.Sprintf("line %d: custom item description is too long", index+1))
	}
	price := item.UnitPrice.InexactFloat64()
	if math.IsNaN(price) || math.IsInf(price, 0) || !item.UnitPrice.IsPositive() {
		return apperr.Validation(fmt.Sprintf("line %d: custom item needs a positive unit price", index+1))
	}
	if strings.TrimSpace(item.VariantID) != "" {
		return apperr.Validation(fmt.Sprintf("line %d: custom item cannot carry a variant_id", index+1))
	}
	if item.IsGiftCard || len(item.SerialNumbers) > 0 || len(item.Batches) > 0 ||
		len(item.ModifierOptionIDs) > 0 || strings.TrimSpace(item.AppointmentID) != "" {
		return apperr.Validation(fmt.Sprintf("line %d: custom item cannot carry tracking, modifiers, gift card, or booking fields", index+1))
	}
	return nil
}

// systemCustomItemProductID finds, or creates once per company, the system
// service product backing custom/open-price POS lines. It never tracks stock
// and stays hidden from the till's product grid.
func (s *DefaultService) systemCustomItemProductID(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID string,
) (string, error) {
	find := func() (string, error) {
		rows, _, err := repo.List(ctx, "Product", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "sku": systemCustomItemSKU,
			"include_archived": true, "__skip_total": true,
		}, 1, 0)
		if err != nil || len(rows) == 0 {
			return "", err
		}
		return crud.Stringify(rows[0]["id"]), nil
	}
	if id, err := find(); err != nil || id != "" {
		return id, err
	}
	if tx := db.TxFromContext(ctx); tx != nil {
		if _, err := tx.Exec(
			ctx,
			"SELECT pg_advisory_xact_lock(hashtextextended('system-custom-item-product:' || $1::text || ':' || $2::text, 0))",
			tenantID, companyID,
		); err != nil {
			return "", fmt.Errorf("lock custom item product: %w", err)
		}
		if id, err := find(); err != nil || id != "" {
			return id, err
		}
	}
	id := uuid.New().String()
	if _, err := createRecord(rulehooks.Settled(ctx), repo, "Product", map[string]any{
		"id":               id,
		"tenant_id":        tenantID,
		"company_id":       companyID,
		"name":             "Custom item",
		"sku":              systemCustomItemSKU,
		"product_type":     "service",
		"price":            0,
		"track_inventory":  false,
		"available_in_pos": false,
		"is_purchasable":   false,
		"is_sellable":      true,
		"is_active":        true,
		"description":      "Ad-hoc custom or open-price line rung up at the till (system product)",
	}); err != nil {
		return "", fmt.Errorf("add system custom item product: %w", err)
	}
	return id, nil
}

// consumeTaxExemptApproval enforces a mandatory manager PIN / approval token
// for every order-level tax-exempt override at the till, verifies the approver
// has POS approval authority (pos:approve or pos:admin), and records an audit
// trail. Unlike cashier discount caps, this gate always requires a verified
// manager token so every manual tax exemption is explicitly authorized.
func (s *DefaultService) consumeTaxExemptApproval(
	ctx context.Context,
	p saleParams,
) (*types.SaleTaxExemptOverride, error) {
	reason := strings.TrimSpace(p.TaxExemptReason)
	if reason == "" {
		return nil, apperr.Validation("a tax-exempt override requires a reason")
	}
	if len(reason) > maxTaxExemptReasonLen {
		return nil, apperr.Validation("tax-exempt reason is too long")
	}
	cert := strings.TrimSpace(p.TaxExemptCertificate)
	if len(cert) > maxTaxExemptCertLen {
		return nil, apperr.Validation("tax-exempt certificate number is too long")
	}

	resourceID := cmp.Or(strings.TrimSpace(p.SessionID), strings.TrimSpace(p.RegisterID))
	details := map[string]any{
		"approval_action": approval.ActionTaxExemptOverride,
		"resource_id":     resourceID,
	}
	refuse := func(code, msg string) error {
		out := map[string]any{"reason": code}
		for k, v := range details {
			out[k] = v
		}
		return apperr.Forbidden(msg).WithDetails(out)
	}

	if strings.TrimSpace(p.TaxExemptApprovalToken) == "" {
		return nil, refuse("approval_required", "a manager PIN is required to override tax exemption on this sale")
	}

	claims, err := approval.Consume(
		ctx,
		p.TaxExemptApprovalToken,
		p.TenantID,
		p.CompanyID,
		approval.Binding{
			Action:     approval.ActionTaxExemptOverride,
			ResourceID: resourceID,
		},
		time.Now(),
	)
	switch {
	case errors.Is(err, approval.ErrNonceClaim):
		return nil, err
	case err != nil:
		return nil, refuse("approval_refused", approval.RefusalMessage(err))
	}

	if err := s.verifyTaxExemptApprover(ctx, claims.AuthorityUserID(), p.TenantID, p.CompanyID); err != nil {
		return nil, refuse("approval_refused", "the approver does not have permission to authorize a tax-exempt override")
	}

	ref := "Tax-exempt override: " + reason
	if cert != "" {
		ref += " (Cert " + cert + ")"
	}
	if err := s.recordTillApproval(ctx, claims, ref); err != nil {
		return nil, err
	}

	logging.LogAuditTrail(ctx, "sales.tax_exempt.override_approved", "Sale", p.SaleID, "approve_tax_exempt",
		slog.String("session_id", p.SessionID),
		slog.String("reason", reason),
		slog.String("certificate", cert),
		slog.String("approver_user_id", claims.ApproverUserID),
	)

	return &types.SaleTaxExemptOverride{
		Reason:      reason,
		Certificate: cert,
		ApprovedBy:  claims.ApproverUserID,
	}, nil
}

func (s *DefaultService) verifyTaxExemptApprover(ctx context.Context, userID, tenantID, companyID string) error {
	if s.auth == nil {
		return apperr.Forbidden("authorization service unavailable")
	}
	for _, action := range []string{"approve", "admin"} {
		decision := s.auth.Authorize(ctx, plugincaps.AuthorizeRequest{
			UserID:    userID,
			TenantID:  tenantID,
			CompanyID: companyID,
			Resource:  "pos",
			Action:    action,
		})
		if decision.Allowed {
			return nil
		}
	}
	return apperr.Forbidden("approver lacks pos:approve or pos:admin authority")
}
