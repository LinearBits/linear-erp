package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Supplier payment approval: a payment to a supplier (a disbursement) or a
// supplier credit refund saved completed, whose amount in the company's base
// currency an active supplier_payment approval chain covers, is kept pending
// and routed to the chain instead of being posted: nothing is journaled,
// applied to bills or deducted from supplier credits while it waits in the
// Approvals inbox. The chain's last decision completes it (approved:
// journaled and applied, like any completed payment or refund) or cancels it
// (rejected). A payment or refund no chain covers is completed at once, so the
// chain's lower bound is the company's payment approval threshold. One dated
// in a closed fiscal period is refused when it is saved, chain or not.

const paymentWaitsForChainMessage = "This payment is waiting for approval. Its approvers decide it in the Approvals inbox."

// supplierPaymentApprovedKey marks the completion an approved chain request
// makes, which must not be routed again.
type supplierPaymentApprovedKey struct{}

func (s *DefaultService) registerPaymentApprovalOutcomes() {
	approvalchain.RegisterOutcome(approvalchain.RecordSupplierPayment, s.applySupplierPaymentChainOutcome)
	approvalchain.RegisterOutcome(approvalchain.RecordCustomerRefund, func(ctx context.Context, paymentID, decision, _ string) error {
		payment, err := s.payments.Repo().Get(ctx, "Payment", paymentID)
		if err != nil {
			return fmt.Errorf("load refund: %w", err)
		}
		if lowerStatus(payment["payment_type"]) == types.PaymentTypeDepositRefund {
			return s.applyDepositRefundOutcome(ctx, paymentID, decision)
		}
		return s.applyRefundChainOutcome(ctx, paymentID, decision, customerRefundSide)
	})
}

// holdSupplierPaymentForApproval keeps a disbursement being saved completed
// pending when a supplier_payment chain covers its amount, so it is neither
// journaled nor applied before its approvers decide it (paymentAfterSave then
// routes it). doc is the payment as the save would leave it.
func (s *DefaultService) holdSupplierPaymentForApproval(ctx context.Context, doc map[string]any) error {
	if ctx.Value(supplierPaymentApprovedKey{}) == true || conv.AsString(doc["direction"]) != paymentflow.Out ||
		lowerStatus(doc["status"]) != "completed" || conv.ToBool(doc["voided"]) {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(doc["tenant_id"]), crud.Stringify(doc["company_id"]))
	if err != nil {
		return err
	}
	chain, _, err := approvalchain.MatchAmount(ctx, s.Repo(), approvalchain.RecordSupplierPayment, func() (float64, error) {
		return s.supplierPaymentApprovalAmount(ctx, resolved.TenantID, resolved.CompanyID, doc)
	})
	if err != nil || chain == nil {
		return err
	}
	// The day its journal would be dated: the day it was paid, else today.
	day := localAccountingDay(time.Now(), s.companyLocation(ctx, resolved.CompanyID))
	if paid := parseJournalDate(doc["paid_at"]); !paid.IsZero() {
		day = s.accountingDay(ctx, resolved.CompanyID, paid, true)
	}
	if err := s.refuseHoldInClosedPeriod(ctx, resolved.TenantID, resolved.CompanyID, day); err != nil {
		return err
	}
	doc["status"] = "pending"
	return nil
}

// supplierPaymentApprovalAmount is the amount a supplier payment's chain is
// matched on: the payment's amount in the company's base currency.
func (s *DefaultService) supplierPaymentApprovalAmount(ctx context.Context, tenantID, companyID string, doc map[string]any) (float64, error) {
	return s.approvalAmount(ctx, tenantID, companyID, crud.Stringify(doc["currency"]), conv.ToFloat64(doc["amount"]),
		conv.ToFloat64(doc["exchange_rate"]), "The payment")
}

// refuseCompletingPendingPayment refuses to complete a payment that waits for
// its approval chain: its approvers decide it. The request is locked, so a
// decision cannot land between the check and the write.
//
// While it waits, what the approvers were shown cannot change either: the
// chain was matched on the amount and the request names the supplier, and
// approval completes the row as it then is. An edit of the amount, party,
// bill, method or currency is refused; cancelling the payment (which closes
// the request) and recording a new one is the way to change it.
func (s *DefaultService) refuseCompletingPendingPayment(ctx context.Context, id string, old, merged map[string]any) error {
	if ctx.Value(supplierPaymentApprovedKey{}) == true || lowerStatus(old["status"]) != "pending" {
		return nil
	}
	staysPending := lowerStatus(merged["status"]) == "pending"
	if staysPending && !paymentPostingFieldsChanged(old, merged) {
		return nil
	}
	recordType := paymentApprovalRecord(old["payment_type"])
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.Repo(), recordType, id)
	if err != nil {
		return err
	}
	if pending == nil {
		return nil
	}
	if staysPending {
		return apperr.Conflict("This payment is waiting for approval and cannot be changed. Cancel it and record a new one.")
	}
	if st := lowerStatus(merged["status"]); st == "cancelled" || st == "failed" {
		// Abandoning the payment closes its request.
		return route.CancelPendingApprovalWorkflow(ctx, s.Repo(), recordType, id)
	}
	return apperr.Conflict(paymentWaitsForChainMessage)
}

// paymentAfterSave routes a supplier payment held for approval, and journals
// a completed payment (journalCompletedPayment).
func (s *DefaultService) paymentAfterSave(ctx context.Context, id string) error {
	if err := s.routeSupplierPayment(ctx, id); err != nil {
		return err
	}
	return s.journalCompletedPayment(ctx, id)
}

// routeSupplierPayment creates the chain request of a pending disbursement
// that a supplier_payment chain covers and that waits for none yet.
func (s *DefaultService) routeSupplierPayment(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" || ctx.Value(supplierPaymentApprovedKey{}) == true {
		return nil
	}
	row, err := s.Repo().Get(ctx, "Payment", id)
	if err != nil || row == nil {
		return err
	}
	// A refund opens its own request when it is recorded (RefundCredit); a
	// customer's pays money out too, but never goes to the supplier chain.
	if conv.AsString(row["direction"]) != paymentflow.Out || lowerStatus(row["status"]) != "pending" ||
		conv.ToBool(row["voided"]) || row["voided_at"] != nil || isRefundPaymentType(crud.Stringify(row["payment_type"])) {
		return nil
	}
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.Repo(), approvalchain.RecordSupplierPayment, id)
	if err != nil || pending != nil {
		return err
	}
	reference := strings.Join(strings.Fields(strings.Join([]string{
		crud.Stringify(row["payment_number"]), crud.Stringify(row["supplier_name"]), crud.Stringify(row["reference_number"]),
	}, " ")), " ")
	amount, err := s.supplierPaymentApprovalAmount(ctx, crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"]), row)
	if err != nil {
		return err
	}
	requesters := []string{tenant.FromContext(ctx).UserID, crud.Stringify(row["created_by_id"])}
	_, err = approvalchain.Route(ctx, s.Repo(), approvalchain.RecordSupplierPayment, id, reference,
		amount, requesters, time.Now())
	return err
}

// applySupplierPaymentChainOutcome completes (approved) or cancels
// (rejected) the payment whose chain request just closed, in the transaction
// that records the decision. Completing it journals it and applies it to its
// bill (or, paid on account, to the supplier's open bills); a bill paid
// meanwhile refuses the approval.
func (s *DefaultService) applySupplierPaymentChainOutcome(ctx context.Context, paymentID, decision, _ string) error {
	row, err := s.Repo().Get(ctx, "Payment", paymentID)
	if err != nil {
		return err
	}
	if row == nil {
		return apperr.NotFound("Payment", paymentID)
	}
	if st := lowerStatus(row["status"]); st != "pending" {
		return apperr.Conflict("the payment is " + st + ", not waiting for approval")
	}
	if lowerStatus(row["payment_type"]) == types.PaymentTypeSupplierRefund {
		return s.applyRefundChainOutcome(ctx, paymentID, decision, supplierRefundSide)
	}
	patch := map[string]any{}
	switch decision {
	case approvalchain.StatusApproved:
		patch["status"] = "completed"
		if row["paid_at"] == nil {
			patch["paid_at"] = time.Now()
		}
	case approvalchain.StatusRejected:
		patch["status"] = "cancelled"
	default:
		return apperr.Validation("unknown approval decision " + decision)
	}
	if _, err := s.payments.Update(crud.WithModuleWrite(context.WithValue(ctx, supplierPaymentApprovedKey{}, true)), paymentID, patch); err != nil {
		return err
	}
	// A payment on account goes to the supplier's open bills, oldest due
	// first, as the supplier panel applies one paid at once.
	if patch["status"] == "completed" && strings.TrimSpace(crud.Stringify(row["reference_id"])) == "" {
		_, _, err = s.AllocatePaymentToOpenInvoices(ctx, paymentID)
	}
	return err
}
