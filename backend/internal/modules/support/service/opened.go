package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

// clampOpenedAt runs on the full document before a support case is written (on
// create, created_at is the time it is being logged). A request is opened
// when or before it is logged: an opened_at after created_at is moved back to
// it, so a later edit cannot restart the service clocks that run from
// opened_at and hide a missed target. An earlier time (a phone call logged
// afterwards) stands.
func clampOpenedAt(data map[string]any) {
	if entityplugin.IsBlank(data["opened_at"]) {
		return
	}
	logged := conv.ToTime(data["created_at"])
	opened := conv.ToTime(data["opened_at"])
	if logged.IsZero() || opened.IsZero() || !opened.After(logged) {
		return
	}
	// The database rounds text to the microsecond but cuts the time it is given,
	// so finer digits here could land after created_at.
	data["opened_at"] = logged.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
}

// OpenedAtBeforeCreate is the support case BeforeCreate hook that keeps opened_at
// no later than now and applies the company's support.sla_policy rule.
func OpenedAtBeforeCreate(ctx context.Context, data map[string]any) error {
	return (&Service{}).OpenedAtBeforeCreate(ctx, data)
}

// OpenedAtBeforeCreate resolves SLA policy with linked Customer tier lookup.
func (s *Service) OpenedAtBeforeCreate(ctx context.Context, data map[string]any) error {
	clampOpenedAt(data)
	s.applySLAPolicy(ctx, data)
	return nil
}

// OpenedAtBeforeUpdate is the support case BeforeUpdate hook (on the merged
// document) that keeps opened_at no later than created_at and refreshes SLA
// targets while open or pending.
func OpenedAtBeforeUpdate(ctx context.Context, id string, data map[string]any) error {
	return (&Service{}).OpenedAtBeforeUpdate(ctx, id, data)
}

// OpenedAtBeforeUpdate keeps opened_at clamped and refreshes active SLA targets.
func (s *Service) OpenedAtBeforeUpdate(ctx context.Context, _ string, data map[string]any) error {
	clampOpenedAt(data)
	s.applySLAPolicy(ctx, data)
	return nil
}
