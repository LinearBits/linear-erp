package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// depositPayout is where a refund's money comes from.
type depositPayout struct {
	account, accountType, method string
}

func (s *DefaultService) depositPayout(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest, deposits []*heldDeposit) (depositPayout, error) {
	if req.ByProvider {
		// The provider took the money back out of where it had put it.
		method := crud.Stringify(deposits[0].row["payment_method"])
		for _, h := range deposits {
			if h.held > 0 {
				method = crud.Stringify(h.row["payment_method"])
				break
			}
		}
		account, accountType, err := s.paymentCashAccount(ctx, d.tenantID, d.companyID, &types.Payment{PaymentMethod: method}, true)
		return depositPayout{account: account, accountType: accountType, method: method}, err
	}
	if registerID := strings.TrimSpace(req.RegisterID); registerID != "" {
		method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
		if method == "" {
			method = "cash"
		}
		account, accountType, err := s.paymentCashAccount(ctx, d.tenantID, d.companyID, &types.Payment{PaymentMethod: method}, true)
		return depositPayout{account: account, accountType: accountType, method: method}, err
	}
	if strings.TrimSpace(req.PaymentAccountID) == "" {
		return depositPayout{}, apperr.Validation("Choose the cash or bank account the refund is paid from.")
	}
	account, err := s.cashOrBankAccount(ctx, d.tenantID, d.companyID, req.PaymentAccountID, customerRefundSide.accountKind())
	if err != nil {
		return depositPayout{}, err
	}
	method, err := s.refundMethod(ctx, d.tenantID, d.companyID, account)
	return depositPayout{account: crud.Stringify(account["id"]), accountType: accountSubtype(account), method: method}, err
}

func (s *DefaultService) refundDeposit(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest, day time.Time) (*plugincaps.DepositRelease, error) {
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(d.tenantID+"|"+d.companyID+"|deposit-refund|"+req.IdempotencyKey)).String()
	existing, err := s.payments.Repo().Get(ctx, "Payment", id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("load deposit refund: %w", err)
	}
	if existing != nil {
		return s.replayDepositRefund(ctx, d, req, existing)
	}
	deposits, err := s.lockedDeposits(ctx, d, req)
	if err != nil {
		return nil, err
	}
	amount, err := s.releaseAmount(ctx, d, req, deposits, "")
	if err != nil {
		return nil, err
	}
	if err := refuseBeforeDeposits(deposits, amount, day); err != nil {
		return nil, err
	}
	payout, err := s.depositPayout(ctx, d, req, deposits)
	if err != nil {
		return nil, err
	}
	var chain *approvalchain.Chain
	// What the provider gave back already has nobody left to ask.
	if !req.ByProvider {
		if chain, err = approvalchain.Match(approvalchain.ForRecord(ctx, id), s.Repo(), approvalchain.RecordCustomerRefund, amount); err != nil {
			return nil, err
		}
	}
	status := "completed"
	if chain != nil {
		if strings.TrimSpace(req.RegisterID) != "" {
			return nil, apperr.Conflict(fmt.Sprintf("A refund of %s needs approval, so it cannot be paid at the till. Ask for it from the order's page in the office.", d.text(amount)))
		}
		if err := s.refuseHoldInClosedPeriod(ctx, d.tenantID, d.companyID, day); err != nil {
			return nil, err
		}
		status = "pending"
	}
	number, err := allocatePaymentNumber(ctx, s.deps.DB, d.tenantID, d.companyID, docnumber.PaymentSeries, docnumber.PaymentPrefix)
	if err != nil {
		return nil, fmt.Errorf("payment number: %w", err)
	}
	customerID, customerName := crud.Stringify(deposits[0].row["customer_id"]), crud.Stringify(deposits[0].row["customer_name"])
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	now := time.Now()
	row := map[string]any{
		"id": id, "tenant_id": d.tenantID, "company_id": d.companyID,
		"payment_type": types.PaymentTypeDepositRefund, "payment_number": number, "direction": paymentflow.Out, "status": status,
		"reference_type": req.For.Type, "reference_id": req.For.ID, "reference_number": strings.TrimSpace(req.Reference),
		"amount": amount, "currency": d.base, "exchange_rate": 1, "paid_at": day, "payment_method": payout.method,
		"payment_account_id": payout.account, "bank_account": payout.account,
		"raw_payload": map[string]any{
			"source": types.PaymentTypeDepositRefund, "document_number": req.For.Number, "notes": req.Reason,
			"deposit_id": req.DepositID, "payment_account_id": payout.account, "payment_account_type": payout.accountType,
			"register_id": strings.TrimSpace(req.RegisterID), "session_id": strings.TrimSpace(req.SessionID),
			"idempotency_key": req.IdempotencyKey, "refund_date": day.Format(time.DateOnly),
		},
		"created_at": now, "updated_at": now,
	}
	if customerID != "" {
		row["customer_id"], row["customer_name"] = customerID, customerName
	}
	if caller != "" {
		row["created_by"], row["created_by_id"] = caller, caller
	}
	stored, err := s.payments.Repo().Create(ctx, "Payment", row)
	if err != nil {
		return nil, fmt.Errorf("record deposit refund: %w", err)
	}
	out := &plugincaps.DepositRelease{Amount: amount, RefundID: id, RefundNumber: number, Status: status, Held: heldTotal(deposits, d)}
	if chain != nil {
		if err := crud.PublishCreated(ctx, "Payment", id, stored); err != nil {
			return nil, err
		}
		reference := strings.Join(strings.Fields(strings.Join([]string{number, customerName, req.For.Number}, " ")), " ")
		_, err := approvalchain.Open(ctx, s.Repo(), *chain, approvalchain.RecordCustomerRefund, id, reference, amount, []string{caller}, now)
		return out, err
	}
	if req.ByProvider {
		ctx = rulehooks.Settled(ctx)
	}
	if err := s.payDepositRefund(ctx, d, deposits, row, nil, day); err != nil {
		return nil, err
	}
	out.Held = heldTotal(deposits, d)
	return out, nil
}

func (s *DefaultService) replayDepositRefund(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest, stored map[string]any) (*plugincaps.DepositRelease, error) {
	amount := d.round(conv.ToFloat64(stored["amount"]))
	if !rowInScope(stored, d.tenantID, d.companyID) || crud.Stringify(stored["payment_type"]) != types.PaymentTypeDepositRefund ||
		crud.Stringify(stored["reference_id"]) != req.For.ID || (req.Amount > 0 && d.minor(req.Amount) != d.minor(amount)) {
		return nil, apperr.Conflict("idempotency_key already belongs to a different refund")
	}
	deposits, err := s.depositsOf(ctx, d, req.For, false)
	if err != nil {
		return nil, err
	}
	return &plugincaps.DepositRelease{
		Amount: amount, RefundID: crud.Stringify(stored["id"]), RefundNumber: crud.Stringify(stored["payment_number"]),
		Status: crud.Stringify(stored["status"]), Held: heldTotal(deposits, d), Replayed: true,
	}, nil
}

// payDepositRefund takes a refund out of the locked deposits, posts it and, at
// a till, takes the cash out of its drawer. waited is the refund as it waited
// for its approvers, nil for one paid at once.
func (s *DefaultService) payDepositRefund(ctx context.Context, d depositScope, deposits []*heldDeposit, refund, waited map[string]any, day time.Time) error {
	id, number := crud.Stringify(refund["id"]), crud.Stringify(refund["payment_number"])
	raw := decodeRefundRawPayload(refund["raw_payload"])
	amount := d.round(conv.ToFloat64(refund["amount"]))
	owner := plugincaps.DepositOwner{Type: crud.Stringify(refund["reference_type"]), ID: crud.Stringify(refund["reference_id"]), Number: crud.Stringify(raw["document_number"])}
	what := "Refund " + number + " of the deposit" + depositFor(owner)
	var lines []types.TransactionLedger
	err := s.takeFromDeposits(ctx, d, deposits, amount, func(h *heldDeposit, use types.DepositUse) error {
		use.Kind, use.UsedOn, use.RefundID = plugincaps.DepositRefunded, day, id
		use.IdempotencyKey = crud.Stringify(raw["idempotency_key"]) + ":" + h.id
		if err := s.financeRepo.CreateDepositUse(ctx, &use); err != nil {
			return fmt.Errorf("record refunded deposit: %w", err)
		}
		lines = append(lines, h.releaseLines(use, d, what)...)
		return nil
	})
	if err != nil {
		return err
	}
	registerID, method := crud.Stringify(raw["register_id"]), crud.Stringify(refund["payment_method"])
	lines = append(lines, types.TransactionLedger{
		AccountID: crud.Stringify(refund["payment_account_id"]), AccountType: crud.Stringify(raw["payment_account_type"]), Credit: amount, Notes: what,
	})
	if err := s.postDepositJournal(ctx, d, depositJournal{
		key: documentJournalKey("payment", id), paymentID: id, number: number, day: day, description: what, registerID: registerID,
	}, lines); err != nil {
		return err
	}
	if err := s.moveDepositCash(ctx, d, depositCash{
		paymentID: id, number: number, method: method, registerID: registerID, sessionID: crud.Stringify(raw["session_id"]),
		movement: "refund", paymentType: types.PaymentTypeDepositRefund, notes: what, amount: amount,
	}); err != nil {
		return err
	}
	return s.announce(ctx, "Payment", id, events.PaymentSent, waited, map[string]any{
		"id": id, "payment_number": number, "payment_type": types.PaymentTypeDepositRefund, "direction": paymentflow.Out,
		"amount": amount, "currency": d.base, "payment_method": method, "customer_id": crud.Stringify(refund["customer_id"]),
		"reference_type": owner.Type, "reference_id": owner.ID, "reference_number": crud.Stringify(refund["reference_number"]),
	})
}

// depositRefundsAwaiting is what a document's refunds that wait for approval
// would pay back, except the one named.
func (s *DefaultService) depositRefundsAwaiting(ctx context.Context, d depositScope, owner plugincaps.DepositOwner, except string) (float64, error) {
	var total float64
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		page, _, err := s.payments.Repo().List(ctx, "Payment", map[string]any{
			"tenant_id": d.tenantID, "company_id": d.companyID, "payment_type": types.PaymentTypeDepositRefund,
			"reference_type": owner.Type, "reference_id": owner.ID, "status": "pending", "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return 0, fmt.Errorf("list deposit refunds awaiting approval: %w", err)
		}
		for _, row := range page {
			if crud.Stringify(row["id"]) != except && !conv.ToBool(row["voided"]) && row["voided_at"] == nil {
				total += conv.ToFloat64(row["amount"])
			}
		}
		if int32(len(page)) < pageSize {
			return d.round(total), nil
		}
	}
}

// applyDepositRefundOutcome pays (approved) or cancels (rejected) a deposit
// refund whose approval chain closed.
func (s *DefaultService) applyDepositRefundOutcome(ctx context.Context, refundID, decision string) error {
	err := s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		d, err := s.depositScope(txCtx)
		if err != nil {
			return err
		}
		stored, err := s.payments.Repo().Get(txCtx, "Payment", refundID)
		if err != nil {
			return fmt.Errorf("load deposit refund: %w", err)
		}
		if err := s.lockDepositOwner(txCtx, d, paymentDepositOwner(stored)); err != nil {
			return err
		}
		refund, err := s.lockPaymentRow(txCtx, d.tenantID, d.companyID, refundID)
		if err != nil {
			return err
		}
		if refund == nil {
			return apperr.NotFound("Payment", refundID)
		}
		if st := lowerStatus(refund["status"]); st != "pending" || conv.ToBool(refund["voided"]) || refund["voided_at"] != nil {
			return apperr.Conflict("the refund is " + st + ", not waiting for approval")
		}
		owner := paymentDepositOwner(refund)
		switch decision {
		case approvalchain.StatusRejected:
			cancelled, err := s.payments.Repo().Update(txCtx, "Payment", refundID, map[string]any{"status": "cancelled", "updated_at": time.Now()})
			if err != nil {
				return err
			}
			return crud.PublishStatusChange(txCtx, "Payment", refundID, refund, cancelled)
		case approvalchain.StatusApproved:
		default:
			return apperr.Validation("unknown approval decision " + decision)
		}
		raw := decodeRefundRawPayload(refund["raw_payload"])
		req := plugincaps.ReleaseDepositRequest{For: owner, DepositID: crud.Stringify(raw["deposit_id"]), Amount: d.round(conv.ToFloat64(refund["amount"]))}
		deposits, err := s.lockedDeposits(txCtx, d, req)
		if err != nil {
			return err
		}
		if _, err := s.releaseAmount(txCtx, d, req, deposits, refundID); err != nil {
			return err
		}
		// The account may have been closed while the refund waited.
		if _, err := s.cashOrBankAccount(txCtx, d.tenantID, d.companyID, crud.Stringify(refund["payment_account_id"]), customerRefundSide.accountKind()); err != nil {
			return err
		}
		if _, err := s.payments.Repo().Update(txCtx, "Payment", refundID, map[string]any{"status": "completed", "updated_at": time.Now()}); err != nil {
			return fmt.Errorf("complete deposit refund: %w", err)
		}
		if err := s.payDepositRefund(txCtx, d, deposits, refund, refund, s.pendingRefundDay(txCtx, d.companyID, raw["refund_date"], refund["paid_at"])); err != nil {
			return err
		}
		if owner.Type == plugincaps.DepositForSalesOrder {
			return s.syncOrderPaymentStatus(txCtx, d.tenantID, d.companyID, owner.ID, true)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if decision == approvalchain.StatusApproved {
		logging.LogAuditTrail(ctx, "finance.deposit."+plugincaps.DepositRefunded, "Payment", refundID, "release_deposit")
	}
	return nil
}
