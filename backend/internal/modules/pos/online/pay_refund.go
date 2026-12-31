package online

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RefundOrder gives back what an order owes its guest, when an earlier try did
// not work. It answers with the order as it stands afterwards: one that still
// owes says why.
func (s *Service) RefundOrder(ctx context.Context, req TillRequest) (*Order, error) {
	if _, err := s.decide(ctx, req, "online_order_refund_asked", func(_ context.Context, _ db.DBTX, o *Order) error {
		if o.RefundDue <= 0 {
			return apperr.Conflict("Nothing has to go back to the guest of this online order.")
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.afterRefund(ctx, req.OrderID)
}

// afterRefund tries the refund an order owes and returns the order as it
// stands then.
func (s *Service) afterRefund(ctx context.Context, orderID string) (*Order, error) {
	if err := s.refund(ctx, orderID); err != nil {
		logging.LogInfraWarning(ctx, "pos.online_order.refund_failed", "online.Service.refund", "refund", err)
	}
	return s.load(ctx, orderID, false)
}

// refund gives back what the order owes its guest: the provider first, then the
// books. Each refund has a key made of what went back before and what goes back
// now, so asking again, by two people at once or after a lost answer, gives
// the money back once. A try that does not work leaves the order owing and
// says why.
func (s *Service) refund(ctx context.Context, orderID string) error {
	o, err := s.load(ctx, orderID, false)
	if err != nil || o.RefundDue <= 0 {
		return err
	}
	if s.pay == nil {
		return s.refundFailed(ctx, o, errors.New("online payments are not set up on this server"))
	}
	decimals := money.Decimals(o.Currency)
	due, before := o.RefundDue, o.Refunded
	key := orderRefundKey(o.ID, before, due, decimals)
	back, err := s.pay.Refund(ctx, onlinepay.RefundOrder{
		Purpose: onlinepay.PurposeOrder, ReferenceID: o.ID, Key: key, Amount: decimal.NewFromFloat(due).Round(int32(decimals)),
	})
	if err != nil {
		return s.refundFailed(ctx, o, err)
	}
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		now, err := s.load(ctx, o.ID, true)
		if err != nil {
			return err
		}
		if money.ToMinor(now.Refunded, decimals) != money.ToMinor(before, decimals) {
			// Somebody else noted this refund meanwhile.
			return nil
		}
		// The money went back: the books follow also while their app is off.
		deposits, err := pluginkit.ResolveToUndo[plugincaps.DepositHoldingPort](ctx, s.deps.Registry, plugincaps.CapDepositHolding)
		if err != nil {
			return err
		}
		if _, err := deposits.ReleaseDeposit(ctx, plugincaps.ReleaseDepositRequest{
			For: now.owner(), Outcome: plugincaps.DepositRefunded, Amount: due, ByProvider: true,
			Reference: back.ProviderRefundID, Reason: "Returned to the guest's card", IdempotencyKey: key,
		}); err != nil {
			return err
		}
		scope := tenant.FromContext(ctx)
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET refunded_amount = refunded_amount + $4,
				refund_due_amount = GREATEST(refund_due_amount - $4, 0), refund_problem = '', updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, o.ID, due); err != nil {
			return fmt.Errorf("note the refund of an online order: %w", err)
		}
		if err := s.publish(ctx, o.ID, now); err != nil {
			return err
		}
		return s.audit(ctx, orderEntity, o.ID, "online_order_refunded", map[string]any{
			"order_number": o.Number, "amount": due, "provider_refund_id": back.ProviderRefundID,
		})
	})
	if err != nil {
		var refused *apperr.AppError
		if errors.As(err, &refused) {
			return s.refundFailed(ctx, o, &onlinepay.RefundProblem{
				Staff: "The money went back to the guest, but the books could not record it: " + apperr.ClientMessage(err) + ". Sort that out, then try again.",
			})
		}
		return err
	}
	return nil
}

// refundFailed keeps why a refund did not work on the order, where the tills
// show it, and tells the staff the first time.
func (s *Service) refundFailed(ctx context.Context, o *Order, cause error) error {
	staff := "The refund could not be made. Try again in a minute."
	var problem *onlinepay.RefundProblem
	if errors.As(cause, &problem) {
		staff, cause = problem.Staff, nil
	}
	scope := tenant.FromContext(ctx)
	if err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET refund_problem = $4, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND refund_due_amount > 0`, scope.TenantID, scope.CompanyID, o.ID, staff); err != nil {
			return fmt.Errorf("keep why the refund of an online order failed: %w", err)
		}
		return s.publish(ctx, o.ID, o)
	}); err != nil {
		return err
	}
	if o.RefundProblem == "" {
		message := fmt.Sprintf("%s of online order %s has to go back to the guest and did not: %s Open Online orders at the till and press Refund to try again.",
			o.amount(o.RefundDue), o.Number, staff)
		if err := s.tellStaff(ctx, o.ID, "An online order's refund needs your attention", message); err != nil {
			logging.LogInfraWarning(ctx, "pos.online_order.refund_notice_failed", "online.Service.refundFailed", "notify", err)
		}
	}
	return cause
}

func (s *Service) expireQuietly(ctx context.Context, orderID string) {
	if err := s.expire(ctx, orderID); err != nil {
		logging.LogInfraWarning(ctx, "pos.online_order.expire_failed", "online.Service.expire", "expire", err)
	}
}

// expire calls off an order whose guest did not pay in time. The page to pay on
// is closed at the provider first, so nothing can be paid for it afterwards; a
// payment that turns out to have been made is the order's, and money that
// arrived and could not be recorded keeps the order for a person to look at.
func (s *Service) expire(ctx context.Context, orderID string) error {
	o, err := s.load(ctx, orderID, false)
	if err != nil || !s.overdue(ctx, o) {
		return err
	}
	review := false
	if s.pay != nil {
		paid, err := s.pay.Close(ctx, onlinepay.PurposeOrder, o.ID)
		if err != nil || paid {
			return err
		}
		standing, err := s.pay.Offer(ctx, onlinepay.PurposeOrder, o.ID, decimal.Zero, o.Currency)
		if err != nil || standing.Open != nil {
			return err
		}
		review = standing.Last != nil && tookMoney(standing.Last)
	}
	return db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		now, err := s.load(ctx, o.ID, true)
		if err != nil || !s.overdue(ctx, now) {
			return err
		}
		scope := tenant.FromContext(ctx)
		q := db.Querier(ctx, s.deps.DB)
		if review {
			if _, err := q.Exec(ctx, `UPDATE online_orders SET pay_review = true, updated_at = now()
				WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, o.ID); err != nil {
				return fmt.Errorf("show an online order whose payment needs a look: %w", err)
			}
			return s.publish(ctx, o.ID, now)
		}
		if _, err := q.Exec(ctx, `UPDATE online_orders SET status = 'cancelled', reason = $4, finished_at = now(), updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, o.ID, notPaidInTime); err != nil {
			return fmt.Errorf("call off an unpaid online order: %w", err)
		}
		return s.audit(ctx, orderEntity, o.ID, "online_order_unpaid_expired", map[string]any{"order_number": o.Number})
	})
}

const (
	sweepBatch = 200
	// A payment the provider did not report within this time is asked about.
	askAfter = time.Minute
)

// Sweep looks after the orders that are paid online, in every company: one
// that was not paid in time is called off, one whose payment the provider has
// not reported is asked about, and money that is owed back and did not go back
// is tried again. ctx reads across tenants to find them; each order is then
// handled in its own company.
func (s *Service) Sweep(ctx context.Context, pool db.Pool) error {
	if s.pay == nil || pool == nil {
		return nil
	}
	bypassCtx := tenant.BypassContext(ctx)
	rows, err := pool.Query(bypassCtx, `SELECT tenant_id::text, company_id, id, refund_due_amount > 0, created_at
		FROM online_orders
		WHERE `+unpaidSQL+` OR (refund_due_amount > 0
			AND (refund_problem = '' OR updated_at < now() - interval '10 minutes'))
		ORDER BY (refund_due_amount > 0 AND refund_problem <> '') ASC, updated_at ASC, created_at ASC
		LIMIT $1`, sweepBatch)
	if err != nil {
		return fmt.Errorf("find the online orders whose money needs a look: %w", err)
	}
	type due struct {
		tenantID, companyID, id string
		refund                  bool
		createdAt               time.Time
	}
	var found []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.tenantID, &d.companyID, &d.id, &d.refund, &d.createdAt); err != nil {
			rows.Close()
			return err
		}
		found = append(found, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range found {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !pluginkit.CompanyHasApps(ctx, s.deps.IsPluginEnabled, d.tenantID, d.companyID, pluginID) {
			continue
		}
		ctx := tenant.WithScope(ctx, tenant.Scope{TenantID: d.tenantID, CompanyID: d.companyID})
		var err error
		switch {
		case d.refund:
			err = s.refundFromSweep(ctx, d.id)
		default:
			err = s.follow(ctx, d.id, d.createdAt)
		}
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "pos.online_order.sweep_failed", slog.String("order_id", d.id), logging.ErrorAttr(err))
		}
	}
	return s.pay.ProcessRefundJobs(bypassCtx, pool)
}

func orderRefundKey(orderID string, before, due float64, decimals int) string {
	return fmt.Sprintf("order:%s:%d:%d", orderID, money.ToMinor(before, decimals), money.ToMinor(due, decimals))
}

func (s *Service) refundFromSweep(ctx context.Context, orderID string) error {
	o, err := s.load(ctx, orderID, false)
	if err != nil || o.RefundDue <= 0 {
		return err
	}
	key := orderRefundKey(o.ID, o.Refunded, o.RefundDue, money.Decimals(o.Currency))
	exhausted, err := s.pay.AutoRefundExhausted(ctx, key)
	if err != nil {
		return err
	}
	if exhausted {
		return nil
	}
	return s.refund(ctx, orderID)
}

// follow moves an unpaid order on: called off when its time is over, else the
// provider is asked whether it was paid.
func (s *Service) follow(ctx context.Context, orderID string, createdAt time.Time) error {
	o, err := s.load(ctx, orderID, false)
	if err != nil || o.PayState != payAwaiting {
		return err
	}
	if s.overdue(ctx, o) {
		return s.expire(ctx, orderID)
	}
	if s.deps.Now(ctx).Sub(createdAt) < askAfter {
		return nil
	}
	return s.pay.Confirm(ctx, onlinepay.PurposeOrder, orderID)
}
