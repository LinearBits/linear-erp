package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// mayOpenDepositDocument checks the caller may work on the document: who sees
// it, or who takes its money at a till.
func (s *DefaultService) mayOpenDepositDocument(ctx context.Context, quotation bool, registerID string, action string) error {
	if strings.TrimSpace(registerID) != "" && s.auth.CheckPermission(ctx, "pos", plugincaps.ActionAccess) == nil {
		return nil
	}
	resource := "salesorder"
	if quotation {
		resource = "quotation"
	}
	return s.auth.CheckPermission(ctx, resource, action)
}

// GetOrderDeposits is what a sales order or a quotation asks for and holds.
func (s *DefaultService) GetOrderDeposits(ctx context.Context, req types.OrderDepositsRequest) (*types.OrderDeposits, error) {
	if err := s.mayOpenDepositDocument(ctx, strings.TrimSpace(req.QuotationID) != "", "", plugincaps.ActionView); err != nil {
		return nil, err
	}
	port, err := s.depositsNeedFinance(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.openDepositDocument(ctx, req.SalesOrderID, req.QuotationID, false)
	if err != nil {
		return nil, err
	}
	out, err := s.orderDeposits(ctx, port, d)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// tillSession checks the caller may use the till a request names and returns
// its register and session; both empty for a request from the office.
func (s *DefaultService) tillSession(ctx context.Context, registerID, sessionID string) (string, string, error) {
	registerID, sessionID = strings.TrimSpace(registerID), strings.TrimSpace(sessionID)
	if registerID == "" && sessionID == "" {
		return "", "", nil
	}
	if sessionID == "" {
		return "", "", apperr.Validation("open a till session first").WithDetails(map[string]any{"reason": "session_not_open"})
	}
	bound, err := s.bindSaleSession(ctx, saleParams{RegisterID: registerID, SessionID: sessionID})
	return bound.RegisterID, bound.SessionID, err
}

// TakeOrderDeposit takes money ahead of the invoices of a sales order or an
// accepted quotation: at a till, or at the office into an account. It is at most
// what is left to pay. An order that already has unpaid invoices settles them
// with it.
func (s *DefaultService) TakeOrderDeposit(ctx context.Context, req types.TakeOrderDepositRequest) (*types.TakeOrderDepositResponse, error) {
	if err := s.mayOpenDepositDocument(ctx, strings.TrimSpace(req.QuotationID) != "", req.RegisterID, plugincaps.ActionView); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "cash"
	}
	if err := s.requireTillForCash(ctx, method, req.RegisterID); err != nil {
		return nil, err
	}
	port, err := s.depositsNeedFinance(ctx)
	if err != nil {
		return nil, err
	}
	var out types.TakeOrderDepositResponse
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		d, err := s.openDepositDocument(txCtx, req.SalesOrderID, req.QuotationID, true)
		if err != nil {
			return err
		}
		out, err = s.takeDeposit(txCtx, port, d, req, method, key)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// takeDeposit takes a deposit for a locked document.
func (s *DefaultService) takeDeposit(ctx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument, req types.TakeOrderDepositRequest, method, key string) (types.TakeOrderDepositResponse, error) {
	var out types.TakeOrderDepositResponse
	registerID, sessionID, err := s.tillSession(ctx, req.RegisterID, req.SessionID)
	if err != nil {
		return out, err
	}
	before, err := s.orderDeposits(ctx, port, d)
	if err != nil {
		return out, err
	}
	taken := func(deposits []plugincaps.Deposit) bool {
		for _, dep := range deposits {
			if dep.RequestKey == key {
				return true
			}
		}
		return false
	}
	// A repeated request is answered with the deposit it made, also when the
	// quotation has become an order since.
	replay := taken(before.Deposits)
	if orderID := conv.AsString(d.row["sales_order_id"]); !replay && d.status == quotationConverted && orderID != "" {
		moved, err := port.DocumentDeposits(ctx, plugincaps.DepositOwner{Type: plugincaps.DepositForSalesOrder, ID: orderID})
		if err != nil {
			return out, err
		}
		replay = taken(moved.Deposits)
	}
	if !replay {
		if !before.CanTake {
			return out, apperr.Conflict(before.TakeRefusal)
		}
		if money.ToMinor(req.Amount, d.decimals) > money.ToMinor(before.LeftToPay, d.decimals) {
			return out, apperr.Validation(fmt.Sprintf("The deposit is more than the %s %.*f left to pay.", d.base, d.decimals, before.LeftToPay))
		}
	}
	deposit, err := port.HoldDeposit(ctx, plugincaps.HoldDepositRequest{
		For: d.owner, CustomerID: conv.AsString(d.row["customer_id"]), Amount: req.Amount, PaymentMethod: method,
		PaymentAccountID: req.PaymentAccountID, RegisterID: registerID, SessionID: sessionID, PaidOn: req.PaidOn,
		Reference: req.Reference, Notes: req.Notes, DocumentTotal: d.money("total"), DocumentTax: d.money("tax_amount"),
		IdempotencyKey: key,
	})
	if err != nil {
		return out, err
	}
	out.Deposit = *deposit
	out.Order, err = s.orderDeposits(ctx, port, d)
	return out, err
}

// RefundOrderDeposit pays held money back. At a till it needs the authority a
// refund of a sale needs; at the office the company's approval chain for
// customer refunds decides when it covers the amount.
func (s *DefaultService) RefundOrderDeposit(ctx context.Context, req types.RefundOrderDepositRequest) (*types.ReleaseOrderDepositResponse, error) {
	if err := s.mayOpenDepositDocument(ctx, strings.TrimSpace(req.QuotationID) != "", req.RegisterID, plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	return s.releaseOrderDeposit(ctx, req.SalesOrderID, req.QuotationID, func(txCtx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) (*plugincaps.DepositRelease, error) {
		return s.refundDeposit(txCtx, port, d, req)
	})
}

// refundDeposit pays back money held for a locked document.
func (s *DefaultService) refundDeposit(ctx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument, req types.RefundOrderDepositRequest) (*plugincaps.DepositRelease, error) {
	registerID, sessionID, err := s.tillSession(ctx, req.RegisterID, req.SessionID)
	if err != nil {
		return nil, err
	}
	key := strings.TrimSpace(req.IdempotencyKey)
	if registerID != "" {
		held, err := port.DocumentDeposits(ctx, d.owner)
		if err != nil {
			return nil, err
		}
		amount, replay := req.Amount, false
		if amount == 0 {
			amount = math.Max(held.Held-held.AwaitingRefund, 0)
		}
		for _, dep := range held.Deposits {
			for _, use := range dep.Uses {
				replay = replay || use.RequestKey == key
			}
		}
		if !replay && amount > 0 {
			if err := s.checkDepositRefundAuthority(ctx, d, amount, req.ApprovalToken); err != nil {
				return nil, err
			}
		}
	}
	return port.ReleaseDeposit(ctx, plugincaps.ReleaseDepositRequest{
		For: d.owner, DepositID: req.DepositID, Outcome: plugincaps.DepositRefunded, Amount: req.Amount,
		PaymentMethod: req.PaymentMethod, PaymentAccountID: req.PaymentAccountID, RegisterID: registerID, SessionID: sessionID,
		Reference: req.Reference, Reason: req.Reason, Day: req.Date, IdempotencyKey: key,
	})
}

// checkDepositRefundAuthority lets a refund at the till through when the
// caller's role may refund the amount, or when somebody whose role may has
// approved exactly this one.
func (s *DefaultService) checkDepositRefundAuthority(ctx context.Context, d *depositDocument, amount float64, token string) error {
	limits, err := s.auth.CheckPermissionWithLimits(ctx, "return", plugincaps.ActionCreate)
	may := err == nil && limits.CanRefund
	if may && (limits.MaxRefundAmount <= 0 || !exceedsLimit(amount, limits.MaxRefundAmount, d.decimals)) {
		return nil
	}
	refuse := func(reason, msg string) error {
		return apperr.Forbidden(msg).WithDetails(map[string]any{
			"reason": reason, "approval_action": approval.ActionRefundDeposit, "resource_id": d.owner.ID, "amount": amount,
		})
	}
	if token = strings.TrimSpace(token); token == "" {
		if may {
			return refuse("approval_required", fmt.Sprintf("a refund of %s is over your role's limit of %s; a manager must approve it", money.Text(amount, d.decimals), money.Text(limits.MaxRefundAmount, d.decimals)))
		}
		return refuse("approval_required", "a manager or supervisor must approve this refund")
	}
	const denied = "the approving user's role does not allow refunds"
	_, err = s.approveTillAction(ctx, token, conv.AsString(d.row["tenant_id"]), conv.AsString(d.row["company_id"]), approval.Binding{
		Action: approval.ActionRefundDeposit, ResourceID: d.owner.ID, Amount: &amount, AmountRequired: true,
		AmountTolerance: money.FromMinor(1, d.decimals),
	}, tillApprovalPolicy{
		resource: "return", action: plugincaps.ActionCreate, reference: "Deposit refund",
		selfMessage: "you cannot approve your own refund", deniedMessage: denied,
		refuse: func(msg string) error { return refuse("approval_refused", msg) },
		check: func(limits plugincaps.RoleLimits) error {
			if !limits.CanRefund {
				return refuse("approval_refused", denied)
			}
			if limits.MaxRefundAmount > 0 && exceedsLimit(amount, limits.MaxRefundAmount, d.decimals) {
				return refuse("approver_limit_exceeded", fmt.Sprintf("a refund of %s is over the approving user's limit of %s; a manager must approve it", money.Text(amount, d.decimals), money.Text(limits.MaxRefundAmount, d.decimals)))
			}
			return nil
		},
	})
	return err
}

// KeepOrderDeposit makes held money the company's own, for a reason, on the
// income account chosen.
func (s *DefaultService) KeepOrderDeposit(ctx context.Context, req types.KeepOrderDepositRequest) (*types.ReleaseOrderDepositResponse, error) {
	if err := s.mayOpenDepositDocument(ctx, strings.TrimSpace(req.QuotationID) != "", "", plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	return s.releaseOrderDeposit(ctx, req.SalesOrderID, req.QuotationID, func(txCtx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) (*plugincaps.DepositRelease, error) {
		return port.ReleaseDeposit(txCtx, plugincaps.ReleaseDepositRequest{
			For: d.owner, DepositID: req.DepositID, Outcome: plugincaps.DepositKept, Amount: req.Amount,
			AccountID: req.AccountID, Reason: req.Reason, Day: req.Date, IdempotencyKey: req.IdempotencyKey,
		})
	})
}

func (s *DefaultService) releaseOrderDeposit(
	ctx context.Context, orderID, quotationID string,
	release func(ctx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) (*plugincaps.DepositRelease, error),
) (*types.ReleaseOrderDepositResponse, error) {
	port, err := s.depositsNeedFinance(ctx)
	if err != nil {
		return nil, err
	}
	var out types.ReleaseOrderDepositResponse
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		d, err := s.openDepositDocument(txCtx, orderID, quotationID, true)
		if err != nil {
			return err
		}
		done, err := release(txCtx, port, d)
		if err != nil {
			return err
		}
		out.Release = *done
		out.Order, err = s.orderDeposits(txCtx, port, d)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ReturnKeptDeposit takes back the decision to keep part of a deposit.
func (s *DefaultService) ReturnKeptDeposit(ctx context.Context, req types.ReturnKeptDepositRequest) (*types.OrderDeposits, error) {
	if err := s.mayOpenDepositDocument(ctx, strings.TrimSpace(req.QuotationID) != "", "", plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.UseID) == "" {
		return nil, apperr.Validation("use_id is required")
	}
	return s.changeOrderDeposits(ctx, req.SalesOrderID, req.QuotationID, func(txCtx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) error {
		return port.ReturnKeptDeposit(txCtx, d.owner, req.UseID, req.Reason)
	})
}

// ApplyOrderDeposits settles the order's unpaid invoices with what its deposits
// hold. Issuing an invoice does it by itself; this is for one that is owed again
// after its payment was voided.
func (s *DefaultService) ApplyOrderDeposits(ctx context.Context, req types.OrderDepositsRequest) (*types.OrderDeposits, error) {
	if err := s.mayOpenDepositDocument(ctx, false, "", plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.QuotationID) != "" {
		return nil, apperr.Validation("a quotation has no invoices; convert it to a sales order first")
	}
	return s.changeOrderDeposits(ctx, req.SalesOrderID, "", func(txCtx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) error {
		return port.ApplyToOpenInvoices(txCtx, d.owner.ID)
	})
}

func (s *DefaultService) changeOrderDeposits(
	ctx context.Context, orderID, quotationID string,
	change func(ctx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) error,
) (*types.OrderDeposits, error) {
	port, err := s.depositsNeedFinance(ctx)
	if err != nil {
		return nil, err
	}
	var out types.OrderDeposits
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		d, err := s.openDepositDocument(txCtx, orderID, quotationID, true)
		if err != nil {
			return err
		}
		if err := change(txCtx, port, d); err != nil {
			return err
		}
		out, err = s.orderDeposits(txCtx, port, d)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}
