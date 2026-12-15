package types

import (
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type CustomerSegment struct {
	store.BaseModel
	Code               string          `json:"code"                db:"code"`
	Name               string          `json:"name"                db:"name"`
	Description        string          `json:"description"         db:"description"`
	Icon               string          `json:"icon"                db:"icon"`
	Color              string          `json:"color"               db:"color"`
	CustomerCount      int32           `json:"customer_count"      db:"customer_count"`
	AvgLtv             float64         `json:"avg_ltv"             db:"avg_ltv"`
	AvgOrderFrequency  float64         `json:"avg_order_frequency" db:"avg_order_frequency"`
	Characteristics    json.RawMessage `json:"characteristics"     db:"characteristics"`
	RecommendedActions json.RawMessage `json:"recommended_actions" db:"recommended_actions"`
	Status             string          `json:"status"              db:"status"`
}
