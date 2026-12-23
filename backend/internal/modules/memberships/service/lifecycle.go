package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *Service) applyMembershipTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "membership"
	transition.RequiredMessage = "member is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeMemberUpdate,
	})
}

// ActivateMembership transitions a pending, inactive or suspended member to
// active. A member is created active and only suspendMembership moves it, so
// without "suspended" here a suspension could never be lifted. One that ended,
// or was never paid for, is renewed instead: switched on by hand it would give
// the benefits for free until the next nightly check ended it again.
func (s *Service) ActivateMembership(ctx context.Context, data map[string]any) error {
	if data != nil && statusOf(data) != "active" {
		if err := s.unpaid(ctx, data); err != nil {
			return err
		}
	}
	return s.applyMembershipTransition(ctx, "ActivateMembership", data, entityplugin.LifecycleTransition{
		From:        []string{"pending", "inactive", "suspended"},
		To:          "active",
		DefaultFrom: "pending",
		FromMessage: "membership can only be activated from pending, inactive or suspended status",
	})
}

// SuspendMembership transitions an active member to suspended.
func (s *Service) SuspendMembership(ctx context.Context, data map[string]any, reason string) error {
	reason = strings.TrimSpace(reason)
	if data != nil {
		if reason == "" {
			return apperr.Validation("a reason is required to suspend a membership")
		}
		data["suspension_reason"] = reason
	}
	return s.applyMembershipTransition(ctx, "SuspendMembership", data, entityplugin.LifecycleTransition{
		From:        []string{"active"},
		To:          "suspended",
		FromMessage: "only active memberships can be suspended",
	})
}
