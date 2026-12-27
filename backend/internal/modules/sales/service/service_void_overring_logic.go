package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

func validateVoidOverringPolicy(ctx context.Context, saleTotal float64, managerApproved bool) error {
	policy := EvaluatePOSOverringPolicy(ctx, saleTotal, "", "void")
	if !policy.RequiresManagerPin || managerApproved {
		return nil
	}
	msg := policy.RejectionReason
	if msg == "" {
		msg = "Manager approval required to void this sale"
	}
	return logicinvoke.Refused(ctx, posOverringPolicyLogicKey, apperr.Forbidden(msg).WithDetails(map[string]any{
		"reason": "approval_required", "approval_action": approval.ActionVoidSale,
	}))
}
