package types

import "time"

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
