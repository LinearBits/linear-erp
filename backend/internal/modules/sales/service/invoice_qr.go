package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// invoiceQR is what the QR code on an issued invoice or credit note says.
func invoiceQR(company, row map[string]any, decimals int) string {
	switch strings.ToLower(conv.AsString(row["status"])) {
	case "", "draft", "cancelled", "voided":
		return ""
	}
	issued := conv.ToTime(row["issued_at"])
	if issued.IsZero() {
		issued = conv.ToTime(row["invoice_date"])
	}
	amount := func(field string) string { return strconv.FormatFloat(conv.ToFloat64(row[field]), 'f', decimals, 64) }
	return documents.QRText(documents.SellerParty(company).Name, conv.AsString(company["tax_id"]), issued, amount("total"), amount("tax"))
}

// InvoiceQRRequest names an invoice or credit note.
type InvoiceQRRequest struct {
	InvoiceID string `json:"invoice_id"`
}

// InvoiceQR is the text of an invoice's QR code; blank when it has none.
type InvoiceQR struct {
	Text string `json:"text"`
}

// GetInvoiceQR is the code the invoice's PDF carries, for the same paper on
// screen. It is blank while the company prints none, and for a caller who does
// not see the amounts in it.
func (s *DefaultService) GetInvoiceQR(ctx context.Context, req InvoiceQRRequest) (*InvoiceQR, error) {
	row, err := s.records.Open(ctx, "Invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	companyID := conv.AsString(row["company_id"])
	settings, err := salessettings.Load(ctx, s.Repo(), companyID)
	if err != nil {
		return nil, err
	}
	if !settings.InvoiceQR || checkSalesDocument(paperKinds["invoice"], row) != nil ||
		!s.records.ShowsFields(ctx, "Invoice", row, []string{"total", "tax"}) {
		//nolint:nilerr // intentional fallback/not-found return
		return &InvoiceQR{}, nil
	}
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return nil, err
	}
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), companyID, conv.AsString(row["currency"]))
	if err != nil {
		return nil, err
	}
	return &InvoiceQR{Text: invoiceQR(company, row, pricing.Decimals)}, nil
}
