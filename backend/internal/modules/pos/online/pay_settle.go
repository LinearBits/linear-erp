package online

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// orderPayments says what a payment that arrived means for its order
// (onlinepay.Settler).
type orderPayments struct{ s *Service }

// HandlePayments makes the orders answer for what their guests pay online.
func (s *Service) HandlePayments() {
	if s.pay != nil {
		s.pay.Handle(onlinepay.PurposeOrder, orderPayments{s})
		s.pay.OnRefundJobDone(s.settleReturnRefundJob)
		s.pay.RefundJobGivenBack(s.returnRefundGivenBack)
	}
}

// hold records what arrived as money the company owes, for the order. One
// payment at the provider is one deposit, however often it is reported.
func (p orderPayments) hold(ctx context.Context, o *Order, a onlinepay.Attempt) (*plugincaps.Deposit, error) {
	s := p.s
	deposits, err := s.deposits.Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, errNoLedger
	}
	if err != nil {
		return nil, err
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	if base := strings.TrimSpace(conv.AsString(company["currency"])); !strings.EqualFold(base, a.Currency) {
		return nil, apperr.Conflict("the payment is in " + a.Currency + ", and the books are kept in " + base)
	}
	return deposits.HoldDeposit(ctx, plugincaps.HoldDepositRequest{
		For: o.owner(), Amount: a.Amount.InexactFloat64(), PaymentMethod: "card", Reference: a.ProviderPaymentID,
		Notes: "Paid online by the guest", IdempotencyKey: "online-order:" + a.ID,
	})
}

// Settle makes an order that waited for its payment a paid one: the money is
// held for it, the tills see it, and the guest hears that it arrived.
func (p orderPayments) Settle(ctx context.Context, a onlinepay.Attempt) (onlinepay.Outcome, error) {
	s := p.s
	o, err := s.load(ctx, a.ReferenceID, true)
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	decimals := money.Decimals(o.Currency)
	switch {
	case o.Status != statusNew || !o.PayOnline:
		return onlinepay.Outcome{}, apperr.Conflict("the order was called off before the payment arrived")
	case o.Paid > 0:
		return onlinepay.Outcome{}, apperr.Conflict("the order was paid before")
	case !strings.EqualFold(a.Currency, o.Currency) || money.ToMinor(a.Amount.InexactFloat64(), decimals) != money.ToMinor(o.Total, decimals):
		return onlinepay.Outcome{}, apperr.Conflict("the payment is not what the order costs")
	}
	deposit, err := p.hold(ctx, o, a)
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET paid_amount = $4::numeric, paid_at = $5, pay_review = false, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, o.ID, a.Amount.String(), a.PaidAt); err != nil {
		return onlinepay.Outcome{}, fmt.Errorf("mark the online order paid: %w", err)
	}
	if err := s.publish(ctx, o.ID, o); err != nil {
		return onlinepay.Outcome{}, err
	}
	if err := s.announce(ctx, o.ID); err != nil {
		return onlinepay.Outcome{}, err
	}
	if err := s.audit(ctx, orderEntity, o.ID, "online_order_paid_online", map[string]any{
		"order_number": o.Number, "amount": a.Amount.String(), "deposit_id": deposit.ID, "provider_payment_id": a.ProviderPaymentID,
	}); err != nil {
		return onlinepay.Outcome{}, err
	}
	s.dispatchOrderPushAsync(ctx, o.ID, o.Number, o.OrderType)
	return onlinepay.Outcome{PaymentID: deposit.ID, Applied: true}, nil
}

// Hold keeps money that arrived for an order which cannot take it any more: it
// was called off, or paid before. The money is held for the order all the same
// and owed back to the guest, so that it is in the books and goes back the way
// every refund of an order does.
func (p orderPayments) Hold(ctx context.Context, a onlinepay.Attempt, why error) (onlinepay.Outcome, error) {
	s := p.s
	o, err := s.load(ctx, a.ReferenceID, true)
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	deposit, err := p.hold(ctx, o, a)
	if err != nil {
		return onlinepay.Outcome{}, err
	}
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET pay_online = true, paid_amount = paid_amount + $4::numeric,
			paid_at = COALESCE(paid_at, $5), refund_due_amount = refund_due_amount + $4::numeric, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, o.ID, a.Amount.String(), a.PaidAt); err != nil {
		return onlinepay.Outcome{}, fmt.Errorf("keep the payment of an online order: %w", err)
	}
	if err := s.publish(ctx, o.ID, o); err != nil {
		return onlinepay.Outcome{}, err
	}
	if o, err = s.load(ctx, o.ID, false); err != nil {
		return onlinepay.Outcome{}, err
	}
	if err := s.tell(ctx, o, msgPayBack); err != nil {
		return onlinepay.Outcome{}, err
	}
	note := fmt.Sprintf("A guest paid %s %s online for order %s, which could not take it", a.Currency, a.Amount.String(), o.Number)
	if why != nil {
		note += ": " + apperr.ClientMessage(why)
	}
	if err := s.audit(ctx, orderEntity, o.ID, "online_order_payment_held", map[string]any{
		"order_number": o.Number, "amount": a.Amount.String(), "deposit_id": deposit.ID, "provider_payment_id": a.ProviderPaymentID,
	}); err != nil {
		return onlinepay.Outcome{}, err
	}
	return onlinepay.Outcome{
		PaymentID: deposit.ID,
		Review:    onlinepay.ReviewHeld,
		Note: note + ". The money is held for the order and is being given back to the guest. " +
			"Check under Online orders at the till that the refund went through.",
	}, nil
}

// Tell tells the people who record payments that an order's payment needs
// them. Money that arrived and could not be recorded also takes the order out
// of the wait for its payment and shows it to the tills.
func (p orderPayments) Tell(ctx context.Context, a onlinepay.Attempt) error {
	s := p.s
	if err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		before, err := s.load(ctx, a.ReferenceID, true)
		if err != nil {
			return err
		}
		if err := p.flag(ctx, a); err != nil {
			return err
		}
		return s.publish(ctx, a.ReferenceID, before)
	}); err != nil {
		return err
	}
	title := "An online order's payment needs your attention"
	switch a.ReviewReason {
	case onlinepay.ReviewRefunded:
		title = "An online order's payment was refunded"
	case onlinepay.ReviewRefundFailed:
		title = "An online order's refund failed"
	}
	return s.tellStaff(ctx, a.ReferenceID, title, a.ReviewNote)
}

// flag marks an order whose payment somebody has to look at.
func (p orderPayments) flag(ctx context.Context, a onlinepay.Attempt) error {
	s := p.s
	scope := tenant.FromContext(ctx)
	switch a.ReviewReason {
	case onlinepay.ReviewNotRecorded, onlinepay.ReviewAmountMismatch:
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET pay_review = true, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND `+unpaidSQL, scope.TenantID, scope.CompanyID, a.ReferenceID); err != nil {
			return fmt.Errorf("show an online order whose payment needs a look: %w", err)
		}
	case onlinepay.ReviewRefunded:
		// A manual provider refund must block accepting or ringing up the order
		// as PAID ONLINE even while paid_amount > 0.
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET pay_review = true, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND status IN ('new', 'accepted', 'ready')`,
			scope.TenantID, scope.CompanyID, a.ReferenceID); err != nil {
			return fmt.Errorf("flag an online order refunded at the provider: %w", err)
		}
	case onlinepay.ReviewRefundFailed:
		// An asynchronous refund failure leaves the merchant holding the money;
		// flag the order and reopen refund_due_amount for settled orders so
		// staff can reconcile without auto-refunding open orders.
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET pay_review = true,
				refund_problem = $4,
				refund_due_amount = CASE
					WHEN status IN ('declined', 'cancelled', 'completed')
					THEN GREATEST(refund_due_amount, paid_amount - refunded_amount - sale_paid_amount)
					ELSE refund_due_amount
				END,
				updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
			scope.TenantID, scope.CompanyID, a.ReferenceID, a.ReviewNote); err != nil {
			return fmt.Errorf("flag an online order whose refund failed: %w", err)
		}
	}
	return nil
}

// tellStaff leaves a notice about an order's money with the people who record
// payments.
func (s *Service) tellStaff(ctx context.Context, orderID, title, message string) error {
	notes := crud.Get("Notification")
	if notes == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	holders, err := plugincaps.PermissionHolders(ctx, s.auth, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: "payment", Action: plugincaps.ActionCreate,
	})
	if err != nil {
		return fmt.Errorf("list who records payments: %w", err)
	}
	// The notice is the company's, written by nobody who is signed in. All of
	// them are told, or the next try tells them.
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: scope.TenantID, CompanyID: scope.CompanyID})
	return db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		for i, h := range holders {
			if i == maxStaffTold {
				break
			}
			if _, err := notes.Create(ctx, map[string]any{
				"auth_user_id": h.UserID, "type": "online_payment", "priority": "high", "title": title, "message": message,
				"entity_type": orderEntity, "entity_id": orderID, "action_url": "/pos/sell",
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
