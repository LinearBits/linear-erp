package validate

import "math"

// NumericFitsScale checks the range and decimal places of a numeric column.
func NumericFitsScale(value float64, integerDigits, scale int) bool {
	if integerDigits < 1 || scale < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return false
	}
	limit, factor := math.Pow10(integerDigits), math.Pow10(scale)
	if math.IsInf(limit, 0) || math.IsInf(factor, 0) || math.Abs(value) >= limit {
		return false
	}
	scaled := value * factor
	if math.IsInf(scaled, 0) {
		return false
	}
	nearest := math.Round(scaled)
	if value != 0 && nearest == 0 {
		return false
	}
	tolerance := math.Max(1e-5, math.Nextafter(scaled, math.Inf(1))-scaled)
	return math.Abs(scaled-nearest) <= tolerance
}
