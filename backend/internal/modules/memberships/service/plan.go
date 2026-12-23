package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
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

// planNew plans selling tier to somebody who holds no membership.
func (s *Service) planNew(ctx context.Context, tierID string) (salePlan, error) {
	tier, err := s.tier(ctx, tierID)
	if err != nil {
		return salePlan{}, err
	}
	months, price, err := s.tierTerms(ctx, tier)
	if err != nil {
		return salePlan{}, err
	}
	today := s.today(ctx)
	return salePlan{tier: tier, months: months, price: price, startsOn: today, endsOn: periodEnd(today, months)}, nil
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
	today := s.today(ctx)
	grace := 0
	if end != nil && end.Before(today) {
		rule, err := s.rule(ctx, member, tier, int(today.Sub(*end).Hours()/24))
		if err != nil {
			return salePlan{}, err
		}
		if !rule.RenewalAllowed {
			return salePlan{}, apperr.Validation(fmt.Sprintf("this membership ended on %s, too long ago to renew by your membership tier rule. Sell the customer a new one.", dayText(*end))).
				WithDetails(map[string]any{"reason": "renewal_refused"})
		}
		grace = rule.GraceDays
	}
	start := renewalStart(end, today, grace)
	last := periodEnd(start, months)
	if last.Before(today) {
		start, last = today, periodEnd(today, months)
	}
	return salePlan{tier: tier, months: months, price: price, startsOn: start, endsOn: last}, nil
}

// rule asks the company's own tier rule about the member's customer.
func (s *Service) rule(ctx context.Context, member, tier map[string]any, daysExpired int) (membershiprule.Result, error) {
	customer, err := s.deps.CRUD.Get(ctx, "Customer", text(member["customer_id"]))
	if err != nil && !apperr.IsNotFound(err) {
		return membershiprule.Result{}, err
	}
	return membershiprule.Evaluate(ctx, membershiprule.InputFor(customer, tier, daysExpired)), nil
}

// unpaid refuses switching on by hand a membership somebody pays for: one
// that ended, and one of a priced tier that was never sold.
func (s *Service) unpaid(ctx context.Context, member map[string]any) error {
	end := s.endDay(ctx, member)
	if end != nil {
		if end.Before(s.today(ctx)) {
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
