package service

import (
	"context"
	"strings"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) applyRmaTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "RMA request"
	transition.RequiredMessage = "RMA request is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeRmaRequestUpdate,
	})
}

// SubmitRmaRequest transitions a draft RMA request to submitted.
func (s *Service) SubmitRmaRequest(ctx context.Context, data map[string]any) error {
	if err := s.applyRmaTransition(ctx, "SubmitRmaRequest", data, entityplugin.LifecycleTransition{
		From:           []string{"draft"},
		To:             "submitted",
		TimestampField: "submitted_at",
		DefaultFrom:    "draft",
		AlreadyMessage: "RMA request is already submitted",
		FromMessage:    "only draft RMA requests can be submitted",
	}); err != nil {
		return err
	}
	items, err := s.requireRmaItems(ctx, data)
	if err != nil {
		return err
	}
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	outcome, err := s.evaluateRmaEligibilityWithItems(policyCtx, data, items, len(items))
	if err != nil {
		return err
	}
	if outcome.usedLogic {
		payload, _ := conv.JSONObject(data["raw_payload"])
		if payload == nil {
			payload = map[string]any{}
		}
		policyOut := map[string]any{"restocking_fee_pct": outcome.restockingFeePct, "auto_approve": outcome.autoApprove}
		if outcome.resolution != "" {
			policyOut["resolution"] = outcome.resolution
		}
		if outcome.reason != "" {
			policyOut["reason"] = outcome.reason
		}
		payload["eligibility_policy"] = policyOut
		data["raw_payload"] = payload
	}
	if outcome.usedLogic && outcome.autoApprove {
		data["status"] = "approved"
		data["approved_at"] = s.deps.Now(ctx)
		data["approved_by_id"] = "policy:" + rmaEligibilityPolicyLogicKey
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
		data["raw_payload"] = raw
	}
	return nil
}

// ApproveRmaRequest transitions a submitted RMA request to approved and
// records who approved it.
func (s *Service) ApproveRmaRequest(ctx context.Context, data map[string]any) error {
	if err := s.refuseOwnRmaDecision(ctx, data, "approve"); err != nil {
		return err
	}
	if err := s.applyRmaTransition(ctx, "ApproveRmaRequest", data, entityplugin.LifecycleTransition{
		From:           []string{"submitted"},
		To:             "approved",
		TimestampField: "approved_at",
		AlreadyMessage: "RMA request is already approved",
		FromMessage:    "only submitted RMA requests can be approved",
	}); err != nil {
		return err
	}
	if _, err := s.requireRmaItems(ctx, data); err != nil {
		return err
	}
	if userID := strings.TrimSpace(tenant.FromContext(ctx).UserID); userID != "" {
		data["approved_by_id"] = userID
	}
	return nil
}

func (s *Service) requireRmaItems(ctx context.Context, data map[string]any) ([]map[string]any, error) {
	items, err := s.deps.CRUD.ListData(ctx, rmatypes.EntityRmaItem, map[string]any{
		"rma_request_id": conv.AsString(data["id"]), "__skip_total": true,
	}, 500, 0)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, apperr.Validation("add at least one item to the RMA request")
	}
	return items, nil
}

// RejectRmaRequest transitions a submitted RMA request to rejected; the
// requester is told why.
func (s *Service) RejectRmaRequest(ctx context.Context, data map[string]any, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return apperr.Validation("give the reason the RMA request is rejected")
	}
	if err := s.refuseOwnRmaDecision(ctx, data, "reject"); err != nil {
		return err
	}
	if data != nil {
		data["rejection_reason"] = reason
	}
	return s.applyRmaTransition(ctx, "RejectRmaRequest", data, entityplugin.LifecycleTransition{
		From:           []string{"submitted"},
		To:             "rejected",
		TimestampField: "rejected_at",
		AlreadyMessage: "RMA request is already rejected",
		FromMessage:    "only submitted RMA requests can be rejected",
	})
}
