package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	forecastingtypes "github.com/LinearBits/linear-erp/internal/modules/forecasting/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// OutlookPeriod is one predicted period next to what has happened in it.
type OutlookPeriod struct {
	PeriodStart string   `json:"period_start"`
	PeriodEnd   string   `json:"period_end"`
	Label       string   `json:"label"`
	Predicted   float64  `json:"predicted"`
	Lower       *float64 `json:"lower"`
	Upper       *float64 `json:"upper"`
	// Actual is the demand so far in a period that has started; nil for a
	// period still ahead.
	Actual *float64 `json:"actual"`
	// Closed: the period has ended, so Actual is final.
	Closed bool `json:"closed"`
}

// Tracking measures a model's predictions against the periods that have
// closed since it was trained.
type Tracking struct {
	// Periods is how many closed periods were compared.
	Periods int `json:"periods"`
	// MAE is the mean absolute error; Bias the mean of predicted − actual
	// (positive over-forecasts).
	MAE  float64 `json:"mae"`
	Bias float64 `json:"bias"`
	// WithinRange is how many of them landed inside their predicted range.
	WithinRange int `json:"within_range"`
	// Above and Below count the periods whose demand came in over or under
	// their predicted range.
	Above int `json:"above"`
	Below int `json:"below"`
	// Signal is the sum of the errors over their mean absolute size. A
	// forecast that misses evenly to both sides stays near 0; it cannot pass
	// the number of periods compared. nil until a period has missed.
	Signal *float64 `json:"signal"`
	// Drifting: the forecast keeps missing to one side and the model wants
	// retraining (see Track).
	Drifting bool `json:"drifting"`
}

// DriftSignal is the tracking signal past which a forecast is taken to be
// drifting to one side. Four periods that all miss the same way by a hair
// give exactly four, as an unbiased forecast does one time in eight: it takes
// more than that.
const DriftSignal = 4.0

// driftRangeMisses is how many closed periods running, the latest ones, must
// leave their range on the same side for a forecast to be drifting whatever
// its signal. A range sized to hold four periods in five is left on one side
// one time in ten: twice running is not chance. They must be running: a
// product that sells in occasional periods beats its range every time it
// sells, with quiet periods between, and its forecast is right.
const driftRangeMisses = 2

// Outlook is a model with its predictions set against actual demand.
type Outlook struct {
	Model   map[string]any  `json:"model"`
	Periods []OutlookPeriod `json:"periods"`
	// Tracking is nil until one predicted period has closed.
	Tracking *Tracking `json:"tracking"`
}

// Track compares the closed periods' predictions with their demand. nil when
// none has closed.
//
// The forecast is drifting when its signal passes ±DriftSignal, or when the
// last driftRangeMisses closed periods all left their range on the same side.
// The second test is the one a short forecast can fail: the signal of three
// periods cannot pass four.
func Track(periods []OutlookPeriod) *Tracking {
	var out Tracking
	var abs, signed float64
	// run is how many of the latest closed periods left their range on the
	// same side, one after the other: above counts up, below counts down.
	run := 0
	for _, p := range periods {
		if !p.Closed || p.Actual == nil {
			continue
		}
		e := p.Predicted - *p.Actual
		out.Periods++
		abs += math.Abs(e)
		signed += e
		side := 0
		if p.Lower != nil && p.Upper != nil {
			switch {
			case *p.Actual > *p.Upper:
				out.Above++
				side = 1
			case *p.Actual < *p.Lower:
				out.Below++
				side = -1
			default:
				out.WithinRange++
			}
		}
		switch {
		case side == 0:
			run = 0
		case (run > 0) == (side > 0) && run != 0:
			run += side
		default:
			run = side
		}
	}
	if out.Periods == 0 {
		return nil
	}
	n := float64(out.Periods)
	out.MAE = round4(abs / n)
	out.Bias = round4(signed / n)
	if abs > 0 {
		signal := round2(signed / (abs / n))
		out.Signal = &signal
		out.Drifting = math.Abs(signal) > DriftSignal
	}
	if run >= driftRangeMisses || run <= -driftRangeMisses {
		out.Drifting = true
	}
	return &out
}

type storedPrediction struct {
	start, end   time.Time
	name         string
	value        float64
	lower, upper *float64
}

// outlookPeriods sets each prediction against the net demand of its days.
// today is the company's current date: a period that starts after it has no
// actual, one that ended before it is closed.
func outlookPeriods(predictions []storedPrediction, daily map[time.Time]float64, period string, today time.Time) []OutlookPeriod {
	out := make([]OutlookPeriod, 0, len(predictions))
	for _, p := range predictions {
		row := OutlookPeriod{
			PeriodStart: p.start.Format(dayLayout),
			PeriodEnd:   p.end.Format(dayLayout),
			Label:       PeriodLabel(p.start, period),
			Predicted:   p.value,
			Lower:       p.lower,
			Upper:       p.upper,
			Closed:      p.end.Before(today),
		}
		if !p.start.After(today) {
			var sum float64
			for day, qty := range daily {
				if !day.Before(p.start) && !day.After(p.end) {
					sum += qty
				}
			}
			actual := math.Max(0, round4(sum))
			row.Actual = &actual
		}
		out = append(out, row)
	}
	return out
}

// GetForecastOutlook returns a model with its predictions set against the
// demand recorded since it was trained: what each started period has sold so
// far, and how the closed ones compare (Tracking). The history the model was
// fitted on is in the model's fit_summary.
func (s *Service) GetForecastOutlook(ctx context.Context, req ModelRef) (*Outlook, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.GetForecastOutlook")
	defer span.End()
	out, err := s.forecastOutlook(ctx, req)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

func (s *Service) forecastOutlook(ctx context.Context, req ModelRef) (*Outlook, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("forecast model id is required")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required to forecast")
	}
	var out *Outlook
	err = s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.crud.List(txCtx, forecastingtypes.EntityForecastModel, map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("load forecast model: %w", err)
		}
		if len(rows) == 0 {
			return apperr.NotFound(forecastingtypes.EntityForecastModel, id)
		}
		q := db.TxFromContext(txCtx)
		if q == nil {
			return apperr.ServiceUnavailable("forecasting requires a database transaction")
		}
		cfg := settingsOf(rows[0])
		predictions, err := loadPredictions(txCtx, q, scope, id)
		if err != nil {
			return err
		}
		out = &Outlook{Model: rows[0], Periods: []OutlookPeriod{}}
		if len(predictions) == 0 {
			return nil
		}
		loc, err := companyLocation(txCtx, q, scope)
		if err != nil {
			return err
		}
		now := s.deps.Now(txCtx).In(loc)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		daily := map[time.Time]float64{}
		first := predictions[0].start
		if !first.After(today) {
			// Demand from the first predicted day up to and including today.
			daily, err = dailyDemand(txCtx, q, scope, cfg,
				localMidnight(first, loc), localMidnight(today.AddDate(0, 0, 1), loc), loc)
			if err != nil {
				return err
			}
		}
		out.Periods = outlookPeriods(predictions, daily, cfg.period, today)
		out.Tracking = Track(out.Periods)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// loadPredictions reads a model's predictions for the product and warehouse it
// names now: those made before it was pointed elsewhere would be set against
// the wrong product's demand.
func loadPredictions(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, modelID string) ([]storedPrediction, error) {
	rows, err := q.Query(ctx, `SELECT p.period_start, p.period_end, COALESCE(p.name, ''),
			p.predicted_value::float8, p.lower_bound::float8, p.upper_bound::float8
		FROM `+predictionsOfModel+`
		WHERE p.model_id = $1 AND p.tenant_id = $2::uuid AND p.company_id = $3 AND p.deleted_at IS NULL
		ORDER BY p.period_start`,
		modelID, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("load forecast predictions: %w", err)
	}
	defer rows.Close()
	var out []storedPrediction
	for rows.Next() {
		var p storedPrediction
		if err := rows.Scan(&p.start, &p.end, &p.name, &p.value, &p.lower, &p.upper); err != nil {
			return nil, fmt.Errorf("scan forecast prediction: %w", err)
		}
		p.start = time.Date(p.start.Year(), p.start.Month(), p.start.Day(), 0, 0, 0, 0, time.UTC)
		p.end = time.Date(p.end.Year(), p.end.Month(), p.end.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load forecast predictions: %w", err)
	}
	return out, nil
}
