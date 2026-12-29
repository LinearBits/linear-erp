package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) refreshSupplierBalance(ctx context.Context, tenantID, companyID, supplierID string) error {
	rows, _, err := s.Repo().ListForUpdate(ctx, "vendor", map[string]any{
		"id": supplierID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return fmt.Errorf("lock supplier: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	balance, err := s.financeRepo.PayableBalance(ctx, tenantID, companyID, supplierID)
	if err != nil {
		return fmt.Errorf("supplier balance: %w", err)
	}
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	updated := map[string]any{"current_balance": money.Round(balance, decimals), "updated_at": time.Now()}
	if _, err := s.Repo().Update(ctx, "vendor", supplierID, updated); err != nil && !apperr.IsNotFound(err) {
		return fmt.Errorf("update supplier balance: %w", err)
	} else if err == nil {
		if pubErr := crud.PublishUpdated(rulehooks.Settled(ctx), "Vendor", supplierID, rows[0], updated); pubErr != nil {
			return fmt.Errorf("announce supplier balance update: %w", pubErr)
		}
	}
	s.invalidatePartyCache(ctx, "Vendor", tenantID, companyID, supplierID)
	return nil
}

// ── Applying credit notes and payments ───────────────────────────────────

// ApplyCreditNote applies an issued credit note to an open invoice of the same
// customer (or a supplier credit note to a bill of the same supplier), up to
// the smaller of the two open amounts when no amount is given.
func (s *DefaultService) ApplyCreditNote(ctx context.Context, req types.ApplyCreditNoteRequest) (*types.AllocationResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.CreditNoteID) == "" || strings.TrimSpace(req.InvoiceID) == "" {
		return nil, apperr.Validation("credit_note_id and invoice_id are required")
	}
	if err := validateAllocationAmount(req.Amount); err != nil {
		return nil, err
	}
	on, err := allocationDate(req.Date)
	if err != nil {
		return nil, err
	}
	var out *types.AllocationResponse
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		note, err := s.lockInvoiceRow(txCtx, resolved.TenantID, resolved.CompanyID, req.CreditNoteID)
		if err != nil {
			return err
		}
		inv, err := s.lockInvoiceRow(txCtx, resolved.TenantID, resolved.CompanyID, req.InvoiceID)
		if err != nil {
			return err
		}
		if note == nil {
			return apperr.NotFound("Invoice", req.CreditNoteID)
		}
		if inv == nil {
			return apperr.NotFound("Invoice", req.InvoiceID)
		}
		if err := s.checkAllocationDay(txCtx, resolved.CompanyID, req.Date, on, map[string]map[string]any{"invoice_date": inv}); err != nil {
			return err
		}
		if err := s.checkAllocationDay(txCtx, resolved.CompanyID, req.Date, on, map[string]map[string]any{"invoice_date": note}); err != nil {
			return err
		}
		noteKind := invoicekind.Classify(crud.Stringify(note["invoice_type"]))
		invKind := invoicekind.Classify(crud.Stringify(inv["invoice_type"]))
		if !(noteKind == invoicekind.SalesCredit && invKind == invoicekind.Sales) && !(noteKind == invoicekind.PurchaseCredit && invKind == invoicekind.Purchase) {
			return apperr.Validation("a customer credit note applies to a customer invoice, a supplier credit note to a bill")
		}
		customer, supplier := sameParty(note, inv)
		if customer == "" && supplier == "" {
			return apperr.Validation("the credit note and the invoice belong to different parties")
		}
		allocs, err := s.financeRepo.InvoiceAllocationsFrom(txCtx, resolved.TenantID, resolved.CompanyID, types.AllocationCreditNote, req.CreditNoteID)
		if err != nil {
			return err
		}
		if replay, err := replayedAllocation(allocs, inv, types.AllocationCreditNote, req.CreditNoteID, req.IdempotencyKey, req.Amount, req.Date); err != nil {
			return err
		} else if replay != nil {
			out = replay
			return nil
		}
		if st := crud.Stringify(note["status"]); !invoiceStatusAcceptsPayment(st) {
			return apperr.Validation(fmt.Sprintf("credit note status %q cannot be applied", st))
		}
		amount := req.Amount
		if amount == 0 {
			noteDue, err := invoiceSettlementAmount(note, "balance_due")
			if err != nil {
				return err
			}
			if noteKind == invoicekind.SalesCredit && customer != "" {
				if reserved, _, err := s.reservedCreditAmount(txCtx, resolved.TenantID, resolved.CompanyID, customer, types.AllocationCreditNote, req.CreditNoteID); err != nil {
					return err
				} else if reserved > 0 {
					noteDue = math.Max(0, roundAlloc(noteDue-reserved, note))
				}
			}
			invoiceDue, err := invoiceSettlementAmount(inv, "balance_due")
			if err != nil {
				return err
			}
			amount = math.Min(noteDue, invoiceDue)
		}
		a, err := s.allocate(txCtx, resolved.TenantID, resolved.CompanyID, inv, types.AllocationCreditNote, req.CreditNoteID, amount, on, req.IdempotencyKey)
		if err != nil {
			return err
		}
		if err := s.postAllocationFX(txCtx, resolved.TenantID, resolved.CompanyID, a, inv, note, customer, supplier); err != nil {
			return err
		}
		out = &types.AllocationResponse{Success: true, AllocationID: a.ID, InvoiceID: a.InvoiceID, Amount: a.Amount,
			InvoiceBalanceDue: conv.ToFloat64(inv["balance_due"])}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
