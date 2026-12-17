package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const purchasingPOPolicyLogicKey = "purchasing.po_policy"

type poPolicyResult struct {
	autoApprove bool
	requiresRFQ bool
	usedLogic   bool
}

// evaluatePurchaseOrderPolicy evaluates purchasing.po_policy when a purchase
// order is submitted for approval.
func evaluatePurchaseOrderPolicy(ctx context.Context, data map[string]any, lineCount int) (poPolicyResult, error) {
	scope := tenant.FromContext(ctx)
	total := conv.ToFloat64(data["total_amount"])
	if total == 0 {
		total = conv.ToFloat64(data["total"])
	}
	vendorID := strings.TrimSpace(conv.AsString(data["vendor_id"]))
	if vendorID == "" {
		vendorID = strings.TrimSpace(conv.AsString(data["supplier_id"]))
	}
	r, ok := logicinvoke.ResolveOptional(ctx, purchasingPOPolicyLogicKey, map[string]any{
		"total_amount":   total,
		"line_count":     float64(lineCount),
		"vendor_id":      vendorID,
		"requester_role": strings.TrimSpace(scope.Role),
		"currency":       strings.TrimSpace(conv.AsString(data["currency"])),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return poPolicyResult{}, nil
	}
	out := poPolicyResult{usedLogic: true}
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		if reason == "" {
			return out, apperr.Validation("purchase order is not allowed by company purchasing policy")
		}
		return out, apperr.Validation(fmt.Sprintf("purchase order is not allowed by company purchasing policy (%s)", strings.ReplaceAll(reason, "_", " ")))
	}
	if rfq, found := logicinvoke.BoolOutput(r.Output, "requires_rfq"); found {
		out.requiresRFQ = rfq
	}
	if auto, found := logicinvoke.BoolOutput(r.Output, "auto_approve"); found {
		out.autoApprove = auto
	}
	return out, nil
}
