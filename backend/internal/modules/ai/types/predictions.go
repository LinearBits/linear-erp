package types

import (
	"strings"
	"time"
)

// PredictionRecord represents one row stored in erp.ml_predictions.
type PredictionRecord struct {
	ID         int64          `json:"id"`
	Task       string         `json:"task"`
	EntityType string         `json:"entity_type,omitempty"`
	EntityID   string         `json:"entity_id,omitempty"`
	Value      *float64       `json:"value,omitempty"`
	Score      *float64       `json:"score,omitempty"`
	Payload    map[string]any `json:"payload,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

// PredictionTaskSummary aggregates the latest state of one ML task in the company.
type PredictionTaskSummary struct {
	Task        string    `json:"task"`
	RowCount    int64     `json:"row_count"`
	AvgScore    *float64  `json:"avg_score,omitempty"`
	MaxScore    *float64  `json:"max_score,omitempty"`
	LatestValue *float64  `json:"latest_value,omitempty"`
	LatestAt    time.Time `json:"latest_at"`
}

// predictionTaskResources maps each known ML prediction task to the canonical
// RBAC resource required to view its predictions. Unknown tasks are denied by
// default (fail closed).
var predictionTaskResources = map[string]string{
	"anomaly.ap_anomaly":                "expense",
	"anomaly.payment_fraud":             "payment",
	"anomaly.pos_fraud":                 "pos",
	"anomaly.shrinkage_anomaly":         "stocklevel",
	"churn.customer_churn":              "customer",
	"customer.churn":                    "customer",
	"customer.lead_scoring":             "customer",
	"customer.ltv":                      "customer",
	"customer.segmentation":             "customer",
	"forecast.cashflow":                 "account",
	"forecast.demand":                   "stocklevel",
	"forecasting.cashflow_forecast":     "account",
	"forecasting.demand_forecast":       "stocklevel",
	"forecasting.revenue_forecast":      "account",
	"forecasting.staffing_forecast":     "employee",
	"forecasting.stockout_prediction":   "stocklevel",
	"hr.attrition":                      "employee",
	"nlp.auto_categorization":           "product",
	"nlp.semantic_search":               "product",
	"nlp.sentiment":                     "tickets",
	"nlp.ticket_triage":                 "tickets",
	"ops.delivery_eta":                  "stocklevel",
	"ops.predictive_maintenance":        "stocklevel",
	"ops.supplier_leadtime":             "stocklevel",
	"ops.yield_prediction":              "stocklevel",
	"people.attrition":                  "employee",
	"people.resume_matching":            "employee",
	"pricing.markdown_optimization":     "product",
	"pricing.price_elasticity":          "product",
	"pricing.promo_uplift":              "product",
	"recommendations.market_basket":     "sale",
	"recommendations.next_best_offer":   "sale",
	"recommendations.personalized_recs": "sale",
	"recommendations.reorder_timing":    "stocklevel",
	"vision.image_tagging":              "product",
	"vision.invoice_ocr":                "invoice",
	"vision.produce_recognition":        "product",
	"vision.qc_vision":                  "product",
}

// predictionEntityResources maps entity_type filter values to canonical RBAC resources.
var predictionEntityResources = map[string]string{
	"account":       "account",
	"bill":          "expense",
	"customer":      "customer",
	"employee":      "employee",
	"expense":       "expense",
	"invoice":       "invoice",
	"order":         "sale",
	"payment":       "payment",
	"pos":           "pos",
	"possession":    "pos",
	"product":       "product",
	"purchaseorder": "stocklevel",
	"sale":          "sale",
	"stocklevel":    "stocklevel",
	"supplier":      "stocklevel",
	"ticket":        "tickets",
	"tickets":       "tickets",
}

// PredictionTaskResource returns the RBAC resource required to view task.
// Unknown tasks return ok=false so callers deny them by default.
func PredictionTaskResource(task string) (string, bool) {
	res, ok := predictionTaskResources[strings.ToLower(strings.TrimSpace(task))]
	return res, ok
}

// KnownPredictionTasks returns all registered ML prediction task names.
func KnownPredictionTasks() []string {
	out := make([]string, 0, len(predictionTaskResources))
	for task := range predictionTaskResources {
		out = append(out, task)
	}
	return out
}

// PredictionEntityResource returns the RBAC resource required to filter
// predictions by entityType. Unknown entity types return ok=false.
func PredictionEntityResource(entityType string) (string, bool) {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(entityType), "_", ""))
	res, ok := predictionEntityResources[normalized]
	return res, ok
}
