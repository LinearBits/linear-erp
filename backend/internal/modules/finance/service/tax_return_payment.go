package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/taxreturn"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const taxPaymentEntity = "TaxPayment"

// Directions of a tax payment.
const (
	taxPaymentOut = "payment"
	taxPaymentIn  = "refund"
)

// PayTaxReturn records money paid to the tax authority for a filed return:
// Dr the account of tax due / Cr the cash or bank account paid from. A return
// whose input tax is the larger is owed money instead, and the same call
// records the refund the other way round. Part of what is due may be paid; a
// payment over it is refused. A retry with the same idempotency key answers with
// the recorded payment.
func (s *DefaultService) PayTaxReturn(ctx context.Context, req types.PayTaxReturnRequest) (*types.TaxPaymentResult, error) {
	ctx = s.ContextWithOp(ctx, "PayTaxReturn")
	if err := s.requirePayment(ctx, plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	req.ID, req.IdempotencyKey = strings.TrimSpace(req.ID), strings.TrimSpace(req.IdempotencyKey)
	req.PaymentAccountID, req.Reference = strings.TrimSpace(req.PaymentAccountID), strings.TrimSpace(req.Reference)
	switch {
	case req.ID == "":
		return nil, apperr.Validation("id is required")
	case req.IdempotencyKey == "":
		return nil, apperr.Validation("idempotency_key is required")
	case !(req.Amount > 0) || math.IsInf(req.Amount, 0):
		return nil, apperr.Validation("amount must be positive")
	case req.PaymentAccountID == "":
		return nil, apperr.Validation("Choose the cash or bank account.")
	case req.Reference == "":
		return nil, apperr.Validation("Enter the payment reference from the tax authority or the bank.")
	}
	var date time.Time
	if raw := strings.TrimSpace(req.PaymentDate); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return nil, apperr.Validation("payment_date must be a YYYY-MM-DD date")
		}
		date = d
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.TaxPaymentResult
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out, err = s.recordTaxPayment(txCtx, resolved, req, date)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *DefaultService) recordTaxPayment(ctx context.Context, resolved tenant.ResolvedScope, req types.PayTaxReturnRequest, date time.Time) (*types.TaxPaymentResult, error) {
	report, err := s.lockTaxReport(ctx, resolved, req.ID)
	if err != nil {
		return nil, err
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(base)
	if _, whole := ledgerMinor(req.Amount, decimals); !whole {
		return nil, apperr.Validation(fmt.Sprintf("amount must be a whole number of %s minor units (%d decimals)", base, decimals))
	}
	amount := money.Round(req.Amount, decimals)
	account, err := s.cashOrBankAccount(ctx, resolved.TenantID, resolved.CompanyID, req.PaymentAccountID, "Tax is paid from, or refunded into, a cash or bank account.")
	if err != nil {
		return nil, err
	}
	accountID := crud.Stringify(account["id"])
	paymentID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(resolved.TenantID+"|"+resolved.CompanyID+"|tax-payment|"+req.IdempotencyKey)).String()
	today := localAccountingDay(time.Now(), s.companyLocation(ctx, resolved.CompanyID))
	if existing, err := s.Repo().Get(ctx, taxPaymentEntity, paymentID); err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("load tax payment: %w", err)
	} else if existing != nil {
		same := rowInScope(existing, resolved.TenantID, resolved.CompanyID) &&
			crud.Stringify(existing["tax_report_id"]) == req.ID &&
			money.ToMinor(conv.ToFloat64(existing["amount"]), decimals) == money.ToMinor(amount, decimals) &&
			crud.Stringify(existing["payment_account_id"]) == accountID && crud.Stringify(existing["reference"]) == req.Reference &&
			(date.IsZero() || taxreturn.Day(conv.ToTime(existing["payment_date"])).Equal(date))
		if !same {
			return nil, apperr.Conflict("idempotency_key already belongs to a different tax payment")
		}
		if lowerStatus(existing["status"]) != "posted" {
			return nil, apperr.Conflict("This payment was recorded and then taken back.")
		}
		return taxPaymentResult(existing, report, decimals, true), nil
	}
	if conv.ToTime(report["submitted_at"]).IsZero() {
		return nil, apperr.Conflict("File the return before recording its payment.")
	}
	outstanding := taxOutstanding(report, decimals)
	if outstanding <= 0 {
		return nil, apperr.Conflict("Nothing is left to pay on this return.")
	}
	if amount > outstanding {
		return nil, apperr.Validation(fmt.Sprintf("%s %.*f is left on this return. Enter that amount or less.", base, decimals, outstanding))
	}
	if date.IsZero() {
		date = today
	}
	if date.After(today) {
		return nil, apperr.Validation("The payment date is in the future. Use today or an earlier date.")
	}

	direction, code := taxPaymentOut, crud.Stringify(report["report_code"])
	settlement := plugincaps.JournalLine{AccountID: crud.Stringify(report["settlement_account_id"]), Debit: amount, Description: "Tax paid for return " + code}
	cash := plugincaps.JournalLine{AccountID: accountID, Credit: amount, Description: "Tax payment " + req.Reference}
	description := "Tax payment for return " + code
	if conv.ToFloat64(report["amount_due"]) < 0 {
		direction, description = taxPaymentIn, "Tax refund for return "+code
		settlement.Debit, settlement.Credit, settlement.Description = 0, amount, "Tax refunded for return "+code
		cash.Debit, cash.Credit, cash.Description = amount, 0, "Tax refund "+req.Reference
	}
	journalID, err := s.postTaxJournal(ctx, plugincaps.JournalEntryRequest{
		CompanyID: resolved.CompanyID, Date: date, Description: description,
		DedupeKey: "tax-payment:" + paymentID, ReferenceType: taxreturn.PaymentReference, ReferenceID: paymentID,
		ReferenceNumber: req.Reference, JournalType: taxreturn.PaymentReference,
		Lines: []plugincaps.JournalLine{settlement, cash},
	})
	if err != nil {
		return nil, err
	}
	payment, err := s.Repo().Create(ctx, taxPaymentEntity, map[string]any{
		"id": paymentID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		"tax_report_id": req.ID, "direction": direction, "amount": amount, "payment_date": date.Format(time.DateOnly),
		"payment_account_id": accountID, "reference": req.Reference, "status": "posted", "journal_id": journalID,
		"created_by_id": conv.NullIfEmpty(tenant.FromContext(ctx).UserID),
	})
	if err != nil {
		return nil, fmt.Errorf("record tax payment: %w", err)
	}
	if err := crud.PublishCreated(ctx, taxPaymentEntity, paymentID, payment); err != nil {
		return nil, err
	}
	patch := map[string]any{"amount_paid": money.Round(conv.ToFloat64(report["amount_paid"])+amount, decimals)}
	if amount == outstanding {
		patch["paid_at"] = date
	}
	if report, err = s.updateTaxReport(ctx, report, patch); err != nil {
		return nil, err
	}
	logging.LogAuditTrail(ctx, "finance.tax_payment.recorded", taxPaymentEntity, paymentID, "record", slog.String("tax_report_id", req.ID))
	if err := s.recordAudit(ctx, resolved.TenantID, resolved.CompanyID, taxPaymentEntity, paymentID, "record", map[string]any{
		"tax_report_id": req.ID, "direction": direction, "amount": amount, "reference": req.Reference, "journal_id": journalID,
	}); err != nil {
		return nil, err
	}
	return taxPaymentResult(payment, report, decimals, false), nil
}

// ReverseTaxPayment takes a recorded tax payment back: the mirror journal puts
// the money back on the account and the amount back on the return as due.
func (s *DefaultService) ReverseTaxPayment(ctx context.Context, req types.ReverseTaxPaymentRequest) (*types.TaxPaymentResult, error) {
	ctx = s.ContextWithOp(ctx, "ReverseTaxPayment")
	if err := s.requirePayment(ctx, plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	paymentID, reason := strings.TrimSpace(req.PaymentID), strings.TrimSpace(req.Reason)
	if paymentID == "" {
		return nil, apperr.Validation("payment_id is required")
	}
	if reason == "" {
		return nil, apperr.Validation("Say why the payment is taken back.")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.TaxPaymentResult
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.Repo().ListForUpdate(txCtx, taxPaymentEntity, map[string]any{
			"id": paymentID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("lock tax payment: %w", err)
		}
		if len(rows) == 0 {
			return apperr.NotFound(taxPaymentEntity, paymentID)
		}
		payment, reportID := rows[0], crud.Stringify(rows[0]["tax_report_id"])
		report, err := s.lockTaxReport(txCtx, resolved, reportID)
		if err != nil {
			return err
		}
		decimals, err := s.ledgerDecimals(txCtx, resolved.TenantID, resolved.CompanyID)
		if err != nil {
			return err
		}
		if lowerStatus(payment["status"]) != "posted" {
			out = taxPaymentResult(payment, report, decimals, true)
			return nil
		}
		reversalID, err := s.reverseTaxJournal(txCtx, resolved, crud.Stringify(payment["journal_id"]), taxreturn.PaymentReference, paymentID,
			crud.Stringify(payment["reference"]), taxreturn.Day(conv.ToTime(payment["payment_date"])), reason)
		if err != nil {
			return err
		}
		if payment, err = s.Repo().Update(txCtx, taxPaymentEntity, paymentID, map[string]any{
			"status": "reversed", "reversal_journal_id": reversalID, "reversed_at": time.Now().UTC(),
			"reversed_by_id": conv.NullIfEmpty(tenant.FromContext(txCtx).UserID), "reverse_reason": reason,
		}); err != nil {
			return fmt.Errorf("update tax payment: %w", err)
		}
		if err := crud.PublishStatusChange(txCtx, taxPaymentEntity, paymentID, rows[0], payment); err != nil {
			return err
		}
		if report, err = s.updateTaxReport(txCtx, report, map[string]any{
			"amount_paid": money.Round(conv.ToFloat64(report["amount_paid"])-conv.ToFloat64(payment["amount"]), decimals), "paid_at": nil,
		}); err != nil {
			return err
		}
		logging.LogAuditTrail(txCtx, "finance.tax_payment.reversed", taxPaymentEntity, paymentID, "reverse", slog.String("tax_report_id", reportID))
		if err := s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, taxPaymentEntity, paymentID, "reverse", map[string]any{
			"tax_report_id": reportID, "reason": reason, "reversal_journal_id": reversalID,
		}); err != nil {
			return err
		}
		out = taxPaymentResult(payment, report, decimals, false)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// updateTaxReport writes what is paid on a locked return.
func (s *DefaultService) updateTaxReport(ctx context.Context, report, patch map[string]any) (map[string]any, error) {
	id := crud.Stringify(report["id"])
	updated, err := s.Repo().Update(ctx, taxReportEntity, id, patch)
	if err != nil {
		return nil, fmt.Errorf("update tax report: %w", err)
	}
	return updated, crud.PublishUpdated(ctx, taxReportEntity, id, report, updated)
}

// requirePayment refuses a caller who may work with tax returns but not with
// payments: recording one moves money like any other.
func (s *DefaultService) requirePayment(ctx context.Context, action string) error {
	if s.authz == nil {
		return apperr.ServiceUnavailable("authorization is unavailable")
	}
	return s.authz.CheckPermission(ctx, "payment", action)
}

// taxOutstanding is what is left to pay, or to be refunded, on a return.
func taxOutstanding(report map[string]any, decimals int) float64 {
	return money.Round(math.Abs(conv.ToFloat64(report["amount_due"]))-conv.ToFloat64(report["amount_paid"]), decimals)
}

func taxPaymentResult(payment, report map[string]any, decimals int, recorded bool) *types.TaxPaymentResult {
	return &types.TaxPaymentResult{
		PaymentID: crud.Stringify(payment["id"]), ID: crud.Stringify(payment["tax_report_id"]),
		Direction: crud.Stringify(payment["direction"]), Amount: money.Round(conv.ToFloat64(payment["amount"]), decimals),
		JournalID: crud.Stringify(payment["journal_id"]), Outstanding: taxOutstanding(report, decimals), AlreadyRecorded: recorded,
	}
}
