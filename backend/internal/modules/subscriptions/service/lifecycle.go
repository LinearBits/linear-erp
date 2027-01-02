package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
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
// billed. While invoices are unpaid, a dunning rule of the company's own is
// asked first.
func (s *Service) ResumeSubscription(ctx context.Context, data map[string]any) error {
	if err := s.applySubscriptionTransition(ctx, "ResumeSubscription", data, entityplugin.LifecycleTransition{
		From:        []string{"paused"},
		To:          "active",
		FromMessage: "only paused subscriptions can be resumed",
	}); err != nil {
		return err
	}
	timezone, err := s.companyTimezone(ctx, data)
	if err != nil {
		return err
	}
	today := companyToday(s.deps.Now(ctx), timezone)
	if err := s.askDunningRule(ctx, data, today, timezone); err != nil {
		return err
	}
	if next, set := parseBillingDate(data["next_billing_date"]); !set || next.Before(today) {
		data["next_billing_date"] = today
	}
	return nil
}

// askDunningRule refuses to start a subscription again that the company's own
// dunning rule would pause or cancel once more tonight, because its invoices
// are still unpaid.
func (s *Service) askDunningRule(ctx context.Context, data map[string]any, today time.Time, timezone string) error {
	own, err := runner.Own(ctx, subscriptionsDunningPolicyLogicKey)
	if err != nil || !own {
		return err
	}
	finance, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.FinanceDocumentsCapability)
	if err != nil || !ok {
		return err
	}
	tenantID, companyID := subscriptionOwner(ctx, data)
	late, err := lateInvoices(ctx, finance, tenantID, companyID, conv.AsString(data["id"]), today, timezone)
	if err != nil {
		return fmt.Errorf("check overdue invoices: %w", err)
	}
	var record *dunningRecord
	if late.HasOverdue {
		late.OldestDueDate = companyDueDay(late.OldestDueDate, timezone)
		unpaid, daysOverdue := resolveDunningInputs(late, today, today)
		due := today.AddDate(0, 0, -daysOverdue)
		before := dunningRecordOf(data["raw_payload"]).about(due)
		answer := evaluateSubscriptionDunningPolicy(ctx, unpaid, daysOverdue, before.retriesBefore(today), conv.ToFloat64(data["amount"]), conv.AsString(data["billing_cycle"]))
		plan := renewalPlan{Status: subscriptionStatusActive}
		applyDunningPolicyToPlan(&plan, answer, daysOverdue)
		if plan.Status != subscriptionStatusActive {
			why := ""
			if reason := strings.TrimSpace(strings.ReplaceAll(answer.reason, "_", " ")); reason != "" {
				why = ": " + strings.TrimRight(reason, ".!?")
			}
			return logicinvoke.Refused(ctx, subscriptionsDunningPolicyLogicKey, apperr.Validation(
				"Your dunning rule does not let this subscription start again while invoices are unpaid"+why+". Record the payment, then resume it."))
		}
		before.Status = plan.Status
		record = &before
	}
	if patch := dunningPatch(data["raw_payload"], record, nil); patch != nil {
		payload, _ := conv.JSONObject(data["raw_payload"])
		payload = maps.Clone(payload)
		maps.Copy(payload, patch)
		data["raw_payload"] = payload
	}
	return nil
}

func subscriptionOwner(ctx context.Context, data map[string]any) (tenantID, companyID string) {
	scope := tenant.FromContext(ctx)
	tenantID, companyID = scope.TenantID, scope.CompanyID
	if tenantID == "" {
		tenantID = strings.TrimSpace(conv.AsString(data["tenant_id"]))
	}
	if companyID == "" {
		companyID = strings.TrimSpace(conv.AsString(data["company_id"]))
	}
	return tenantID, companyID
}

// companyToday is today's date in the subscription company's timezone.
func (s *Service) companyToday(ctx context.Context, data map[string]any) (time.Time, error) {
	timezone, err := s.companyTimezone(ctx, data)
	if err != nil {
		return time.Time{}, err
	}
	return companyToday(s.deps.Now(ctx), timezone), nil
}

func (s *Service) companyTimezone(ctx context.Context, data map[string]any) (string, error) {
	tenantID, companyID := subscriptionOwner(ctx, data)
	var q db.DBTX = db.TxFromContext(ctx)
	if q == nil {
		q = s.deps.DB
	}
	if tenantID == "" || companyID == "" || q == nil {
		return "", nil
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(timezone, '') FROM companies WHERE id = $1 AND tenant_id = $2::uuid`, companyID, tenantID)
	if err != nil {
		return "", fmt.Errorf("read company timezone: %w", err)
	}
	defer rows.Close()
	var tz string
	if rows.Next() {
		if err := rows.Scan(&tz); err != nil {
			return "", fmt.Errorf("read company timezone: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("read company timezone: %w", err)
	}
	return tz, nil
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
