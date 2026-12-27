package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// orderCreditWithoutLimit is the credit left a rule is told about an order of a
// customer without a limit. Nothing holds such an order, so a rule that
// compares with the credit left has to let it through too.
const orderCreditWithoutLimit = 1e12

// creditQuestion is an order, or a charge to the customer's account, as the
// company's own sales.credit_check rule is asked about it. Amounts are in the
// company's currency.
type creditQuestion struct {
	customer  *plugincaps.CustomerInfo
	companyID string
	amount    float64
	// owes is what the customer owes; ordered is what their confirmed orders
	// not invoiced yet come to.
	owes, ordered float64
	// withoutLimit is the credit a customer without a limit has.
	withoutLimit float64
	decimals     int
}

// askOwnCreditRule puts the question to a rule of the company's own and returns
// why it says no, "" when it says yes. ruled is false without such a rule, and
// when it cannot run: the customer's limit then decides.
func (s *DefaultService) askOwnCreditRule(ctx context.Context, q creditQuestion) (refusal string, ruled bool, err error) {
	if !ownRule(ctx, salesCreditCheckLogicKey) {
		return "", false, nil
	}
	overdue, err := s.customerOverdueDays(ctx, q.customer.CustomerID, q.companyID)
	if err != nil {
		return "", false, err
	}
	limit := math.Max(0, q.customer.CreditLimit)
	owed := math.Max(0, q.owes+q.ordered)
	left := limit - q.owes - q.ordered
	if limit == 0 {
		left += q.withoutLimit
	}
	r, ok := logicinvoke.ResolveOptional(ctx, salesCreditCheckLogicKey, map[string]any{
		"customer_id":      q.customer.CustomerID,
		"order_total":      q.amount,
		"credit_limit":     limit,
		"has_credit_limit": limit > 0,
		"open_balance":     owed,
		"available_credit": left,
		"risk_tier":        customerCreditRiskTier(q.customer.CustomerType, owed, limit),
		"overdue_days":     overdue,
	})
	if !ok || r.Error != "" || !r.Source.Own() {
		return "", false, nil
	}
	approved, answered := logicinvoke.BoolOutput(r.Output, "approved")
	if !answered {
		return "", false, nil
	}
	if approved {
		return "", true, nil
	}
	// The platform's table, which many rules start from, answers 0 for any order
	// past the limit, so 0 says nothing about what is left.
	remaining := math.Max(0, limit-q.owes-q.ordered)
	if said, _ := logicinvoke.FloatOutput(r.Output, "limit_remaining"); said > 0 && said < orderCreditWithoutLimit/2 {
		remaining = said
	}
	reason := cmp.Or(ruleWords(trimLogicString(r.Output["rejection_reason"])), "the company's credit rule does not allow it")
	return fmt.Sprintf("%s (%s)", reason, q.standing(remaining)), true, nil
}

// standing tells what the customer owes and what is left of their credit.
func (q creditQuestion) standing(remaining float64) string {
	facts := []string{fmt.Sprintf("%s owes %.*f", cmp.Or(q.customer.Name, "the customer"), q.decimals, q.owes)}
	if q.ordered > 0 {
		facts = append(facts, fmt.Sprintf("has %.*f on confirmed orders not invoiced yet", q.decimals, q.ordered))
	}
	left := fmt.Sprintf("has %.*f left", q.decimals, remaining)
	switch {
	case q.customer.CreditLimit > 0:
		left += fmt.Sprintf(" of a credit limit of %.*f", q.decimals, q.customer.CreditLimit)
	case remaining == 0:
		left = "has no credit limit"
	}
	return strings.Join(facts, ", ") + " and " + left
}

// customerOverdueDays is how many days the customer's longest unpaid sales
// invoice is past its due date, 0 when none is.
func (s *DefaultService) customerOverdueDays(ctx context.Context, customerID, companyID string) (int, error) {
	due, err := s.oldestUnpaidDue(ctx, customerID, companyID)
	if err != nil || due.IsZero() {
		return 0, err
	}
	loc := companyday.Location(ctx, s.Repo(), companyID)
	late := companyday.Date(s.deps.Now(ctx), loc).Sub(companyday.OfDocument(due, loc))
	return max(0, int(late.Hours()/24)), nil
}

// oldestUnpaidDue is when the customer's longest unpaid sales invoice was due,
// the zero time without one.
func (s *DefaultService) oldestUnpaidDue(ctx context.Context, customerID, companyID string) (time.Time, error) {
	var oldest time.Time
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		filter := map[string]any{
			"customer_id": customerID, "invoice_type": "sales", "balance_due": map[string]any{"$gt": 0},
			"__fields": []string{"id", "status", "due_at", "invoice_date", "created_at", "balance_due", "company_id"}, "__skip_total": true,
		}
		if companyID != "" {
			filter["company_id"] = companyID
		}
		rows, _, err := s.Repo().List(ctx, "Invoice", filter, pageSize, offset)
		if err != nil {
			return time.Time{}, err
		}
		for _, row := range rows {
			switch strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))) {
			case "draft", "cancelled", "canceled", "voided", "void", "paid":
				continue
			}
			// An invoice without a due date (an on-account till sale) is due
			// on its date, as the customer statement reads it.
			due := conv.ToTime(row["due_at"])
			if due.IsZero() {
				due = conv.ToTime(row["invoice_date"])
			}
			if due.IsZero() {
				due = conv.ToTime(row["created_at"])
			}
			if !due.IsZero() && (oldest.IsZero() || due.Before(oldest)) {
				oldest = due
			}
		}
		if len(rows) < int(pageSize) {
			return oldest, nil
		}
	}
}
