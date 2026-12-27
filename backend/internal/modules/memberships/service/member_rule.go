package service

import (
	"context"
	"fmt"
	"maps"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
)

// RuleMemberCreate asks the company's own tier rule about a member somebody adds
// by hand: one without a tier starts on the tier the rule names.
func (s *Service) RuleMemberCreate(ctx context.Context, data map[string]any) error {
	if !membershiprule.Own(ctx) {
		return nil
	}
	return s.ruleTier(ctx, data, "sell them a %s membership")
}

// RuleMemberUpdate asks the company's own tier rule about an edit that does what
// it decides: a later end date is a renewal by hand, and another tier has to be
// one the rule leaves the customer on.
func (s *Service) RuleMemberUpdate(ctx context.Context, id string, merged map[string]any) error {
	if err := CheckMemberDates(ctx, merged); err != nil || !membershiprule.Own(ctx) {
		return err
	}
	before, err := s.member(ctx, id)
	if err != nil {
		return err
	}
	after := maps.Clone(merged)
	if end, ok := memberInstant(text(merged["expires_at"]), s.location(ctx)); ok {
		after["expires_at"] = end
	}
	was, is := s.endDay(ctx, before), s.endDay(ctx, after)
	if was != nil && (is == nil || is.After(*was)) {
		if _, err := s.mayRenew(ctx, before); err != nil {
			return err
		}
	}
	if text(before["membership_tier_id"]) == text(after["membership_tier_id"]) &&
		text(before["customer_id"]) == text(after["customer_id"]) && s.daysExpired(ctx, before) == 0 {
		return nil
	}
	if err := s.ruleTier(ctx, after, "renew the membership on %s"); err != nil {
		return err
	}
	merged["membership_tier_id"] = after["membership_tier_id"]
	return nil
}

// ruleTier puts a member without a tier on the one the company's own rule names,
// and refuses a tier the rule would take away again at once. instead says how to
// give a priced tier to somebody who pays for it.
func (s *Service) ruleTier(ctx context.Context, member map[string]any, instead string) error {
	customer, err := s.deps.CRUD.Get(ctx, "Customer", text(member["customer_id"]))
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	held, err := s.heldTier(ctx, member)
	if err != nil || customer == nil {
		return err
	}
	l, err := s.ladder(ctx)
	if err != nil {
		return err
	}
	tier, _, err := s.ruled(ctx, l, member, customer, held)
	if err != nil || tier == nil {
		return err
	}
	if held == nil {
		member["membership_tier_id"] = tier["id"]
		return nil
	}
	message := fmt.Sprintf("Your membership tier rule puts this customer on %s. Choose that tier", text(tier["name"]))
	if instead != "" && conv.ToFloat64(held["price"]) > 0 {
		message += ", or " + fmt.Sprintf(instead, text(held["name"]))
	}
	return logicinvoke.Refused(ctx, membershiprule.Key, apperr.Validation(message+".").WithDetails(map[string]any{
		"field": "membership_tier_id", "reason": "membership_tier_rule", "membership_tier_id": tier["id"],
	}))
}
