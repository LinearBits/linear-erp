package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RunDepreciationRequest names the last month to depreciate (runDepreciation).
type RunDepreciationRequest struct {
	// Period is "YYYY-MM"; blank is the previous month.
	Period string `json:"period,omitempty"`
}

// RunDepreciation posts every due month through the period for each active
// schedule of the company: the period-end run. Each schedule posts in its
// own transaction and is idempotent per month, so a rerun posts only what is
// still due. A schedule that fails is reported and the others still post.
func (s *Service) RunDepreciation(ctx context.Context, req RunDepreciationRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.RunDepreciation")
	defer span.End()
	run, err := s.depreciateCompany(ctx, req)
	if err != nil {
		return nil, err
	}
	failed := make([]map[string]any, 0, len(run.failed))
	for _, f := range run.failed {
		failed = append(failed, map[string]any{"schedule_id": f.scheduleID, "error": runFailureMessage(ctx, f.err)})
	}
	return map[string]any{"through": run.through.Format("2006-01-02"), "posted": run.posted, "failed": failed}, nil
}

// depreciationRun is what one run did for a company.
type depreciationRun struct {
	through time.Time
	posted  []map[string]any
	failed  []scheduleFailure
}

type scheduleFailure struct {
	scheduleID string
	err        error
}

func (s *Service) depreciateCompany(ctx context.Context, req RunDepreciationRequest) (depreciationRun, error) {
	run := depreciationRun{posted: []map[string]any{}}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return run, err
	}
	today := s.companyToday(ctx, resolved.CompanyID)
	run.through = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	if raw := strings.TrimSpace(req.Period); raw != "" {
		start, err := time.Parse("2006-01", raw)
		if err != nil {
			return run, apperr.Validation("period must be a YYYY-MM month")
		}
		run.through = start.AddDate(0, 1, -1)
		if run.through.After(today) {
			run.through = today
		}
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.CompanyID)
	if err != nil {
		return run, err
	}
	schedules, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.crud.List(ctx, assetstypes.EntityDepreciationSchedule, map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "status": "active", "__skip_total": true,
		}, limit, offset)
		return page, listErr
	})
	if err != nil {
		return run, fmt.Errorf("list depreciation schedules: %w", err)
	}
	for _, sch := range schedules {
		id := crud.Stringify(sch["id"])
		entries, err := s.depreciateThrough(ctx, resolved, id, run.through, decimals)
		run.posted = append(run.posted, entries...)
		if err != nil {
			run.failed = append(run.failed, scheduleFailure{scheduleID: id, err: err})
		}
	}
	return run, nil
}

// askAction puts what a run does by itself to the company's rule on the action
// people do it with.
func (s *Service) askAction(ctx context.Context, action string, subject rulehooks.Subject) error {
	hook := rulehooks.Action(action)
	live, err := s.deps.Rules.Has(ctx, hook)
	if err != nil || !live {
		return err
	}
	_, err = s.deps.Rules.Ask(ctx, hook, subject)
	return err
}

const unexpectedRunFailure = "This schedule couldn't be posted. Try again; if it keeps failing, contact support."

// runFailureMessage is a schedule's failure as the run reports it: an app
// error's own message, without the transaction wrapper and error code. Any
// other error is logged and reported generically, so database text stays
// on the server.
func runFailureMessage(ctx context.Context, err error) string {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		return apperr.ClientMessage(err)
	}
	logging.LogInfraFailure(ctx, "assets.depreciation_run.schedule_failed", "assets.runFailureMessage", "depreciate_schedule", err)
	return unexpectedRunFailure
}

// depreciateThrough posts every due month of one schedule through the date,
// in one transaction.
func (s *Service) depreciateThrough(ctx context.Context, scope tenant.ResolvedScope, scheduleID string, through time.Time, decimals int) ([]map[string]any, error) {
	var out []map[string]any
	err := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out = nil
		schedule, asset, err := s.lockScheduleForPosting(txCtx, scope, scheduleID)
		if err != nil {
			return err
		}
		if !strings.EqualFold(conv.AsString(schedule["status"]), "active") {
			return nil
		}
		if err := requireActiveDepreciationAsset(asset); err != nil {
			return err
		}
		progress, err := s.scheduleProgress(txCtx, scope, schedule, decimals)
		if err != nil {
			return err
		}
		due, err := nextDepreciationPeriod(conv.AsString(schedule["start_date"]), progress.last)
		if err != nil {
			return err
		}
		if due.After(through) {
			return nil
		}
		if err := s.askAction(txCtx, "postDepreciationEntry", rulehooks.Subject{
			Entity: assetstypes.EntityDepreciationSchedule, Record: schedule, Request: map[string]any{"id": scheduleID},
		}); err != nil {
			return err
		}
		for {
			entry, err := s.postPeriod(txCtx, scope, schedule, asset, &progress, through, 1)
			if errors.Is(err, errNotDue) {
				return nil
			}
			if errors.Is(err, errFullyDepreciated) {
				return s.closeSchedule(txCtx, schedule)
			}
			if err != nil {
				return err
			}
			out = append(out, entry)
			if entry["fully_depreciated"] == true {
				return nil
			}
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// depreciateForDisposal brings the asset's active schedule up to the disposal
// date inside the disposal transaction: every full month before the disposal
// month, then the disposal month's charge pro rata to the days the asset was
// held in it. The schedule then closes ("posted").
func (s *Service) depreciateForDisposal(txCtx context.Context, scope tenant.ResolvedScope, asset map[string]any, disposal time.Time, decimals int) error {
	schedules, _, err := s.crud.ListForUpdate(txCtx, assetstypes.EntityDepreciationSchedule, map[string]any{
		"asset_id": crud.Stringify(asset["id"]), "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"status": "active", "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return fmt.Errorf("lock depreciation schedule: %w", err)
	}
	if len(schedules) == 0 {
		return nil
	}
	schedule := schedules[0]
	progress, err := s.scheduleProgress(txCtx, scope, schedule, decimals)
	if err != nil {
		return err
	}
	disposalMonth := time.Date(disposal.Year(), disposal.Month(), 1, 0, 0, 0, 0, time.UTC)
	for {
		next, err := nextDepreciationPeriod(conv.AsString(schedule["start_date"]), progress.last)
		if err != nil {
			return err
		}
		if next.After(disposalMonth) {
			break
		}
		share := 1.0
		if next.Equal(disposalMonth) {
			daysInMonth := disposalMonth.AddDate(0, 1, -1).Day()
			share = float64(disposal.Day()) / float64(daysInMonth)
		}
		entry, err := s.postPeriod(txCtx, scope, schedule, asset, &progress, disposal, share)
		if errors.Is(err, errFullyDepreciated) {
			break
		}
		if err != nil {
			return err
		}
		if entry["fully_depreciated"] == true || share < 1 {
			break
		}
	}
	return s.closeSchedule(txCtx, schedule)
}

// closeSchedule ends a schedule that has nothing left to post. It follows from
// the posting or the disposal that the company's rules judge, so they are not
// asked again.
func (s *Service) closeSchedule(txCtx context.Context, schedule map[string]any) error {
	id := crud.Stringify(schedule["id"])
	closed, err := s.crud.Update(txCtx, assetstypes.EntityDepreciationSchedule, id, map[string]any{"status": "posted"})
	if err != nil {
		return fmt.Errorf("close depreciation schedule: %w", err)
	}
	if err := crud.PublishStatusChange(rulehooks.Settled(txCtx), assetstypes.EntityDepreciationSchedule, id, schedule, closed); err != nil {
		return err
	}
	maps.Copy(schedule, closed)
	return nil
}
