package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/memberships/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var _ plugincaps.SourceBillingPort = (*Service)(nil)

// amountEpsilon is less than the smallest unit of any currency.
const amountEpsilon = 0.0005

// BillSource starts the membership periods the invoice's lines sell, once: the
// member's end date moves when the invoice is issued and never again for it.
func (s *Service) BillSource(ctx context.Context, src plugincaps.BillingSource, lines []plugincaps.BillingLine) ([]plugincaps.BilledItem, error) {
	var out []plugincaps.BilledItem
	for _, line := range lines {
		if line.MembershipPeriodID == "" {
			continue
		}
		if src.Type != plugincaps.BillingSourceInvoice {
			return nil, apperr.Validation(fmt.Sprintf("line %d sells a membership; memberships are sold on an invoice", line.Line+1))
		}
		if math.Abs(line.Quantity-1) > 0.00005 {
			return nil, apperr.Validation(fmt.Sprintf("line %d sells a membership; bill it as one unit", line.Line+1))
		}
		period, err := s.periods.ByID(ctx, line.MembershipPeriodID)
		if err != nil {
			return nil, err
		}
		if period == nil {
			return nil, apperr.Validation(fmt.Sprintf("the membership on line %d no longer exists", line.Line+1))
		}
		if period.StartedAt != nil {
			if period.InvoiceID != src.ID {
				return nil, apperr.Conflict(fmt.Sprintf("the membership period on line %d was already billed on another invoice", line.Line+1)).
					WithDetails(map[string]any{"reason": "already_billed", "invoice_id": period.InvoiceID})
			}
		} else {
			member, err := s.member(ctx, period.MemberID)
			if err != nil {
				return nil, err
			}
			if customer := text(member["customer_id"]); src.CustomerID != "" && customer != src.CustomerID {
				return nil, apperr.Validation(fmt.Sprintf("the membership on line %d is another customer's", line.Line+1))
			}
			if err := s.start(ctx, period, src.ID, line.UnitNet); err != nil {
				return nil, err
			}
		}
		out = append(out, plugincaps.BilledItem{ID: period.ID, Line: line.Line})
	}
	return out, nil
}

// start gives the member the days of period. A suspended member keeps the
// suspension: paying does not lift it.
func (s *Service) start(ctx context.Context, period *repository.Period, invoiceID string, price float64) error {
	member, err := s.lockMember(ctx, period.MemberID)
	if err != nil {
		return err
	}
	if gone(member) {
		return apperr.Validation("this membership is archived; restore it first")
	}
	planned := period.Prior.ExpiresAt
	now := priorOf(member)
	if (planned == nil) != (now.ExpiresAt == nil) || (planned != nil && !planned.Equal(*now.ExpiresAt)) {
		return apperr.Conflict("This invoice was made for another end date than the membership has now. Cancel it and renew the membership again.").
			WithDetails(map[string]any{"reason": "membership_changed", "member_id": period.MemberID})
	}
	at := s.deps.Now(ctx)
	period.Prior, period.InvoiceID, period.Price, period.StartedAt = now, invoiceID, price, &at
	patch := map[string]any{"expires_at": period.EndsOn, "membership_tier_id": period.TierID}
	if now.Status != "suspended" {
		patch["status"] = "active"
	}
	if _, err := s.saveMember(ctx, member, patch, "membership_paid", about(*period)); err != nil {
		return err
	}
	return s.periods.Save(ctx, *period)
}

func about(p repository.Period) map[string]any {
	return map[string]any{
		"period_id": p.ID, "invoice_id": p.InvoiceID, "price": p.Price,
		"starts_on": p.StartsOn.Format(time.DateOnly), "ends_on": p.EndsOn.Format(time.DateOnly),
	}
}

// ReverseSource takes back the periods of a voided invoice, or of the invoice
// line a credit note gives back. A line credited in part keeps its period: it
// ends once the whole price was given back.
func (s *Service) ReverseSource(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	return s.eachReversed(ctx, src, rev, func(period repository.Period) error {
		if !period.Running() {
			return nil
		}
		if rev.Line != nil {
			period.Credited += rev.Net
			if period.Credited < period.Price-amountEpsilon {
				return s.periods.Save(ctx, period)
			}
		}
		return s.takeBack(ctx, period, rev)
	})
}

// UndoReversal gives back the period a voided credit note had taken, or that
// its amount helped to take: part of the price stands again.
func (s *Service) UndoReversal(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	return s.eachReversed(ctx, src, rev, func(period repository.Period) error {
		if rev.Line != nil {
			period.Credited = math.Max(0, period.Credited-rev.Net)
		}
		standsAgain := period.ReversedBy == rev.Ref || (rev.Line != nil && period.Credited < period.Price-amountEpsilon)
		if period.ReversedAt == nil || !standsAgain {
			return s.periods.Save(ctx, period)
		}
		return s.putBack(ctx, period, rev)
	})
}

func (s *Service) eachReversed(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal, fn func(repository.Period) error) error {
	if src.Type != plugincaps.BillingSourceInvoice || (rev.Line != nil && rev.MembershipPeriodID == "") || (rev.Line == nil && rev.ProductID != "") {
		return nil
	}
	periods, err := s.periods.OfInvoice(ctx, src.ID)
	if err != nil {
		return err
	}
	for _, period := range periods {
		if period.StartedAt == nil || (rev.MembershipPeriodID != "" && period.ID != rev.MembershipPeriodID) {
			continue
		}
		if err := fn(period); err != nil {
			return err
		}
	}
	return nil
}

// takeBack undoes a started period. The last one puts the member back exactly
// as it was. When later periods follow it without a gap they move up to where
// it began, and the end date moves with them. A period the member has since
// lapsed from changes nothing but itself.
func (s *Service) takeBack(ctx context.Context, period repository.Period, rev plugincaps.BillingReversal) error {
	member, err := s.lockMember(ctx, period.MemberID)
	if err != nil {
		return err
	}
	at := s.deps.Now(ctx)
	period.ReversedAt, period.ReversedBy = &at, rev.Ref
	if err := s.periods.Save(ctx, period); err != nil {
		return err
	}
	following, last, err := s.following(ctx, period, period.EndsOn.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	moved, err := s.chain(ctx, following, period.StartsOn, period.EndsOn, period.Prior)
	if err != nil {
		return err
	}
	end := s.endDay(ctx, member)
	patch := map[string]any{}
	switch {
	case end == nil || !last:
	case len(following) == 0 && end.Equal(period.EndsOn):
		patch["expires_at"] = nil
		if period.Prior.ExpiresAt != nil {
			patch["expires_at"] = *period.Prior.ExpiresAt
		}
		if text(member["membership_tier_id"]) == period.TierID {
			patch["membership_tier_id"] = nullable(period.Prior.TierID)
		}
		if statusOf(member) == "active" {
			patch["status"] = period.Prior.Status
		}
	case end.After(period.EndsOn):
		patch["expires_at"] = notBefore(end.AddDate(0, 0, moved), conv.ToTime(member["joined_at"]))
	case period.Prior.ExpiresAt != nil && period.Prior.ExpiresAt.Before(*end):
		patch["expires_at"] = *period.Prior.ExpiresAt
	}
	return s.saveReversed(ctx, member, patch, "membership_payment_reversed", rev, period)
}

// putBack starts a taken back period again, for a credit note that was voided.
func (s *Service) putBack(ctx context.Context, period repository.Period, rev plugincaps.BillingReversal) error {
	member, err := s.lockMember(ctx, period.MemberID)
	if err != nil {
		return err
	}
	following, last, err := s.following(ctx, period, period.StartsOn)
	if err != nil {
		return err
	}
	now := priorOf(member)
	if len(following) > 0 {
		period.Prior = following[0].Prior
	}
	ends := period.EndsOn
	moved, err := s.chain(ctx, following, ends.AddDate(0, 0, 1), period.StartsOn.AddDate(0, 0, -1),
		repository.Prior{Status: "active", TierID: period.TierID, ExpiresAt: &ends})
	if err != nil {
		return err
	}
	end := s.endDay(ctx, member)
	patch := map[string]any{}
	switch {
	case !last:
	case len(following) == 0 && (end == nil || end.Before(period.EndsOn)):
		period.Prior = now
		patch["expires_at"], patch["membership_tier_id"] = period.EndsOn, period.TierID
	case end != nil:
		patch["expires_at"] = end.AddDate(0, 0, moved)
	}
	if patch["expires_at"] != nil && now.Status != "suspended" {
		patch["status"] = "active"
	}
	period.ReversedAt, period.ReversedBy = nil, ""
	if err := s.periods.Save(ctx, period); err != nil {
		return err
	}
	return s.saveReversed(ctx, member, patch, "membership_payment_restored", rev, period)
}

// chain lays following periods end to end from the day from on, each as many
// months as it was sold for, and reports how many days the last day of the
// membership moved; before is that day when nothing follows. Each period's
// record of the member before it moves too: the first now follows first, the
// others the one before them.
func (s *Service) chain(ctx context.Context, following []repository.Period, from, before time.Time, first repository.Prior) (int, error) {
	if len(following) > 0 {
		before = following[len(following)-1].EndsOn
	}
	for i, p := range following {
		p.StartsOn, p.EndsOn = from, periodEnd(from, p.Months)
		if i == 0 {
			p.Prior = first
		} else {
			ends := from.AddDate(0, 0, -1)
			p.Prior.ExpiresAt = &ends
		}
		if err := s.periods.Save(ctx, p); err != nil {
			return 0, err
		}
		from = p.EndsOn.AddDate(0, 0, 1)
	}
	return int(from.AddDate(0, 0, -1).Sub(before).Hours() / 24), nil
}

// saveReversed stores what a reversal changed on the member. A membership
// whose end date is now past is over: the nightly check would say so too.
func (s *Service) saveReversed(ctx context.Context, member, patch map[string]any, action string, rev plugincaps.BillingReversal, period repository.Period) error {
	if len(patch) == 0 {
		return nil
	}
	status := statusOf(member)
	if next, ok := patch["status"].(string); ok {
		status = next
	}
	if ends, ok := patch["expires_at"].(time.Time); ok && status == "active" && ends.Before(s.today(ctx)) {
		patch["status"] = "inactive"
	}
	details := about(period)
	details["reason"], details["reference"] = rev.Reason, rev.Ref
	_, err := s.saveMember(ctx, member, patch, action, details)
	return err
}

// following lists the member's other running periods that go on from start
// without a gap, in order. last reports that no running period comes after
// them, so the member's end date is theirs (or period's own).
func (s *Service) following(ctx context.Context, period repository.Period, start time.Time) ([]repository.Period, bool, error) {
	all, err := s.periods.OfMember(ctx, period.MemberID)
	if err != nil {
		return nil, false, err
	}
	var later []repository.Period
	for _, p := range all {
		if p.ID != period.ID && p.Running() && !p.StartsOn.Before(start) {
			later = append(later, p)
		}
	}
	sort.SliceStable(later, func(i, j int) bool { return later[i].StartsOn.Before(later[j].StartsOn) })
	var out []repository.Period
	for _, p := range later {
		if !p.StartsOn.Equal(start) {
			return out, false, nil
		}
		out = append(out, p)
		start = p.EndsOn.AddDate(0, 0, 1)
	}
	return out, true, nil
}

func statusOf(member map[string]any) string { return strings.ToLower(text(member["status"])) }

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// notBefore keeps an end date on or after the day the member joined, as the
// table requires.
func notBefore(end, joined time.Time) time.Time {
	if !joined.IsZero() && end.Before(joined) {
		return joined
	}
	return end
}
