package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// creditNoteRestockLines are the credit note's lines marked restock: goods
// the customer physically returned. A credit note for a price concession or
// an allowance on goods the customer kept names products too, but moves no
// stock, so restocking is opt-in per line.
func creditNoteRestockLines(note map[string]any) ([]invoiceStockLine, error) {
	items, err := decodeInvoiceItems(note["items"])
	if err != nil {
		return nil, err
	}
	var returned []map[string]any
	for _, item := range items {
		if conv.ToBool(item["restock"]) {
			returned = append(returned, item)
		}
	}
	if len(returned) == 0 {
		return nil, nil
	}
	return stockLinesFromItems(returned, strings.TrimSpace(conv.AsString(note["warehouse_id"])))
}

// claimCreditedInvoice serializes the credit notes of one invoice: each puts
// back what the others left.
func claimCreditedInvoice(ctx context.Context, scope tenant.ResolvedScope, invoiceID string) error {
	if invoiceID == "" {
		return nil
	}
	return claimInvoiceStockDocument(ctx, scope, invoiceStockDocInvoice, invoiceID)
}

// RestockCreditNote puts a sales credit note's returned goods (its lines
// marked restock) back into the warehouses they left from at their current average
// cost and moves that value out of cost of goods sold back into inventory, in
// the caller's transaction. A product with sizes/colours must name the
// variant returned, and a tracked one the serials or batches, unless the
// invoice shipped it without recording any. A retry finds the restock
// recorded. A credit note whose void inventory applied first restocks nothing.
func (s *DefaultService) RestockCreditNote(ctx context.Context, note map[string]any) error {
	noteID := strings.TrimSpace(conv.AsString(note["id"]))
	if noteID == "" {
		return apperr.Validation("credit note id is required")
	}
	scope, err := tenant.ResolveScope(ctx, conv.AsString(note["tenant_id"]), conv.AsString(note["company_id"]))
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := claimInvoiceStockDocument(txCtx, scope, invoiceStockDocCreditNote, noteID); err != nil {
			return err
		}
		if voided, err := invoiceStockVoided(txCtx, scope, invoiceStockDocCreditNote, noteID); err != nil || voided {
			return err
		}
		invoiceID := creditedInvoiceID(note)
		if err := claimCreditedInvoice(txCtx, scope, invoiceID); err != nil {
			return err
		}
		restocked, err := s.invoiceMovements(txCtx, scope, creditNoteStockReference, noteID)
		if err != nil {
			return err
		}
		if len(restocked) == 0 {
			parsed, err := creditNoteRestockLines(note)
			if err != nil {
				return err
			}
			shipped, err := bundlesStillOut(txCtx, scope, invoiceID, noteID)
			if err != nil {
				return err
			}
			if err := recordCreditedInvoice(txCtx, scope, noteID, invoiceID); err != nil {
				return err
			}
			var bundles shippedBundles
			if parsed, bundles, err = s.expandBundles(txCtx, scope, parsed, shipped, true); err != nil {
				return err
			}
			if err := recordShippedBundles(txCtx, scope, invoiceStockDocCreditNote, noteID, bundles); err != nil {
				return err
			}
			lines, err := s.stockedInvoiceLines(txCtx, scope.CompanyID, parsed, true)
			if err != nil || len(lines) == 0 {
				return err
			}
			// Let the stock transaction read the current average under the cost lock.
			items, err := s.invoiceStockItems(txCtx, scope, lines, 1)
			if err != nil {
				return err
			}
			if err := s.returnBundledBatches(txCtx, scope, invoiceID, lines, items); err != nil {
				return err
			}
			unnamed, err := s.shippedWithoutPicks(txCtx, scope, invoiceID)
			if err != nil {
				return err
			}
			if err := s.checkDocumentPicks(txCtx, items, unnamed); err != nil {
				return err
			}
			if items, err = s.backWhereItLeft(txCtx, scope, invoiceID, items); err != nil {
				return err
			}
			if _, err := s.AtomicStockUpdate(txCtx, types.AtomicStockUpdateRequest{
				TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items,
				MovementType: "return_restock", ReferenceType: creditNoteStockReference, ReferenceID: noteID,
				ReferenceNumber: conv.AsString(note["invoice_number"]),
				Reason:          "Credit note " + conv.AsString(note["invoice_number"]),
			}); err != nil {
				return err
			}
			if err := s.takeSerialsBackFromInvoice(txCtx, scope, items, invoiceID); err != nil {
				return err
			}
			if restocked, err = s.invoiceMovements(txCtx, scope, creditNoteStockReference, noteID); err != nil {
				return err
			}
		}
		return s.postCreditNoteCOGS(txCtx, scope, note, restocked, false)
	})
}

// CreditsShippedGoods reports whether the invoice a credit note is against sent
// goods out of stock, itself or by the deliveries it bills.
func (s *DefaultService) CreditsShippedGoods(ctx context.Context, note map[string]any) (bool, error) {
	invoiceID := creditedInvoiceID(note)
	if invoiceID == "" {
		return false, nil
	}
	scope, err := tenant.ResolveScope(ctx, conv.AsString(note["tenant_id"]), conv.AsString(note["company_id"]))
	if err != nil {
		return false, err
	}
	var moves []map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		moves, err = s.shippedMovements(txCtx, scope, invoiceID)
		return err
	})
	return len(moves) > 0, err
}

// UnstockVoidedCreditNote takes back out what RestockCreditNote returned when
// the credit note is voided, and reverses its inventory journal. A void that
// arrives before the restock it reverses records that, so the restock skips.
func (s *DefaultService) UnstockVoidedCreditNote(ctx context.Context, note map[string]any) error {
	noteID := strings.TrimSpace(conv.AsString(note["id"]))
	if noteID == "" {
		return apperr.Validation("credit note id is required")
	}
	scope, err := tenant.ResolveScope(ctx, conv.AsString(note["tenant_id"]), conv.AsString(note["company_id"]))
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := claimInvoiceStockDocument(txCtx, scope, invoiceStockDocCreditNote, noteID); err != nil {
			return err
		}
		if err := claimCreditedInvoice(txCtx, scope, creditedInvoiceID(note)); err != nil {
			return err
		}
		restocked, err := s.invoiceMovements(txCtx, scope, creditNoteStockReference, noteID)
		if err != nil {
			return err
		}
		if len(restocked) == 0 {
			return recordInvoiceStockVoid(txCtx, scope, invoiceStockDocCreditNote, note, noteID)
		}
		// What was scrapped of the goods comes back first, one adjustment and its
		// journal at a time: all of them are locked before that.
		goods := make([]types.StockUpdateItem, len(restocked))
		for i, m := range restocked {
			goods[i] = restockItemFromMovement(m, true)
		}
		if err := s.lockGoods(txCtx, scope, goods, nil); err != nil {
			return err
		}
		if err := s.putBackReturnedGoods(txCtx, scope, noteID, "void of credit note "+conv.AsString(note["invoice_number"])); err != nil {
			return err
		}
		items, reversed, err := s.reversalItems(txCtx, scope, restocked, creditNoteVoidStockReference, noteID, false)
		if err != nil {
			return err
		}
		if _, err := s.AtomicStockUpdate(txCtx, types.AtomicStockUpdateRequest{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items,
			// An adjustment, not a sale: voiding the note is no customer demand.
			MovementType: "adjustment", ReferenceType: creditNoteVoidStockReference, ReferenceID: noteID,
			ReferenceNumber: conv.AsString(note["invoice_number"]),
			Reason:          "Void of credit note " + conv.AsString(note["invoice_number"]),
		}); err != nil {
			return err
		}
		if !reversed {
			if err := s.sellSerialsToInvoice(txCtx, scope, items, creditedInvoiceID(note)); err != nil {
				return err
			}
		}
		if err := forgetReturnedBundles(txCtx, scope, noteID); err != nil {
			return err
		}
		// The goods left at today's average: book what the void's movements record.
		unstocked, err := s.invoiceMovements(txCtx, scope, creditNoteVoidStockReference, noteID)
		if err != nil {
			return err
		}
		return s.postCreditNoteCOGS(txCtx, scope, note, unstocked, true)
	})
}

// postCreditNoteCOGS books returned goods back into inventory (Dr inventory /
// Cr cost of goods sold), or the reverse when the credit note is voided.
func (s *DefaultService) postCreditNoteCOGS(ctx context.Context, scope tenant.ResolvedScope, note map[string]any, moves []map[string]any, void bool) error {
	if s.finance == nil {
		return nil
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, scope.CompanyID)
	if err != nil {
		return err
	}
	values, ids, total := invoiceCOGSValues(moves, decimals)
	if total <= 0 {
		return nil
	}
	noteID := conv.AsString(note["id"])
	number := conv.AsString(note["invoice_number"])
	desc, key := "Goods returned to stock, credit note "+number, "credit-note-cogs:"+noteID
	if void {
		desc, key = "Goods returned reversed, void of credit note "+number, "credit-note-cogs-void:"+noteID
	}
	// A return is the reverse of a sale's cost entry; its void re-applies it.
	return s.postCOGSJournal(ctx, scope, noteID, number, conv.AsString(note["cost_center_id"]), values, ids, total, 0, decimals, !void, desc, key, documentPostingDate(note, void))
}
