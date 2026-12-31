package online

import (
	"context"
	"errors"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A guest can pay an order by card on its page, on the payment provider's own
// page, through the company's own account with the provider.
//
// What arrives is not a sale yet: it is held for the order, as money the
// company owes, until a till rings the order up and takes it as the sale's
// tender. An order that is called off owes it back, and it goes back the way
// it came. The order's own columns say where the money stands:
//
//	paid_amount        what arrived
//	sale_paid_amount   what the till's sale took of it
//	refund_due_amount  what has to go back and did not yet
//	refunded_amount    what went back
//
// What is left of paid_amount is held for the sale.
const (
	// How a page lets its guests pay.
	paymentShop   = "shop"
	paymentChoice = "choice"
	paymentOnline = "online"

	// Where an order that is paid online stands.
	payAwaiting  = "awaiting"
	payChecking  = "checking"
	payPaid      = "paid"
	payRefundDue = "refund_due"
	payRefunded  = "refunded"
	payUnpaid    = "unpaid"

	// payWindow is how long a guest has to pay before the order is called off:
	// long enough for a bank's extra check, short for food. onlinepay.Start
	// clamps the provider session expiry upward to satisfy provider minimums
	// (such as Stripe's 30-minute floor), while expire() closes it at payWindow.
	payWindow = 20 * time.Minute
	// maxUnpaid is how many orders of one page may wait for their payment.
	maxUnpaid = 25
	// maxStaffTold bounds how many people one order's money tells.
	maxStaffTold = 25

	// unpaidSQL selects an order that waits for its guest to pay. No till has
	// it yet.
	unpaidSQL = `(pay_online AND paid_amount = 0 AND NOT pay_review AND status = 'new')`
	// owedBackSQL is what an order that is called off owes its guest: all that
	// arrived, went into no sale and did not go back.
	owedBackSQL = `(paid_amount - refunded_amount - sale_paid_amount)`

	notPaidInTime = "It was not paid in time."
)

var (
	errNoPay      = apperr.Conflict("This order cannot be paid online right now. Reload the page to see where it stands.")
	errPayTooLate = apperr.Conflict("The time to pay ran out, so the order was called off. Please order again.")
	errPayBusy    = apperr.Conflict("Your payment is still being checked. Try again in a moment.")
	errNoLedger   = apperr.Conflict("the books cannot take the money: the accounting app is switched off")
)

// Money is how an order stands that its guest pays on the page.
type Money struct {
	// PayOnline: the guest pays on the page, not at the till.
	PayOnline bool `json:"pay_online"`
	// PayState is awaiting, checking, paid, refund_due, refunded or unpaid; ""
	// for an order that is paid at the till.
	PayState string `json:"pay_state,omitempty"`
	// Paid arrived online. Held of it is there for the till's sale to take,
	// RefundDue has to go back to the guest and Refunded went back.
	Paid      float64 `json:"paid"`
	Held      float64 `json:"held"`
	RefundDue float64 `json:"refund_due"`
	Refunded  float64 `json:"refunded"`
	// RefundProblem is why the last try to give money back did not work, in
	// words for the staff.
	RefundProblem string `json:"refund_problem,omitempty"`
	// PayReview is true whenever staff must inspect the online payment (including
	// a manual refund or failed refund at the provider) before fulfilling/selling.
	PayReview bool `json:"pay_review,omitempty"`

	payReview    bool
	payExpiresAt *time.Time
	salePaid     float64
}

// stand works out what the columns of a paid order mean.
func (o *Order) stand() {
	m := &o.Money
	if !m.PayOnline {
		return
	}
	m.PayReview = m.payReview
	m.Held = max(0, money.Round(m.Paid-m.salePaid-m.RefundDue-m.Refunded, money.Decimals(o.Currency)))
	switch {
	case m.payReview:
		m.PayState = payChecking
	case m.Paid <= 0 && o.Status == statusNew:
		m.PayState = payAwaiting
	case m.Paid <= 0:
		m.PayState = payUnpaid
	case m.RefundDue > 0:
		m.PayState = payRefundDue
	case m.Refunded >= m.Paid:
		m.PayState = payRefunded
	default:
		m.PayState = payPaid
	}
}

// owedBack is what an order that is called off owes its guest (owedBackSQL).
func (o *Order) owedBack() float64 {
	return max(0, money.Round(o.Paid-o.Refunded-o.salePaid, money.Decimals(o.Currency)))
}

func (o *Order) owner() plugincaps.DepositOwner {
	return plugincaps.DepositOwner{Type: plugincaps.DepositForOnlineOrder, ID: o.ID, Number: o.Number}
}

func (o *Order) amount(v float64) string {
	text := money.Text(v, money.Decimals(o.Currency))
	if o.Currency != "" {
		text += " " + o.Currency
	}
	return text
}

// overdue reports an unpaid order whose time to pay is over.
func (s *Service) overdue(ctx context.Context, o *Order) bool {
	return o.PayState == payAwaiting && o.payExpiresAt != nil && !s.deps.Now(ctx).Before(*o.payExpiresAt)
}

// payReady reports whether the company in ctx can take a guest's payment of
// amount: its account takes payments for orders, the provider can charge the
// amount, the books can hold it and the server knows the page to come back to.
func (s *Service) payReady(ctx context.Context, amount decimal.Decimal, currency string) (bool, error) {
	if s.pay == nil || publicpage.Address(s.deps.Config, "") == "" {
		return false, nil
	}
	if _, err := s.deposits.Resolve(ctx); err != nil {
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return false, nil
		}
		return false, err
	}
	return s.pay.Takes(ctx, onlinepay.PurposeOrder, amount, currency)
}

// payment is how the guests of a page pay right now: what the page asks for,
// while the company can take payments online. A page that takes nothing else
// takes no orders without them.
func (s *Service) payment(ctx context.Context, page *Page) (string, error) {
	if page.Payment != paymentChoice && page.Payment != paymentOnline {
		return paymentShop, nil
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return "", err
	}
	ready, err := s.payReady(ctx, probeAmount, conv.AsString(company["currency"]))
	switch {
	case err != nil:
		return "", err
	case ready:
		return page.Payment, nil
	case page.Payment == paymentOnline:
		return "", errNoPage
	}
	return paymentShop, nil
}

// probeAmount is an amount every currency can be charged for, to ask whether a
// currency can be charged at all.
var probeAmount = decimal.NewFromInt(1000)

// GuestPay is where paying an order online stands for its guest.
type GuestPay struct {
	// State is awaiting, processing, checking, paid, returning, refunded or
	// unpaid.
	State string `json:"state"`
	// Amount is what is to pay while the order waits for it, else what was paid.
	Amount float64 `json:"amount"`
	// Until is when an order that is not paid is called off.
	Until string `json:"until,omitempty"`
	// CanPay: the page to pay on can be opened now.
	CanPay bool `json:"can_pay,omitempty"`
	// Last is expired or failed when the newest try took no money.
	Last string `json:"last,omitempty"`
	// Returning is on its way back to the guest, Returned went back.
	Returning float64 `json:"returning,omitempty"`
	Returned  float64 `json:"returned,omitempty"`
}

// guestPay reads where paying o stands, from the order and from what the
// provider said so far. It is nil for an order that is paid at the till.
func (s *Service) guestPay(ctx context.Context, o *Order, loc *time.Location) (*GuestPay, error) {
	if !o.PayOnline {
		return nil, nil
	}
	out := &GuestPay{Amount: o.Paid, Returning: o.RefundDue, Returned: o.Refunded}
	switch o.PayState {
	case payPaid, payRefunded, payUnpaid, payChecking:
		out.State = o.PayState
		return out, nil
	case payRefundDue:
		out.State = "returning"
		return out, nil
	}
	out.State, out.Amount = payAwaiting, o.Total
	if o.payExpiresAt != nil {
		out.Until = o.payExpiresAt.In(loc).Format(time.RFC3339)
	}
	if s.pay == nil {
		return out, nil
	}
	standing, err := s.pay.Offer(ctx, onlinepay.PurposeOrder, o.ID, decimal.NewFromFloat(o.Total), o.Currency)
	if err != nil {
		return nil, err
	}
	switch last := standing.Last; {
	case standing.Open != nil && standing.Open.Status == onlinepay.StatusProcessing:
		out.State = "processing"
		return out, nil
	case last != nil && tookMoney(last):
		// The money arrived and is not the order's yet: asking for it again
		// would take it twice.
		out.State = payChecking
		return out, nil
	case last != nil && standing.Open == nil:
		out.Last = last.Status
	}
	ready, err := s.payReady(ctx, decimal.NewFromFloat(o.Total), o.Currency)
	if err != nil {
		return nil, err
	}
	out.CanPay = ready && !s.overdue(ctx, o)
	return out, nil
}

func tookMoney(a *onlinepay.Attempt) bool {
	switch a.Status {
	case onlinepay.StatusPaid, onlinepay.StatusNeedsReview, onlinepay.StatusRefunded:
		return true
	}
	return false
}

// Pay opens the provider's page to pay the order behind a guest's link.
func (s *Service) Pay(ctx context.Context, token string) (*onlinepay.Started, error) {
	ctx, id, err := s.order(ctx, token)
	if err != nil {
		return nil, err
	}
	o, err := s.load(ctx, id, false)
	if err != nil {
		return nil, err
	}
	switch {
	case s.pay == nil || o.PayState != payAwaiting:
		return nil, errNoPay
	case s.overdue(ctx, o):
		s.expireQuietly(ctx, id)
		return nil, errPayTooLate
	}
	if ready, err := s.payReady(ctx, decimal.NewFromFloat(o.Total), o.Currency); err != nil || !ready {
		return nil, cmpError(err, errNoPay)
	}
	payOrder := onlinepay.Order{
		Purpose: onlinepay.PurposeOrder, ReferenceID: o.ID,
		Amount:   decimal.NewFromFloat(o.Total).Round(int32(money.Decimals(o.Currency))),
		Currency: o.Currency, Description: "Order " + o.Number,
		// The order's link is a secret, and the provider keeps this address: the
		// guest's own browser remembers which order it left to pay.
		ReturnURL: publicpage.Address(s.deps.Config, "/order/status"),
	}
	if o.payExpiresAt != nil {
		payOrder.ExpiresAt = *o.payExpiresAt
	}
	started, err := s.pay.Start(ctx, payOrder)
	if err != nil {
		return nil, err
	}
	// Re-check order state after starting the provider session to close the
	// Pay/Cancel TOCTOU window if the order was cancelled or accepted meanwhile.
	latest, loadErr := s.load(ctx, id, false)
	if loadErr != nil || latest.Status != statusNew || latest.PayState != payAwaiting {
		if _, closeErr := s.pay.Close(ctx, onlinepay.PurposeOrder, id); closeErr != nil {
			logging.LogInfraWarning(ctx, "pos.online_order.close_after_race_failed", "online.Service.Pay", "close", closeErr)
		}
		if loadErr != nil {
			return nil, loadErr
		}
		return nil, errNoPay
	}
	return started, nil
}

func cmpError(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// Paid is the order behind a guest's link after they came back from the
// provider's page: what the provider says is recorded first, so the guest does
// not wait for its message. A provider that does not answer is no reason to
// hide the order: its message brings the same news.
func (s *Service) Paid(ctx context.Context, token string) (*Visit, error) {
	ctx, id, err := s.order(ctx, token)
	if err != nil {
		return nil, err
	}
	if s.pay != nil {
		if err := s.pay.Confirm(ctx, onlinepay.PurposeOrder, id); err != nil {
			logging.LogInfraWarning(ctx, "pos.online_order.confirm_failed", "online.Service.Paid", "confirm", err)
		}
	}
	s.expireQuietly(ctx, id)
	return s.visit(ctx, id)
}
