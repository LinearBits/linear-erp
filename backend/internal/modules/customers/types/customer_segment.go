package types

import (
	"encoding/json"
	"time"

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
	// Rules say who is a member, all of them or any of them as RulesMatch has
	// it. setSegmentRules sets them and works the members out.
	Rules      json.RawMessage `json:"rules"       db:"rules"`
	RulesMatch string          `json:"rules_match" db:"rules_match"`
	// RefreshedAt is when the members and the figures were last worked out, and
	// RefreshProblem why they could not be since.
	RefreshedAt    *time.Time `json:"refreshed_at"    db:"refreshed_at"`
	RefreshProblem string     `json:"refresh_problem" db:"refresh_problem"`
}
