package service

import (
	"context"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const financePaymentAllocationLogicKey = "finance.payment_allocation"

// The orders finance.payment_allocation can settle a party's open items in.
const (
	allocOldestDueFirst = "oldest_due_first"
	allocNewestFirst    = "newest_first"
	allocLargestFirst   = "largest_first"
	allocSmallestFirst  = "smallest_first"
)

// What is put against the open items, as finance.payment_allocation is told.
const (
	allocSourcePayment    = "payment"
	allocSourceCreditNote = "credit_note"
	allocSourceReturn     = "return"
)

// allocationPlan is how a posted payment or credit is applied to the party's
// open invoices or bills: the order they are settled in and whether it may
// part-pay an item it cannot settle in full (else that item is skipped and the
// money stays unapplied, a credit on the account).
type allocationPlan struct {
	strategy     string
	allowPartial bool
}

// defaultAllocationPlan is what the product does when nobody published a
// rule: oldest due first, part-paying the last item the money reaches.
var defaultAllocationPlan = allocationPlan{strategy: allocOldestDueFirst, allowPartial: true}

// allocationSource is the payment or credit the rule is asked about.
type allocationSource struct {
	kind      string
	partyType string
	amount    float64
	currency  string
	method    string
}

// paymentAllocationPlan asks the company's finance.payment_allocation rule
// how to apply a payment or credit to the party's open items. The decision is
// recorded on the collector of ctx (logicinvoke.WithDecisions) like any other
// rule's; an unpublished or failing rule leaves the default plan.
func paymentAllocationPlan(ctx context.Context, from allocationSource, open []map[string]any) allocationPlan {
	openTotal := 0.0
	for _, inv := range open {
		openTotal += conv.ToFloat64(inv["balance_due"])
	}
	r, ok := logicinvoke.ResolveOptional(ctx, financePaymentAllocationLogicKey, map[string]any{
		"source":         from.kind,
		"party_type":     from.partyType,
		"payment_amount": from.amount,
		"currency":       from.currency,
		"payment_method": from.method,
		"open_items":     len(open),
		"open_total":     openTotal,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return defaultAllocationPlan
	}
	return allocationPlanFromOutput(r.Output)
}

// creditAllocationPlan is paymentAllocationPlan for a credit note or a return,
// which only a rule of the company's own decides on.
func creditAllocationPlan(ctx context.Context, from allocationSource, open []map[string]any) allocationPlan {
	if len(open) == 0 || !ownRule(ctx, financePaymentAllocationLogicKey) {
		return defaultAllocationPlan
	}
	return paymentAllocationPlan(ctx, from, open)
}

// allocationPlanFromOutput reads a plan from what the rule answered; an
// unknown strategy keeps the default order.
func allocationPlanFromOutput(out map[string]any) allocationPlan {
	plan := defaultAllocationPlan
	switch s := strings.ToLower(strings.TrimSpace(crud.Stringify(out["strategy"]))); s {
	case allocOldestDueFirst, allocNewestFirst, allocLargestFirst, allocSmallestFirst:
		plan.strategy = s
	}
	if b, ok := out["allow_partial"].(bool); ok {
		plan.allowPartial = b
	}
	return plan
}

// skips reports whether the plan leaves an item with due open because what
// is left of the payment or credit cannot settle it in full.
func (p allocationPlan) skips(due, remaining float64) bool {
	return !p.allowPartial && due > remaining
}

// sortOpenItems orders open invoices the way the plan settles them. Every
// order starts from oldest due first (sortByDue), so ties keep that order.
func sortOpenItems(rows []map[string]any, strategy string) {
	sortByDue(rows)
	switch strategy {
	case allocNewestFirst:
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
	case allocLargestFirst:
		sort.SliceStable(rows, func(i, j int) bool {
			return conv.ToFloat64(rows[i]["balance_due"]) > conv.ToFloat64(rows[j]["balance_due"])
		})
	case allocSmallestFirst:
		sort.SliceStable(rows, func(i, j int) bool {
			return conv.ToFloat64(rows[i]["balance_due"]) < conv.ToFloat64(rows[j]["balance_due"])
		})
	}
}

// storePaymentDecisions records on the payment the rules that decided how
// it was applied (raw_payload.logic_applied); nothing when none did.
func (s *DefaultService) storePaymentDecisions(ctx context.Context, payment map[string]any, decisions *logicinvoke.Decisions) error {
	raw, ok := logicinvoke.PayloadWithDecisions(payment["raw_payload"], decisions.List())
	if !ok {
		return nil
	}
	_, err := s.payments.Repo().Update(ctx, "Payment", crud.Stringify(payment["id"]), map[string]any{"raw_payload": raw})
	return err
}
