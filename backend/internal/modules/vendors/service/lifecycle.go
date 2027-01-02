package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *Service) applyVendorTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	if conv.ToBool(data["archived"]) {
		verb := "suspended"
		if transition.To == "active" {
			verb = "activated"
		}
		return apperr.Validation("an archived vendor cannot be " + verb + "; restore it first")
	}
	transition.EntityLabel = "vendor"
	transition.RequiredMessage = "vendor is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeVendorUpdate,
	})
}

// ActivateVendor makes a draft, pending, inactive or suspended vendor active
// (purchase orders can only be submitted to active vendors).
func (s *Service) ActivateVendor(ctx context.Context, data map[string]any) error {
	return s.applyVendorTransition(ctx, "ActivateVendor", data, entityplugin.LifecycleTransition{
		From:           []string{"inactive", "pending", "draft", "suspended"},
		To:             "active",
		AlreadyMessage: "vendor is already active",
		FromMessage:    "an archived vendor cannot be activated",
	})
}

// SuspendVendor transitions an active vendor to suspended.
func (s *Service) SuspendVendor(ctx context.Context, data map[string]any) error {
	return s.applyVendorTransition(ctx, "SuspendVendor", data, entityplugin.LifecycleTransition{
		From:        []string{"active"},
		To:          "suspended",
		FromMessage: "only active vendors can be suspended",
	})
}
