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

// reach is the tier the customer reaches, or nil when none is above held. The
// company's own rule decides when it has one; else, if it chose so, the points
// earned over time against each tier's points.
func (l ladder) reach(ctx context.Context, customer, held map[string]any) map[string]any {
	rule := membershiprule.Evaluate(ctx, membershiprule.InputFor(customer, held, 0))
	var best map[string]any
	for _, tier := range l.tiers {
		points := conv.ToFloat64(tier["points_required"])
		switch {
		case rule.Own:
			if membershiprule.Names(tier, rule.QualifiedTier) {
				best = tier
			}
		case l.byPoints && points > 0 && points <= conv.ToFloat64(customer["total_points_earned"]):
			best = tier
		}
	}
	if best == nil || (held != nil && !rankBelow(held, best)) {
		return nil
	}
	return best
}

// Move is a member moved to a higher tier.
type Move struct {
	MemberID string `json:"member_id"`
	From     string `json:"from,omitempty"`
	To       string `json:"to"`
}

// moveUp moves one member to the tier its customer reaches, or returns nil.
func (s *Service) moveUp(ctx context.Context, l ladder, memberID string) (*Move, error) {
	var out *Move
	err := s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		out = nil
		member, err := s.lockMember(ctx, memberID)
		if err != nil {
			return err
		}
		if end := s.endDay(ctx, member); gone(member) || statusOf(member) != "active" || (end != nil && end.Before(s.today(ctx))) {
			return nil
		}
		customer, err := s.deps.CRUD.Get(ctx, "Customer", text(member["customer_id"]))
		if err != nil || customer == nil {
			return err
		}
		var held map[string]any
		if id := text(member["membership_tier_id"]); id != "" {
			if held, err = s.deps.CRUD.Get(ctx, entityTier, id); err != nil && !apperr.IsNotFound(err) {
				return err
			}
		}
		tier := l.reach(ctx, customer, held)
		if tier == nil {
			return nil
		}
		out = &Move{MemberID: memberID, From: text(held["name"]), To: text(tier["name"])}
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

// CustomerPointsChanged moves the customer's membership up when their points
// now reach a higher tier. It runs after the points were saved, in its own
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
		if _, err := s.moveUp(ctx, l, text(member["id"])); err != nil {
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
// have: for the day the company switches the setting on or edits its rule.
func (s *Service) MoveMembersUp(ctx context.Context, _ struct{}) (*MoveUpResult, error) {
	if _, err := pluginkit.Resolve[plugincaps.LoyaltyPointsPort](ctx, s.deps.Registry, plugincaps.CapLoyaltyPoints); err != nil {
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return nil, apperr.Validation("Members move up by their loyalty points. Turn the Loyalty app on first.")
		}
		return nil, err
	}
	l, err := s.ladder(ctx)
	if err != nil {
		return nil, err
	}
	if !l.byPoints && !membershiprule.Evaluate(ctx, membershiprule.Input{}).Own {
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
		moved, err := s.moveUp(ctx, l, id)
		if err != nil {
			return nil, err
		}
		if moved != nil {
			out.Moved = append(out.Moved, *moved)
		}
	}
	return out, nil
}
