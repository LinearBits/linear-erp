package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// lockDepositOwner locks the order or quotation a deposit is for, as sales does
// before it touches its deposits. Another module's document is its own to lock.
func (s *DefaultService) lockDepositOwner(ctx context.Context, d depositScope, owner plugincaps.DepositOwner) error {
	entity := map[string]string{
		plugincaps.DepositForSalesOrder: "SalesOrder", plugincaps.DepositForQuotation: "Quotation",
	}[owner.Type]
	if entity == "" {
		return nil
	}
	if _, _, err := s.Repo().ListForUpdate(ctx, entity, map[string]any{
		"id": owner.ID, "tenant_id": d.tenantID, "company_id": d.companyID, "__skip_total": true,
	}, 1, 0); err != nil {
		return fmt.Errorf("lock %s: %w", strings.ReplaceAll(owner.Type, "_", " "), err)
	}
	return nil
}

func paymentDepositOwner(payment map[string]any) plugincaps.DepositOwner {
	return plugincaps.DepositOwner{Type: crud.Stringify(payment["reference_type"]), ID: crud.Stringify(payment["reference_id"])}
}

// ReturnKeptDeposit holds a kept part of a deposit for its document again.
func (s *DefaultService) ReturnKeptDeposit(ctx context.Context, owner plugincaps.DepositOwner, useID, reason string) error {
	ctx = s.ContextWithOp(ctx, "ReturnKeptDeposit")
	owner, err := validDepositOwner(owner)
	if err != nil {
		return err
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return err
	}
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		deposits, err := s.depositsOf(txCtx, d, owner, true)
		if err != nil {
			return err
		}
		for _, h := range deposits {
			for _, u := range h.uses {
				if u.ID != strings.TrimSpace(useID) || u.Kind != plugincaps.DepositKept {
					continue
				}
				if u.Voided {
					return apperr.Conflict("this deposit is already held again")
				}
				if err := s.takeBackDepositUse(ownJournal(txCtx), d, u, reason); err != nil {
					return err
				}
				if owner.Type == plugincaps.DepositForSalesOrder {
					return s.syncOrderPaymentStatus(txCtx, d.tenantID, d.companyID, owner.ID, true)
				}
				return nil
			}
		}
		return apperr.NotFound("Kept deposit", useID)
	})
	if err != nil {
		return err
	}
	logging.LogAuditTrail(ctx, "finance.deposit.returned", "Payment", useID, "return_kept_deposit",
		slog.String("reference_type", owner.Type), slog.String("reference_id", owner.ID))
	return nil
}

// ReturnSoldDeposit holds again what a till sale took of a document's deposits.
func (s *DefaultService) ReturnSoldDeposit(ctx context.Context, owner plugincaps.DepositOwner, saleID string) (float64, error) {
	ctx = s.ContextWithOp(ctx, "ReturnSoldDeposit")
	owner, err := validDepositOwner(owner)
	if err != nil {
		return 0, err
	}
	if saleID = strings.TrimSpace(saleID); saleID == "" {
		return 0, apperr.Validation("sale_id is required")
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return 0, err
	}
	var back float64
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		back = 0
		deposits, err := s.depositsOf(txCtx, d, owner, true)
		if err != nil {
			return err
		}
		for _, h := range deposits {
			for _, u := range h.uses {
				if u.Voided || u.Kind != plugincaps.DepositSold || u.SaleID != saleID {
					continue
				}
				if err := s.takeBackDepositUse(txCtx, d, u, "sale voided"); err != nil {
					return err
				}
				back += u.Amount
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if back > 0 {
		logging.LogAuditTrail(ctx, "finance.deposit.returned", "Sale", saleID, "return_sold_deposit",
			slog.String("reference_type", owner.Type), slog.String("reference_id", owner.ID))
	}
	return d.round(back), nil
}

// beforeVoidDeposit prepares the void of a deposit or a deposit refund: its
// document is locked first, and money already refunded or kept cannot be taken
// back with the deposit it came from.
func (s *DefaultService) beforeVoidDeposit(ctx context.Context, tenantID, companyID, paymentID string) error {
	stored, err := s.payments.Repo().Get(ctx, "Payment", paymentID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("load payment: %w", err)
	}
	if stored == nil || !isDepositPaymentType(crud.Stringify(stored["payment_type"])) || !rowInScope(stored, tenantID, companyID) {
		return nil
	}
	if lowerStatus(stored["reference_type"]) == plugincaps.DepositForOnlineOrder {
		// The order says whether it is paid, and the provider has the money.
		return apperr.Validation("This is a guest's online payment for an online order. Call the order off at the till to give it back.")
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return err
	}
	if err := s.lockDepositOwner(ctx, d, paymentDepositOwner(stored)); err != nil {
		return err
	}
	if lowerStatus(stored["payment_type"]) != types.PaymentTypeCustomerDeposit || lowerStatus(stored["status"]) != "completed" {
		return nil
	}
	locked, err := s.lockPaymentRow(ctx, tenantID, companyID, paymentID)
	if err != nil || locked == nil {
		return err
	}
	uses, err := s.financeRepo.DepositUses(ctx, tenantID, companyID, []string{paymentID})
	if err != nil {
		return fmt.Errorf("deposit uses: %w", err)
	}
	h := readDeposit(locked, uses, d)
	for _, u := range h.uses {
		if u.Voided {
			continue
		}
		switch u.Kind {
		case plugincaps.DepositRefunded:
			return apperr.Validation("Part of this deposit was refunded. Void the refund first, then void the deposit.")
		case plugincaps.DepositKept:
			return apperr.Validation("Part of this deposit was kept. Take that back on the order first, then void the deposit.")
		case plugincaps.DepositSold:
			return apperr.Validation("A till sale took part of this deposit. Void the sale first, then void the deposit.")
		}
	}
	waiting, err := s.depositRefundsAwaiting(ctx, d, paymentDepositOwner(locked), "")
	if err != nil {
		return err
	}
	if waiting > 0 {
		return apperr.Validation(fmt.Sprintf("A refund of %s is waiting for approval. Decide it first.", d.text(waiting)))
	}
	for _, u := range h.uses {
		if u.Voided {
			continue
		}
		if err := s.takeBackDepositUse(ctx, d, u, "deposit "+h.number+" voided"); err != nil {
			return err
		}
	}
	return nil
}

// afterVoidDeposit finishes the void of a deposit or a deposit refund: what the
// refund paid back is held again, the till's drawer follows, and the order says
// what is paid.
func (s *DefaultService) afterVoidDeposit(ctx context.Context, tenantID, companyID string, payment *types.Payment) error {
	if !isDepositPaymentType(payment.PaymentType) {
		return nil
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return err
	}
	if strings.EqualFold(payment.PaymentType, types.PaymentTypeDepositRefund) {
		uses, err := s.financeRepo.LiveDepositUsesOfRefund(ctx, tenantID, companyID, payment.ID)
		if err != nil {
			return fmt.Errorf("refunded deposits: %w", err)
		}
		for _, u := range uses {
			if err := s.takeBackDepositUse(ctx, d, u, ""); err != nil {
				return err
			}
		}
	}
	if err := s.reversePaymentDrawer(ctx, tenantID, companyID, payment); err != nil {
		return err
	}
	if payment.ReferenceType == plugincaps.DepositForSalesOrder {
		return s.syncOrderPaymentStatus(ctx, tenantID, companyID, payment.ReferenceID, true)
	}
	return nil
}

func isDepositPaymentType(paymentType string) bool {
	switch lowerStatus(paymentType) {
	case types.PaymentTypeCustomerDeposit, types.PaymentTypeDepositRefund:
		return true
	}
	return false
}
