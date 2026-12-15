package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// publishSessionCloseExceptions publishes the close's exceptions as their own
// workflow triggers, beside pos.session.closed: pos.session.force_closed for a
// force close, and pos.session.variance_exceeded for a counted difference over
// the company's reason threshold (Settings → POS), so a workflow can notify,
// open a task or ask for a review without filtering every close.
func (s *DefaultService) publishSessionCloseExceptions(ctx context.Context, tenantID, companyID, sessionID string, res *sessionCloseResult, rules posSettings, closerID string, force bool) error {
	if force {
		if err := s.PublishEventTx(ctx, events.POSessionForceClosed, tenantID, companyID, sessionID, map[string]any{
			"register_id":      res.registerID,
			"cashier_id":       crud.Stringify(res.session["cashier_id"]),
			"closed_by":        closerID,
			"approved_by":      res.approverID,
			"expected_balance": res.expected,
			"closing_balance":  uncountedAsNil(res.drawerUncounted, res.counted),
			"variance":         uncountedAsNil(res.drawerUncounted, res.variance),
			"drawer_uncounted": res.drawerUncounted,
			"close_reason":     crud.Stringify(res.session["close_reason"]),
		}); err != nil {
			return fmt.Errorf("publish session force closed event: %w", err)
		}
	}
	abs := math.Abs(res.variance)
	if res.drawerUncounted || !exceedsThreshold(abs, rules.ReasonThreshold) {
		return nil
	}
	if err := s.PublishEventTx(ctx, events.POSessionVarianceExceeded, tenantID, companyID, sessionID, map[string]any{
		"register_id":        res.registerID,
		"cashier_id":         crud.Stringify(res.session["cashier_id"]),
		"cashier_name":       crud.Stringify(res.session["cashier_name"]),
		"session_number":     crud.Stringify(res.session["session_number"]),
		"expected_balance":   res.expected,
		"closing_balance":    res.counted,
		"variance":           res.variance,
		"abs_variance":       roundSnapshotMoney(abs),
		"direction":          map[bool]string{true: "short", false: "over"}[res.variance < 0],
		"reason_threshold":   rules.ReasonThreshold,
		"approval_threshold": rules.ApprovalThreshold,
		"over_approval":      exceedsThreshold(abs, rules.ApprovalThreshold),
		"approved_by":        res.approverID,
		"force_closed":       force,
		"notes":              crud.Stringify(res.session["notes"]),
	}); err != nil {
		return fmt.Errorf("publish session variance event: %w", err)
	}
	return nil
}

// afterSessionClosed runs the post-commit side effects of a close: the
// variance audit entry and list-cache invalidation. Workflows start from the
// pos.session.closed event the close published.
func (s *DefaultService) afterSessionClosed(ctx context.Context, sessionID string, res *sessionCloseResult) {
	scope := tenant.FromContext(ctx)
	s.deps.Audit.WriteEntry(ctx, audit.Entry{
		EntityType: "CashierSession",
		EntityID:   sessionID,
		Action:     "close",
		TenantID:   scope.TenantID,
		CompanyID:  scope.CompanyID,
		UserID:     scope.UserID,
		Changes: []audit.ChangeSet{{
			Field:    "variance",
			OldValue: res.previousVariance,
			NewValue: uncountedAsNil(res.drawerUncounted, res.variance),
		}},
		Metadata: map[string]any{
			"closing_balance":  uncountedAsNil(res.drawerUncounted, res.counted),
			"expected_balance": res.expected,
			"variance":         uncountedAsNil(res.drawerUncounted, res.variance),
			"drawer_uncounted": res.drawerUncounted,
			"approved_by":      res.approverID,
			"status":           res.status,
		},
		Timestamp: time.Now().UTC(),
	})
	s.InvalidateList(ctx, "CashierSession")
	s.InvalidateList(ctx, "Register")
}

// buildSessionVarianceMovement returns the close-variance cash movement, built
// from the server-side session and computed variance. Only the note is taken
// from the client; session, register, cashier, amount, direction and the
// approver never are — approved_by is set only from a verified approval.
// A variance smaller than one minor unit of the currency is not a movement.
func buildSessionVarianceMovement(
	session, client map[string]any,
	expected, closing, variance, minorUnit float64,
	approverID string,
	now time.Time,
) map[string]any {
	if math.Abs(variance) < minorUnit/2 {
		return nil
	}
	movementType, reason := types.CashMovementOverage, "cash_overage"
	if variance < 0 {
		movementType, reason = types.CashMovementShortage, "cash_shortage"
	}
	sessionID := crud.Stringify(session["id"])
	// cash_movements has no balance/approver columns; those facts ride in
	// raw_payload (an unknown column fails the whole insert).
	details := map[string]any{
		"balance_before": expected,
		"balance_after":  closing,
	}
	if approverID != "" {
		details["approved_by"] = approverID
	}
	movement := map[string]any{
		"tenant_id":      session["tenant_id"],
		"company_id":     session["company_id"],
		"session_id":     sessionID,
		"register_id":    session["register_id"],
		"cashier_id":     session["cashier_id"],
		"movement_type":  movementType,
		"amount":         math.Abs(variance),
		"reference_type": types.SessionVarianceReferenceType,
		"reference_id":   sessionID,
		"reason":         reason,
		"created_at":     now,
		"raw_payload":    details,
	}
	// The movement names the session's cashier, never a client-typed name.
	if name := strings.TrimSpace(crud.Stringify(session["cashier_name"])); name != "" {
		movement["cashier_name"] = name
	}
	if v, ok := client["notes"]; ok {
		movement["notes"] = v
	}
	return movement
}

// currencyMinorUnit returns the smallest unit of an ISO 4217 currency.
func currencyMinorUnit(code string) float64 {
	return math.Pow10(-money.Decimals(code))
}

// freshSession reads a cashier session from the database.
func (s *DefaultService) freshSession(ctx context.Context, sessionID string) (types.CashierSession, error) {
	row, err := s.sessions.Get(ctx, sessionID)
	if err != nil {
		return types.CashierSession{}, err
	}
	session, err := conv.ToStructResult[types.CashierSession](row)
	if err != nil {
		return types.CashierSession{}, fmt.Errorf("map cashier session: %w", err)
	}
	return session, nil
}

// uncountedAsNil records an amount of a drawer that was not counted as absent
// rather than 0.
func uncountedAsNil(uncounted bool, v float64) any {
	if uncounted {
		return nil
	}
	return v
}
