package types

import (
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type AuditLog struct {
	store.BaseModel
	Severity          string          `json:"severity"           db:"severity"`
	Action            string          `json:"action"             db:"action"`
	Status            string          `json:"status"             db:"status"`
	EntityName        string          `json:"entity_name"        db:"entity_name"`
	EntityType        string          `json:"entity_type"        db:"entity_type"`
	EntityID          string          `json:"entity_id"          db:"entity_id"`
	UserID            string          `json:"user_id"            db:"user_id"`
	UserName          string          `json:"user_name"          db:"user_name"`
	UserEmail         string          `json:"user_email"         db:"user_email"`
	RoleID            string          `json:"role_id"            db:"role_id"`
	RoleType          string          `json:"role_type"          db:"role_type"`
	Resource          string          `json:"resource"           db:"resource"`
	ResourceAction    string          `json:"resource_action"    db:"resource_action"`
	IPAddr            string          `json:"ip_address"         db:"ip_address"`
	UserAgent         string          `json:"user_agent"         db:"user_agent"`
	RequestID         string          `json:"request_id"         db:"request_id"`
	Changes           json.RawMessage `json:"changes"            db:"changes"`
	PermissionChanges json.RawMessage `json:"permission_changes" db:"permission_changes"`
	Metadata          json.RawMessage `json:"metadata"           db:"metadata"`
	ErrorMessage      string          `json:"error_message"      db:"error_message"`
}

type Notification struct {
	store.BaseModel
	UserID     string          `json:"user_id"     db:"user_id"`
	Type       string          `json:"type"        db:"type"`
	Title      string          `json:"title"       db:"title"`
	Message    string          `json:"message"     db:"message"`
	ActorID    string          `json:"actor_id"    db:"actor_id"`
	ActorName  string          `json:"actor_name"  db:"actor_name"`
	EntityType string          `json:"entity_type" db:"entity_type"`
	EntityID   string          `json:"entity_id"   db:"entity_id"`
	EntityName string          `json:"entity_name" db:"entity_name"`
	ActionURL  string          `json:"action_url"  db:"action_url"`
	Priority   string          `json:"priority"    db:"priority"`
	IsRead     bool            `json:"is_read"     db:"is_read"`
	Tags       []string        `json:"tags"        db:"tags"`
	Metadata   json.RawMessage `json:"metadata"    db:"metadata"`
}

type SystemSettings struct {
	store.BaseModel
	Category    string          `json:"category"     db:"category"`
	Key         string          `json:"setting_key"  db:"setting_key"`
	Value       json.RawMessage `json:"setting_value" db:"setting_value"`
	DataType    string          `json:"data_type"    db:"data_type"`
	Description string          `json:"description"  db:"description"`
	IsPublic    bool            `json:"is_public"    db:"is_public"`
	IsEncrypted bool            `json:"is_encrypted" db:"is_encrypted"`
}

type Company struct {
	store.BaseModel
	Name               string          `json:"name"                db:"name"`
	LegalName          string          `json:"legal_name"          db:"legal_name"`
	Code               string          `json:"code"                db:"code"`
	Country            string          `json:"country"             db:"country"`
	Currency           string          `json:"currency"            db:"currency"`
	Timezone           string          `json:"timezone"            db:"timezone"`
	Address            string          `json:"address"             db:"address"`
	City               string          `json:"city"                db:"city"`
	State              string          `json:"state"               db:"state"`
	PostalCode         string          `json:"postal_code"         db:"postal_code"`
	Phone              string          `json:"phone"               db:"phone"`
	Email              string          `json:"email"               db:"email"`
	Website            string          `json:"website"             db:"website"`
	RegistrationNumber string          `json:"registration_number" db:"registration_number"`
	TaxID              string          `json:"tax_id"              db:"tax_id"`
	IsActive           bool            `json:"is_active"           db:"is_active"`
	Settings           json.RawMessage `json:"settings"            db:"settings"`
	Tags               []string        `json:"tags"                db:"tags"`
}
