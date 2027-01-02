package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/supportsla"
)

// OpenedAtBeforeCreate is the ticket BeforeCreate hook that keeps opened_at
// no later than now and applies the company's support.sla_policy rule.
func OpenedAtBeforeCreate(ctx context.Context, data map[string]any) error {
	return (&Service{}).OpenedAtBeforeCreate(ctx, data)
}

// OpenedAtBeforeCreate resolves SLA policy with linked Customer tier lookup.
func (s *Service) OpenedAtBeforeCreate(ctx context.Context, data map[string]any) error {
	supportsla.ClampOpenedAt(data)
	s.applySLAPolicy(ctx, data)
	return nil
}

// OpenedAtBeforeUpdate is the ticket BeforeUpdate hook (on the merged
// document) that keeps opened_at no later than created_at and refreshes SLA
// targets while open or pending.
func OpenedAtBeforeUpdate(ctx context.Context, id string, data map[string]any) error {
	return (&Service{}).OpenedAtBeforeUpdate(ctx, id, data)
}

// OpenedAtBeforeUpdate keeps opened_at clamped and refreshes active SLA targets
// only when the company's own rule applies (or the ticket already runs under one).
func (s *Service) OpenedAtBeforeUpdate(ctx context.Context, _ string, data map[string]any) error {
	supportsla.ClampOpenedAt(data)
	s.applySLAPolicyIfOwn(ctx, data, !underOwnRule(data))
	return nil
}
