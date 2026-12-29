package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"

	forecastingtypes "github.com/LinearBits/linear-erp/internal/modules/forecasting/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const dayLayout = "2006-01-02"

// ModelRef is the payload of trainForecastModel, publishForecast and
// getForecastOutlook.
type ModelRef struct {
	ID string `json:"id"`
}

// TrainResult is the trained model and the predictions that replaced its
// previous ones.
type TrainResult struct {
	Model       map[string]any   `json:"model"`
	Predictions []map[string]any `json:"predictions"`
}

// modelSettings are a stored model's forecasting settings.
type modelSettings struct {
	name        string
	productID   string
	warehouseID string
	period      string
	history     int
	horizon     int
	params      ForecastParams
}

func settingsOf(model map[string]any) modelSettings {
	return modelSettings{
		name:        strings.TrimSpace(conv.AsString(model["name"])),
		productID:   strings.TrimSpace(conv.AsString(model["product_id"])),
		warehouseID: strings.TrimSpace(conv.AsString(model["warehouse_id"])),
		period:      conv.AsString(model["period"]),
		history:     int(conv.ToFloat64(model["history_periods"])),
		horizon:     int(conv.ToFloat64(model["horizon_periods"])),
		params: ForecastParams{
			ModelType:    conv.AsString(model["model_type"]),
			Window:       int(conv.ToFloat64(model["smoothing_window"])),
			Alpha:        conv.ToFloat64(model["smoothing_alpha"]),
			Beta:         conv.ToFloat64(model["smoothing_beta"]),
			Gamma:        conv.ToFloat64(model["smoothing_gamma"]),
			SeasonLength: int(conv.ToFloat64(model["season_length"])),
			Coverage:     conv.ToFloat64(model["coverage_percent"]),
		},
	}
}

// TrainForecastModel forecasts the model's product demand from its stock
// movements: the net outbound quantity of each of the last history_periods
// complete periods, projected by the model's method (or the one an automatic
// model's replay picks) over horizon_periods periods starting with the
// current one. In one transaction it replaces the model's predictions, each
// with the range its demand should fall in, and marks the model trained with
// the in-sample accuracy, the method used and what the fit measured
// (fit_summary). Retraining a trained or published model is allowed and
// returns it to trained.
func (s *Service) TrainForecastModel(ctx context.Context, req ModelRef) (*TrainResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.TrainForecastModel")
	defer span.End()
	var out *TrainResult
	err := s.withLockedModel(ctx, req.ID, func(txCtx context.Context, scope tenant.ResolvedScope, model map[string]any) error {
		q := db.TxFromContext(txCtx)
		if q == nil {
			return apperr.ServiceUnavailable("forecasting requires a database transaction")
		}
		cfg := settingsOf(model)
		if err := s.checkModelScope(txCtx, q, scope, cfg); err != nil {
			return err
		}
		loc, err := companyLocation(txCtx, q, scope)
		if err != nil {
			return err
		}
		current := PeriodStart(s.deps.Now(txCtx).In(loc), cfg.period)
		first := AddPeriods(current, cfg.period, -cfg.history)
		daily, err := dailyDemand(txCtx, q, scope, cfg, localMidnight(first, loc), localMidnight(current, loc), loc)
		if err != nil {
			return err
		}
		history := DemandHistory(daily, first, cfg.period, cfg.history)
		proj, ok := Project(history, cfg.params, cfg.horizon)
		if !ok {
			return apperr.Validation("a seasonal forecast needs two full seasons of history: set history_periods to at least twice season_length")
		}
		summary, err := summaryOf(proj, cfg, history, first).asMap()
		if err != nil {
			return err
		}

		modelID := conv.AsString(model["id"])
		if _, err := q.Exec(txCtx, `DELETE FROM forecast_predictions
			WHERE model_id = $1 AND tenant_id = $2::uuid AND company_id = $3`,
			modelID, scope.TenantID, scope.CompanyID); err != nil {
			return fmt.Errorf("delete previous forecast predictions: %w", err)
		}
		if err := crud.PublishDeleted(rulehooks.Settled(txCtx), forecastingtypes.EntityForecastPrediction, modelID, map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "model_id": modelID,
		}); err != nil {
			return fmt.Errorf("announce deleted forecast predictions: %w", err)
		}
		predictions := make([]map[string]any, 0, cfg.horizon)
		for i, point := range proj.Points {
			start := AddPeriods(current, cfg.period, i)
			end := AddPeriods(start, cfg.period, 1).AddDate(0, 0, -1)
			row := map[string]any{
				"id":              uuid.NewString(),
				"tenant_id":       scope.TenantID,
				"company_id":      scope.CompanyID,
				"model_id":        modelID,
				"product_id":      cfg.productID,
				"warehouse_id":    nullableString(cfg.warehouseID),
				"name":            cfg.name + " " + PeriodLabel(start, cfg.period),
				"predicted_value": point.Value,
				"lower_bound":     point.Lower,
				"upper_bound":     point.Upper,
				"period_start":    start.Format(dayLayout),
				"period_end":      end.Format(dayLayout),
				"confidence":      optionalFloat(proj.Accuracy),
				"status":          "active",
			}
			created, err := s.crud.Create(txCtx, forecastingtypes.EntityForecastPrediction, row)
			if err != nil {
				return fmt.Errorf("record forecast prediction: %w", err)
			}
			if err := crud.PublishCreated(rulehooks.Settled(txCtx), forecastingtypes.EntityForecastPrediction, conv.AsString(created["id"]), created); err != nil {
				return fmt.Errorf("announce forecast prediction: %w", err)
			}
			predictions = append(predictions, created)
		}
		trained := map[string]any{
			"status":              StatusTrained,
			"accuracy":            optionalFloat(proj.Accuracy),
			"trained_at":          s.deps.Now(txCtx).UTC(),
			"selected_model_type": proj.Method,
			"fit_summary":         summary,
		}
		before := maps.Clone(model)
		updated, err := s.crud.Update(txCtx, forecastingtypes.EntityForecastModel, modelID, trained)
		if err != nil {
			return fmt.Errorf("mark forecast model trained: %w", err)
		}
		// The predictions are the model's: they are announced with it.
		if err := announceModel(txCtx, modelID, before, updated, trained); err != nil {
			return err
		}
		out = &TrainResult{Model: updated, Predictions: predictions}
		return nil
	})
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

// PublishForecast moves a trained model to published.
func (s *Service) PublishForecast(ctx context.Context, req ModelRef) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.PublishForecast")
	defer span.End()
	var out map[string]any
	err := s.withLockedModel(ctx, req.ID, func(txCtx context.Context, _ tenant.ResolvedScope, model map[string]any) error {
		if status := strings.ToLower(conv.AsString(model["status"])); status != StatusTrained {
			return apperr.Validation("only trained forecast models can be published")
		}
		published := map[string]any{"status": StatusPublished}
		before := maps.Clone(model)
		updated, err := s.crud.Update(txCtx, forecastingtypes.EntityForecastModel, conv.AsString(model["id"]), published)
		if err != nil {
			return fmt.Errorf("publish forecast model: %w", err)
		}
		if err := announceModel(txCtx, conv.AsString(model["id"]), before, updated, published); err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

// announceModel publishes a change of a model written past its service.
// written is the row the port handed back, patch what was written when it
// handed back nothing.
func announceModel(ctx context.Context, id string, before, written, patch map[string]any) error {
	if written == nil {
		written = patch
	}
	return crud.PublishUpdated(ctx, forecastingtypes.EntityForecastModel, id, before, written)
}

// withLockedModel runs fn in one transaction holding the caller's company's
// model row locked (SELECT ... FOR UPDATE).
func (s *Service) withLockedModel(
	ctx context.Context,
	rawID string,
	fn func(txCtx context.Context, scope tenant.ResolvedScope, model map[string]any) error,
) error {
	id := strings.TrimSpace(rawID)
	if id == "" {
		return apperr.Validation("forecast model id is required")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	if scope.TenantID == "" || scope.CompanyID == "" {
		return apperr.Validation("a company is required to forecast")
	}
	return s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.crud.ListForUpdate(txCtx, forecastingtypes.EntityForecastModel, map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("lock forecast model: %w", err)
		}
		if len(rows) == 0 {
			return apperr.NotFound(forecastingtypes.EntityForecastModel, id)
		}
		return fn(txCtx, scope, rows[0])
	})
}

// checkModelScope refuses a model whose product or warehouse is not the
// caller's company's. The catalog owns the products; without it the product
// cannot be confirmed and the model is refused.
func (s *Service) checkModelScope(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, cfg modelSettings) error {
	productOK, err := s.productInCompany(ctx, scope, cfg.productID)
	if err != nil {
		return fmt.Errorf("check forecast model product: %w", err)
	}
	var warehouseOK bool
	err = q.QueryRow(ctx, `SELECT
			$1::text IS NULL OR EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL)`,
		nullableString(cfg.warehouseID), scope.TenantID, scope.CompanyID).Scan(&warehouseOK)
	if err != nil {
		return fmt.Errorf("check forecast model product: %w", err)
	}
	if !productOK {
		return apperr.Validation("the forecast model's product does not exist in this company")
	}
	if !warehouseOK {
		return apperr.Validation("the forecast model's warehouse does not exist in this company")
	}
	return nil
}

// productInCompany asks the catalog whether the product is live in the
// caller's company, on the transaction carried by ctx.
func (s *Service) productInCompany(ctx context.Context, scope tenant.ResolvedScope, productID string) (bool, error) {
	if s.deps.Registry == nil {
		return false, nil
	}
	products, err := pluginkit.NewPort(s.deps.Registry, pluginkit.CatalogProductReadsCapability).Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return products.ProductInCompany(ctx, scope.TenantID, scope.CompanyID, productID)
}

// companyLocation is the company's timezone (UTC when unset or unknown);
// periods follow the company's calendar.
func companyLocation(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope) (*time.Location, error) {
	var tz string
	err := q.QueryRow(ctx, `SELECT COALESCE(
			(SELECT timezone FROM companies WHERE id = $1 AND tenant_id = $2::uuid), '')`,
		scope.CompanyID, scope.TenantID).Scan(&tz)
	if err != nil {
		return nil, fmt.Errorf("read company timezone: %w", err)
	}
	if loc, err := time.LoadLocation(strings.TrimSpace(tz)); err == nil && tz != "" {
		return loc, nil
	}
	return time.UTC, nil
}

// dailyDemand is the net demand per company-local day in [from, to).
func dailyDemand(
	ctx context.Context,
	q db.DBTX,
	scope tenant.ResolvedScope,
	cfg modelSettings,
	from, to time.Time,
	loc *time.Location,
) (map[time.Time]float64, error) {
	rows, err := q.Query(ctx, `SELECT (sm.moved_at AT TIME ZONE $7)::date,
			SUM(-sm.quantity)::float8
		FROM stock_movements sm
		WHERE sm.tenant_id = $1::uuid AND sm.company_id = $2 AND sm.product_id = $3
		  AND ($4::text IS NULL OR sm.warehouse_id = $4)
		  AND sm.deleted_at IS NULL
		  AND (sm.movement_type = ANY($8::text[]) OR (sm.movement_type = 'adjustment' AND sm.reference_type = $9))
		  AND sm.moved_at >= $5 AND sm.moved_at < $6
		GROUP BY 1`,
		scope.TenantID, scope.CompanyID, cfg.productID, nullableString(cfg.warehouseID), from, to, loc.String(),
		demandMovementTypes, plugincaps.StockReferenceCreditNoteVoid)
	if err != nil {
		return nil, fmt.Errorf("load demand history: %w", err)
	}
	defer rows.Close()
	out := make(map[time.Time]float64)
	for rows.Next() {
		var day time.Time
		var qty float64
		if err := rows.Scan(&day, &qty); err != nil {
			return nil, fmt.Errorf("scan demand history: %w", err)
		}
		out[time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)] = qty
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load demand history: %w", err)
	}
	return out, nil
}

func localMidnight(day time.Time, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
}

func optionalFloat(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
