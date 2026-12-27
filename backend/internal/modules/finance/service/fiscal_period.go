package service

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// FiscalPeriods is the generic fiscal period service: it refuses a period that
// ends before it starts.
func (s *DefaultService) FiscalPeriods() crud.Service { return s.fiscalPeriods }

// newFiscalPeriodService checks a period's date order, on create and on the
// stored row merged with a patch. A period that ends before it starts covers
// no date, so closing or locking it would protect nothing.
func newFiscalPeriodService(deps pluginkit.ServiceDeps) *crud.BaseService[map[string]any] {
	period := func(_ context.Context, data map[string]any) error {
		return entityplugin.NormalizeDatePeriod(data, "start_date", "end_date")
	}
	return crud.NewBaseServiceFromDeps[map[string]any](crud.EntityConfigWithHooks("FiscalPeriod", "finance", period, period), deps)
}

// A fiscal period is open (postings allowed), closed (only a finance
// administrator posts into it) or locked (final: nothing posts into it).
// Its status moves only through these functions, each under the period's
// row lock, which a posting's share lock (LockFiscalPeriods) waits on.

// CloseFiscalPeriod closes an open period.
func (s *DefaultService) CloseFiscalPeriod(ctx context.Context, req types.FiscalPeriodRequest) (map[string]any, error) {
	return s.moveFiscalPeriod(ctx, req, "open", "closed", events.FiscalPeriodClosed)
}

// ReopenFiscalPeriod reopens a closed period; the reason is recorded.
func (s *DefaultService) ReopenFiscalPeriod(ctx context.Context, req types.FiscalPeriodRequest) (map[string]any, error) {
	if strings.TrimSpace(req.Reason) == "" {
		return nil, apperr.Validation("a reason is required to reopen a fiscal period")
	}
	return s.moveFiscalPeriod(ctx, req, "closed", "open", events.FiscalPeriodReopened)
}

// LockFiscalPeriod locks a closed period for good.
func (s *DefaultService) LockFiscalPeriod(ctx context.Context, req types.FiscalPeriodRequest) (map[string]any, error) {
	return s.moveFiscalPeriod(ctx, req, "closed", "locked", events.FiscalPeriodLocked)
}

// moveFiscalPeriod moves a period from one status to another under its row
// lock and publishes moved in the same transaction.
func (s *DefaultService) moveFiscalPeriod(ctx context.Context, req types.FiscalPeriodRequest, from, to string, moved events.Type) (map[string]any, error) {
	id := strings.TrimSpace(req.PeriodID)
	if id == "" {
		return nil, apperr.Validation("period_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.financeRepo.LockFiscalPeriodsForTransition(txCtx, resolved.TenantID, resolved.CompanyID); err != nil {
			return err
		}
		rows, _, err := s.Repo().ListForUpdate(txCtx, "FiscalPeriod", map[string]any{
			"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("lock fiscal period: %w", err)
		}
		if len(rows) == 0 {
			return apperr.NotFound("FiscalPeriod", id)
		}
		status := lowerStatus(rows[0]["status"])
		if status == to {
			out = rows[0]
			return nil
		}
		if status != from {
			return apperr.Validation(fmt.Sprintf("a %s fiscal period cannot become %s", status, to))
		}
		patch := map[string]any{"status": to}
		switch to {
		case "closed":
			// Open foreign-currency items are revalued at the period's
			// closing rates, in the period, before it closes.
			end, ok := periodEndDay(rows[0]["end_date"])
			if !ok {
				return apperr.Validation("the fiscal period has no end date")
			}
			if _, err := s.revalueForeignCurrency(txCtx, resolved.TenantID, resolved.CompanyID, end); err != nil {
				return err
			}
			patch["closed_at"], patch["closed_by"] = time.Now().UTC(), resolved.UserID
		case "open":
			patch["closed_at"], patch["closed_by"] = nil, nil
		}
		out, err = s.Repo().Update(txCtx, "FiscalPeriod", id, patch)
		if err != nil {
			return err
		}
		payload := maps.Clone(out)
		maps.Copy(payload, map[string]any{
			"id":          id,
			"name":        conv.AsString(rows[0]["name"]),
			"start_date":  periodBoundDay(rows[0]["start_date"]),
			"end_date":    periodBoundDay(rows[0]["end_date"]),
			"from_status": from,
			"status":      to,
			"reason":      strings.TrimSpace(req.Reason),
		})
		return events.PublishDomainEvent(rulehooks.WithBefore(txCtx, rows[0]), s.deps.EventBus, s.deps.Outbox, moved,
			resolved.TenantID, resolved.CompanyID, id, "FiscalPeriod",
			events.MarkRecordChange(payload, events.RecordUpdated, from, to))
	})
	if err != nil {
		return nil, err
	}
	logging.LogAuditTrail(ctx, "finance.fiscal_period."+to, "FiscalPeriod", id, "fiscal_period_"+to,
		slog.String("from", from), slog.String("reason", strings.TrimSpace(req.Reason)),
		slog.String("period", conv.AsString(out["name"])))
	s.InvalidateList(context.WithoutCancel(ctx), "FiscalPeriod")
	return out, nil
}

// periodBoundDay is a period bound as YYYY-MM-DD ("" when unset).
func periodBoundDay(v any) string {
	if d, ok := periodEndDay(v); ok {
		return d.Format(time.DateOnly)
	}
	return ""
}

// periodEndDay reads a fiscal period's end date (a DATE) as midnight UTC.
func periodEndDay(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), !t.IsZero()
	case *time.Time:
		if t == nil {
			return time.Time{}, false
		}
		return periodEndDay(*t)
	}
	raw := strings.TrimSpace(conv.AsString(v))
	if len(raw) < 10 {
		return time.Time{}, false
	}
	d, err := time.Parse(time.DateOnly, raw[:10])
	return d, err == nil
}
