package service

import (
	"context"
	"errors"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// QuoteRequest asks what selling (CustomerID) or renewing (ID) would do.
type QuoteRequest struct {
	ID         string `json:"id"`
	CustomerID string `json:"customer_id"`
	TierID     string `json:"membership_tier_id"`
}

// Quote is what the next period costs and covers, or why there is none.
type Quote struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason,omitempty"`
	// MemberID is the membership to renew when the customer already has one.
	MemberID string `json:"member_id,omitempty"`
	TierID   string `json:"membership_tier_id,omitempty"`
	TierName string `json:"tier_name,omitempty"`
	Months   int    `json:"months,omitempty"`
	// Price is before tax.
	Price    float64 `json:"price"`
	Currency string  `json:"currency"`
	StartsOn string  `json:"starts_on,omitempty"`
	EndsOn   string  `json:"ends_on,omitempty"`
}

// QuoteMembership answers without changing anything. A refusal the person can
// act on comes back as the reason, not as an error.
func (s *Service) QuoteMembership(ctx context.Context, req QuoteRequest) (*Quote, error) {
	currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	out := &Quote{Currency: currency}
	plan, err := s.quotePlan(ctx, req)
	if err != nil {
		var refusal *apperr.AppError
		if !errors.As(err, &refusal) || (refusal.Code != apperr.CodeValidation && refusal.Code != apperr.CodeConflict) {
			return nil, err
		}
		out.Reason = refusal.Message
		if details, ok := refusal.Details.(map[string]any); ok {
			out.MemberID = text(details["member_id"])
		}
		return out, nil
	}
	out.Allowed, out.MemberID = true, strings.TrimSpace(req.ID)
	out.TierID, out.TierName, out.Months, out.Price = text(plan.tier["id"]), text(plan.tier["name"]), plan.months, plan.price
	out.StartsOn, out.EndsOn = plan.startsOn.Format(time.DateOnly), plan.endsOn.Format(time.DateOnly)
	return out, nil
}

func (s *Service) quotePlan(ctx context.Context, req QuoteRequest) (salePlan, error) {
	if id := strings.TrimSpace(req.ID); id != "" {
		member, err := s.member(ctx, id)
		if err != nil {
			return salePlan{}, err
		}
		return s.planRenewal(ctx, member, strings.TrimSpace(req.TierID))
	}
	customerID := strings.TrimSpace(req.CustomerID)
	if customerID != "" {
		if err := s.refuseSecondMembership(ctx, customerID); err != nil {
			return salePlan{}, err
		}
	}
	return s.planNew(ctx, customerID, strings.TrimSpace(req.TierID))
}

// MemberPeriodsRequest names a member.
type MemberPeriodsRequest struct {
	ID string `json:"id"`
}

// MemberPeriod is one paid period, as a member's page lists it.
type MemberPeriod struct {
	SaleResult
	TierName string `json:"tier_name,omitempty"`
	// Reversed marks a period whose invoice was voided or credited.
	Reversed bool `json:"reversed"`
}

// MemberPeriodsResult lists a member's periods, the newest first.
type MemberPeriodsResult struct {
	Periods []MemberPeriod `json:"periods"`
}

// MembershipPeriods lists what a member paid for. A period whose invoice was
// given up before it was issued is left out: nothing came of it.
func (s *Service) MembershipPeriods(ctx context.Context, req MemberPeriodsRequest) (*MemberPeriodsResult, error) {
	id := strings.TrimSpace(req.ID)
	if _, err := s.member(ctx, id); err != nil {
		return nil, err
	}
	periods, err := s.periods.OfMember(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &MemberPeriodsResult{Periods: []MemberPeriod{}}
	names := map[string]string{}
	for i := len(periods) - 1; i >= 0; i-- {
		p := periods[i]
		sale, err := s.saleResult(ctx, p)
		if err != nil {
			return nil, err
		}
		if !sale.Started {
			switch strings.ToLower(sale.InvoiceStatus) {
			case "", "cancelled", "canceled", "void", "voided":
				continue
			}
		}
		if _, known := names[p.TierID]; !known {
			tier, err := s.deps.CRUD.Get(ctx, entityTier, p.TierID)
			if err != nil && !apperr.IsNotFound(err) {
				return nil, err
			}
			names[p.TierID] = text(tier["name"])
		}
		out.Periods = append(out.Periods, MemberPeriod{SaleResult: *sale, TierName: names[p.TierID], Reversed: p.ReversedAt != nil})
	}
	return out, nil
}
