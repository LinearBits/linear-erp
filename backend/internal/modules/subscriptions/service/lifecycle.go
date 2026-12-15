package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) applySubscriptionTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "subscription"
	transition.RequiredMessage = "subscription is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeCustomerSubscriptionUpdate,
	})
}

// PauseSubscription transitions an active subscription to paused.
func (s *Service) PauseSubscription(ctx context.Context, data map[string]any) error {
	return s.applySubscriptionTransition(ctx, "PauseSubscription", data, entityplugin.LifecycleTransition{
		From:        []string{"active"},
		To:          "paused",
		FromMessage: "only active subscriptions can be paused",
	})
}

// ActivateSubscription transitions a pending subscription to active. Billing
// starts on its next_billing_date, or today (company time) when none was set
// or the date has already passed: a mistyped past date must not be billed as
// months of back periods on the next renewal run. Without a date of its own,
// a subscription to a plan with a free trial bills first when the trial ends.
func (s *Service) ActivateSubscription(ctx context.Context, data map[string]any) error {
	if err := s.applySubscriptionTransition(ctx, "ActivateSubscription", data, entityplugin.LifecycleTransition{
		From:           []string{"pending"},
		To:             "active",
		TimestampField: "started_at",
		DefaultFrom:    "pending",
		FromMessage:    "only pending subscriptions can be activated",
	}); err != nil {
		return err
	}
	today, err := s.companyToday(ctx, data)
	if err != nil {
		return err
	}
	next, set := parseBillingDate(data["next_billing_date"])
	if !set {
		trial, err := s.planTrialDays(ctx, data)
		if err != nil {
			return err
		}
		data["next_billing_date"] = today.AddDate(0, 0, trial)
		return nil
	}
	if next.Before(today) {
		data["next_billing_date"] = today
	}
	return nil
}

// CancelSubscription transitions an active, paused or overdue subscription to
// cancelled; the renewal job only bills active subscriptions.
func (s *Service) CancelSubscription(ctx context.Context, data map[string]any, reason string) error {
	reason = strings.TrimSpace(reason)
	if data != nil && reason != "" {
		data["cancel_reason"] = reason
	}
	return s.applySubscriptionTransition(ctx, "CancelSubscription", data, entityplugin.LifecycleTransition{
		From:           []string{"active", "paused", "overdue"},
		To:             "cancelled",
		TimestampField: "cancelled_at",
		FromMessage:    "only active, paused or overdue subscriptions can be cancelled",
	})
}

// ResumeSubscription transitions a paused subscription back to active. A
// billing date that passed while paused moves to today: paused time is not
// billed.
func (s *Service) ResumeSubscription(ctx context.Context, data map[string]any) error {
	if err := s.applySubscriptionTransition(ctx, "ResumeSubscription", data, entityplugin.LifecycleTransition{
		From:        []string{"paused"},
		To:          "active",
		FromMessage: "only paused subscriptions can be resumed",
	}); err != nil {
		return err
	}
	today, err := s.companyToday(ctx, data)
	if err != nil {
		return err
	}
	if next, set := parseBillingDate(data["next_billing_date"]); !set || next.Before(today) {
		data["next_billing_date"] = today
	}
	return nil
}

// companyToday is today's date in the subscription company's timezone.
func (s *Service) companyToday(ctx context.Context, data map[string]any) (time.Time, error) {
	now := s.deps.Now(ctx)
	scope := tenant.FromContext(ctx)
	tenantID, companyID := scope.TenantID, scope.CompanyID
	if tenantID == "" {
		tenantID = strings.TrimSpace(conv.AsString(data["tenant_id"]))
	}
	if companyID == "" {
		companyID = strings.TrimSpace(conv.AsString(data["company_id"]))
	}
	var q db.DBTX = db.TxFromContext(ctx)
	if q == nil {
		q = s.deps.DB
	}
	if tenantID == "" || companyID == "" {
		return companyToday(now, ""), nil
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(timezone, '') FROM companies WHERE id = $1 AND tenant_id = $2::uuid`, companyID, tenantID)
	if err != nil {
		return time.Time{}, fmt.Errorf("read company timezone: %w", err)
	}
	defer rows.Close()
	var tz string
	if rows.Next() {
		if err := rows.Scan(&tz); err != nil {
			return time.Time{}, fmt.Errorf("read company timezone: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return time.Time{}, fmt.Errorf("read company timezone: %w", err)
	}
	return companyToday(now, tz), nil
}

// parseBillingDate reads a date field stored as a date, a timestamp or an
// ISO date string.
func parseBillingDate(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, false
		}
		return calendarDay(t), true
	case *time.Time:
		if t == nil || t.IsZero() {
			return time.Time{}, false
		}
		return calendarDay(*t), true
	case string:
		raw := strings.TrimSpace(t)
		if raw == "" {
			return time.Time{}, false
		}
		if d, err := time.Parse(time.DateOnly, raw); err == nil {
			return d, true
		}
		if d, err := time.Parse(time.RFC3339, raw); err == nil {
			return calendarDay(d), true
		}
	}
	return time.Time{}, false
}
