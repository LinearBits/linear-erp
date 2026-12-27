package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// renewal is what a run made of one subscription. A date or an invoice that is
// nil stays as it is.
type renewal struct {
	status                 string
	nextBilling            any
	periodStart, periodEnd any
	anchor, lastInvoiceID  any
	answer                 dunningPolicyResult
	// payload is what changes of raw_payload.
	payload map[string]any
}

const saveRenewalSQL = `
UPDATE customer_subscriptions
SET status = $4, next_billing_date = COALESCE($5::date, next_billing_date),
	current_period_start = COALESCE($6::date, current_period_start),
	current_period_end = COALESCE($7::date, current_period_end),
	last_invoice_id = COALESCE($8, last_invoice_id),
	billing_anchor = COALESCE($9::date, billing_anchor),
	raw_payload = CASE WHEN $10::jsonb IS NULL THEN raw_payload ELSE COALESCE(raw_payload, '{}'::jsonb) || $10::jsonb END,
	cancelled_at = CASE WHEN $4 = 'cancelled' THEN COALESCE(cancelled_at, NOW()) ELSE cancelled_at END,
	cancel_reason = CASE WHEN $4 = 'cancelled' THEN COALESCE(NULLIF(cancel_reason, ''), $11) ELSE cancel_reason END,
	updated_at = NOW()
WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3
RETURNING to_jsonb(customer_subscriptions)`

// saveRenewal keeps what a run made of a locked subscription, with its audit
// entry, and announces it. A rule of the company may refuse the new status:
// the invoices and mails of the run are part of the same transaction.
func saveRenewal(ctx context.Context, tx pgx.Tx, before map[string]any, r renewal, now time.Time) error {
	scope, id := tenant.FromContext(ctx), crud.Stringify(before["id"])
	var payload any
	if r.payload != nil {
		kept, err := json.Marshal(r.payload)
		if err != nil {
			return fmt.Errorf("save subscription dunning details: %w", err)
		}
		payload = kept
	}
	reason := r.answer.reason
	if reason == "" {
		reason = "dunning_policy_" + r.answer.action
	}
	var after map[string]any
	if err := tx.QueryRow(ctx, saveRenewalSQL, id, scope.TenantID, scope.CompanyID, r.status, r.nextBilling,
		r.periodStart, r.periodEnd, r.lastInvoiceID, r.anchor, payload, reason).Scan(&after); err != nil {
		return fmt.Errorf("save subscription renewal: %w", err)
	}
	if changes := audit.Diff(historyOf(before), historyOf(after)); len(changes) > 0 {
		about := map[string]any{"by": "nightly renewal"}
		if r.answer.usedLogic {
			about["dunning_action"], about["reason"] = r.answer.action, r.answer.reason
		}
		if err := audit.Insert(ctx, tx, audit.Entry{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, UserID: "system",
			EntityType: subscriptionstypes.EntityCustomerSubscription, EntityID: id, EntityName: crud.Stringify(after["subscription_number"]),
			Action: "renewal", Changes: changes, Metadata: about, Timestamp: now,
		}); err != nil {
			return fmt.Errorf("record subscription renewal: %w", err)
		}
	}
	return crud.PublishUpdated(ctx, subscriptionstypes.EntityCustomerSubscription, id, before, after)
}

// historyOf are the fields a person looks for in a subscription's history.
func historyOf(row map[string]any) map[string]any {
	out := map[string]any{}
	for _, field := range []string{
		"status", "next_billing_date", "current_period_start", "current_period_end", "last_invoice_id", "cancelled_at", "cancel_reason",
	} {
		out[field] = row[field]
	}
	return out
}

// refusedByRule reports whether a rule of the company refused what a run would
// have saved. The subscription then stays as it is, and the run did not fail.
func refusedByRule(err error) bool {
	var refusal *apperr.AppError
	if !apperr.IsClientStatus(err) || !errors.As(err, &refusal) {
		return false
	}
	details, _ := refusal.Details.(map[string]any)
	return details[rulehooks.RefusedBy] != nil
}
