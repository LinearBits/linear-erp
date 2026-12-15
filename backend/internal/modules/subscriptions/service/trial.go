package service

import (
	"context"
	"strings"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// maxTrialDays bounds a plan's trial so a typo cannot push the first bill
// years out.
const maxTrialDays = 366

// planTrialDays is the free trial of the subscription's plan (0 without a
// plan, or for a plan with none).
func (s *Service) planTrialDays(ctx context.Context, data map[string]any) (int, error) {
	planID := strings.TrimSpace(conv.AsString(data["plan_id"]))
	if planID == "" || s.deps.CRUD == nil {
		return 0, nil
	}
	plan, err := s.deps.CRUD.Get(ctx, subscriptionstypes.EntitySubscriptionPlan, planID)
	if apperr.IsNotFound(err) || (err == nil && plan == nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	days := int(conv.ToFloat64(plan["trial_days"]))
	return max(0, min(days, maxTrialDays)), nil
}
