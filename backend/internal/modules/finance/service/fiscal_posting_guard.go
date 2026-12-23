package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	financedomain "github.com/LinearBits/linear-erp/internal/modules/finance/domain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// fiscalPeriodOverrideResource/Action is the finance-admin permission that
// may still post into a soft-closed (status "closed") period.
const (
	fiscalPeriodOverrideResource = "fiscalperiod"
	fiscalPeriodOverrideAction   = plugincaps.ActionAdmin
)

// validatePostingPeriodOpen rejects a posting dated in a closed or locked
// fiscal period. A closed (soft-closed) period, or an uncovered date before
// the latest closed period, still accepts postings from a user holding
// fiscalperiod:admin; a locked period accepts none.
func (s *DefaultService) validatePostingPeriodOpen(ctx context.Context, tenantID, companyID string, postingDate time.Time) error {
	override, err := s.checkPostingPeriod(ctx, tenantID, companyID, postingDate)
	if err != nil || override == nil {
		return err
	}
	return s.recordClosedPeriodOverride(ctx, tenantID, companyID, override, postingDate)
}

// checkPostingPeriod is validatePostingPeriodOpen without the audit record:
// it returns the period check when the caller may post into a closed period
// only by the finance-administrator override, nil when the period is open. A
// record held for approval is checked with it when it is submitted; its
// override is recorded when it posts.
func (s *DefaultService) checkPostingPeriod(ctx context.Context, tenantID, companyID string, postingDate time.Time) (map[string]any, error) {
	if err := s.financeRepo.LockFiscalPeriods(ctx, tenantID, companyID); err != nil {
		return nil, err
	}
	mgr := financedomain.NewFiscalPeriodManager(s.Repo())
	out, err := mgr.ValidatePostingPeriod(ctx, map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"posting_date": postingDateParam(postingDate),
	})
	if err != nil {
		return nil, err
	}
	if allowed, ok := out["allowed"].(bool); ok && !allowed {
		reason := "posting date falls in a closed fiscal period"
		if r, ok := out["reason"].(string); ok && r != "" {
			reason = r
		}
		if override, _ := out["override_allowed"].(bool); override {
			if s.canPostIntoClosedPeriod(ctx) {
				return out, nil
			}
			return nil, apperr.Validation(reason + "; only a finance administrator can post into it")
		}
		return nil, apperr.Validation(reason)
	}
	return nil, nil
}

// refuseHoldInClosedPeriod refuses to hold a record for its approval chain
// when the day it would post on falls in a closed or locked period, with the
// message the record gets without a chain: approval could never post it.
func (s *DefaultService) refuseHoldInClosedPeriod(ctx context.Context, tenantID, companyID string, day time.Time) error {
	_, err := s.checkPostingPeriod(ctx, tenantID, companyID, day)
	return err
}

func (s *DefaultService) canPostIntoClosedPeriod(ctx context.Context) bool {
	return s.authz.CheckPermission(ctx, fiscalPeriodOverrideResource, fiscalPeriodOverrideAction) == nil
}

// postingDateParam passes a document date (a DATE column or a date-only
// string, i.e. midnight UTC) as a calendar date. As an instant it would be
// shifted into the company timezone, moving an invoice dated the 1st into the
// previous day's period west of UTC.
func postingDateParam(t time.Time) string {
	if t.Location() == time.UTC && t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
		return t.Format("2006-01-02")
	}
	return t.Format(time.RFC3339)
}

// recordClosedPeriodOverride writes the soft-close override to the audit log
// (audit_logs, in the posting transaction, so it exists exactly when the
// posting commits). An override that cannot be recorded is refused.
func (s *DefaultService) recordClosedPeriodOverride(ctx context.Context, tenantID, companyID string, out map[string]any, postingDate time.Time) error {
	periodID := crud.Stringify(out["period_id"])
	day := postingDateParam(postingDate)
	logging.LogAuditTrail(ctx, "finance.fiscal_period.closed_period_override", "FiscalPeriod",
		periodID, "post_into_closed_period", slog.String("posting_date", day))
	if err := s.recordAudit(ctx, tenantID, companyID, "FiscalPeriod", periodID, "post_into_closed_period", map[string]any{
		"posting_date":  day,
		"period_name":   crud.Stringify(out["period_name"]),
		"period_status": crud.Stringify(out["period_status"]),
		"reason":        crud.Stringify(out["reason"]),
	}); err != nil {
		return fmt.Errorf("record closed fiscal period override: %w", err)
	}
	return nil
}

// recordAudit writes who did what to a record to the audit log, in the
// caller's transaction, so the entry exists exactly when the change commits.
func (s *DefaultService) recordAudit(ctx context.Context, tenantID, companyID, entityType, entityID, action string, metadata map[string]any) error {
	actor := tenant.FromContext(ctx).UserID
	if actor == "" {
		actor = "system"
	}
	if _, err := s.Repo().Create(ctx, "AuditLog", map[string]any{
		"id":          uuid.NewString(),
		"tenant_id":   tenantID,
		"company_id":  companyID,
		"entity_type": entityType,
		"entity_id":   entityID,
		"action":      action,
		"actor_id":    actor,
		"metadata":    metadata,
		"created_at":  time.Now(),
	}); err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	return nil
}

// reversalPostingDate is the day the reversal journal of a void is dated: the
// day of the journal it reverses while that day's fiscal period takes
// postings (the two cancel inside one period), otherwise the company's today.
// A closed or locked period keeps the balances it was closed with, and the
// correction lands in the open period it was made in. Dated on the original
// day regardless, a document of a locked period could never be voided and a
// finance administrator's void rewrote a closed one.
func (s *DefaultService) reversalPostingDate(ctx context.Context, tenantID, companyID string, original time.Time) (time.Time, error) {
	today := localAccountingDay(time.Now(), s.companyLocation(ctx, companyID))
	if original.IsZero() {
		return today, nil
	}
	day := s.accountingDay(ctx, companyID, original, true)
	if err := s.financeRepo.LockFiscalPeriods(ctx, tenantID, companyID); err != nil {
		return time.Time{}, err
	}
	out, err := financedomain.NewFiscalPeriodManager(s.Repo()).ValidatePostingPeriod(ctx, map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"posting_date": postingDateParam(day),
	})
	if err != nil {
		return time.Time{}, err
	}
	if allowed, ok := out["allowed"].(bool); ok && !allowed {
		return today, nil
	}
	return day, nil
}
