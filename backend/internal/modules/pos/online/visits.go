package online

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Visit is an order as its guest sees it.
type Visit struct {
	Company publicpage.CompanyCard `json:"company"`
	Number  string                 `json:"number"`
	// Status is new, accepted, ready, completed, declined or cancelled.
	Status    string `json:"status"`
	OrderType string `json:"order_type"`
	Priced
	CreatedAt string `json:"created_at"`
	// WantedAt is the time the guest asked for, ReadyAt when the shop says it is.
	WantedAt string `json:"wanted_at,omitempty"`
	ReadyAt  string `json:"ready_at,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// Token opens the order again. It is given once, to who just sent it.
	Token string `json:"token,omitempty"`
	// Emailed and Texted: the guest hears that way when the order changes.
	Emailed bool `json:"emailed,omitempty"`
	Texted  bool `json:"texted,omitempty"`
	// Pay is where paying the order online stands; nil for an order that is
	// paid at the shop or on delivery.
	Pay *GuestPay `json:"pay,omitempty"`
}

// secretOf is the token of the order a request made at a company: only who made
// up the request's id, at random, can work it out.
func secretOf(companyID, requestID string) string {
	sum := sha256.Sum256([]byte("online-order:" + companyID + ":" + requestID))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// order resolves the secret link of one order, like open does a page. It works
// while the page is closed: the order is still to be collected.
func (s *Service) order(ctx context.Context, token string) (context.Context, string, error) {
	if !publicpage.IsSecret(token) {
		return nil, "", errNoOrder
	}
	return publicpage.Open(ctx, s.deps, pluginID, `SELECT tenant_id::text, company_id, id FROM online_orders WHERE secret_hash = $1
		AND created_at > now() - interval '`+fmt.Sprint(int(linkFor.Hours()))+` hours'`, publicpage.Hash(token), errNoOrder)
}

// Visit returns the order behind a guest's link. An order that was not paid in
// time is called off as soon as its guest looks.
func (s *Service) Visit(ctx context.Context, token string) (*Visit, error) {
	ctx, id, err := s.order(ctx, token)
	if err != nil {
		return nil, err
	}
	s.expireQuietly(ctx, id)
	return s.visit(ctx, id)
}

// Cancel calls the order off, until the shop accepted it. What the guest paid
// for it online goes back to them.
func (s *Service) Cancel(ctx context.Context, token string) (*Visit, error) {
	ctx, id, err := s.order(ctx, token)
	if err != nil {
		return nil, err
	}
	before, err := s.load(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if before.PayState == payAwaiting && s.pay != nil {
		// The page to pay on is closed first: a payment that is being made
		// while the order is called off would arrive for nothing.
		if _, err := s.pay.Close(ctx, onlinepay.PurposeOrder, id); err != nil {
			logging.LogInfraWarning(ctx, "pos.online_order.close_failed", "online.Service.Cancel", "close", err)
			return nil, errPayBusy
		}
	}
	owed := false
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		owed = false
		o, err := s.load(ctx, id, true)
		if err != nil {
			return err
		}
		switch o.Status {
		case statusCancelled:
			return nil
		case statusNew:
		default:
			return apperr.Conflict("We already have your order in hand. Please call us to change it.")
		}
		scope := tenant.FromContext(ctx)
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET status = 'cancelled', finished_at = now(),
				refund_due_amount = `+owedBackSQL+`, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id); err != nil {
			return fmt.Errorf("cancel the online order: %w", err)
		}
		if err := s.publish(ctx, id, o); err != nil {
			return err
		}
		if owed = o.owedBack() > 0; !owed {
			return nil
		}
		o.Status = statusCancelled
		if err := s.tell(ctx, o, msgPayBack); err != nil {
			return err
		}
		return s.audit(ctx, orderEntity, o.ID, "online_order_cancelled_by_guest", map[string]any{"order_number": o.Number, "to_refund": o.owedBack()})
	})
	if err != nil {
		return nil, err
	}
	// Sweep any provider session started concurrently between pre-close and the
	// cancel transaction commit.
	if before.PayState == payAwaiting && s.pay != nil {
		if _, err := s.pay.Close(ctx, onlinepay.PurposeOrder, id); err != nil {
			logging.LogInfraWarning(ctx, "pos.online_order.post_cancel_close_failed", "online.Service.Cancel", "close", err)
		}
	}
	if owed {
		if err := s.refund(ctx, id); err != nil {
			logging.LogInfraWarning(ctx, "pos.online_order.refund_failed", "online.Service.Cancel", "refund", err)
		}
	}
	return s.visit(ctx, id)
}

func (s *Service) visit(ctx context.Context, id string) (*Visit, error) {
	o, err := s.load(ctx, id, false)
	if err != nil {
		return nil, err
	}
	card, loc, err := publicpage.Card(ctx, s.deps)
	if err != nil {
		return nil, err
	}
	stamp := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.In(loc).Format(time.RFC3339)
	}
	out := &Visit{
		Company: card, Number: o.Number, Status: o.Status, OrderType: o.OrderType, Priced: o.Priced,
		CreatedAt: stamp(&o.CreatedAt), WantedAt: stamp(o.WantedAt), ReadyAt: stamp(o.ReadyAt), Reason: cmp.Or(o.Reason, ""),
	}
	if out.Pay, err = s.guestPay(ctx, o, loc); err != nil {
		return nil, err
	}
	return out, s.heard(ctx, id, out)
}
