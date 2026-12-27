package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NameInvoiceUnits implements plugincaps.InvoiceUnitsPort.
func (s *DefaultService) NameInvoiceUnits(ctx context.Context, tenantID, companyID, invoiceID string, lines []plugincaps.InvoiceLineUnits) error {
	doc, err := s.lockInvoiceRow(ctx, tenantID, companyID, invoiceID)
	if err != nil {
		return err
	}
	if doc == nil {
		return apperr.NotFound("invoice", invoiceID)
	}
	items := slices.Clone(conv.ExtractItems(doc["items"]))
	for _, l := range lines {
		var item map[string]any
		if l.Line >= 0 && l.Line < len(items) {
			item, _ = items[l.Line].(map[string]any)
		}
		if item == nil || strings.TrimSpace(conv.AsString(item["product_id"])) != l.ProductID {
			return apperr.Conflict(fmt.Sprintf("line %d of %s changed since its stock was refused; reload and try again",
				l.Line+1, firstNonBlank(conv.AsString(doc["invoice_number"]), "the invoice")))
		}
		item = maps.Clone(item)
		items[l.Line] = item
		delete(item, "serial_numbers")
		delete(item, "batches")
		if len(l.SerialNumbers) > 0 {
			item["serial_numbers"] = l.SerialNumbers
		}
		if len(l.Batches) > 0 {
			item["batches"] = l.Batches
		}
	}
	if err := s.checkNamedUnitsReturn(ctx, tenantID, companyID, invoiceID, strings.TrimSpace(conv.AsString(doc["credited_invoice_id"])), items); err != nil {
		return err
	}
	if _, err := s.Repo().Update(ctx, "Invoice", invoiceID, map[string]any{"items": items, "updated_at": time.Now()}); err != nil {
		return fmt.Errorf("name the units of an invoice: %w", err)
	}
	return s.announce(ctx, "Invoice", invoiceID, "", doc, nil)
}

// checkNamedUnitsReturn holds a credit note's batches to what its invoice
// shipped of them, as issuing the note does.
func (s *DefaultService) checkNamedUnitsReturn(ctx context.Context, tenantID, companyID, noteID, creditedID string, items []any) error {
	if creditedID == "" {
		return nil
	}
	original, err := s.lockInvoiceRow(ctx, tenantID, companyID, creditedID)
	if err != nil || original == nil {
		return err
	}
	if err := touchCreditedInvoice(ctx, tenantID, creditedID); err != nil {
		return err
	}
	_, _, returned, err := s.creditedSoFar(ctx, tenantID, companyID, creditedID, noteID)
	if err != nil {
		return err
	}
	return refuseReturnedBeyondInvoiced(original, returned, items)
}

func refuseReturnedBeyondInvoiced(original map[string]any, returned map[string]float64, items any) error {
	if name, over := returnedBeyondInvoiced(original["items"], returned, items); over {
		return apperr.Validation(fmt.Sprintf("more %s would come back than %s sold; lower the returned quantity",
			name, firstNonBlank(conv.AsString(original["invoice_number"]), "the invoice")))
	}
	return nil
}
