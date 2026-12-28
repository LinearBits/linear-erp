package service

import "math"

// modelFit is one method run over a history (oldest first).
type modelFit struct {
	// fitted[t] is the forecast of period t made from the periods before it;
	// periods before warmup have none.
	fitted []float64
	warmup int
	// ahead is the forecast h periods after the history (h ≥ 1). It can be
	// negative under a falling trend; callers floor it at zero.
	ahead func(h int) float64
	// shock is how far one period's forecast error moves the forecast j
	// periods later (the model's impulse response). The spread of an h-step
	// forecast is σ·√(1 + Σ shock(j)², j = 1..h−1). nil: the spread does not
	// widen with the horizon.
	shock func(j int) float64
}

// fitMovingAverage forecasts every period with the mean of the window before
// it.
func fitMovingAverage(history []float64, window int) modelFit {
	n := len(history)
	window = max(window, 1)
	mean := func(end int) float64 {
		start := max(0, end-window)
		if end == start {
			return 0
		}
		var sum float64
		for _, v := range history[start:end] {
			sum += v
		}
		return sum / float64(end-start)
	}
	fitted := make([]float64, n)
	for t := 1; t < n; t++ {
		fitted[t] = mean(t)
	}
	next := mean(n)
	return modelFit{fitted: fitted, warmup: 1, ahead: func(int) float64 { return next }}
}

// fitSmoothing is simple exponential smoothing: a level seeded with the first
// period and moved alpha of the way to each later one.
func fitSmoothing(history []float64, alpha float64) modelFit {
	n := len(history)
	fitted := make([]float64, n)
	if n == 0 {
		return modelFit{fitted: fitted, warmup: 1, ahead: func(int) float64 { return 0 }}
	}
	level := history[0]
	for t := 1; t < n; t++ {
		fitted[t] = level
		level = alpha*history[t] + (1-alpha)*level
	}
	return modelFit{
		fitted: fitted, warmup: 1,
		ahead: func(int) float64 { return level },
		shock: func(int) float64 { return alpha },
	}
}

// dampedSum is phi + phi² + … + phi^h: how many periods of trend an h-step
// forecast adds when the trend is damped by phi each period.
func dampedSum(phi float64, h int) float64 {
	if phi >= 1 {
		return float64(h)
	}
	return phi * (1 - math.Pow(phi, float64(h))) / (1 - phi)
}

// fitHolt is Holt's linear trend method with a damped trend. Each period's
// error e moves the level by alpha·e and the trend by alpha·beta·e; the trend
// shrinks by phi every period (phi = 1: no damping). The level and trend
// start on the least-squares line through the first periods, so one noisy
// first period does not set the course.
func fitHolt(history []float64, alpha, beta, phi float64) modelFit {
	n := len(history)
	if n < 2 {
		return fitSmoothing(history, alpha)
	}
	trendGain := alpha * beta
	level, trend := openingLine(history)
	fitted := make([]float64, n)
	for t := 1; t < n; t++ {
		forecast := level + phi*trend
		fitted[t] = forecast
		e := history[t] - forecast
		level = forecast + alpha*e
		trend = phi*trend + trendGain*e
	}
	return modelFit{
		fitted: fitted, warmup: 1,
		ahead: func(h int) float64 { return level + dampedSum(phi, h)*trend },
		shock: func(j int) float64 { return alpha + trendGain*dampedSum(phi, j) },
	}
}

// openingLine is the least-squares line through the first periods (up to
// six): its value at the first period and its slope.
func openingLine(history []float64) (level, slope float64) {
	k := min(len(history), 6)
	if k < 2 {
		if k == 1 {
			return history[0], 0
		}
		return 0, 0
	}
	meanT := float64(k-1) / 2
	var meanY float64
	for _, v := range history[:k] {
		meanY += v
	}
	meanY /= float64(k)
	var num, den float64
	for t, v := range history[:k] {
		dt := float64(t) - meanT
		num += dt * (v - meanY)
		den += dt * dt
	}
	slope = num / den
	return meanY - slope*meanT, slope
}

// fitHoltWinters is the additive Holt-Winters method: a level, a damped trend
// and one seasonal offset per position in a season of m periods. Each period's
// error e moves the level by alpha·e, the trend by alpha·beta·e and that
// position's offset by gamma·(1−alpha)·e (the scaling keeps the seasonal
// update inside the method's stable region for any gamma up to 1).
//
// It needs two full seasons. The opening level and trend come from the first
// two seasons' means; the opening offsets are each position's mean distance
// from its season's trend line, centred on zero. ok is false when the history
// is too short or m < 2.
func fitHoltWinters(history []float64, alpha, beta, gamma, phi float64, m int) (fit modelFit, ok bool) {
	n := len(history)
	if m < 2 || n < 2*m {
		return modelFit{}, false
	}
	trendGain := alpha * beta
	seasonGain := gamma * (1 - alpha)

	seasonMean := func(k int) float64 {
		var sum float64
		for _, v := range history[k*m : (k+1)*m] {
			sum += v
		}
		return sum / float64(m)
	}
	trend := (seasonMean(1) - seasonMean(0)) / float64(m)
	// A season's mean sits at its middle, (m−1)/2 periods after its start; the
	// level one period before the history is that much plus one trend step back.
	mid := float64(m-1) / 2
	level := seasonMean(0) - trend*(mid+1)

	seasons := n / m
	offsets := make([]float64, m)
	for k := 0; k < seasons; k++ {
		mean := seasonMean(k)
		for i := 0; i < m; i++ {
			offsets[i] += history[k*m+i] - (mean + trend*(float64(i)-mid))
		}
	}
	var offsetMean float64
	for i := range offsets {
		offsets[i] /= float64(seasons)
		offsetMean += offsets[i]
	}
	offsetMean /= float64(m)
	for i := range offsets {
		offsets[i] -= offsetMean
	}

	fitted := make([]float64, n)
	for t := 0; t < n; t++ {
		pos := t % m
		forecast := level + phi*trend + offsets[pos]
		fitted[t] = forecast
		e := history[t] - forecast
		level = level + phi*trend + alpha*e
		trend = phi*trend + trendGain*e
		offsets[pos] += seasonGain * e
	}
	return modelFit{
		fitted: fitted,
		// The opening state is read off the first season, so its forecasts
		// are not made from earlier periods alone.
		warmup: m,
		ahead: func(h int) float64 {
			return level + dampedSum(phi, h)*trend + offsets[(n-1+h)%m]
		},
		shock: func(j int) float64 {
			c := alpha + trendGain*dampedSum(phi, j)
			if j%m == 0 {
				c += seasonGain
			}
			return c
		},
	}, true
}

// fitCroston is Croston's method for demand that arrives in occasional
// periods, with the Syntetos-Boylan correction. It smooths the size of a
// demand and the gap between demands separately, each only in the periods
// that have demand, and forecasts the rate (1 − alpha/2) · size / gap per
// period.
//
// The size starts at the first demand and the gap at the distance between the
// first two: one demand says how much sells, not how often, so periods up to
// the second demand have no forecast. A history with a single demand is
// forecast as that demand spread over the periods since it, or up to it when
// that is longer.
func fitCroston(history []float64, alpha float64) modelFit {
	n := len(history)
	fitted := make([]float64, n)
	first := -1
	firstVal := 0.0
	for t, v := range history {
		if v > 0 {
			first, firstVal = t, v
			break
		}
	}
	if first < 0 || first >= len(history) {
		return modelFit{fitted: fitted, warmup: n, ahead: func(int) float64 { return 0 }}
	}
	size, gap := firstVal, 0.0
	rate := func() float64 { return (1 - alpha/2) * size / gap }
	sinceDemand, warmup := 0, n
	for t := first + 1; t < n; t++ {
		if gap > 0 {
			fitted[t] = rate()
		}
		sinceDemand++
		if history[t] > 0 {
			size = alpha*history[t] + (1-alpha)*size
			if gap == 0 {
				gap, warmup = float64(sinceDemand), t+1
			} else {
				gap = alpha*float64(sinceDemand) + (1-alpha)*gap
			}
			sinceDemand = 0
		}
	}
	if gap == 0 {
		// One sale is all that is known: it happened once in the periods
		// since it, or once in the periods up to it, whichever is the longer
		// (a first sale in the latest period is not a sale every period).
		gap = float64(max(n-first, first+1))
	}
	next := rate()
	return modelFit{fitted: fitted, warmup: warmup, ahead: func(int) float64 { return next }}
}

// fitModel runs the method p names. ok is false when the history cannot
// support it (Holt-Winters without two full seasons).
func fitModel(history []float64, p ForecastParams) (modelFit, bool) {
	switch p.ModelType {
	case ModelMovingAverage:
		return fitMovingAverage(history, p.Window), true
	case ModelHoltLinear:
		return fitHolt(history, p.Alpha, p.Beta, phiOrDefault(p.Phi)), true
	case ModelHoltWinters:
		return fitHoltWinters(history, p.Alpha, p.Beta, p.Gamma, phiOrDefault(p.Phi), p.SeasonLength)
	case ModelCroston:
		return fitCroston(history, p.Alpha), true
	default:
		return fitSmoothing(history, p.Alpha), true
	}
}

// DefaultTrendDamping keeps a fitted trend from running on forever: each
// period ahead adds 98% of the step before it.
const DefaultTrendDamping = 0.98

func phiOrDefault(phi float64) float64 {
	if phi <= 0 || phi > 1 {
		return DefaultTrendDamping
	}
	return phi
}
