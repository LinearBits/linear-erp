package service

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// How a plan's renewals book their revenue (subscription_plans
// .revenue_recognition). Immediate, every plan's unless it opts in, books
// the whole billed period on the invoice date; deferred books it to
// deferred revenue and finance recognises it month by month over the
// period the invoice bills.
const (
	PlanRevenueImmediate = "immediate"
	PlanRevenueDeferred  = "deferred"
)

// deferredRevenueSymbol is finance's posting account a deferred renewal
// books to.
const deferredRevenueSymbol = "deferred_revenue"

// normalizePlanRevenueRecognition defaults a new plan to immediate and
// checks a supplied value; a blank one is immediate.
func normalizePlanRevenueRecognition(data map[string]any, isUpdate bool) error {
	raw, supplied := data["revenue_recognition"]
	if !supplied {
		if !isUpdate {
			data["revenue_recognition"] = PlanRevenueImmediate
		}
		return nil
	}
	switch mode := strings.ToLower(strings.TrimSpace(conv.AsString(raw))); mode {
	case "":
		data["revenue_recognition"] = PlanRevenueImmediate
	case PlanRevenueImmediate, PlanRevenueDeferred:
		data["revenue_recognition"] = mode
	default:
		return apperr.Validation("revenue_recognition must be immediate (on the invoice date) or deferred (spread over the billing period)")
	}
	return nil
}

// errNoDeferredRevenueAccount is the refusal of a plan set to spread its
// revenue in a company whose books have nowhere to defer it.
var errNoDeferredRevenueAccount = apperr.Validation(
	"spreading revenue over the billing period books it to a deferred revenue account first; " +
		"set the \"Deferred revenue\" posting account (Settings, Finance, Default accounts)")

// RequireDeferredRevenueAccount refuses to set a plan to spread its revenue
// while the company's posting profile has no deferred revenue account: its
// renewals could not be invoiced. Without finance the check is left to the
// renewal, which finance refuses the same way.
func (s *Service) RequireDeferredRevenueAccount(ctx context.Context, data map[string]any) error {
	if !strings.EqualFold(strings.TrimSpace(conv.AsString(data["revenue_recognition"])), PlanRevenueDeferred) {
		return nil
	}
	if s == nil || s.deps.Registry == nil {
		return nil
	}
	finance, err := pluginkit.NewPort(s.deps.Registry, pluginkit.FinanceLookupCapability).Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	if finance == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	tenantID, companyID := scope.TenantID, scope.CompanyID
	if v := strings.TrimSpace(conv.AsString(data["tenant_id"])); v != "" {
		tenantID = v
	}
	if v := strings.TrimSpace(conv.AsString(data["company_id"])); v != "" {
		companyID = v
	}
	if tenantID == "" || companyID == "" {
		return nil
	}
	profile, err := finance.PostingAccounts(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(profile[deferredRevenueSymbol]) == "" {
		return errNoDeferredRevenueAccount
	}
	return nil
}
