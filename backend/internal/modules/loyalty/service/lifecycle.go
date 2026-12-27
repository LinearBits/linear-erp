package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const rewardReferenceType = "LOYALTY_REWARD"

// RedeemReward runs with the reward locked in the transaction that records redemption.
func (s *DomainService) RedeemReward(ctx context.Context, data map[string]any, customerID string, points types.Service) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DomainService.RedeemReward")
	defer span.End()
	now := s.deps.Now(ctx)
	if raw := data["expires_at"]; raw != nil {
		expiresAt := conv.ToTime(raw)
		if expiresAt.IsZero() {
			return apperr.Validation("reward expiry is invalid")
		}
		if !now.Before(expiresAt) {
			return apperr.Validation("expired rewards cannot be redeemed")
		}
	}
	if err := entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: entityplugin.LifecycleTransition{
			EntityLabel:     "reward",
			From:            []string{"available"},
			To:              "redeemed",
			TimestampField:  "redeemed_at",
			DefaultFrom:     "available",
			RequiredMessage: "loyalty reward is required",
			FromMessage:     "only available rewards can be redeemed",
		},
		Normalize: NormalizeLoyaltyRewardUpdate,
	}); err != nil {
		observability.RecordSpanError(span, err)
		return err
	}
	if cost := conv.ToFloat64(data["points_cost"]); cost > 0 {
		customerID = strings.TrimSpace(customerID)
		if customerID == "" {
			return apperr.Validation(fmt.Sprintf("this reward costs %s points; choose the customer who pays with them", strconv.FormatFloat(cost, 'f', -1, 64))).
				WithDetails(map[string]any{"field": "customer_id"})
		}
		auth := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
		if err := auth.CheckPermission(ctx, "loyalty", plugincaps.ActionEdit); err != nil {
			return err
		}
		return points.RedeemPoints(ctx, tenant.FromContext(ctx).TenantID, customerID, cost, rewardReferenceType, conv.AsString(data["id"]))
	}
	return nil
}
