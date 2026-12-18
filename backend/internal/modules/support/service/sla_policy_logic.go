package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const supportSLAPolicyLogicKey = "support.sla_policy"

// applySupportSLAPolicy evaluates support.sla_policy using defaults only; callers
// with Service dependencies should call Service.applySLAPolicy so linked
// customer tiers can be resolved as well.
func applySupportSLAPolicy(ctx context.Context, data map[string]any) {
	(&Service{}).applySLAPolicy(ctx, data)
}

func (s *Service) resolveCustomerTier(ctx context.Context, data map[string]any) string {
	if tier := strings.ToLower(strings.TrimSpace(conv.AsString(data["customer_tier"]))); tier != "" {
		return tier
	}
	customerID := strings.TrimSpace(conv.AsString(data["customer_id"]))
	if customerID == "" || s == nil || s.deps.CRUD == nil {
		return ""
	}
	cust, err := s.deps.CRUD.Get(ctx, "Customer", customerID)
	if err != nil || cust == nil {
		return ""
	}
	for _, field := range []string{"customer_tier", "loyalty_tier", "tier"} {
		if tier := strings.ToLower(strings.TrimSpace(conv.AsString(cust[field]))); tier != "" {
			return tier
		}
	}
	return ""
}

// applySLAPolicy evaluates support.sla_policy on an open/pending support case,
// attaching computed SLA targets and recording decision provenance in raw_payload.
func (s *Service) applySLAPolicy(ctx context.Context, data map[string]any) {
	if data == nil {
		return
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"])))
	if status == "resolved" || status == "closed" {
		return
	}
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	priority := strings.ToLower(strings.TrimSpace(conv.AsString(data["priority"])))
	if priority == "" {
		priority = "normal"
	}
	r, ok := logicinvoke.ResolveOptional(policyCtx, supportSLAPolicyLogicKey, map[string]any{
		"priority":      priority,
		"category":      strings.ToLower(strings.TrimSpace(conv.AsString(data["category"]))),
		"customer_tier": s.resolveCustomerTier(ctx, data),
		"channel":       strings.ToLower(strings.TrimSpace(conv.AsString(data["channel"]))),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return
	}
	opened := conv.ToTime(data["opened_at"])
	if opened.IsZero() {
		opened = conv.ToTime(data["created_at"])
	}
	if opened.IsZero() {
		opened = time.Now().UTC()
	}
	payload, _ := conv.JSONObject(data["raw_payload"])
	if payload == nil {
		payload = map[string]any{}
	}
	sla, _ := conv.JSONObject(payload["sla_policy"])
	if sla == nil {
		sla = map[string]any{}
	}
	if firstResp, found := logicinvoke.FloatOutput(r.Output, "first_response_hours"); found && firstResp > 0 {
		sla["first_response_hours"] = firstResp
		sla["first_response_due_at"] = opened.UTC().Add(time.Duration(firstResp * float64(time.Hour))).Format(time.RFC3339)
	}
	if resHours, found := logicinvoke.FloatOutput(r.Output, "resolution_hours"); found && resHours > 0 {
		sla["resolution_hours"] = resHours
		sla["resolution_due_at"] = opened.UTC().Add(time.Duration(resHours * float64(time.Hour))).Format(time.RFC3339)
	}
	if escRole, found := logicinvoke.StringOutput(r.Output, "escalation_role"); found {
		sla["escalation_role"] = escRole
	}
	if len(sla) > 0 {
		payload["sla_policy"] = sla
		data["raw_payload"] = payload
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
		data["raw_payload"] = raw
	}
}
