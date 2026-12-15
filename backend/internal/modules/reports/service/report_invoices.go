package service

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// invoiceIssued reports invoices that reached the ledger: drafts are not
// issued and cancelled or voided ones never post (finance
// invoiceStatusPostable).
func invoiceIssued(row map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"]))) {
	case "draft", "cancelled", "voided":
		return false
	}
	return true
}

// invoiceBaseRate converts invoice-currency amounts to the company base
// currency: exchange_rate is recorded when a foreign invoice is posted and is
// NULL for base-currency invoices.
func invoiceBaseRate(row map[string]any) float64 {
	if r := conv.ToFloat64(row["exchange_rate"]); r > 0 {
		return r
	}
	return 1
}
