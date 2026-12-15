package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// refuseCreditedSaleReturn refuses a till return of a sale whose invoice an
// issued credit note credits: the return would give the same sale back a
// second time. IssueCreditNote refuses a till sale's invoice, so only a
// credit note written some other way (an import, the API) gets here.
func refuseCreditedSaleReturn(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, saleID string) error {
	invoices, err := listAllRows(ctx, repo, "Invoice", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "sale_id": saleID,
		"invoice_type": invoicekind.TypeSales,
		"__fields":     []string{"id", "invoice_number"},
	})
	if err != nil {
		return err
	}
	for _, invoice := range invoices {
		notes, err := listAllRows(ctx, repo, "Invoice", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "credited_invoice_id": crud.Stringify(invoice["id"]),
			"invoice_type": invoicekind.TypeCreditNote,
			"__fields":     []string{"id", "invoice_number", "status"},
		})
		if err != nil {
			return err
		}
		for _, note := range notes {
			if creditNoteCounts(crud.Stringify(note["status"])) {
				return apperr.Validation("credit note " + firstNonBlankString(crud.Stringify(note["invoice_number"]), "") +
					" already credits this sale's invoice " + firstNonBlankString(crud.Stringify(invoice["invoice_number"]), "") +
					"; cancel the credit note before taking the goods back here")
			}
		}
	}
	return nil
}
