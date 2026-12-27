package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/loyaltyprogram"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func companyRedemptionRate(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string) (float64, error) {
	return loyaltyprogram.RedemptionRate(ctx, repo, tenantID, companyID)
}

// customerLoyaltyAccount returns the customer's active loyalty account in the
// company (the loyalty module keeps one per tenant, company and customer).
func customerLoyaltyAccount(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, customerID string) (map[string]any, error) {
	rows, _, err := repo.List(ctx, "LoyaltyAccount", map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"customer_id":  customerID,
		"__skip_total": true,
	}, 10, 0)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if conv.ToBool(row["voided"]) || conv.ToBool(row["archived"]) {
			continue
		}
		return row, nil
	}
	return nil, nil
}

// customerLoyaltyTier is the customer's tier as the rules spell it, in lower
// case, and empty without an account.
func customerLoyaltyTier(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, customerID string) (string, error) {
	if customerID == "" {
		return "", nil
	}
	account, err := customerLoyaltyAccount(ctx, repo, tenantID, companyID, customerID)
	return strings.ToLower(strings.TrimSpace(conv.AsString(account["tier"]))), err
}
