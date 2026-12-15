package domain

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const financePaymentTermsLogicKey = "finance.payment_terms"

// PaymentTermsFromLogic resolves the payment terms the company's
// finance.payment_terms rule gives a new sales invoice of total for the
// customer: the Net period the rule answers (due_days) as a terms code
// ("net_15"; "immediate" for 0). ok is false when the rule gave no answer (the
// engine is off, the rule is not published or it failed): the caller falls
// back to the settings precedence. The decision is recorded on the collector
// of ctx (logicinvoke.WithDecisions) like any other rule's.
func PaymentTermsFromLogic(ctx context.Context, customerID string, total float64) (terms string, ok bool) {
	r, ok := logicinvoke.ResolveOptional(ctx, financePaymentTermsLogicKey, map[string]any{
		"customer_id":   strings.TrimSpace(customerID),
		"invoice_total": total,
		"amount":        total,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return "", false
	}
	days, found := logicinvoke.FloatOutput(r.Output, "due_days")
	if !found || days < 0 {
		return "", false
	}
	if days == 0 {
		return "immediate", true
	}
	return fmt.Sprintf("net_%d", int(days)), true
}
