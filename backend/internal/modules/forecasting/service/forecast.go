package service

import (
	"fmt"
	"math"
	"time"
)

// Forecast methods and periods (forecast_models CHECK constraints).
const (
	ModelMovingAverage        = "moving_average"
	ModelExponentialSmoothing = "exponential_smoothing"
	// ModelHoltLinear follows a level and a damped trend.
	ModelHoltLinear = "holt_linear"
	// ModelHoltWinters adds a repeating seasonal pattern to the trend.
	ModelHoltWinters = "holt_winters"
	// ModelCroston forecasts demand that arrives in occasional periods.
	ModelCroston = "croston"
	// ModelAuto replays the history and keeps the method that forecast it best.
	ModelAuto = "auto"

	PeriodWeek  = "week"
	PeriodMonth = "month"
)

// Methods lists every forecast method a model can be set to.
var Methods = []string{
	ModelAuto, ModelExponentialSmoothing, ModelMovingAverage, ModelHoltLinear, ModelHoltWinters, ModelCroston,
}

// Parts used to make other items are demand for them, as sales are.
var demandMovementTypes = []string{"sale", "return_restock", "void_reversal", "assembly_use", "assembly_return"}

// ForecastParams are a model's forecasting settings. Each method reads only
// its own (see Used).
type ForecastParams struct {
	ModelType string
	// Window is the moving average's length in periods.
	Window int
	// Alpha is how far the level moves towards each new period (0 to 1).
	Alpha float64
	// Beta is the share of a level correction the trend takes (0 to 1).
	Beta float64
	// Gamma is how far a seasonal offset moves towards each new season (0 to 1).
	Gamma float64
	// Phi damps the trend each period ahead (0 to 1; 0: DefaultTrendDamping).
	Phi float64
	// SeasonLength is the number of periods in one season.
	SeasonLength int
	// Coverage is the percentage of future periods a prediction's range
	// should contain (0: DefaultCoverage).
	Coverage float64
}

// Used returns the settings the method reads, by their stored names.
func (p ForecastParams) Used() map[string]any {
	switch p.ModelType {
	case ModelMovingAverage:
		return map[string]any{"window": p.Window}
	case ModelHoltLinear:
		return map[string]any{"alpha": p.Alpha, "beta": p.Beta, "phi": phiOrDefault(p.Phi)}
	case ModelHoltWinters:
		return map[string]any{
			"alpha": p.Alpha, "beta": p.Beta, "gamma": p.Gamma, "phi": phiOrDefault(p.Phi),
			"season_length": p.SeasonLength,
		}
	default:
		return map[string]any{"alpha": p.Alpha}
	}
}

// ForecastResult is the next period's forecast and the in-sample accuracy
// (nil when the history has fewer than two periods with demand).
type ForecastResult struct {
	Value    float64
	Accuracy *float64
}

// Forecast smooths history (oldest first, one value per period) into the next
// period's forecast: the first point of Project. A method the history cannot
// support forecasts zero.
func Forecast(history []float64, p ForecastParams) ForecastResult {
	proj, ok := Project(history, p, 1)
	if !ok || len(proj.Points) == 0 {
		return ForecastResult{}
	}
	return ForecastResult{Value: proj.Points[0].Value, Accuracy: proj.Accuracy}
}

// accuracy is 100 − MAPE of the one-step-ahead forecasts from warmup on, over
// the periods with demand, floored at 0. nil when the history has fewer than
// two periods with demand or none of them has a forecast.
func accuracy(history, fitted []float64, warmup int) *float64 {
	withDemand := 0
	for _, v := range history {
		if v > 0 {
			withDemand++
		}
	}
	if withDemand < 2 {
		return nil
	}
	var sum float64
	var count int
	for t := max(warmup, 1); t < len(history); t++ {
		if history[t] <= 0 {
			continue
		}
		sum += math.Abs(history[t]-fitted[t]) / history[t]
		count++
	}
	if count == 0 {
		return nil
	}
	acc := round2(math.Max(0, 100-sum/float64(count)*100))
	return &acc
}

// PeriodStart is the first day of the period containing day: the 1st of the
// month, or the Monday of the week. The result is midnight UTC of that date.
func PeriodStart(day time.Time, period string) time.Time {
	d := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	if period == PeriodWeek {
		offset := (int(d.Weekday()) + 6) % 7 // Monday = 0
		return d.AddDate(0, 0, -offset)
	}
	return d.AddDate(0, 0, 1-d.Day())
}

// AddPeriods moves a period start n periods forward (negative n: back).
func AddPeriods(start time.Time, period string, n int) time.Time {
	if period == PeriodWeek {
		return start.AddDate(0, 0, 7*n)
	}
	return start.AddDate(0, n, 0)
}

// PeriodLabel names a period: "2026-09" for a month, "2026-W39" (ISO week)
// for a week.
func PeriodLabel(start time.Time, period string) string {
	if period == PeriodWeek {
		year, week := start.ISOWeek()
		return fmt.Sprintf("%d-W%02d", year, week)
	}
	return start.Format("2006-01")
}

// DemandHistory buckets daily net demand into the periods starting at
// firstStart, periods long. Days outside the window are ignored; a period
// whose returns exceed its demand counts as zero demand.
func DemandHistory(daily map[time.Time]float64, firstStart time.Time, period string, periods int) []float64 {
	out := make([]float64, periods)
	end := AddPeriods(firstStart, period, periods)
	for day, qty := range daily {
		if day.Before(firstStart) || !day.Before(end) {
			continue
		}
		start := PeriodStart(day, period)
		idx := periodIndex(firstStart, start, period)
		if idx >= 0 && idx < periods {
			out[idx] += qty
		}
	}
	for i, v := range out {
		out[i] = math.Max(0, round4(v))
	}
	return out
}

func periodIndex(firstStart, start time.Time, period string) int {
	if period == PeriodWeek {
		return int(start.Sub(firstStart).Hours() / (24 * 7))
	}
	return (start.Year()-firstStart.Year())*12 + int(start.Month()) - int(firstStart.Month())
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
