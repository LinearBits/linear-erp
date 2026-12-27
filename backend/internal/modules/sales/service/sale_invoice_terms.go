package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

const paymentTermsLogicKey = "finance.payment_terms"

// maxTermsDays is the longest period an invoice may fall due by.
const maxTermsDays = 3650

// accountSaleTerms is when the invoice of a sale on account falls due, in the
// order every sales invoice follows: the terms its customer agreed to, else the
// answer of a finance.payment_terms rule of the company's own. Without either
// the invoice names no terms and counts as due on its date.
func (s *DefaultService) accountSaleTerms(ctx context.Context, p saleParams, customerID string) (terms string, due time.Time, err error) {
	if customerID == "" {
		return "", time.Time{}, nil
	}
	customer, err := s.Repo().Get(ctx, "Customer", customerID)
	if err != nil && !apperr.IsNotFound(err) {
		return "", time.Time{}, err
	}
	terms = strings.TrimSpace(conv.AsString(customer["payment_terms"]))
	days, agreed := salessettings.PaymentTerms[terms]
	if !agreed {
		if terms, days, agreed = ruledSaleTerms(ctx, p, customerID, conv.AsString(customer["loyalty_tier"])); !agreed {
			return "", time.Time{}, nil
		}
	}
	return terms, p.Now.AddDate(0, 0, days), nil
}

// ruledSaleTerms asks the company's own rule, as finance does for an invoice
// that is written. ok is false without such a rule or without an answer.
func ruledSaleTerms(ctx context.Context, p saleParams, customerID, tier string) (terms string, days int, ok bool) {
	if !ownRule(ctx, paymentTermsLogicKey) {
		return "", 0, false
	}
	total := p.Total.InexactFloat64()
	r, asked := logicinvoke.ResolveOptional(ctx, paymentTermsLogicKey, map[string]any{
		"customer_id":   customerID,
		"customer_tier": strings.ToLower(strings.TrimSpace(tier)),
		"invoice_total": total,
		"amount":        total,
		"currency":      strings.ToUpper(strings.TrimSpace(p.Currency)),
	})
	if !asked || r.Error != "" || !r.Source.Own() {
		return "", 0, false
	}
	answer, found := logicinvoke.FloatOutput(r.Output, "due_days")
	if !found || answer < 0 || answer > maxTermsDays {
		return "", 0, false
	}
	if days, terms = int(answer), "immediate"; days > 0 {
		terms = fmt.Sprintf("net_%d", days)
	}
	if label, _ := logicinvoke.StringOutput(r.Output, "payment_terms_label"); strings.TrimSpace(label) != "" &&
		!strings.EqualFold(strings.TrimSpace(label), salessettings.PaymentTermsLabel(terms)) {
		terms = strings.TrimSpace(label)
	}
	return terms, days, true
}
