package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/memberships/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/sourcebilling"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SellRequest enrols a customer in a tier.
type SellRequest struct {
	CustomerID   string `json:"customer_id"`
	TierID       string `json:"membership_tier_id"`
	MemberNumber string `json:"member_number"`
	// StartsOn is the first day the seller was shown; a sale that would now
	// start on another day is refused.
	StartsOn       string `json:"starts_on"`
	IdempotencyKey string `json:"idempotency_key"`
}

// RenewRequest pays one more period of a membership.
type RenewRequest struct {
	ID string `json:"id"`
	// TierID renews onto another tier; empty keeps the one held.
	TierID         string `json:"membership_tier_id"`
	StartsOn       string `json:"starts_on"`
	IdempotencyKey string `json:"idempotency_key"`
}

// SaleResult is a sold or renewed membership and the invoice that bills it.
type SaleResult struct {
	MemberID      string  `json:"member_id"`
	PeriodID      string  `json:"period_id"`
	StartsOn      string  `json:"starts_on"`
	EndsOn        string  `json:"ends_on"`
	Price         float64 `json:"price"`
	Currency      string  `json:"currency"`
	InvoiceID     string  `json:"invoice_id,omitempty"`
	InvoiceNumber string  `json:"invoice_number,omitempty"`
	InvoiceStatus string  `json:"invoice_status,omitempty"`
	// Started is false while the invoice waits (for approval, say): the
	// membership starts when it is issued.
	Started bool `json:"started"`
	// AlreadyRecorded marks a repeat of a request that was done before.
	AlreadyRecorded bool `json:"already_recorded,omitempty"`
}

// SellMembership enrols a customer who has no membership and raises the
// invoice for its first period. The membership starts when the invoice is
// issued; a free tier starts at once.
func (s *Service) SellMembership(ctx context.Context, req SellRequest) (*SaleResult, error) {
	customerID := strings.TrimSpace(req.CustomerID)
	if customerID == "" {
		return nil, apperr.Validation("choose the customer")
	}
	lock := func(ctx context.Context) error { return s.periods.LockSale(ctx, customerID) }
	return s.sell(ctx, "sell:", req.IdempotencyKey, lock, func(ctx context.Context) (map[string]any, salePlan, error) {
		customer, err := s.deps.CRUD.Get(ctx, "Customer", customerID)
		if err != nil && !apperr.IsNotFound(err) {
			return nil, salePlan{}, err
		}
		if customer == nil || gone(customer) {
			return nil, salePlan{}, apperr.Validation("that customer no longer exists; choose another")
		}
		if err := s.refuseSecondMembership(ctx, customerID); err != nil {
			return nil, salePlan{}, err
		}
		plan, err := s.planNew(ctx, strings.TrimSpace(req.TierID))
		if err != nil {
			return nil, salePlan{}, err
		}
		member := map[string]any{
			"customer_id": customerID, "membership_tier_id": plan.tier["id"], "status": "pending",
			"joined_at": plan.startsOn,
		}
		if number := strings.TrimSpace(req.MemberNumber); number != "" {
			member["member_number"] = number
		}
		created, err := s.deps.CRUD.Create(ctx, entityMember, member)
		if err != nil {
			return nil, salePlan{}, err
		}
		if err := s.audit(ctx, created, "create", nil, map[string]any{"customer_id": customerID, "membership_tier_id": plan.tier["id"]}); err != nil {
			return nil, salePlan{}, err
		}
		if err := crud.PublishCreated(ctx, entityMember, text(created["id"]), created); err != nil {
			return nil, salePlan{}, err
		}
		return created, plan, nil
	}, req.StartsOn)
}

// RenewMembership raises the invoice for one more period of a membership. The
// end date moves once, when that invoice is issued.
func (s *Service) RenewMembership(ctx context.Context, req RenewRequest) (*SaleResult, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("choose the membership to renew")
	}
	lock := func(ctx context.Context) error {
		_, err := s.lockMember(ctx, id)
		return err
	}
	return s.sell(ctx, "renew:", req.IdempotencyKey, lock, func(ctx context.Context) (map[string]any, salePlan, error) {
		member, err := s.member(ctx, id)
		if err != nil {
			return nil, salePlan{}, err
		}
		plan, err := s.planRenewal(ctx, member, strings.TrimSpace(req.TierID))
		return member, plan, err
	}, req.StartsOn)
}

func (s *Service) member(ctx context.Context, id string) (map[string]any, error) {
	member, err := s.deps.CRUD.Get(ctx, entityMember, id)
	if err != nil {
		return nil, err
	}
	if member == nil {
		return nil, apperr.NotFound(entityMember, id)
	}
	return member, nil
}

// refuseSecondMembership refuses selling to a customer who has a membership
// to renew. One the company's rule no longer renews does not count.
func (s *Service) refuseSecondMembership(ctx context.Context, customerID string) error {
	rows, _, err := s.deps.CRUD.List(ctx, entityMember, map[string]any{"customer_id": customerID}, 50, 0)
	if err != nil {
		return err
	}
	today := s.today(ctx)
	for _, member := range rows {
		if gone(member) {
			continue
		}
		if end := s.endDay(ctx, member); end != nil && end.Before(today) {
			tier, err := s.deps.CRUD.Get(ctx, entityTier, text(member["membership_tier_id"]))
			if err != nil && !apperr.IsNotFound(err) {
				return err
			}
			rule, err := s.rule(ctx, member, tier, int(today.Sub(*end).Hours()/24))
			if err != nil {
				return err
			}
			if !rule.RenewalAllowed {
				continue
			}
		}
		name := "This customer"
		if number := text(member["member_number"]); number != "" {
			name = "Member " + number + " is this customer, who"
		}
		return apperr.Conflict(name + " already has a membership. Renew that one instead.").
			WithDetails(map[string]any{"reason": "already_member", "member_id": text(member["id"])})
	}
	return nil
}

// sell records a period and bills it. lock is taken before the request is
// looked up, so a repeat that arrives while the first still runs finds it.
func (s *Service) sell(
	ctx context.Context,
	kind, requestKey string,
	lock func(context.Context) error,
	prepare func(context.Context) (map[string]any, salePlan, error),
	startsOn string,
) (*SaleResult, error) {
	requestKey = strings.TrimSpace(requestKey)
	if requestKey == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	if s.deps.TxMgr == nil {
		return nil, apperr.Internal("selling a membership requires a transaction", nil)
	}
	var out *SaleResult
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		if err := lock(ctx); err != nil {
			return err
		}
		done, err := s.periods.ByRequest(ctx, kind+requestKey)
		if err != nil {
			return err
		}
		if done != nil {
			out, err = s.saleResult(ctx, *done)
			if out != nil {
				out.AlreadyRecorded = true
			}
			return err
		}
		member, plan, err := prepare(ctx)
		if err != nil {
			return err
		}
		if day := strings.TrimSpace(startsOn); day != "" && day != plan.startsOn.Format(time.DateOnly) {
			return apperr.Conflict(fmt.Sprintf("This membership changed since you opened it: the next period now starts on %s. Check it and try again.", dayText(plan.startsOn))).
				WithDetails(map[string]any{"reason": "membership_changed"})
		}
		period := repository.Period{
			ID: uuid.NewString(), MemberID: text(member["id"]), TierID: text(plan.tier["id"]),
			Months: plan.months, StartsOn: plan.startsOn, EndsOn: plan.endsOn, Price: plan.price,
			RequestKey: kind + requestKey, Prior: priorOf(member),
		}
		if err := s.periods.Insert(ctx, period); err != nil {
			return err
		}
		if plan.free() {
			if err := s.start(ctx, &period, "", period.Price); err != nil {
				return err
			}
		} else if err := s.bill(ctx, member, plan, period); err != nil {
			return err
		}
		saved, err := s.periods.ByID(ctx, period.ID)
		if err != nil {
			return err
		}
		if saved == nil {
			return apperr.Internal("the membership period was not saved", nil)
		}
		out, err = s.saleResult(ctx, *saved)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// bill raises the issued sales invoice for a period. Issuing it starts the
// period (BillSource); an invoice held for approval starts it later.
func (s *Service) bill(ctx context.Context, member map[string]any, plan salePlan, period repository.Period) error {
	creator, err := s.invoiceCreator()
	if err != nil {
		return err
	}
	label := fmt.Sprintf("Membership: %s, %s to %s", text(plan.tier["name"]), dayText(plan.startsOn), dayText(plan.endsOn))
	if number := text(member["member_number"]); number != "" {
		label += " (member " + number + ")"
	}
	line := map[string]any{
		sourcebilling.FieldMembershipPeriod: period.ID,
		"description":                       label,
		"quantity":                          1,
		"unit_price":                        plan.price,
	}
	if productID := text(plan.tier["product_id"]); productID != "" {
		line["product_id"] = productID
	}
	invoice, err := creator.Create(ctx, map[string]any{
		"invoice_type": "sales",
		"status":       "sent",
		"customer_id":  text(member["customer_id"]),
		"items":        []any{line},
	})
	if err != nil {
		return err
	}
	now, err := s.periods.ByID(ctx, period.ID)
	if err != nil {
		return err
	}
	if now == nil || now.InvoiceID != "" {
		return nil
	}
	now.InvoiceID = text(invoice["id"])
	return s.periods.Save(ctx, *now)
}

func priorOf(member map[string]any) repository.Prior {
	prior := repository.Prior{Status: strings.ToLower(text(member["status"])), TierID: text(member["membership_tier_id"])}
	if at := conv.ToTime(member["expires_at"]); !at.IsZero() {
		prior.ExpiresAt = &at
	}
	return prior
}

func (s *Service) saleResult(ctx context.Context, p repository.Period) (*SaleResult, error) {
	currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	out := &SaleResult{
		MemberID: p.MemberID, PeriodID: p.ID, Price: p.Price, Currency: currency, Started: p.StartedAt != nil,
		StartsOn: p.StartsOn.Format(time.DateOnly), EndsOn: p.EndsOn.Format(time.DateOnly), InvoiceID: p.InvoiceID,
	}
	if p.InvoiceID == "" {
		return out, nil
	}
	invoice, err := s.deps.CRUD.Get(ctx, "Invoice", p.InvoiceID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	out.InvoiceNumber, out.InvoiceStatus = text(invoice["invoice_number"]), text(invoice["status"])
	return out, nil
}
