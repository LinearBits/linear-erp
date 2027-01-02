package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DepreciationCharge is the charge for one monthly period of a schedule.
type DepreciationCharge struct {
	Amount           float64
	DepreciableBase  float64
	AlreadyPosted    float64
	FullyDepreciated bool
}

// ComputeMonthlyCharge derives a period's depreciation from the asset cost,
// salvage value and useful life — never from a client-entered annual amount.
// Straight line spreads (cost − salvage) evenly over the useful life;
// declining balance applies twice the straight-line rate to the net book
// value and switches to straight line over the remaining life once that is
// larger, so the asset reaches salvage by the end of its useful life. The
// charge is capped so cumulative depreciation never exceeds cost − salvage.
// Amounts are rounded to decimals, those of the currency the ledger is in.
func ComputeMonthlyCharge(method string, cost, salvage float64, usefulLifeMonths int64, alreadyPosted float64, periodsPosted int64, decimals int) (DepreciationCharge, error) {
	if cost <= 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
		return DepreciationCharge{}, apperr.Validation("asset cost must be positive to depreciate")
	}
	if salvage < 0 || salvage > cost || math.IsNaN(salvage) || math.IsInf(salvage, 0) {
		return DepreciationCharge{}, apperr.Validation("salvage_value must be between 0 and the asset cost")
	}
	if usefulLifeMonths < 1 {
		return DepreciationCharge{}, apperr.Validation("useful_life_months must be at least 1")
	}
	if alreadyPosted < 0 || math.IsNaN(alreadyPosted) || math.IsInf(alreadyPosted, 0) || periodsPosted < 0 {
		return DepreciationCharge{}, apperr.Validation("posted depreciation must be non-negative and finite")
	}
	method = strings.ToLower(strings.TrimSpace(method))
	if method != "straight_line" && method != "declining_balance" {
		return DepreciationCharge{}, apperr.Validation("invalid depreciation method")
	}
	round := func(v float64) float64 { return money.Round(v, decimals) }
	minorUnit := 1 / math.Pow10(decimals)
	base := round(cost - salvage)
	if cost > salvage && base == 0 {
		return DepreciationCharge{}, apperr.Validation("depreciable amount is below the currency's smallest unit")
	}
	out := DepreciationCharge{DepreciableBase: base, AlreadyPosted: round(alreadyPosted)}
	remaining := round(base - alreadyPosted)
	if remaining <= 0 {
		out.FullyDepreciated = true
		return out, nil
	}
	if method == "straight_line" && base/float64(usefulLifeMonths) < minorUnit {
		return DepreciationCharge{}, apperr.Validation("monthly depreciation is below the currency's smallest unit; shorten useful life or adjust asset values")
	}
	remainingMonths := usefulLifeMonths - periodsPosted
	var charge float64
	switch method {
	case "declining_balance":
		nbv := cost - alreadyPosted
		charge = nbv * 2 / float64(usefulLifeMonths)
		if remainingMonths > 0 {
			charge = math.Max(charge, remaining/float64(remainingMonths))
		}
	default:
		charge = remaining
		if remainingMonths > 0 {
			charge = remaining / float64(remainingMonths)
		}
	}
	charge = round(charge)
	if charge <= 0 && remainingMonths > 1 && remaining > minorUnit {
		return DepreciationCharge{}, apperr.Validation("monthly depreciation is below the currency's smallest unit; shorten useful life or adjust asset values")
	}
	if charge <= 0 || remainingMonths <= 1 || charge >= remaining {
		charge = remaining
	}
	out.Amount = charge
	out.FullyDepreciated = round(alreadyPosted+charge) >= out.DepreciableBase
	return out, nil
}

// scheduleProgress is what a schedule has posted: the amount, the number of
// periods and the last period ("YYYY-MM"). prior is what earlier schedules
// posted for the same asset: that part of its cost is already depreciated.
type scheduleProgress struct {
	posted  float64
	periods int64
	last    string
	prior   float64
	// decimals of the ledger currency every amount is rounded to.
	decimals int
}

// lockSchedule locks a depreciation schedule of the caller's company.
func (s *Service) lockSchedule(txCtx context.Context, scope tenant.ResolvedScope, id string) (map[string]any, error) {
	rows, _, err := s.crud.ListForUpdate(txCtx, assetstypes.EntityDepreciationSchedule, map[string]any{
		"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock depreciation schedule: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound(assetstypes.EntityDepreciationSchedule, id)
	}
	return rows[0], nil
}

func (s *Service) lockScheduleForPosting(txCtx context.Context, scope tenant.ResolvedScope, id string) (map[string]any, map[string]any, error) {
	ref, err := s.crud.Get(txCtx, assetstypes.EntityDepreciationSchedule, id)
	if err != nil {
		return nil, nil, err
	}
	assetID := strings.TrimSpace(crud.Stringify(ref["asset_id"]))
	if assetID == "" {
		return nil, nil, apperr.Validation("depreciation schedule has no asset")
	}
	// Disposal locks the asset before its schedules.
	asset, err := s.lockAsset(txCtx, scope, assetID)
	if apperr.IsNotFound(err) {
		return nil, nil, apperr.Validation("the schedule's asset does not exist")
	}
	if err != nil {
		return nil, nil, err
	}
	schedule, err := s.lockSchedule(txCtx, scope, id)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(crud.Stringify(schedule["asset_id"])) != assetID {
		return nil, nil, apperr.Conflict("the depreciation schedule's asset changed; retry posting")
	}
	return schedule, asset, nil
}

func (s *Service) scheduleProgress(txCtx context.Context, scope tenant.ResolvedScope, schedule map[string]any, decimals int) (scheduleProgress, error) {
	scheduleID := crud.Stringify(schedule["id"])
	entries, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.crud.List(txCtx, assetstypes.EntityDepreciationEntry, map[string]any{
			"asset_id": crud.Stringify(schedule["asset_id"]), "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, limit, offset)
		return page, listErr
	})
	if err != nil {
		return scheduleProgress{}, fmt.Errorf("list depreciation entries: %w", err)
	}
	p := scheduleProgress{decimals: decimals}
	for _, e := range entries {
		amount, err := postedDepreciationAmount(e)
		if err != nil {
			return scheduleProgress{}, err
		}
		if amount == 0 {
			continue
		}
		if crud.Stringify(e["schedule_id"]) != scheduleID {
			p.prior += amount
			continue
		}
		p.posted += amount
		p.periods++
		if period := conv.AsString(e["period_label"]); period > p.last {
			p.last = period
		}
	}
	p.posted, p.prior = money.Round(p.posted, decimals), money.Round(p.prior, decimals)
	return p, nil
}

func postedDepreciationAmount(entry map[string]any) (float64, error) {
	if !strings.EqualFold(conv.AsString(entry["status"]), "posted") {
		return 0, nil
	}
	amount, valid := conv.AsFloat64(entry["amount"])
	if !valid || amount <= 0 {
		return 0, apperr.Validation("posted depreciation entry has invalid amount")
	}
	return amount, nil
}

var (
	// errNotDue refuses a period after the one asked for.
	errNotDue = errors.New("depreciation period not due")
	// errFullyDepreciated: nothing remains to depreciate.
	errFullyDepreciated = errors.New("the asset is already fully depreciated")
)

// postPeriod posts the next month of a locked, active schedule (the month
// after its last posted one, the start month for the first) if that month is
// not after through: a DepreciationEntry, its journal (Dr depreciation expense
// / Cr accumulated depreciation) and the asset's new book value, once per
// schedule and month. The entry is dated the month end, or through when that
// is earlier. share < 1 posts that share of the month's charge (the month an
// asset is disposed in). A fully depreciated schedule moves to "posted".
func (s *Service) postPeriod(txCtx context.Context, scope tenant.ResolvedScope, schedule, asset map[string]any,
	progress *scheduleProgress, through time.Time, share float64,
) (map[string]any, error) {
	scheduleID := crud.Stringify(schedule["id"])
	periodStart, err := nextDepreciationPeriod(conv.AsString(schedule["start_date"]), progress.last)
	if err != nil {
		return nil, err
	}
	period := periodStart.Format("2006-01")
	if period > through.Format("2006-01") {
		return nil, fmt.Errorf("%w: depreciation for %s is not due yet", errNotDue, period)
	}
	entryDate := periodStart.AddDate(0, 1, -1)
	if entryDate.After(through) {
		entryDate = through
	}
	lifeMonths, _ := conv.AsWholeInt64(schedule["useful_life_months"])
	salvage := 0.0
	if raw := schedule["salvage_value"]; raw != nil {
		var valid bool
		salvage, valid = conv.AsFloat64(raw)
		if !valid {
			return nil, apperr.Validation("depreciation schedule has invalid salvage value")
		}
	}
	// This schedule depreciates the cost earlier schedules left.
	cost := money.Round(conv.ToFloat64(asset["purchase_cost"])-progress.prior, progress.decimals)
	if progress.prior > 0 && cost <= salvage {
		return nil, errFullyDepreciated
	}
	charge, err := ComputeMonthlyCharge(conv.AsString(schedule["method"]), cost,
		salvage, lifeMonths, progress.posted, progress.periods, progress.decimals)
	if err != nil {
		return nil, err
	}
	amount := charge.Amount
	if share < 1 {
		amount = money.Round(amount*share, progress.decimals)
	}
	if amount <= 0 {
		return nil, errFullyDepreciated
	}

	entryID := uuid.New().String()
	description := fmt.Sprintf("Depreciation %s — %s", period, conv.AsString(schedule["name"]))
	post, err := s.finance.PostJournalEntry(txCtx, plugincaps.JournalEntryRequest{
		CompanyID:     scope.CompanyID,
		Date:          entryDate,
		Description:   description,
		DedupeKey:     "depreciation:" + scheduleID + ":" + period,
		ReferenceType: "depreciation_entry",
		ReferenceID:   entryID,
		JournalType:   "depreciation",
		CostSource:    plugincaps.CostSource{CostCenterID: conv.AsString(asset["cost_center_id"])},
		Lines: []plugincaps.JournalLine{
			{AccountID: "depreciation_expense", Debit: amount, Description: "Depreciation expense"},
			{AccountID: "accumulated_depreciation", Credit: amount, Description: "Accumulated depreciation"},
		},
	})
	if err != nil {
		return nil, err
	}
	if !post.Posted {
		return nil, apperr.Validation("depreciation journal was not posted: " + strings.Join(post.ValidationErrors, "; "))
	}
	if _, err := s.crud.Create(txCtx, assetstypes.EntityDepreciationEntry, map[string]any{
		"id":           entryID,
		"tenant_id":    scope.TenantID,
		"company_id":   scope.CompanyID,
		"name":         fmt.Sprintf("%s %s", conv.AsString(schedule["name"]), period),
		"schedule_id":  scheduleID,
		"asset_id":     schedule["asset_id"],
		"entry_date":   entryDate.Format("2006-01-02"),
		"period_label": period,
		"amount":       amount,
		"currency":     schedule["currency"],
		"status":       "posted",
		"description":  description,
	}); err != nil {
		return nil, fmt.Errorf("record depreciation entry: %w", err)
	}
	progress.posted = money.Round(progress.posted+amount, progress.decimals)
	progress.periods++
	progress.last = period
	bookValue := money.Round(cost-progress.posted, progress.decimals)
	assetID := crud.Stringify(asset["id"])
	written, err := s.crud.Update(txCtx, "FixedAsset", assetID, map[string]any{"current_value": bookValue})
	if err != nil {
		return nil, fmt.Errorf("update asset book value: %w", err)
	}
	if err := crud.PublishUpdated(txCtx, "FixedAsset", assetID, asset, written); err != nil {
		return nil, err
	}
	maps.Copy(asset, written)
	fullyDepreciated := share >= 1 && charge.FullyDepreciated
	if fullyDepreciated {
		if err := s.closeSchedule(txCtx, schedule); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"schedule_id":       scheduleID,
		"entry_id":          entryID,
		"journal_id":        post.EntryID,
		"period":            period,
		"entry_date":        entryDate.Format("2006-01-02"),
		"amount":            amount,
		"book_value":        bookValue,
		"fully_depreciated": fullyDepreciated,
	}, nil
}

// PostDepreciationEntry posts the next due month of an active schedule, never
// a month after the current one (see postPeriod).
func (s *Service) PostDepreciationEntry(ctx context.Context, scheduleID string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.PostDepreciationEntry")
	defer span.End()

	scheduleID = strings.TrimSpace(scheduleID)
	if scheduleID == "" {
		return nil, apperr.Validation("depreciation schedule id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	today := s.companyToday(ctx, resolved.CompanyID)
	decimals, err := s.ledgerDecimals(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		schedule, asset, err := s.lockScheduleForPosting(txCtx, resolved, scheduleID)
		if err != nil {
			return err
		}
		if st := strings.ToLower(conv.AsString(schedule["status"])); st != "active" {
			return apperr.Validation("only active depreciation schedules can be posted")
		}
		if err := requireActiveDepreciationAsset(asset); err != nil {
			return err
		}
		progress, err := s.scheduleProgress(txCtx, resolved, schedule, decimals)
		if err != nil {
			return err
		}
		result, err = s.postPeriod(txCtx, resolved, schedule, asset, &progress, today, 1)
		switch {
		case errors.Is(err, errNotDue):
			return apperr.Validation("nothing to post: " + strings.TrimPrefix(err.Error(), errNotDue.Error()+": "))
		case errors.Is(err, errFullyDepreciated):
			return apperr.Validation(err.Error())
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// nextDepreciationPeriod is the first day of the month to post next: the month
// after lastPeriod ("YYYY-MM"), or the start date's month when nothing is posted.
func nextDepreciationPeriod(startDate, lastPeriod string) (time.Time, error) {
	if lastPeriod != "" {
		last, err := time.Parse("2006-01", lastPeriod)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid posted depreciation period %q: %w", lastPeriod, err)
		}
		return last.AddDate(0, 1, 0), nil
	}
	start, err := conv.ParseDate(startDate)
	if err != nil {
		return time.Time{}, apperr.Validation("the depreciation schedule has no start date")
	}
	return time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC), nil
}

// scheduleAsset loads the schedule's fixed asset, which must belong to the
// schedule's company and be in service: capitalised by acquireAsset (active)
// and not disposed.
func (s *Service) scheduleAsset(ctx context.Context, schedule map[string]any) (map[string]any, error) {
	assetID := strings.TrimSpace(crud.Stringify(schedule["asset_id"]))
	if assetID == "" {
		return nil, apperr.Validation("depreciation schedule has no asset")
	}
	asset, err := s.crud.Get(ctx, "FixedAsset", assetID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, apperr.Validation("the schedule's asset does not exist")
		}
		return nil, fmt.Errorf("load asset: %w", err)
	}
	if asset == nil || conv.ToBool(asset["archived"]) || crud.Stringify(asset["company_id"]) != crud.Stringify(schedule["company_id"]) {
		return nil, apperr.Validation("the schedule's asset does not exist")
	}
	if err := requireActiveDepreciationAsset(asset); err != nil {
		return nil, err
	}
	return asset, nil
}

var errAssetNotInService = apperr.Validation("the schedule's asset is not in service: acquire it first, and a disposed asset no longer depreciates")

func requireActiveDepreciationAsset(asset map[string]any) error {
	if !strings.EqualFold(strings.TrimSpace(conv.AsString(asset["status"])), "active") {
		return errAssetNotInService
	}
	return nil
}
