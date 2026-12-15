package service

import (
	"math"
	"math/rand"
	"testing"
)

func near(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

// wobble is a disturbance within ±3 that is the same on every run and repeats
// at no season length.
var wobble = func() []float64 {
	r := rand.New(rand.NewSource(20261201))
	out := make([]float64, 48)
	for i := range out {
		out[i] = math.Round((r.Float64()*6-3)*100) / 100
	}
	return out
}()

func series(n int, at func(t int) float64) []float64 {
	out := make([]float64, n)
	for t := range out {
		out[t] = at(t)
	}
	return out
}

func TestHoltContinuesAStraightLine(t *testing.T) {
	history := series(8, func(t int) float64 { return 10 + 2*float64(t) })
	proj, ok := Project(history, ForecastParams{ModelType: ModelHoltLinear, Alpha: 0.5, Beta: 0.3, Phi: 1}, 3)
	if !ok {
		t.Fatal("holt refused a straight line")
	}
	for h, p := range proj.Points {
		want := 10 + 2*float64(len(history)+h)
		if p.Value != want || p.Lower != want || p.Upper != want {
			t.Fatalf("period +%d = %+v, want exactly %v (a line has no error to spread)", h+1, p, want)
		}
	}
	if proj.Accuracy == nil || *proj.Accuracy != 100 {
		t.Fatalf("accuracy = %v, want 100", derefOr(proj.Accuracy))
	}
}

func TestHoltDampsTheTrend(t *testing.T) {
	history := series(8, func(t int) float64 { return 10 + 2*float64(t) })
	const phi = 0.5
	fit := fitHolt(history, 0.5, 0.3, phi)
	step := fit.ahead(2) - fit.ahead(1)
	if step <= 0 {
		t.Fatalf("a rising line must keep rising, second step = %v", step)
	}
	for h := 3; h <= 6; h++ {
		next := fit.ahead(h) - fit.ahead(h-1)
		if !near(next, step*phi, 1e-9) {
			t.Fatalf("step to period +%d = %v, want %v (each step is phi of the one before)", h, next, step*phi)
		}
		step = next
	}
}

func TestHoltWintersRecoversTrendAndSeason(t *testing.T) {
	season := []float64{10, -5, -15, 10}
	at := func(t int) float64 { return 100 + 2*float64(t) + season[t%4] }
	history := series(12, at)
	proj, ok := Project(history, ForecastParams{
		ModelType: ModelHoltWinters, Alpha: 0.3, Beta: 0.1, Gamma: 0.2, Phi: 1, SeasonLength: 4,
	}, 6)
	if !ok {
		t.Fatal("holt-winters refused three full seasons")
	}
	for h, p := range proj.Points {
		if want := at(len(history) + h); !near(p.Value, want, 0.01) {
			t.Fatalf("period +%d = %v, want %v", h+1, p.Value, want)
		}
	}
	if proj.Warmup != 4 {
		t.Fatalf("warmup = %d, want the first season (4)", proj.Warmup)
	}
}

func TestHoltWintersNeedsTwoSeasons(t *testing.T) {
	p := ForecastParams{ModelType: ModelHoltWinters, Alpha: 0.3, Beta: 0.1, Gamma: 0.2, SeasonLength: 12}
	if _, ok := Project(series(23, func(t int) float64 { return float64(t) }), p, 3); ok {
		t.Fatal("23 periods are not two seasons of 12")
	}
	if _, ok := Project(series(24, func(t int) float64 { return float64(t) }), p, 3); !ok {
		t.Fatal("24 periods are two seasons of 12")
	}
}

// The spread of an h-step forecast comes from the model's response to one
// error. For the undamped additive Holt-Winters model it has a closed form
// (Hyndman & Athanasopoulos, Forecasting: Principles and Practice, table of
// forecast variances): σ²[1 + (h−1){α² + αβh + β²h(2h−1)/6} + γk{2α + γ + βm(k+1)}]
// with k the whole seasons in h−1 periods and β, γ the per-error gains.
func TestHoltWintersSpreadMatchesClosedForm(t *testing.T) {
	const alpha, betaShare, gammaShare, m = 0.3, 0.2, 0.4, 4
	history := series(16, func(t int) float64 { return 50 + float64(t%4)*3 + wobble[t%len(wobble)] })
	fit, ok := fitHoltWinters(history, alpha, betaShare, gammaShare, 1, m)
	if !ok {
		t.Fatal("fit refused")
	}
	beta, gamma := alpha*betaShare, gammaShare*(1-alpha)
	sum := 0.0
	for h := 1; h <= 11; h++ {
		if h > 1 {
			c := fit.shock(h - 1)
			sum += c * c
		}
		hf, k := float64(h), float64((h-1)/m)
		want := (hf-1)*(alpha*alpha+alpha*beta*hf+beta*beta*hf*(2*hf-1)/6) + gamma*k*(2*alpha+gamma+beta*m*(k+1))
		if !near(sum, want, 1e-9) {
			t.Fatalf("h = %d: summed squared responses = %v, closed form = %v", h, sum, want)
		}
	}
}

func TestSmoothingRangeWidensWithTheHorizon(t *testing.T) {
	history := series(12, func(t int) float64 { return 40 + wobble[t] })
	const alpha = 0.5
	proj, _ := Project(history, ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: alpha, Coverage: 95}, 4)
	first := proj.Points[0].Upper - proj.Points[0].Value
	if first <= 0 {
		t.Fatalf("a noisy history must have a range, got %+v", proj.Points[0])
	}
	for h, p := range proj.Points {
		want := first * math.Sqrt(1+float64(h)*alpha*alpha)
		if got := p.Upper - p.Value; !near(got, want, 0.02) {
			t.Fatalf("period +%d half-width = %v, want %v", h+1, got, want)
		}
		if p.Lower > p.Value || p.Value > p.Upper || p.Lower < 0 {
			t.Fatalf("period +%d range out of order: %+v", h+1, p)
		}
	}
	narrow, _ := Project(history, ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: alpha, Coverage: 50}, 1)
	if got := narrow.Points[0].Upper - narrow.Points[0].Value; got >= first {
		t.Fatalf("50%% coverage half-width %v must be narrower than 95%% (%v)", got, first)
	}
}

func TestRangeNeverGoesBelowZero(t *testing.T) {
	proj, _ := Project([]float64{0, 9, 0, 1, 0, 8}, ForecastParams{ModelType: ModelExponentialSmoothing, Alpha: 0.3, Coverage: 99}, 2)
	for _, p := range proj.Points {
		if p.Lower != 0 {
			t.Fatalf("lower = %v, want 0 (demand cannot be negative)", p.Lower)
		}
	}
}

func TestCrostonForecastsTheDemandRate(t *testing.T) {
	// 6 units every third period: size 6 and a gap of 3 throughout. The quiet
	// period before the first demand is not a gap between demands.
	history := []float64{0, 6, 0, 0, 6, 0, 0, 6}
	proj, _ := Project(history, ForecastParams{ModelType: ModelCroston, Alpha: 0.1}, 2)
	want := round2(0.95 * 6 / 3)
	for _, p := range proj.Points {
		if p.Value != want {
			t.Fatalf("forecast = %v, want %v per period", p.Value, want)
		}
	}
	if proj.Warmup != 5 {
		t.Fatalf("warmup = %d, want 5 (no forecast until two demands show how often it sells)", proj.Warmup)
	}
	none, _ := Project([]float64{0, 0, 0, 0}, ForecastParams{ModelType: ModelCroston, Alpha: 0.1}, 1)
	if none.Points[0].Value != 0 || none.Accuracy != nil {
		t.Fatalf("no demand: %+v accuracy %v, want 0 and none", none.Points[0], none.Accuracy)
	}
}

func TestProfileDemand(t *testing.T) {
	cases := []struct {
		name    string
		history []float64
		class   string
	}{
		{"no demand", []float64{0, 0, 0}, ProfileNone},
		{"every period, steady", []float64{10, 11, 9, 10, 10, 11}, ProfileSmooth},
		{"every period, sizes vary", []float64{1, 30, 2, 40, 1, 25}, ProfileErratic},
		{"occasional, steady", []float64{5, 0, 0, 5, 0, 0, 6, 0, 0}, ProfileIntermittent},
		{"occasional, sizes vary", []float64{1, 0, 0, 40, 0, 0, 2, 0, 0, 30, 0}, ProfileLumpy},
		{"quiet before the first sale is not counted", []float64{0, 0, 0, 0, 10, 11, 9, 10}, ProfileSmooth},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ProfileDemand(tc.history); got.Class != tc.class {
				t.Fatalf("class = %q (%+v), want %q", got.Class, got, tc.class)
			}
		})
	}
}

func selected(t *testing.T, proj Projection) Candidate {
	t.Helper()
	for i, c := range proj.Candidates {
		if c.Selected {
			if i != 0 {
				t.Fatalf("the selected candidate must be listed first, got %+v", proj.Candidates)
			}
			return c
		}
	}
	t.Fatalf("no candidate selected among %+v", proj.Candidates)
	return Candidate{}
}

func TestAutoPicksTheMethodTheHistoryCallsFor(t *testing.T) {
	season := []float64{40, -10, -50, 20}
	cases := []struct {
		name         string
		history      []float64
		seasonLength int
		want         string
	}{
		{"steady demand stays with the simplest method",
			series(12, func(int) float64 { return 25 }), 4, ModelExponentialSmoothing},
		{"a rising trend",
			series(18, func(t int) float64 { return 50 + 5*float64(t) + wobble[t] }), 12, ModelHoltLinear},
		{"a repeating season",
			series(24, func(t int) float64 { return 200 + season[t%4] + wobble[t] }), 4, ModelHoltWinters},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proj, ok := Project(tc.history, ForecastParams{ModelType: ModelAuto, Alpha: 0.3, SeasonLength: tc.seasonLength}, 3)
			if !ok {
				t.Fatal("auto refused the history")
			}
			if proj.Method != tc.want {
				t.Fatalf("method = %q, want %q; candidates %+v", proj.Method, tc.want, proj.Candidates)
			}
			if c := selected(t, proj); c.Method != tc.want || proj.Replay == nil || *proj.Replay != c.Replay {
				t.Fatalf("selected candidate %+v does not match the projection (replay %+v)", c, proj.Replay)
			}
		})
	}
}

// A method that only edges out a simpler one in the replay has fitted noise:
// the simpler one keeps the forecast.
func TestAutoKeepsTheSimplerMethodOnANearTie(t *testing.T) {
	candidates := []Candidate{
		{Method: ModelExponentialSmoothing, Replay: FitMetrics{RMSE: 10}},
		{Method: ModelHoltLinear, Replay: FitMetrics{RMSE: 9.7}},
	}
	if got := pickCandidate(candidates); got != 0 {
		t.Fatalf("picked %d, want the simpler method (3%% is inside the margin)", got)
	}
	candidates[1].Replay.RMSE = 9.4
	if got := pickCandidate(candidates); got != 1 {
		t.Fatalf("picked %d, want the trend method (6%% better)", got)
	}
}

func TestAutoOffersCrostonOnlyForOccasionalDemand(t *testing.T) {
	has := func(proj Projection, method string) bool {
		for _, c := range proj.Candidates {
			if c.Method == method {
				return true
			}
		}
		return false
	}
	occasional, _ := Project([]float64{0, 6, 0, 0, 7, 0, 0, 5, 0, 0, 6, 0}, ForecastParams{ModelType: ModelAuto}, 2)
	if !has(occasional, ModelCroston) {
		t.Fatalf("occasional demand must consider croston: %+v", occasional.Candidates)
	}
	steady, _ := Project(series(12, func(t int) float64 { return 20 + wobble[t] }), ForecastParams{ModelType: ModelAuto}, 2)
	if has(steady, ModelCroston) {
		t.Fatalf("steady demand must not consider croston: %+v", steady.Candidates)
	}
	if has(steady, ModelHoltWinters) {
		t.Fatalf("12 periods cannot hold two seasons of an unset length: %+v", steady.Candidates)
	}
}

func TestAutoIgnoresPeriodsBeforeTheFirstDemand(t *testing.T) {
	history := []float64{0, 0, 0, 0, 0, 0, 20, 20, 20, 20, 20, 20}
	proj, _ := Project(history, ForecastParams{ModelType: ModelAuto}, 2)
	if proj.Points[0].Value != 20 || proj.Points[1].Value != 20 {
		t.Fatalf("forecast = %+v, want 20 (the quiet start must not drag it down)", proj.Points)
	}
	if len(proj.Fitted) != len(history) || proj.Warmup != 7 {
		t.Fatalf("fitted %d periods from %d, want %d from 7 (aligned with the history)", len(proj.Fitted), proj.Warmup, len(history))
	}
	// A history that only just started keeps three periods to fit on.
	short, _ := Project([]float64{0, 0, 0, 0, 0, 9}, ForecastParams{ModelType: ModelAuto}, 1)
	if short.Warmup != 4 {
		t.Fatalf("warmup = %d, want 4 (three periods kept, the first seeds the level)", short.Warmup)
	}
}

func TestReplayMeasuresUnseenPeriods(t *testing.T) {
	history := series(12, func(t int) float64 { return 30 + wobble[t] })
	proj, _ := Project(history, ForecastParams{ModelType: ModelMovingAverage, Window: 3}, 2)
	if proj.Replay == nil {
		t.Fatal("12 periods leave room for a replay")
	}
	// The last 4 periods are origins (a third of 12); each forecasts two
	// periods except the last, which has one left to compare with.
	if proj.Replay.Forecasts != 7 {
		t.Fatalf("replay measured %d forecasts, want 7", proj.Replay.Forecasts)
	}
	if proj.Replay.MASE == nil || proj.Replay.WAPE == nil {
		t.Fatalf("replay = %+v, want scaled errors for a history with demand that changes", proj.Replay)
	}
	if proj.Sigma <= 0 {
		t.Fatal("a noisy history has a spread")
	}
	tooShort, _ := Project([]float64{4, 5}, ForecastParams{ModelType: ModelHoltLinear, Alpha: 0.3, Beta: 0.1}, 1)
	if tooShort.Replay != nil {
		t.Fatalf("two periods cannot be replayed, got %+v", tooShort.Replay)
	}
}

func TestUsedSettingsFollowTheMethod(t *testing.T) {
	p := ForecastParams{Window: 4, Alpha: 0.3, Beta: 0.1, Gamma: 0.2, SeasonLength: 12}
	for method, keys := range map[string][]string{
		ModelMovingAverage:        {"window"},
		ModelExponentialSmoothing: {"alpha"},
		ModelCroston:              {"alpha"},
		ModelHoltLinear:           {"alpha", "beta", "phi"},
		ModelHoltWinters:          {"alpha", "beta", "gamma", "phi", "season_length"},
	} {
		p.ModelType = method
		used := p.Used()
		if len(used) != len(keys) {
			t.Fatalf("%s uses %v, want %v", method, used, keys)
		}
		for _, k := range keys {
			if _, ok := used[k]; !ok {
				t.Fatalf("%s uses %v, want %v", method, used, keys)
			}
		}
	}
}
