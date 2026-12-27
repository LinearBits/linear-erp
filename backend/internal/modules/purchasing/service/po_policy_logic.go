package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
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
// totalAmount is its total in the company's currency, contractShortfall what
// contractShortfall says of it.
func evaluatePurchaseOrderPolicy(ctx context.Context, data map[string]any, totalAmount, contractShortfall float64, lineCount int) poPolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, purchasingPOPolicyLogicKey, map[string]any{
		"total_amount":       totalAmount,
		"order_total":        conv.ToFloat64(data["total"]),
		"contract_shortfall": contractShortfall,
		"line_count":         float64(lineCount),
		"vendor_id":          strings.TrimSpace(conv.AsString(data["supplier_id"])),
		"requester_role":     strings.TrimSpace(tenant.FromContext(ctx).Role),
		"currency":           strings.TrimSpace(conv.AsString(data["currency"])),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return poPolicyResult{}
	}
	out := poPolicyResult{usedLogic: true, own: r.Source.Own()}
	reason, _ := logicinvoke.StringOutput(r.Output, "reason")
	out.reason = strings.TrimSpace(reason)
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		out.refused = logicinvoke.Refused(ctx, purchasingPOPolicyLogicKey,
			apperr.Validation("purchase order is not allowed by company purchasing policy"+out.because()))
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
	short, err := s.contractShortfall(ctx, data)
	if err != nil {
		return poPolicyResult{}, err
	}
	policy := evaluatePurchaseOrderPolicy(ctx, data, total, short, lineCount)
	if !policy.own || !policy.requiresRFQ {
		return policy, nil
	}
	rfqID, err := awardedRFQOfOrder(ctx, s.deps.CRUD, data)
	if err != nil {
		return policy, err
	}
	if policy.requiresRFQ = false; rfqID == "" {
		policy.refused = logicinvoke.Refused(ctx, purchasingPOPolicyLogicKey, apperr.Validation(
			"Your company's purchasing policy asks for quotations before this order"+policy.because()+
				". Create a request for quotation and award it: that makes the order."))
	}
	return policy, nil
}

// contractShortfall is how far the goods of an order, before tax, are below
// the smallest order its supplier's contracts running today allow: 0 when they
// are not. A contract in another currency is not compared.
func (s *DomainService) contractShortfall(ctx context.Context, order map[string]any) (float64, error) {
	supplierID := strings.TrimSpace(conv.AsString(order["supplier_id"]))
	if supplierID == "" {
		return 0, nil
	}
	contracts, _, err := s.deps.CRUD.List(ctx, "VendorContract", map[string]any{"vendor_id": supplierID, "status": "active"}, 100, 0)
	if err != nil || len(contracts) == 0 {
		return 0, err
	}
	today := companyday.Today(ctx, s.deps.CRUD, conv.AsString(order["company_id"]), s.deps.Now(ctx))
	minimum := 0.0
	for _, contract := range contracts {
		currency := strings.TrimSpace(conv.AsString(contract["currency"]))
		other := currency != "" && !strings.EqualFold(currency, strings.TrimSpace(conv.AsString(order["currency"])))
		if other || companyday.Date(conv.ToTime(contract["start_date"]), time.UTC).After(today) || companyday.Over(contract["end_date"], today) {
			continue
		}
		minimum = max(minimum, conv.ToFloat64(contract["minimum_order_amount"]))
	}
	return money.Round(max(minimum-conv.ToFloat64(order["subtotal"]), 0), money.MaxDecimals), nil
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
