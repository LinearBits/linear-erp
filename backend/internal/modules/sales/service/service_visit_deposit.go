package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Payment types of a visit's deposit. Finance does not void them: the visit
// that holds the money returns it.
const (
	paymentTypeVisitDeposit       = "visit_deposit"
	paymentTypeVisitDepositReturn = "visit_deposit_return"
)

var _ plugincaps.VisitDepositsPort = (*DefaultService)(nil)

// TakeVisitDeposit records a guest's deposit: the payment, the drawer pay-in
// for cash, and Dr the tender's account / Cr customer credit liability. It is
// owed to the guest and is not store credit yet, so nothing else can spend it.
func (s *DefaultService) TakeVisitDeposit(ctx context.Context, d plugincaps.VisitDeposit) (string, error) {
	return s.moveVisitDeposit(ctx, d, paymentflow.In)
}

// ReturnVisitDeposit pays a deposit back, the opposite of taking it.
func (s *DefaultService) ReturnVisitDeposit(ctx context.Context, d plugincaps.VisitDeposit) (string, error) {
	return s.moveVisitDeposit(ctx, d, paymentflow.Out)
}

func (s *DefaultService) moveVisitDeposit(ctx context.Context, d plugincaps.VisitDeposit, direction string) (string, error) {
	method := strings.ToLower(strings.TrimSpace(d.PaymentMethod))
	switch tender.Classify(method) {
	case tender.Cash, tender.Card, tender.Bank:
	default:
		return "", apperr.Validation("a deposit is paid with cash, card or bank transfer")
	}
	registerID := strings.TrimSpace(d.RegisterID)
	if err := s.requireTillForCash(ctx, method, registerID); err != nil {
		return "", err
	}
	amount, err := s.visitDepositAmount(ctx, d)
	if err != nil {
		return "", err
	}
	in := direction == paymentflow.In
	if !in {
		if err := s.checkVisitRefundAuthority(ctx, amount.InexactFloat64()); err != nil {
			return "", err
		}
	}
	paymentType, label, drawer := paymentTypeVisitDeposit, "Deposit for ", "pay_in"
	if !in {
		paymentType, label, drawer = paymentTypeVisitDepositReturn, "Deposit returned for ", "refund"
	}
	label += d.SourceNumber
	err = s.withTx(ctx, func(ctx context.Context, _ db.Tx) error {
		scope, now := tenant.FromContext(ctx), time.Now()
		if err := s.insertPayment(ctx, s.Repo(), types.Payment{
			BaseModel:       types.BaseModel{ID: d.MoveID, TenantID: scope.TenantID, CompanyID: scope.CompanyID, CreatedAt: now, UpdatedAt: now},
			PaymentType:     paymentType,
			ReferenceType:   d.SourceType,
			ReferenceID:     d.SourceID,
			ReferenceNumber: d.SourceNumber,
			CustomerID:      d.CustomerID,
			PaymentMethod:   method,
			Direction:       direction,
			Status:          "completed",
			Amount:          amount.InexactFloat64(),
			Notes:           d.Notes,
			RegisterID:      registerID,
			SessionID:       d.SessionID,
		}); err != nil {
			return err
		}
		value := amount.InexactFloat64()
		money := plugincaps.JournalLine{AccountID: saleTenderAccount(method), Description: label}
		owed := plugincaps.JournalLine{AccountID: saleAcctCustomerCredit, Description: label}
		if in {
			money.Debit, owed.Credit = value, value
		} else {
			money.Credit, owed.Debit = value, value
		}
		if _, err := s.postJournal(ctx, plugincaps.JournalEntryRequest{
			CompanyID: scope.CompanyID, Date: companyFiscalDate(ctx, s.deps.CRUD, scope.CompanyID), Description: label,
			Lines: []plugincaps.JournalLine{money, owed}, DedupeKey: "visit-deposit:" + d.MoveID,
			ReferenceType: "payment", ReferenceID: d.MoveID, JournalType: "payment",
			CostSource: plugincaps.CostSource{RegisterID: registerID},
		}); err != nil {
			return err
		}
		if registerID == "" || !sale.IsCashMethod(method) {
			return nil
		}
		_, err := s.posOps.AdjustRegisterCash(ctx, plugincaps.AdjustRegisterCashOpsRequest{
			RegisterID: registerID, SessionID: strings.TrimSpace(d.SessionID), Type: drawer, Amount: value, Reason: paymentType,
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, ReferenceType: paymentType, ReferenceID: d.MoveID,
			Notes: label, IdempotencyKey: "visit-deposit-cash:" + d.MoveID,
		})
		return err
	})
	if err != nil {
		return "", err
	}
	return d.MoveID, nil
}

// checkVisitRefundAuthority holds money given back for a reservation to the
// refund right and limit of the caller's role, as a return at the till is. Its
// screens have no step for a manager's approval, so somebody who may refund
// does it themselves.
func (s *DefaultService) checkVisitRefundAuthority(ctx context.Context, amount float64) error {
	limits, err := s.auth.CheckPermissionWithLimits(ctx, "return", plugincaps.ActionCreate)
	if err != nil || !limits.CanRefund {
		return apperr.Forbidden("your role may not give money back; ask somebody who may refund to do this")
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return err
	}
	if limits.MaxRefundAmount > 0 && exceedsLimit(amount, limits.MaxRefundAmount, decimals) {
		return apperr.Forbidden(fmt.Sprintf("this is more than the %.*f your role may give back; ask somebody who may refund more", decimals, limits.MaxRefundAmount))
	}
	return nil
}

func (s *DefaultService) visitDepositAmount(ctx context.Context, d plugincaps.VisitDeposit) (decimal.Decimal, error) {
	if strings.TrimSpace(d.MoveID) == "" || strings.TrimSpace(d.CustomerID) == "" {
		return decimal.Zero, apperr.Internal("a deposit needs its move and its customer", nil)
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return decimal.Zero, err
	}
	amount := decimal.NewFromFloat(d.Amount).Round(int32(decimals))
	if !amount.IsPositive() {
		return decimal.Zero, apperr.Validation("the deposit must be more than zero")
	}
	return amount, nil
}

func keptDepositKey(d plugincaps.VisitDeposit) string { return "visit-deposit-kept:" + d.MoveID }

// KeepVisitDeposit books a deposit the guest lost as sales revenue. No tax is
// worked out on it: whether a kept deposit is taxed differs by country.
func (s *DefaultService) KeepVisitDeposit(ctx context.Context, d plugincaps.VisitDeposit) error {
	amount, err := s.visitDepositAmount(ctx, d)
	if err != nil {
		return err
	}
	companyID := tenant.FromContext(ctx).CompanyID
	label := "Deposit kept from " + d.SourceNumber
	_, err = s.postJournal(ctx, plugincaps.JournalEntryRequest{
		CompanyID: companyID, Date: companyFiscalDate(ctx, s.deps.CRUD, companyID), Description: label,
		Lines: []plugincaps.JournalLine{
			{AccountID: saleAcctCustomerCredit, Debit: amount.InexactFloat64(), Description: label},
			{AccountID: saleAcctRevenue, Credit: amount.InexactFloat64(), Description: label},
		},
		DedupeKey: keptDepositKey(d), ReferenceType: d.SourceType, ReferenceID: d.SourceID, ReferenceNumber: d.SourceNumber,
		JournalType: "visit_deposit_kept",
	})
	return err
}

// UndoKeepVisitDeposit mirrors the journal KeepVisitDeposit posted, account by
// account.
func (s *DefaultService) UndoKeepVisitDeposit(ctx context.Context, d plugincaps.VisitDeposit) error {
	companyID := tenant.FromContext(ctx).CompanyID
	_, err := journalpost.Reverse(ctx, s.deps.Registry, s.outbox, plugincaps.JournalReversal{
		DedupeKey: keptDepositKey(d), ReversalKey: "visit-deposit-unkept:" + d.MoveID, CompanyID: companyID,
		SourceType: "visit_deposit_unkept", SourceID: d.SourceID, SourceNumber: d.SourceNumber,
		Description: "Deposit no longer kept from " + d.SourceNumber, Date: companyFiscalDate(ctx, s.deps.CRUD, companyID),
		LinePrefix: "Undone: ", ReferenceType: d.SourceType,
	})
	return err
}

// CreditVisitDeposit gives the guest the deposit as store credit. Both are
// customer credit liability, so the ledger does not move.
func (s *DefaultService) CreditVisitDeposit(ctx context.Context, d plugincaps.VisitDeposit) error {
	amount, err := s.visitDepositAmount(ctx, d)
	if err != nil {
		return err
	}
	if s.customerCredit == nil {
		return apperr.Internal("customer credit port not available", nil)
	}
	scope := tenant.FromContext(ctx)
	_, err = s.customerCredit.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, CustomerID: d.CustomerID, Amount: amount.InexactFloat64(),
		ReferenceType: paymentTypeVisitDeposit, ReferenceID: d.MoveID, ReferenceNumber: d.SourceNumber,
		TransactionType: "deposit", Notes: "Deposit for " + d.SourceNumber,
	})
	return err
}

// PaidWith is the method a deposit was taken or returned with.
func (s *DefaultService) PaidWith(ctx context.Context, paymentID string) (string, error) {
	payment, err := s.Repo().Get(ctx, "Payment", paymentID)
	if err != nil {
		return "", err
	}
	switch conv.AsString(payment["payment_type"]) {
	case paymentTypeVisitDeposit, paymentTypeVisitDepositReturn:
		return conv.AsString(payment["payment_method"]), nil
	}
	return "", apperr.NotFound("Payment", paymentID)
}
