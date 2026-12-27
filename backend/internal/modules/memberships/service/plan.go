package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// salePlan is what selling or renewing a membership would do now.
type salePlan struct {
	tier     map[string]any
	months   int
	price    float64
	startsOn time.Time
	endsOn   time.Time
}

func (p salePlan) free() bool { return p.price <= 0 }

// periodEnd is the last day of months months from start: a year from 1 March
// ends on the last day of February. A day the last month does not have (a
// month from 31 January) ends the period with that month, so nobody is sold
// less than the calendar gives.
func periodEnd(start time.Time, months int) time.Time {
	first := time.Date(start.Year(), start.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	if start.Day() > last.Day() {
		return last
	}
	return first.AddDate(0, 0, start.Day()-2)
}

// renewalStart is the first day a renewal pays for. A membership that still
// runs goes on from its end. One that ended starts again today: the days
// between were not paid for and gave nothing. Within the company's grace days
// it goes on from its end instead, as if it had been renewed in time.
func renewalStart(end *time.Time, today time.Time, graceDays int) time.Time {
	if end == nil {
		return today
	}
	next := end.AddDate(0, 0, 1)
	if !end.Before(today) || int(today.Sub(*end).Hours()/24) <= graceDays {
		return next
	}
	return today
}

// tierTerms are what one payment for tier costs and how many months it buys.
func (s *Service) tierTerms(ctx context.Context, tier map[string]any) (months int, price float64, err error) {
	months = int(conv.ToFloat64(tier["period_months"]))
	if months <= 0 {
		return 0, 0, apperr.Validation(text(tier["name"]) + " has no period, so it cannot be sold or renewed. Say on the tier how many months one payment lasts.").
			WithDetails(map[string]any{"reason": "tier_period"})
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return 0, 0, err
	}
	return months, money.Round(conv.ToFloat64(tier["price"]), decimals), nil
}

// planNew plans selling tier to a customer who holds no membership; a quote may
// not name the customer yet.
func (s *Service) planNew(ctx context.Context, customerID, tierID string) (salePlan, error) {
	tier, err := s.tier(ctx, tierID)
	if err != nil {
		return salePlan{}, err
	}
	months, price, err := s.tierTerms(ctx, tier)
	if err != nil {
		return salePlan{}, err
	}
	today := s.today(ctx)
	plan := salePlan{tier: tier, months: months, price: price, startsOn: today, endsOn: periodEnd(today, months)}
	return plan, s.checkFree(ctx, plan, "", customerID)
}

// checkFree refuses giving a tier away to a customer whom the company's own tier
// rule puts on another one. A tier somebody pays for is theirs for as long as the
// payment lasts, whatever the rule says.
func (s *Service) checkFree(ctx context.Context, plan salePlan, memberID, customerID string) error {
	if !plan.free() || customerID == "" || !membershiprule.Own(ctx) {
		return nil
	}
	return s.ruleTier(ctx, map[string]any{
		"id": memberID, "customer_id": customerID, "membership_tier_id": plan.tier["id"],
	}, "")
}

// planRenewal plans one more period for member, on tierID or the tier held.
func (s *Service) planRenewal(ctx context.Context, member map[string]any, tierID string) (salePlan, error) {
	if gone(member) {
		return salePlan{}, apperr.Validation("this membership is archived; sell the customer a new one")
	}
	held := text(member["membership_tier_id"])
	if tierID == "" {
		tierID = held
	}
	tier, err := s.tier(ctx, tierID)
	if err != nil {
		return salePlan{}, err
	}
	months, price, err := s.tierTerms(ctx, tier)
	if err != nil {
		return salePlan{}, err
	}
	end := s.endDay(ctx, member)
	status := strings.ToLower(text(member["status"]))
	if end == nil && (status == "active" || status == "suspended") {
		return salePlan{}, apperr.Validation("this membership has no end date, so there is nothing to renew. Give it an end date first.").
			WithDetails(map[string]any{"reason": "no_end_date"})
	}
	rule, err := s.mayRenew(ctx, member)
	if err != nil {
		return salePlan{}, err
	}
	today := s.today(ctx)
	start := renewalStart(end, today, rule.GraceDays)
	last := periodEnd(start, months)
	if last.Before(today) {
		start, last = today, periodEnd(today, months)
	}
	plan := salePlan{tier: tier, months: months, price: price, startsOn: start, endsOn: last}
	return plan, s.checkFree(ctx, plan, text(member["id"]), text(member["customer_id"]))
}

// mayRenew refuses a renewal that the company's own tier rule does not allow.
func (s *Service) mayRenew(ctx context.Context, member map[string]any) (membershiprule.Result, error) {
	days := s.daysExpired(ctx, member)
	rule, err := membershiprule.EvaluateMember(ctx, s.deps.CRUD, member, days)
	if err != nil || rule.RenewalAllowed {
		return rule, err
	}
	message := "your membership tier rule does not renew this membership"
	switch end := s.endDay(ctx, member); {
	case days > 0:
		message = fmt.Sprintf("this membership ended on %s, too long ago to renew by your membership tier rule. Sell the customer a new one.", dayText(*end))
	case end != nil:
		message = fmt.Sprintf("your membership tier rule does not renew this membership. It runs until %s; sell the customer a new one after that.", dayText(*end))
	}
	return rule, logicinvoke.Refused(ctx, membershiprule.Key, apperr.Validation(message).WithDetails(map[string]any{"reason": "renewal_refused"}))
}

// unpaid refuses switching on by hand a membership somebody pays for: one
// that ended, unless it is in its days of grace, and one of a priced tier that
// was never sold.
func (s *Service) unpaid(ctx context.Context, member map[string]any) error {
	end := s.endDay(ctx, member)
	if end != nil {
		if days := s.daysExpired(ctx, member); days > 0 {
			if grace, err := membershiprule.InGrace(ctx, s.deps.CRUD, member, days); err != nil || grace {
				return err
			}
			return apperr.Validation(fmt.Sprintf("this membership ended on %s. Renew it, or change its end date first.", dayText(*end))).
				WithDetails(map[string]any{"reason": "membership_ended"})
		}
		return nil
	}
	status := strings.ToLower(text(member["status"]))
	tierID := text(member["membership_tier_id"])
	if tierID == "" || (status != "pending" && status != "inactive") {
		return nil
	}
	tier, err := s.deps.CRUD.Get(ctx, entityTier, tierID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if conv.ToFloat64(tier["price"]) > 0 {
		return apperr.Validation(text(tier["name"]) + " is a paid tier and this membership was not paid for. Renew it to raise its invoice.").
			WithDetails(map[string]any{"reason": "membership_unpaid"})
	}
	return nil
}
