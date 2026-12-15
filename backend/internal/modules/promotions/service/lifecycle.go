package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/promotions/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// Promotion lifecycle: draft → active (launch); active ↔ paused (pause /
// resume); active|paused → expired (expire); draft|active|paused → cancelled
// (cancel). Expired and cancelled are final. Entering active re-validates the
// whole record so an incomplete promotion can never apply to a sale.
var promotionTransitions = map[string]entityplugin.LifecycleTransition{
	"LaunchPromotion": {
		From: []string{types.StatusDraft}, To: types.StatusActive,
		FromMessage: "only draft promotions can be launched",
	},
	"PausePromotion": {
		From: []string{types.StatusActive}, To: types.StatusPaused,
		FromMessage: "only active promotions can be paused",
	},
	"ResumePromotion": {
		From: []string{types.StatusPaused}, To: types.StatusActive,
		FromMessage: "only paused promotions can be resumed",
	},
	"ExpirePromotion": {
		From: []string{types.StatusActive, types.StatusPaused}, To: types.StatusExpired,
		FromMessage: "only active or paused promotions can be expired",
	},
	"CancelPromotion": {
		From: []string{types.StatusDraft, types.StatusActive, types.StatusPaused}, To: types.StatusCancelled,
		FromMessage: "only draft, active or paused promotions can be cancelled",
	},
}

func (s *Service) applyPromotionTransition(ctx context.Context, name string, data map[string]any) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+name)
	defer span.End()
	transition := promotionTransitions[name]
	transition.EntityLabel = "promotion"
	transition.RequiredMessage = "promotion is required"
	action := entityplugin.LifecycleAction{Transition: transition}
	if transition.To == types.StatusActive {
		action.Normalize = normalizeCompletePromotion
	}
	return entityplugin.ApplyLifecycleAction(ctx, data, action)
}

// LaunchPromotion transitions a draft promotion to active.
func (s *Service) LaunchPromotion(ctx context.Context, data map[string]any) error {
	return s.applyPromotionTransition(ctx, "LaunchPromotion", data)
}

// PausePromotion transitions an active promotion to paused.
func (s *Service) PausePromotion(ctx context.Context, data map[string]any) error {
	return s.applyPromotionTransition(ctx, "PausePromotion", data)
}

// ResumePromotion transitions a paused promotion back to active.
func (s *Service) ResumePromotion(ctx context.Context, data map[string]any) error {
	return s.applyPromotionTransition(ctx, "ResumePromotion", data)
}

// ExpirePromotion ends an active or paused promotion.
func (s *Service) ExpirePromotion(ctx context.Context, data map[string]any) error {
	return s.applyPromotionTransition(ctx, "ExpirePromotion", data)
}

// CancelPromotion withdraws a promotion that has not expired.
func (s *Service) CancelPromotion(ctx context.Context, data map[string]any) error {
	return s.applyPromotionTransition(ctx, "CancelPromotion", data)
}
