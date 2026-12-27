package service

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const purchasingPOPolicyLogicKey = "purchasing.po_policy"

type poPolicyResult struct {
	usedLogic bool
	// own is set for a rule the company wrote itself. Only such a rule is
	// followed where the platform's rule never had a say.
	own         bool
	autoApprove bool
	// requiresRFQ is left set only by the platform's rule, which recommends
	// quotations and holds nothing back.
	requiresRFQ bool
	reason      string
	refused     error
}

// evaluatePurchaseOrderPolicy puts an order to purchasing.po_policy.
// totalAmount is its total in the company's currency.
func evaluatePurchaseOrderPolicy(ctx context.Context, data map[string]any, totalAmount float64, lineCount int) poPolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, purchasingPOPolicyLogicKey, map[string]any{
		"total_amount":   totalAmount,
		"order_total":    conv.ToFloat64(data["total"]),
		"line_count":     float64(lineCount),
		"vendor_id":      strings.TrimSpace(conv.AsString(data["supplier_id"])),
		"requester_role": strings.TrimSpace(tenant.FromContext(ctx).Role),
		"currency":       strings.TrimSpace(conv.AsString(data["currency"])),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return poPolicyResult{}
	}
	out := poPolicyResult{usedLogic: true, own: r.Source.Own()}
	reason, _ := logicinvoke.StringOutput(r.Output, "reason")
	out.reason = strings.TrimSpace(reason)
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		out.refused = apperr.Validation("purchase order is not allowed by company purchasing policy" + out.because())
		return out
	}
	if rfq, found := logicinvoke.BoolOutput(r.Output, "requires_rfq"); found {
		out.requiresRFQ = rfq
	}
	if auto, found := logicinvoke.BoolOutput(r.Output, "auto_approve"); found {
		out.autoApprove = auto
	}
	return out
}

// because is the rule's reason as it follows a sentence.
func (p poPolicyResult) because() string {
	if p.reason == "" {
		return ""
	}
	return fmt.Sprintf(" (%s)", strings.ReplaceAll(p.reason, "_", " "))
}

// askPolicy puts the order to the purchasing policy, and holds back an order
// for which the company's own rule wants quotations when no request for
// quotation made it.
func (s *DomainService) askPolicy(ctx context.Context, data map[string]any, lineCount int) (poPolicyResult, error) {
	total := conv.ToFloat64(data["total"])
	if s.financePost != nil {
		var err error
		if total, err = s.approvalAmount(ctx, data); err != nil {
			return poPolicyResult{}, err
		}
	}
	policy := evaluatePurchaseOrderPolicy(ctx, data, total, lineCount)
	if !policy.own || !policy.requiresRFQ {
		return policy, nil
	}
	rfqID, err := awardedRFQOfOrder(ctx, s.deps.CRUD, data)
	if err != nil {
		return policy, err
	}
	if policy.requiresRFQ = false; rfqID == "" {
		policy.refused = apperr.Validation("Your company's purchasing policy asks for quotations before this order" + policy.because() +
			". Create a request for quotation and award it: that makes the order.")
	}
	return policy, nil
}

const purchasingPolicyField = "po_policy"

// withPolicyNote is an order's payload with what the purchasing policy said of
// it, false when there is nothing to write.
func withPolicyNote(raw any, policy poPolicyResult) (map[string]any, bool) {
	note := map[string]any{}
	if policy.requiresRFQ {
		note["requires_rfq"] = true
	}
	if policy.reason != "" && (policy.own || policy.requiresRFQ) {
		note["reason"] = policy.reason
	}
	payload, _ := conv.JSONObject(raw)
	if _, said := payload[purchasingPolicyField]; len(note) == 0 && (!policy.own || !said) {
		return nil, false
	}
	out := map[string]any{}
	maps.Copy(out, payload)
	delete(out, purchasingPolicyField)
	if len(note) > 0 {
		out[purchasingPolicyField] = note
	}
	return out, true
}

// policyRemark is the reason the company's own rule gave for what became of an
// order it was just asked about, as it follows the sentence that says so.
func policyRemark(po map[string]any) string {
	payload, _ := conv.JSONObject(po["raw_payload"])
	note, _ := conv.JSONObject(payload[purchasingPolicyField])
	if conv.ToBool(note["requires_rfq"]) {
		return ""
	}
	return poPolicyResult{reason: conv.AsString(note["reason"])}.because()
}
