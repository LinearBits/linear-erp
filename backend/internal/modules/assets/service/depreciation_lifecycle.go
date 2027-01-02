package service

import (
	"context"
	"strings"
	"time"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) lockAndActivateSchedule(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	ref, err := s.crud.Get(ctx, assetstypes.EntityDepreciationSchedule, id)
	if err != nil {
		return nil, err
	}
	assetID := strings.TrimSpace(crud.Stringify(ref["asset_id"]))
	var out map[string]any
	err = s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		scope, err := tenant.ResolveScope(txCtx, "", "")
		if err != nil {
			return err
		}
		if assetID != "" {
			if _, err := s.lockAsset(txCtx, scope, assetID); err != nil {
				if apperr.IsNotFound(err) {
					return apperr.Validation("the schedule's asset does not exist")
				}
				return err
			}
		}
		schedule, err := s.lockSchedule(txCtx, scope, id)
		if err != nil {
			return err
		}
		if assetID != "" && strings.TrimSpace(crud.Stringify(schedule["asset_id"])) != assetID {
			return apperr.Conflict("the depreciation schedule's asset changed; retry activation")
		}
		out, err = crud.ApplyEntityAction(txCtx, crud.ApplyActionConfig{
			EntityName: assetstypes.EntityDepreciationSchedule,
			CRUD:       s.crud,
			Actions:    map[string]crud.ActionFunc{"activate": s.ActivateDepreciationSchedule},
		}, id, "activate")
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ActivateDepreciationSchedule transitions a draft schedule to active once it
// can be posted: an in-service asset of the company with cost left to
// depreciate, a useful life, a salvage value below that cost, a start date
// (today when missing) not before the month the asset was bought, and no other active schedule for the same asset (the
// partial unique index uq_depreciation_schedules_active_asset closes the race).
func (s *Service) ActivateDepreciationSchedule(ctx context.Context, data map[string]any) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.ActivateDepreciationSchedule")
	defer span.End()
	if conv.ToBool(data["archived"]) {
		return apperr.Validation("an archived depreciation schedule cannot be activated; restore it first")
	}
	if err := entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: entityplugin.LifecycleTransition{
			EntityLabel:     "depreciation schedule",
			RequiredMessage: "depreciation schedule is required",
			From:            []string{"draft"},
			To:              "active",
			DefaultFrom:     "draft",
			FromMessage:     "only draft depreciation schedules can be activated",
		},
		Normalize: NormalizeDepreciationScheduleUpdate,
	}); err != nil {
		return err
	}
	asset, err := s.scheduleAsset(ctx, data)
	if err != nil {
		return err
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	decimals, err := s.ledgerDecimals(ctx, scope.CompanyID)
	if err != nil {
		return err
	}
	// What earlier schedules posted for the asset is already depreciated.
	prior, err := s.postedDepreciation(ctx, scope, crud.Stringify(asset["id"]), decimals)
	if err != nil {
		return err
	}
	cost, salvage := money.Round(conv.ToFloat64(asset["purchase_cost"])-prior, decimals), conv.ToFloat64(data["salvage_value"])
	if prior > 0 && cost <= salvage {
		return apperr.Validation(errFullyDepreciated.Error())
	}
	lifeMonths, _ := conv.AsWholeInt64(data["useful_life_months"])
	charge, err := ComputeMonthlyCharge(conv.AsString(data["method"]), cost, salvage, lifeMonths, 0, 0, decimals)
	if err != nil {
		return err
	}
	// A schedule with nothing to post could never close, and it would keep
	// the asset from getting another.
	if charge.Amount <= 0 {
		return apperr.Validation("nothing to depreciate: salvage_value equals the asset cost")
	}
	if strings.TrimSpace(conv.AsString(data["start_date"])) == "" {
		// Today on the company's calendar, not UTC's.
		loc := time.UTC
		company, err := s.crud.Get(ctx, "Company", scope.CompanyID)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if err == nil && company != nil {
			if l, err := time.LoadLocation(strings.TrimSpace(conv.AsString(company["timezone"]))); err == nil {
				loc = l
			}
		}
		data["start_date"] = s.clock().In(loc).Format(time.DateOnly)
	}
	start, startErr := conv.ParseDate(conv.AsString(data["start_date"]))
	if startErr != nil {
		return apperr.Validation("start_date must be a valid YYYY-MM-DD date")
	}
	bought, boughtErr := conv.ParseDate(conv.AsString(asset["purchase_date"]))
	if boughtErr == nil && start.Format("2006-01") < bought.Format("2006-01") {
		return apperr.Validation("the depreciation schedule cannot start before the month the asset was purchased")
	}
	others, _, err := s.crud.List(ctx, assetstypes.EntityDepreciationSchedule, map[string]any{
		"asset_id": crud.Stringify(data["asset_id"]), "status": "active", "__skip_total": true,
	}, 2, 0)
	if err != nil {
		return err
	}
	for _, o := range others {
		if crud.Stringify(o["id"]) != crud.Stringify(data["id"]) {
			return apperr.Conflict("the asset already has an active depreciation schedule")
		}
	}
	return nil
}
