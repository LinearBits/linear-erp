package service

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// normalizeCustomerPaymentTerms keeps a customer's own terms on the terms an
// invoice can fall due by; empty means the company default (Settings > Sales
// & CRM), stored as null.
func normalizeCustomerPaymentTerms(data map[string]any) error {
	raw, ok := data["payment_terms"]
	if !ok {
		return nil
	}
	terms := strings.TrimSpace(conv.AsString(raw))
	if raw == nil || terms == "" || terms == "default" {
		data["payment_terms"] = nil
		return nil
	}
	if !salessettings.IsPaymentTerms(terms) {
		return apperr.Validation("payment_terms must be immediate, net_7, net_15, net_30, net_45, net_60 or net_90")
	}
	data["payment_terms"] = terms
	return nil
}
