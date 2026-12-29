package service

import "math"

// DefaultCoverage is the share of future periods (in percent) whose demand a
// prediction's range is sized to contain.
const DefaultCoverage = 80.0

// ForecastPoint is one future period: the forecast and the range its demand
// should fall in at the model's coverage.
type ForecastPoint struct {
	Value float64 `json:"value"`
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
}

// FitMetrics measure forecasts against the demand that followed, in the
// product's units.
type FitMetrics struct {
	// Forecasts is how many forecasts were measured.
	Forecasts int `json:"forecasts"`
	// MAE is the mean absolute error and RMSE the root mean squared error.
	MAE  float64 `json:"mae"`
	RMSE float64 `json:"rmse"`
	// Bias is the mean of forecast − demand: positive over-forecasts.
	Bias float64 `json:"bias"`
	// WAPE is the total absolute error as a percentage of the total demand;
	// nil when there was no demand to measure against.
	WAPE *float64 `json:"wape"`
	// MASE is MAE over the error of repeating the previous period; below 1
	// beats that. nil when demand never changed.
	MASE *float64 `json:"mase"`
}

// Candidate is one method's result in the replay that picks a method.
type Candidate struct {
	Method   string         `json:"method"`
	Params   ForecastParams `json:"-"`
	Replay   FitMetrics     `json:"replay"`
	Selected bool           `json:"selected"`
	// oneStep is the replay's error on the first forecast of each origin and
	// origins how many there were.
	oneStep float64
	origins int
}

// Projection is a trained forecast.
type Projection struct {
	// Method produced the forecast: the model's method, or the one the replay
	// picked for an automatic model.
	Method string
	Params ForecastParams
	Points []ForecastPoint
	// Fitted[t] is the forecast of history period t made from the periods
	// before it; periods before Warmup have none.
	Fitted []float64
	Warmup int
	// Accuracy is 100 − MAPE of the fitted forecasts over the periods with
	// demand, floored at 0; nil with fewer than two such periods.
	Accuracy *float64
	// Sigma is the spread of a one-period forecast error.
	Sigma float64
	// InSample measures the fitted forecasts; Replay measures forecasts of
	// periods the method had not seen (nil when the history is too short to
	// hold any back).
	InSample FitMetrics
	Replay   *FitMetrics
	// Candidates are the methods an automatic model compared, best first.
	Candidates []Candidate
	Profile    DemandProfile
}

// Project forecasts horizon periods after history (oldest first, one value
// per period). An automatic model picks its method and settings by replaying
// the last periods (see selectModel) and ignores periods before the first
// demand; any other model runs its own settings over the whole history. ok is
// false when the history cannot support the method (Holt-Winters needs two
// full seasons).
func Project(history []float64, p ForecastParams, horizon int) (proj Projection, ok bool) {
	profile := ProfileDemand(history)
	series, lead := history, 0
	chosen := p
	var candidates []Candidate
	var replay *FitMetrics
	var replayOneStep float64
	var replayOrigins int
	if p.ModelType == ModelAuto {
		lead = leadingQuiet(history)
		series = history[lead:]
		chosen, candidates = selectModel(series, p, horizon, profile)
		for _, c := range candidates {
			if c.Selected {
				m := c.Replay
				replay, replayOneStep, replayOrigins = &m, c.oneStep, c.origins
			}
		}
	} else if m, oneStep, origins := replayForecasts(series, horizon, replayStart(len(series), minTrain(p)), func([]float64) ForecastParams { return p }); origins > 0 {
		replay = &m
		replayOneStep, replayOrigins = oneStep, origins
	}

	fit, ok := fitModel(series, chosen)
	if !ok {
		return Projection{}, false
	}
	inSample, sigma := measureFit(series, fit)
	// A method tuned on a history fits it better than it will fit what comes
	// next: the spread is never narrower than the replay's one-period error.
	sigma = math.Max(sigma, replayOneStep)
	// A seasonal fit reads one offset per position off the very seasons it is
	// then measured on, and with barely two of them there is nothing left to
	// replay: its errors say little. Until a few periods can be held back the
	// spread is at least that of repeating the season before.
	if chosen.ModelType == ModelHoltWinters && replayOrigins < minSeasonalOrigins {
		sigma = math.Max(sigma, seasonalNaiveError(series, chosen.SeasonLength))
	}

	z := math.Sqrt2 * math.Erfinv(coverageOrDefault(p.Coverage)/100)
	points := make([]ForecastPoint, 0, max(horizon, 0))
	variance := 1.0
	for h := 1; h <= horizon; h++ {
		if h > 1 && fit.shock != nil {
			c := fit.shock(h - 1)
			variance += c * c
		}
		v := fit.ahead(h)
		margin := z * sigma * math.Sqrt(variance)
		points = append(points, ForecastPoint{
			Value: round2(math.Max(0, v)),
			Lower: round2(math.Max(0, v-margin)),
			Upper: round2(math.Max(0, v+margin)),
		})
	}

	fitted := make([]float64, len(history))
	copy(fitted[lead:], fit.fitted)
	warmup := lead + fit.warmup
	return Projection{
		Method:     chosen.ModelType,
		Params:     chosen,
		Points:     points,
		Fitted:     fitted,
		Warmup:     warmup,
		Accuracy:   accuracy(history, fitted, warmup),
		Sigma:      round4(sigma),
		InSample:   inSample,
		Replay:     replay,
		Candidates: candidates,
		Profile:    profile,
	}, true
}

func coverageOrDefault(coverage float64) float64 {
	if coverage <= 0 || coverage >= 100 {
		return DefaultCoverage
	}
	return coverage
}

// leadingQuiet is how many periods come before the first demand, keeping at
// least three periods (a product not yet on sale says nothing about its
// demand). A history without demand keeps every period.
func leadingQuiet(history []float64) int {
	for t, v := range history {
		if v > 0 {
			return max(0, min(t, len(history)-3))
		}
	}
	return 0
}

// measureFit scores a fit's one-step forecasts from its warmup on and returns
// the spread of their errors (sample standard deviation about zero).
func measureFit(history []float64, fit modelFit) (FitMetrics, float64) {
	var acc errorSum
	for t := fit.warmup; t < len(history); t++ {
		acc.add(fit.fitted[t], history[t])
	}
	metrics := acc.metrics(naiveScale(history))
	if acc.n == 0 {
		return metrics, 0
	}
	return metrics, math.Sqrt(acc.squared / float64(max(1, acc.n-1)))
}

// errorSum accumulates forecast errors.
type errorSum struct {
	n                    int
	abs, squared, signed float64
	demand               float64
}

func (s *errorSum) add(forecast, actual float64) {
	e := forecast - actual
	s.n++
	s.abs += math.Abs(e)
	s.squared += e * e
	s.signed += e
	s.demand += actual
}

func (s *errorSum) metrics(scale float64) FitMetrics {
	m := FitMetrics{Forecasts: s.n}
	if s.n == 0 {
		return m
	}
	n := float64(s.n)
	m.MAE = round4(s.abs / n)
	m.RMSE = round4(math.Sqrt(s.squared / n))
	m.Bias = round4(s.signed / n)
	if s.demand > 0 {
		wape := round2(s.abs / s.demand * 100)
		m.WAPE = &wape
	}
	if scale > 0 {
		mase := round4(s.abs / n / scale)
		m.MASE = &mase
	}
	return m
}

// naiveScale is the mean absolute change from one period to the next: the
// error of forecasting every period with the one before it.
func naiveScale(history []float64) float64 {
	if len(history) < 2 {
		return 0
	}
	var sum float64
	for t := 1; t < len(history); t++ {
		sum += math.Abs(history[t] - history[t-1])
	}
	return sum / float64(len(history)-1)
}

// maxReplayOrigins bounds the replay to the most recent periods: a third of
// the history, at least 3 and at most 12.
func maxReplayOrigins(n int) int { return min(max(n/3, 3), 12) }

// replayStart is the first origin of a replay: the last maxReplayOrigins
// periods, or fewer when the method needs more periods than that leaves.
func replayStart(n, minTrain int) int { return max(minTrain, n-maxReplayOrigins(n)) }

// minSeasonalOrigins is the fewest periods a seasonal method must be replayed
// over before its error is taken at its word.
const minSeasonalOrigins = 3

// seasonalNaiveError is the root mean squared error of forecasting each
// period with the one a season before it; 0 without two seasons.
func seasonalNaiveError(history []float64, m int) float64 {
	if m < 1 || len(history) <= m {
		return 0
	}
	var squared float64
	for t := m; t < len(history); t++ {
		e := history[t] - history[t-m]
		squared += e * e
	}
	return math.Sqrt(squared / float64(len(history)-m))
}

// replayForecasts measures a method on periods it has not seen. For each of
// the periods from start on (the origin) it fits on the periods before the
// origin with the settings paramsFor returns for them and forecasts up to
// horizon periods from there, comparing each with what happened. oneStep is
// the root mean squared error of the first forecast of each origin; origins
// is how many were forecast from (0: the history is too short).
func replayForecasts(
	history []float64,
	horizon, start int,
	paramsFor func(train []float64) ForecastParams,
) (metrics FitMetrics, oneStep float64, origins int) {
	n := len(history)
	var acc errorSum
	var firstSquared float64
	var firstN int
	for origin := start; origin < n; origin++ {
		train := history[:origin]
		fit, ok := fitModel(train, paramsFor(train))
		if !ok {
			continue
		}
		for h := 1; h <= max(horizon, 1) && origin+h-1 < n; h++ {
			forecast := math.Max(0, fit.ahead(h))
			actual := history[origin+h-1]
			acc.add(forecast, actual)
			if h == 1 {
				firstSquared += (forecast - actual) * (forecast - actual)
				firstN++
			}
		}
	}
	if firstN == 0 {
		return FitMetrics{}, 0, 0
	}
	return acc.metrics(naiveScale(history)), math.Sqrt(firstSquared / float64(firstN)), firstN
}

// minTrain is the fewest periods a method can be fitted on.
func minTrain(p ForecastParams) int {
	switch p.ModelType {
	case ModelHoltWinters:
		return 2 * p.SeasonLength
	case ModelHoltLinear:
		return 3
	default:
		return 2
	}
}

// parsimonyMargin is how much lower a method's replay error must be to
// displace a simpler one. A more flexible method always finds something to
// fit in a short history; one that is only a few percent ahead has fitted
// noise.
const parsimonyMargin = 0.05

// selectModel picks the method and settings for an automatic model. It
// replays each candidate over the last periods of the history, re-tuning its
// settings at every origin on the periods before it, and keeps the candidate
// with the lowest root mean squared error. Squared error is the criterion
// because it rewards forecasting the mean demand, which is what stock is
// planned against (absolute error rewards forecasting zero for a product that
// sells in few periods). Every candidate is replayed from the same origin:
// errors measured over different periods cannot be compared. Candidates run
// simplest first and a later one must beat the best so far by
// parsimonyMargin. The settings returned are tuned on the whole history; the
// candidates come back best first.
//
// Demand that arrives in occasional periods is forecast as a rate, by
// Croston's method or slow smoothing: a short moving average or a trend line
