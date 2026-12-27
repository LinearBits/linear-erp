package service

import (
	"context"
	"errors"
	"log/slog"
	"sort"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/membershipsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var _ plugincaps.MembershipTiersPort = (*Service)(nil)

// ladder is what decides who moves up: the company's tiers, lowest first, and
// whether points move members by themselves.
type ladder struct {
	tiers    []map[string]any
	byPoints bool
}

func (s *Service) ladder(ctx context.Context) (ladder, error) {
	settings, err := membershipsettings.Load(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return ladder{}, err
	}
	out := ladder{byPoints: settings.MoveUpByPoints}
	const page = 100
	for offset := int32(0); ; offset += page {
		rows, _, err := s.deps.CRUD.List(ctx, entityTier, map[string]any{"status": "active", "__skip_total": true}, page, offset)
		if err != nil {
			return ladder{}, err
		}
		for _, row := range rows {
			if tierOpen(row) {
				out.tiers = append(out.tiers, row)
			}
		}
		if len(rows) < page {
			break
		}
	}
	sort.SliceStable(out.tiers, func(i, j int) bool { return rankBelow(out.tiers[i], out.tiers[j]) })
	return out, nil
}

// rankBelow orders tiers by the points that reach them, then by discount.
func rankBelow(a, b map[string]any) bool {
	pa, pb := conv.ToFloat64(a["points_required"]), conv.ToFloat64(b["points_required"])
	if pa != pb {
		return pa < pb
	}
	return conv.ToFloat64(a["discount_percent"]) < conv.ToFloat64(b["discount_percent"])
}

// reached is the highest tier whose points the customer earned over time, or nil
// when points move nobody or reach none.
func (l ladder) reached(customer map[string]any) map[string]any {
	var best map[string]any
	for _, tier := range l.tiers {
		points := conv.ToFloat64(tier["points_required"])
		if l.byPoints && points > 0 && points <= conv.ToFloat64(customer["total_points_earned"]) {
			best = tier
		}
	}
	return best
}

// named is the tier a rule calls name, or nil when the company has none.
func (l ladder) named(name string) map[string]any {
	var found map[string]any
	for _, tier := range l.tiers {
		if membershiprule.Names(tier, name) {
			found = tier
		}
	}
	return found
}

// next is the tier a running membership moves to when its customer holds held, or
// nil when it stays. Points, for a company that chose so and has no rule of its
// own that names a tier, only ever move a member up.
func (s *Service) next(ctx context.Context, l ladder, member, customer, held map[string]any) (map[string]any, error) {
	tier, ruled, err := s.ruled(ctx, l, member, customer, held)
	if err != nil || ruled {
		return tier, err
	}
	if best := l.reached(customer); best != nil && s.daysExpired(ctx, member) == 0 && (held == nil || rankBelow(held, best)) {
		return best, nil
	}
	return nil, nil
}

// ruled is the tier the company's own rule moves a running membership to when
// its customer holds held, or nil when it leaves them there: exactly the tier it
// names, a lower one too. decided is false when no such rule names a tier.
func (s *Service) ruled(ctx context.Context, l ladder, member, customer, held map[string]any) (tier map[string]any, decided bool, err error) {
	days := s.daysExpired(ctx, member)
	rule := membershiprule.Evaluate(ctx, membershiprule.InputFor(customer, held, days))
	if !rule.Own || rule.QualifiedTier == "" {
		return nil, false, nil
	}
	best := l.named(rule.QualifiedTier)
	switch {
	case best == nil, days > 0 && !rule.Covers(days), held != nil && membershiprule.Names(held, rule.QualifiedTier):
		return nil, true, nil
	case held == nil || rankBelow(held, best):
		return best, true, nil
	}
	if best, err = s.notBelowPaid(ctx, l, member, held, best); err != nil || text(best["id"]) == text(held["id"]) {
		return nil, true, err
	}
	return best, true, nil
}

// notBelowPaid is tier, or the higher one, up to held, that a period the
// customer paid for still gives them.
func (s *Service) notBelowPaid(ctx context.Context, l ladder, member, held, tier map[string]any) (map[string]any, error) {
	id := text(member["id"])
	if id == "" {
		return tier, nil
	}
	periods, err := s.periods.OfMember(ctx, id)
	if err != nil {
		return nil, err
	}
	today := s.today(ctx)
	paid := map[string]bool{}
	for _, p := range periods {
		if p.Running() && p.Price > 0 && !p.EndsOn.Before(today) {
			paid[p.TierID] = true
		}
	}
	for _, other := range append([]map[string]any{held}, l.tiers...) {
		if paid[text(other["id"])] && !rankBelow(other, tier) && !rankBelow(held, other) {
			tier = other
		}
	}
	return tier, nil
}

// Move is a member moved to another tier.
type Move struct {
	MemberID string `json:"member_id"`
	From     string `json:"from,omitempty"`
	To       string `json:"to"`
	Down     bool   `json:"down,omitempty"`
}

// move puts one member on the tier they belong on now, or returns nil when that
// is the one they hold.
func (s *Service) move(ctx context.Context, l ladder, memberID string) (*Move, error) {
	var out *Move
	err := s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		out = nil
		member, err := s.lockMember(ctx, memberID)
		if err != nil {
			return err
		}
		if gone(member) || statusOf(member) != "active" {
			return nil
		}
		customer, err := s.deps.CRUD.Get(ctx, "Customer", text(member["customer_id"]))
		if err != nil || customer == nil {
			return err
		}
		held, err := s.heldTier(ctx, member)
		if err != nil {
			return err
		}
		tier, err := s.next(ctx, l, member, customer, held)
		if err != nil || tier == nil {
			return err
		}
		out = &Move{MemberID: memberID, From: text(held["name"]), To: text(tier["name"]), Down: held != nil && rankBelow(tier, held)}
		_, err = s.saveMember(ctx, member, map[string]any{"membership_tier_id": tier["id"]}, "membership_tier_reached", map[string]any{
			"from": out.From, "to": out.To,
			"points_balance": customer["loyalty_points"], "points_earned": customer["total_points_earned"],
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// heldTier is the tier a member is on, or nil when there is none.
func (s *Service) heldTier(ctx context.Context, member map[string]any) (map[string]any, error) {
	id := text(member["membership_tier_id"])
	if id == "" {
		return nil, nil
	}
	tier, err := s.deps.CRUD.Get(ctx, entityTier, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	return tier, nil
}

// CustomerPointsChanged moves the customer's membership when their points now
// put them on another tier. It runs after the points were saved, in its own
// transaction: a failure is logged, and the next change or
// moveMembersUp looks again.
func (s *Service) CustomerPointsChanged(ctx context.Context, tenantID, companyID, customerID string) {
	if customerID == "" || companyID == "" || s.deps.TxMgr == nil {
		return
	}
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = tenantID, companyID
	run := context.WithoutCancel(tenant.WithScope(ctx, scope))
	review := func() {
		if err := s.reviewCustomer(run, customerID); err != nil {
			logging.InfraEvent(run, slog.LevelWarn, "memberships.move_up_failed",
				slog.String("tenant_id", tenantID), slog.String("company_id", companyID),
				slog.String("customer_id", customerID), logging.ErrorAttr(err))
		}
	}
	if db.TxFromContext(ctx) == nil {
		review()
		return
	}
	run = db.ContextWithTx(run, nil)
	db.AfterCommit(ctx, review)
}

func (s *Service) reviewCustomer(ctx context.Context, customerID string) error {
	members, _, err := s.deps.CRUD.List(ctx, entityMember, map[string]any{"customer_id": customerID, "status": "active", "__skip_total": true}, 20, 0)
	if err != nil || len(members) == 0 {
		return err
	}
	l, err := s.ladder(ctx)
	if err != nil {
		return err
	}
	for _, member := range members {
		if _, err := s.move(ctx, l, text(member["id"])); err != nil {
			return err
		}
	}
	return nil
}

// MoveUpResult is what checking every member did.
type MoveUpResult struct {
	Checked int    `json:"checked"`
	Moved   []Move `json:"moved"`
}

// MoveMembersUp checks every active member against the points they already
// have: for the day the company switches the setting on or edits its rule. A
// rule of its own can go by what customers spent, so it needs no loyalty points.
func (s *Service) MoveMembersUp(ctx context.Context, _ struct{}) (*MoveUpResult, error) {
	own := membershiprule.Own(ctx)
	if _, err := pluginkit.Resolve[plugincaps.LoyaltyPointsPort](ctx, s.deps.Registry, plugincaps.CapLoyaltyPoints); err != nil && !own {
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return nil, apperr.Validation("Members move up by their loyalty points. Turn the Loyalty app on first.")
		}
		return nil, err
	}
	l, err := s.ladder(ctx)
	if err != nil {
		return nil, err
	}
	if !l.byPoints && !own {
		return nil, apperr.Validation("Nothing moves members up yet. Switch it on in Settings > Memberships, or publish your own membership tier rule.")
	}
	var ids []string
	const page = 200
	for offset := int32(0); ; offset += page {
		members, _, err := s.deps.CRUD.List(ctx, entityMember, map[string]any{"status": "active", "__skip_total": true}, page, offset)
		if err != nil {
			return nil, err
		}
		for _, member := range members {
			ids = append(ids, text(member["id"]))
		}
		if len(members) < page {
			break
		}
	}
	out := &MoveUpResult{Checked: len(ids), Moved: []Move{}}
	for _, id := range ids {
		moved, err := s.move(ctx, l, id)
		if err != nil {
			return nil, err
		}
		if moved != nil {
			out.Moved = append(out.Moved, *moved)
		}
	}
	return out, nil
}
