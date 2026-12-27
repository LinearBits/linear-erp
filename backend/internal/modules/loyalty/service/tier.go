package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const (
	entityLoyaltyAccount = "LoyaltyAccount"
	entityMembershipTier = "MembershipTier"
)

// ruledTier is the tier the company's own points rule moves a customer to, and
// "" when they stay. A tier the rule does not know was given by hand: it stays
// too, unless the rule's is a higher one.
func ruledTier(ctx context.Context, current, answered string) string {
	if strings.EqualFold(strings.TrimSpace(current), answered) {
		return ""
	}
	if ruleTier(current) == defaultLoyaltyTier ||
		(TierMultiplier(current) > 1 && TierMultiplier(answered) > TierMultiplier(current)) {
		return answered
	}
	known, err := runner.OwnTexts(ctx, loyaltyCalculateLogicKey)
	if err != nil || !slices.ContainsFunc(known, func(text string) bool { return ruleTier(text) == ruleTier(current) }) {
		return ""
	}
	return answered
}

// MoveToTier puts a customer's active account on tier, which the company's own
// points rule answered (LoyaltyEarnQuote.MovesTo). The account then refers to
// the company's membership tier of that name, when there is one.
func (s *DefaultService) MoveToTier(ctx context.Context, tenantID, customerID, tier string) error {
	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return loyaltyScopeError(ctx, "loyalty.tier_scope_resolution_failed", "move_to_tier", err)
	}
	err = s.withTx(ctx, func(ctx context.Context) error {
		account, err := s.repo.GetAccountForUpdate(ctx, resolved.TenantID, resolved.CompanyID, customerID)
		if err != nil || account == nil || !strings.EqualFold(strings.TrimSpace(account.Status), "active") {
			return err
		}
		name, tierID, err := s.membershipTier(ctx, resolved.TenantID, resolved.CompanyID, tier)
		if err != nil || strings.EqualFold(strings.TrimSpace(account.Tier), name) {
			return err
		}
		before, err := s.Get(ctx, account.ID)
		if err != nil {
			return err
		}
		changed := map[string]any{"tier": name, "tier_id": nil}
		if tierID != "" {
			changed["tier_id"] = tierID
		}
		if err := publishTierChange(ctx, s.CompositeService, account.ID, changed); err != nil {
			return err
		}
		if err := s.repo.SetTier(ctx, resolved.TenantID, resolved.CompanyID, customerID, name, tierID); err != nil {
			return err
		}
		return crud.PublishUpdated(rulehooks.Settled(ctx), entityLoyaltyAccount, account.ID, before, changed)
	})
	if err != nil {
		return logLoyaltyInfraError(ctx, "loyalty.tier_move_failed", "move_to_tier", "save_tier", err,
			slog.String("customer_id_hash", logging.EventID(customerID)),
		)
	}
	return nil
}

// membershipTier is the company's membership tier called tier, by its name or
// code, or tier as it stands with no id.
func (s *DefaultService) membershipTier(ctx context.Context, tenantID, companyID, tier string) (name, id string, err error) {
	filters := pagination.SkipTotal(map[string]any{"tenant_id": tenantID, "company_id": companyID, "status": "active"})
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.Repo().List(ctx, entityMembershipTier, filters, limit, offset)
		return page, err
	})
	if err != nil {
		return "", "", err
	}
	for _, row := range rows {
		if membershiprule.Names(row, tier) && !conv.ToBool(row["archived"]) {
			return strings.TrimSpace(conv.AsString(row["name"])), conv.AsString(row["id"]), nil
		}
	}
	return tier, "", nil
}
