package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *Service) applyContractTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "contract"
	transition.RequiredMessage = "contract is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeB2bContractUpdate,
	})
}

// ActivateContract transitions a draft contract to active, unless another
// active contract of the customer covers any of its days.
func (s *Service) ActivateContract(ctx context.Context, data map[string]any) error {
	if err := s.applyContractTransition(ctx, "ActivateContract", data, entityplugin.LifecycleTransition{
		From:           []string{"draft"},
		To:             "active",
		TimestampField: "activated_at",
		DefaultFrom:    "draft",
		AlreadyMessage: "contract is already active",
		FromMessage:    "only a draft contract can be activated",
	}); err != nil {
		return err
	}
	return s.refuseOverlappingActiveContract(ctx, data)
}

// TerminateContract transitions an active contract to terminated.
func (s *Service) TerminateContract(ctx context.Context, data map[string]any, reason string) error {
	if data != nil {
		if reason = strings.TrimSpace(reason); reason == "" {
			return apperr.Validation("a reason is required to terminate a contract")
		}
		data["termination_reason"] = reason
	}
	return s.applyContractTransition(ctx, "TerminateContract", data, entityplugin.LifecycleTransition{
		From:           []string{"active"},
		To:             "terminated",
		TimestampField: "terminated_at",
		AlreadyMessage: "contract is already terminated",
		FromMessage:    "only active contracts can be terminated",
	})
}
