package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const commissionsClawbackPolicyLogicKey = "commissions.clawback_policy"

// What a commission is taken back for.
const (
	clawbackCauseReturn           = "return"
	clawbackCauseCreditNote       = "credit_note"
	clawbackCauseSaleVoided       = "sale_voided"
	clawbackCauseInvoiceCancelled = "invoice_cancelled"
	clawbackCauseInvoiceUnpaid    = "invoice_unpaid"
)

// clawbackCase is one commission about to be taken back, as the clawback rule
// is asked about it.
type clawbackCase struct {
	cause  string
	reason string
	days   int     // from the sale or invoice to what undid it
	paid   bool    // the employee has it, or a payslip is paying it
	amount float64 // the commission to take back
	value  float64 // the goods that came back: before tax, without gift cards
}

type clawbackPolicyResult struct {
	allowed   bool
	pct       float64
	reason    string
	usedLogic bool
	// own reports a rule of the company's or the workspace's own.
	own     bool
	decided []logicinvoke.Decision
}

// share is the percent of the commission to take back.
func (p clawbackPolicyResult) share() float64 {
	if !p.allowed {
		return 0
	}
	return p.pct
}

// because is what happened, with the reason the company's own rule gives for
// how it decided.
func (p clawbackPolicyResult) because(event string) string {
	if !p.own || p.reason == "" {
		return event
	}
	return event + " (" + p.reason + ")"
}

// sign writes on the entry that takes commission back what the company's own
// rule said about it.
func (p clawbackPolicyResult) sign(entry map[string]any) {
	entry["adjustment_reason"] = p.because(conv.AsString(entry["adjustment_reason"]))
	if raw, ok := logicinvoke.PayloadWithDecisions(entry["raw_payload"], p.decided); ok {
		entry["raw_payload"] = raw
	}
}

func evaluateCommissionClawbackPolicy(ctx context.Context, c clawbackCase) clawbackPolicyResult {
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	r, ok := logicinvoke.ResolveOptional(ctx, commissionsClawbackPolicyLogicKey, map[string]any{
		"cause":           c.cause,
		"days_since_sale": float64(max(c.days, 0)),
		"already_paid":    c.paid,
		"return_reason":   canonicalReason(c.reason),
		"return_amount":   max(c.amount, 0),
		"returned_value":  max(c.value, 0),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return clawbackPolicyResult{allowed: true, pct: 100}
	}
	out := clawbackPolicyResult{allowed: true, pct: 100, usedLogic: true, own: r.Source.Own(), decided: decisions.List()}
	if v, found := logicinvoke.BoolOutput(r.Output, "clawback_allowed"); found {
		out.allowed = v
	}
	if pct, found := logicinvoke.FloatOutput(r.Output, "clawback_pct"); found && pct >= 0 && pct <= 100 {
		out.pct = pct
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = strings.TrimSpace(reason)
	}
	return out
}

// keepCommission writes on a commission entry that the company's own clawback
// rule let it stand after event, and why: no other entry says so.
func (s *Service) keepCommission(ctx context.Context, row map[string]any, event string, policy clawbackPolicyResult) error {
	note := "not taken back: " + policy.because(event)
	if !policy.own || conv.AsString(row["adjustment_reason"]) == note {
		return nil
	}
	patch := map[string]any{"adjustment_reason": note}
	if raw, ok := logicinvoke.PayloadWithDecisions(row["raw_payload"], policy.decided); ok {
		patch["raw_payload"] = raw
	}
	id, before := strings.TrimSpace(conv.AsString(row["id"])), maps.Clone(row)
	kept, err := s.deps.CRUD.Update(ctx, entityCommissionEntry, id, patch)
	if err != nil {
		return err
	}
	if kept == nil {
		kept = patch
	}
	maps.Copy(row, patch)
	return crud.PublishUpdated(ctx, entityCommissionEntry, id, before, kept)
}

// canonicalReason is a reason as the clawback rule reads it: in lower case,
// and with the one code the return policy also has for a customer who changed
// their mind.
func canonicalReason(raw string) string {
	reason := strings.ToLower(strings.TrimSpace(raw))
	switch strings.NewReplacer(" ", "_", "-", "_").Replace(reason) {
	case "changed_mind", "changed_my_mind", "customer_changed_mind", "change_of_mind":
		return "change_of_mind"
	}
	return reason
}

// returnReason is why goods came back, as recorded on the return or, when it
// has none, the one reason all its lines give.
func returnReason(ret map[string]any) string {
	payload, _ := conv.JSONObject(ret["raw_payload"])
	if reason := strings.TrimSpace(conv.AsString(payload["reason"])); reason != "" {
		return reason
	}
	shared := ""
	for _, raw := range conv.ExtractItems(ret["items"]) {
		line, _ := raw.(map[string]any)
		reason := strings.TrimSpace(conv.AsString(line["reason"]))
		if reason == "" || shared != "" && !strings.EqualFold(reason, shared) {
			return ""
		}
		shared = reason
	}
	return shared
}

func clawbackReturnContext(ctx context.Context, crudPort plugincaps.CRUDPort, saleID string, ret map[string]any, fallbackReason string, now time.Time) (int, string, error) {
	reason := returnReason(ret)
	if reason == "" {
		reason = strings.TrimSpace(crud.Stringify(ret["reason"]))
	}
	if reason == "" {
		reason = fallbackReason
	}
	daysSinceSale := 0
	sale, saleErr := crudPort.Get(ctx, "Sale", saleID)
	if saleErr != nil && !apperr.IsNotFound(saleErr) {
		return 0, "", fmt.Errorf("read the sale of a return: %w", saleErr)
	}
	if saleErr == nil && sale != nil {
		daysSinceSale = daysBetween(
			firstNonZeroTime(sale["sale_date"], sale["created_at"]),
			firstNonZeroTime(ret["completed_at"], ret["return_date"], ret["created_at"], now),
		)
	}
	return daysSinceSale, reason, nil
}

// daysBetween counts whole days, 0 when either end is unknown or they are the
// wrong way round.
func daysBetween(from, to time.Time) int {
	if from.IsZero() || !to.After(from) {
		return 0
	}
	return int(to.Sub(from).Hours() / 24)
}

func firstNonZeroTime(values ...any) time.Time {
	for _, v := range values {
		if t := conv.ToTime(v); !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}
