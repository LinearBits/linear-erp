package service

import "math"

// selectModel chooses a forecasting method by replaying candidates over the
// trailing origins. Holt-Winters is a candidate only when enough periods can be
// held back after two full seasons.
func selectModel(history []float64, base ForecastParams, horizon int, profile DemandProfile) (ForecastParams, []Candidate) {
	n := len(history)
	intermittent := profile.ADI >= intermittentADI
	methods := []string{ModelExponentialSmoothing, ModelMovingAverage, ModelHoltLinear}
	if intermittent {
		methods = []string{ModelCroston, ModelExponentialSmoothing}
	} else if base.SeasonLength >= 2 && n-2*base.SeasonLength >= max(minSeasonalOrigins, maxReplayOrigins(n)/2) {
		methods = append(methods, ModelHoltWinters)
	}
	tune := func(train []float64, p ForecastParams) ForecastParams {
		if intermittent && p.ModelType == ModelExponentialSmoothing {
			return optimiseOn(train, p, crostonGrid)
		}
		return optimise(train, p)
	}

	start := replayStart(n, 0)
	var replayable []ForecastParams
	for _, method := range methods {
		p := base
		p.ModelType = method
		if need := minTrain(p); need < n {
			start = max(start, need)
			replayable = append(replayable, p)
		}
	}

	var candidates []Candidate
	for _, p := range replayable {
		metrics, oneStep, origins := replayForecasts(history, horizon, start, func(train []float64) ForecastParams {
			return tune(train, p)
		})
		if origins == 0 {
			continue
		}
		candidates = append(candidates, Candidate{
			Method: p.ModelType, Params: tune(history, p), Replay: metrics, oneStep: oneStep, origins: origins,
		})
	}
	best := pickCandidate(candidates)
	if best < 0 {
		p := base
		p.ModelType = ModelExponentialSmoothing
		return p, nil
	}
	candidates[best].Selected = true
	chosen := candidates[best].Params
	sortCandidates(candidates)
	return chosen, candidates
}

func pickCandidate(candidates []Candidate) int {
	best := -1
	bestRMSE := 0.0
	for i, c := range candidates {
		if best < 0 || c.Replay.RMSE < bestRMSE*(1-parsimonyMargin) {
			best = i
			bestRMSE = c.Replay.RMSE
		}
	}
	return best
}

func sortCandidates(c []Candidate) {
	less := func(a, b Candidate) bool {
		if a.Selected != b.Selected && math.Abs(a.Replay.RMSE-b.Replay.RMSE) <= parsimonyMargin*math.Max(a.Replay.RMSE, b.Replay.RMSE) {
			return a.Selected
		}
		return a.Replay.RMSE < b.Replay.RMSE
	}
	for i := 1; i < len(c); i++ {
		for j := i; j > 0 && less(c[j], c[j-1]); j-- {
			c[j], c[j-1] = c[j-1], c[j]
		}
	}
}

var (
	alphaGrid       = []float64{0.05, 0.1, 0.15, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9}
	trendAlphaGrid  = []float64{0.1, 0.2, 0.3, 0.5, 0.7, 0.9}
	trendBetaGrid   = []float64{0.05, 0.1, 0.2, 0.4}
	trendPhiGrid    = []float64{0.8, 0.9, 0.98, 1}
	seasonAlphaGrid = []float64{0.1, 0.2, 0.3, 0.5, 0.7}
	seasonBetaGrid  = []float64{0.05, 0.1, 0.2}
	seasonGammaGrid = []float64{0.05, 0.1, 0.2, 0.4}
	seasonPhiGrid   = []float64{0.9, 0.98, 1}
	crostonGrid     = []float64{0.05, 0.1, 0.15, 0.2, 0.3}
)

func optimise(history []float64, base ForecastParams) ForecastParams {
	return optimiseOn(history, base, alphaGrid)
}

func optimiseOn(history []float64, base ForecastParams, smoothing []float64) ForecastParams {
	best, bestSSE := base, math.Inf(1)
	first := true
	try := func(p ForecastParams) {
		fit, ok := fitModel(history, p)
		if !ok {
			return
		}
		sse, measured := 0.0, false
		for t := fit.warmup; t < len(history); t++ {
			e := history[t] - fit.fitted[t]
			sse += e * e
			measured = true
		}
		if !measured {
			sse = math.Inf(1)
		}
		if first || sse < bestSSE {
			best, bestSSE, first = p, sse, false
		}
	}
	p := base
	switch base.ModelType {
	case ModelMovingAverage:
		for w := 2; w <= min(12, max(2, len(history)-1)); w++ {
			p.Window = w
			try(p)
		}
	case ModelHoltLinear:
		for _, a := range trendAlphaGrid {
			for _, b := range trendBetaGrid {
				for _, phi := range trendPhiGrid {
					p.Alpha, p.Beta, p.Phi = a, b, phi
					try(p)
				}
			}
		}
	case ModelHoltWinters:
		for _, a := range seasonAlphaGrid {
			for _, b := range seasonBetaGrid {
				for _, g := range seasonGammaGrid {
					for _, phi := range seasonPhiGrid {
						p.Alpha, p.Beta, p.Gamma, p.Phi = a, b, g, phi
						try(p)
					}
				}
			}
		}
	case ModelCroston:
		for _, a := range crostonGrid {
			p.Alpha = a
			try(p)
		}
	default:
		for _, a := range smoothing {
			p.Alpha = a
			try(p)
		}
	}
	return best
}

// Demand profile classes (Syntetos-Boylan): how often a product sells and how
// much the size of a sale varies.
const (
	ProfileNone         = "none"         // no demand in the history
	ProfileSmooth       = "smooth"       // sells most periods, steady sizes
	ProfileErratic      = "erratic"      // sells most periods, sizes vary
	ProfileIntermittent = "intermittent" // sells in occasional periods, steady sizes
	ProfileLumpy        = "lumpy"        // sells in occasional periods, sizes vary

	intermittentADI = 1.32
	erraticCV2      = 0.49
)

// DemandProfile describes the shape of a demand history.
type DemandProfile struct {
	Class     string  `json:"class"`
	ADI       float64 `json:"adi"`
	CV2       float64 `json:"cv2"`
	ZeroShare float64 `json:"zero_share"`
}

// ProfileDemand classifies a history from its first demand on.
func ProfileDemand(history []float64) DemandProfile {
	first := -1
	for t, v := range history {
		if v > 0 {
			first = t
			break
		}
	}
	if first < 0 {
		return DemandProfile{Class: ProfileNone, ZeroShare: 1}
	}
	live := history[first:]
	var count int
	var sum float64
	for _, v := range live {
		if v > 0 {
			count++
			sum += v
		}
	}
	mean := sum / float64(count)
	var variance float64
	for _, v := range live {
		if v > 0 {
			variance += (v - mean) * (v - mean)
		}
	}
	variance /= float64(count)
	p := DemandProfile{
		ADI:       round4(float64(len(live)) / float64(count)),
		CV2:       round4(variance / (mean * mean)),
		ZeroShare: round4(float64(len(live)-count) / float64(len(live))),
	}
	switch {
	case p.ADI < intermittentADI && p.CV2 < erraticCV2:
		p.Class = ProfileSmooth
	case p.ADI < intermittentADI:
		p.Class = ProfileErratic
	case p.CV2 < erraticCV2:
		p.Class = ProfileIntermittent
	default:
		p.Class = ProfileLumpy
	}
	return p
}
