package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// checkReturnRefundAuthority lets the return through when the caller's role
// may refund this amount, or when a manager/supervisor approved exactly this
// return (process_return token bound to the sale and the refund, consumed in
// the return transaction). Returns the approver's user id when one was used.
// Amounts compare in the sale currency's minor units (decimals).
func (s *DefaultService) checkReturnRefundAuthority(
	ctx context.Context,
	req ProcessReturnRequest,
	tenantID, companyID string,
	decimals int,
	netRefund float64,
	unapprovedBefore float64,
	callerMayRefund bool,
	limits plugincaps.RoleLimits,
) (string, error) {
	// The role limit holds per sale, not per return: refunds already given on
	// this sale without an approval count toward it, so one refund split into
	// several returns still needs a manager once it passes the limit.
	cumulative := netRefund + math.Max(0, unapprovedBefore)
	if callerMayRefund && (limits.MaxRefundAmount <= 0 || !exceedsLimit(cumulative, limits.MaxRefundAmount, decimals)) {
		return "", nil
	}
	token := strings.TrimSpace(req.ApprovalToken)
	if token == "" {
		msg := "a manager or supervisor must approve this refund"
		if callerMayRefund {
			msg = fmt.Sprintf("refund of %.2f exceeds your role limit of %.2f; a manager must approve it", netRefund, limits.MaxRefundAmount)
			if cumulative > netRefund {
				msg = fmt.Sprintf("refunds on this sale would total %.2f, over your role limit of %.2f; a manager must approve this one", cumulative, limits.MaxRefundAmount)
			}
		}
		return "", apperr.Forbidden(msg).WithDetails(map[string]any{
			"reason":          "approval_required",
			"approval_action": approval.ActionProcessReturn,
			"net_refund":      netRefund,
		})
	}
	amount := netRefund
	claims, err := approval.Consume(ctx, token, tenantID, companyID, approval.Binding{
		Action:          approval.ActionProcessReturn,
		ResourceID:      req.SaleID,
		Amount:          &amount,
		AmountTolerance: money.FromMinor(1, decimals),
		// An approval names the refund it approves: one given without an
		// amount would cover any refund on the sale.
		AmountRequired: true,
	}, time.Now())
	if errors.Is(err, approval.ErrNonceClaim) {
		return "", err
	}
	if err != nil {
		return "", apperr.Forbidden(approval.RefusalMessage(err)).WithDetails(map[string]any{
			"reason":          "approval_refused",
			"approval_action": approval.ActionProcessReturn,
			"net_refund":      netRefund,
		})
	}
	if claims.ApproverUserID == tenant.FromContext(ctx).UserID {
		return "", apperr.Forbidden("you cannot approve your own refund").WithDetails(map[string]any{
			"reason":          "approval_refused",
			"approval_action": approval.ActionProcessReturn,
			"net_refund":      netRefund,
		})
	}
	// The approver needs refund authority of their own, up to their own role
	// limit (a supervisor approves up to 500; a manager without limit).
	approverLimits, err := plugincaps.RoleLimitsForUser(ctx, s.auth, plugincaps.AuthorizeRequest{
		UserID:    claims.ApproverUserID,
		TenantID:  tenantID,
		CompanyID: companyID,
		Action:    plugincaps.ActionCreate,
		Resource:  "return",
	})
	if err != nil || !approverLimits.CanRefund {
		return "", apperr.Forbidden("the approving user's role does not allow processing refunds").WithDetails(map[string]any{
			"reason":          "approval_refused",
			"approval_action": approval.ActionProcessReturn,
			"net_refund":      netRefund,
		})
	}
	if approverLimits.MaxRefundAmount > 0 && exceedsLimit(netRefund, approverLimits.MaxRefundAmount, decimals) {
		return "", apperr.Forbidden(fmt.Sprintf(
			"refund of %.2f exceeds the approving user's refund limit of %.2f; a manager must approve it",
			netRefund, approverLimits.MaxRefundAmount,
		)).WithDetails(map[string]any{
			"reason":              "approver_limit_exceeded",
			"approval_action":     approval.ActionProcessReturn,
			"net_refund":          netRefund,
			"approver_max_refund": approverLimits.MaxRefundAmount,
		})
	}
	if err := s.recordTillApproval(ctx, claims, "Refund"); err != nil {
		return "", err
	}
	return claims.ApproverUserID, nil
}

// checkCashRefundOfNonCash lets a refund pay out in cash only what the sale's
// own cash tenders can take back; paying out a card (or other non-cash) sale
// in cash needs a manager's approval of that amount (cash_refund token bound
// to the sale), from someone else with refund authority.
func (s *DefaultService) checkCashRefundOfNonCash(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	req ProcessReturnRequest,
	tenantID, companyID string,
	saleRow map[string]any,
	tenders []returnRefundTender,
) error {
	var cashOut float64
	for _, t := range tenders {
		if tender.Classify(t.Method) == tender.Cash {
			cashOut += t.Amount
		}
	}
	d := saleRowDecimals(saleRow)
	if cashOut = money.Round(cashOut, d); cashOut <= 0 {
		return nil
	}
	refundable, err := s.saleRefundableTenders(ctx, repo, tenantID, companyID, saleRow)
	if err != nil {
		return err
	}
	var cashBack float64
	for _, t := range refundable {
		if tender.Classify(t.Method) == tender.Cash {
			cashBack += t.Amount
		}
	}
	excess := money.Round(cashOut-cashBack, d)
	if money.ToMinor(excess, d) <= 0 {
		return nil
	}
	details := map[string]any{
		"approval_action": approval.ActionCashRefund,
		"resource_id":     req.SaleID,
		"amount":          excess,
	}
	refuse := func(reason, msg string) error {
		out := map[string]any{"reason": reason}
		for k, v := range details {
			out[k] = v
		}
		return apperr.Forbidden(msg).WithDetails(out)
	}
	token := strings.TrimSpace(req.CashRefundApprovalToken)
	if token == "" {
		return refuse("approval_required", fmt.Sprintf(
			"%.2f of this refund was paid by card or another non-cash method; a manager must approve refunding it in cash", excess))
	}
	claims, err := approval.Consume(ctx, token, tenantID, companyID, approval.Binding{
		Action:          approval.ActionCashRefund,
		ResourceID:      req.SaleID,
		Amount:          &excess,
		AmountRequired:  true,
		AmountTolerance: money.FromMinor(1, d),
	}, time.Now())
	if errors.Is(err, approval.ErrNonceClaim) {
		return err
	}
	if err != nil {
		return refuse("approval_refused", approval.RefusalMessage(err))
	}
	if claims.ApproverUserID == tenant.FromContext(ctx).UserID {
		return refuse("approval_refused", "you cannot approve your own cash refund")
	}
	approver, err := plugincaps.RoleLimitsForUser(ctx, s.auth, plugincaps.AuthorizeRequest{
		UserID: claims.ApproverUserID, TenantID: tenantID, CompanyID: companyID,
		Action: plugincaps.ActionCreate, Resource: "return",
	})
	if err != nil || !approver.CanRefund {
		return refuse("approval_refused", "the approving user's role does not allow refunds")
	}
	return s.recordTillApproval(ctx, claims, "Cash refund of a non-cash sale")
}

// refuseGiftCardReturnLines refuses returning a gift card sold on the sale: its
// value is a liability on a card the customer holds, which a return can
// neither take back nor reverse in the ledger. An unspent card is refunded by
// voiding the sale.
func (s *DefaultService) refuseGiftCardReturnLines(ctx context.Context, items []plugincaps.ValidatedReturnItem) error {
	for _, it := range items {
		product, err := s.catalogLookup.GetProductRecord(ctx, it.ProductID)
		if err != nil {
			return apperr.Wrap("load returned product", err)
		}
		if product == nil {
			continue
		}
		if isGiftCardProduct(&types.Product{ProductType: crud.Stringify(product["product_type"])}) {
			return apperr.Validation("gift cards cannot be returned; void the sale to refund an unspent gift card").WithDetails(map[string]any{
				"reason": plugincaps.ReturnRefusalInvalidItems,
				"issues": []string{"product " + it.ProductID + " is a gift card"},
			})
		}
	}
	return nil
}

// returnRefusalError turns a refused validation into the API error the POS
// acts on (details.reason tells it to ask for an override, fix the lines, ...).
func returnRefusalError(v *plugincaps.ValidateReturnResponse) error {
	details := map[string]any{"reason": v.ReasonCode}
	if len(v.Issues) > 0 {
		details["issues"] = v.Issues
	}
	msg := v.Reason
	if len(v.Issues) > 0 {
		msg += ": " + strings.Join(v.Issues, "; ")
	}
	switch v.ReasonCode {
	case plugincaps.ReturnRefusalWindowExpired:
		details["return_window_days"] = v.ReturnWindowDays
		details["approval_action"] = approval.ActionReturnWindowOverride
		return apperr.Validation(msg).WithDetails(details)
	case plugincaps.ReturnRefusalSaleNotReturnable:
		return apperr.Conflict(msg).WithDetails(details)
	case "":
		details["reason"] = plugincaps.ReturnRefusalInvalidItems
	}
	return apperr.Validation(msg).WithDetails(details)
}

// exceedsLimit compares the rounded amounts in the sale currency.
func exceedsLimit(amount, limit float64, decimals int) bool {
	comparison, valid := money.CompareRounded(amount, limit, decimals)
	return !valid || comparison > 0
}
