package types

import (
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type Tenant struct {
	store.BaseModel
	Name               string          `json:"name"                  db:"name"`
	Code               string          `json:"code"                  db:"code"`
	Host               string          `json:"host"                  db:"host"`
	Settings           json.RawMessage `json:"settings"              db:"settings"`
	IsActive           bool            `json:"is_active"             db:"is_active"`
	LogoURL            string          `json:"logo_url"              db:"logo_url"`
	SubscriptionStatus string          `json:"subscription_status"   db:"subscription_status"`
	SubscriptionPlan   string          `json:"subscription_plan"     db:"subscription_plan"`
	Industry           string          `json:"industry"              db:"industry"`
	Tags               []string        `json:"tags"                  db:"tags"`
}
