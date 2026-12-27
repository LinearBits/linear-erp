package domain

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// PaymentTermsLogicKey is the rule that gives a new sales invoice its terms.
const PaymentTermsLogicKey = "finance.payment_terms"

// MaxTermsDays is the longest period an invoice may fall due by.
const MaxTermsDays = 3650

// TermsQuestion is the sales invoice the rule is asked about.
type TermsQuestion struct {
	CustomerID string
	// CustomerTier is the customer's loyalty tier, in lower case.
	CustomerTier string
	// Currency is the invoice's own. Total is in the company's.
	Currency string
	Total    float64
}

// RuledTerms are the terms the rule answered.
type RuledTerms struct {
	// Terms is what the invoice says: the Net period as a terms code ("net_15";
	// "immediate" for 0), or the label a rule of the company's own gives it.
	Terms string
	// Days is the Net period itself, which a label need not spell out.
	Days int
}

// PaymentTermsFromLogic resolves the payment terms the finance.payment_terms
// rule gives a sales invoice. ok is false when the rule gave no answer (the
// engine is off, the rule is not published or it failed): the caller falls
// back to the settings precedence. The decision is recorded on the collector
// of ctx (logicinvoke.WithDecisions) like any other rule's.
func PaymentTermsFromLogic(ctx context.Context, q TermsQuestion) (terms RuledTerms, ok bool) {
	r, ok := logicinvoke.ResolveOptional(ctx, PaymentTermsLogicKey, map[string]any{
		"customer_id":   strings.TrimSpace(q.CustomerID),
		"customer_tier": strings.ToLower(strings.TrimSpace(q.CustomerTier)),
		"invoice_total": q.Total,
		"amount":        q.Total,
		"currency":      strings.ToUpper(strings.TrimSpace(q.Currency)),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return RuledTerms{}, false
	}
	days, found := logicinvoke.FloatOutput(r.Output, "due_days")
	if !found || days < 0 || days > MaxTermsDays {
		return RuledTerms{}, false
	}
	terms = RuledTerms{Terms: "immediate", Days: int(days)}
	if terms.Days > 0 {
		terms.Terms = fmt.Sprintf("net_%d", terms.Days)
	}
	// The platform's example labels its answers as the codes already read.
	if label, _ := logicinvoke.StringOutput(r.Output, "payment_terms_label"); r.Source.Own() {
		if label = strings.TrimSpace(label); label != "" && !strings.EqualFold(label, salessettings.PaymentTermsLabel(terms.Terms)) {
			terms.Terms = label
		}
	}
	return terms, true
}
