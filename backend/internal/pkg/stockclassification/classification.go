// Package stockclassification provides shared reorder/low-stock threshold logic
// used by catalog stats and inventory alerting without cross-module imports.
package stockclassification

// Classification is the result of classifying a stock position against its
// reorder point and safety stock thresholds.
type Classification struct {
	AlertType string
	Severity  string
	Deficit   float64
	Alerting  bool
}

// Classify applies the standard reorder/low-stock rule.
func Classify(quantityOnHand, reorderPoint, safetyStock float64) Classification {
	switch {
	case quantityOnHand < 0:
		return Classification{AlertType: "negative_stock", Severity: "critical", Alerting: true}
	case quantityOnHand == 0:
		return Classification{AlertType: "out_of_stock", Severity: "critical", Alerting: true}
	case reorderPoint > 0 && quantityOnHand <= reorderPoint:
		return Classification{
			AlertType: "low_stock",
			Severity:  "high",
			Deficit:   reorderPoint - quantityOnHand,
			Alerting:  true,
		}
	case safetyStock > 0 && quantityOnHand <= safetyStock:
		return Classification{AlertType: "below_safety", Severity: "medium", Alerting: true}
	default:
		return Classification{}
	}
}

// IsLowStock reports whether a stock position warrants a low-stock/reorder alert.
func IsLowStock(quantityOnHand, reorderPoint, safetyStock float64) bool {
	return Classify(quantityOnHand, reorderPoint, safetyStock).Alerting
}
