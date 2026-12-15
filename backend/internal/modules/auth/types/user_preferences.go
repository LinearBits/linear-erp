package types

import (
	"bytes"
	"encoding/json"
	"time"
)

// JSONHasContent reports whether raw JSON carries user-facing preference data.
func JSONHasContent(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return false
	}
	return !bytes.Equal(b, []byte("{}")) && !bytes.Equal(b, []byte("[]"))
}

// UserPreferences stores per-user UI and app settings (one row per user per tenant).
type UserPreferences struct {
	ID                      string          `json:"id"                                 db:"id"`
	TenantID                string          `json:"tenant_id"                          db:"tenant_id"`
	UserID                  string          `json:"user_id"                            db:"user_id"`
	ThemePreferences        json.RawMessage `json:"theme_preferences,omitempty"        db:"theme_preferences"`
	LayoutSettings          json.RawMessage `json:"layout_settings,omitempty"          db:"layout_settings"`
	TableColumns            json.RawMessage `json:"table_columns,omitempty"            db:"table_columns"`
	PageVisits              json.RawMessage `json:"page_visits,omitempty"              db:"page_visits"`
	ViewPreferences         json.RawMessage `json:"view_preferences,omitempty"         db:"view_preferences"`
	AppSettings             json.RawMessage `json:"app_settings,omitempty"             db:"app_settings"`
	NotificationPreferences json.RawMessage `json:"notification_preferences,omitempty" db:"notification_preferences"`
	SecuritySettings        json.RawMessage `json:"security_settings,omitempty"        db:"security_settings"`
	ProfileSettings         json.RawMessage `json:"profile_settings,omitempty"         db:"profile_settings"`
	CurrentSession          json.RawMessage `json:"current_session,omitempty"          db:"current_session"`
	PosConfig               json.RawMessage `json:"pos_config,omitempty"               db:"pos_config"`
	CreatedAt               time.Time       `json:"created_at"                         db:"created_at"`
	UpdatedAt               time.Time       `json:"updated_at"                         db:"updated_at"`
	CreatedByID             string          `json:"created_by_id,omitempty"            db:"created_by_id"`
	CreatedBy               string          `json:"created_by,omitempty"               db:"created_by"`
	IsSample                bool            `json:"is_sample"                          db:"is_sample"`
	Version                 int64           `json:"version,omitempty"                  db:"version"`
	DeletedAt               *time.Time      `json:"deleted_at,omitempty"               db:"deleted_at"`
}

// UserPreferencesPatch holds optional JSON preference updates. Only non-nil fields are merged.
type UserPreferencesPatch struct {
	ThemePreferences        *json.RawMessage
	LayoutSettings          *json.RawMessage
	TableColumns            *json.RawMessage
	PageVisits              *json.RawMessage
	ViewPreferences         *json.RawMessage
	AppSettings             *json.RawMessage
	NotificationPreferences *json.RawMessage
	SecuritySettings        *json.RawMessage
	ProfileSettings         *json.RawMessage
	CurrentSession          *json.RawMessage
	PosConfig               *json.RawMessage
}

func (p *UserPreferences) ApplyToUser(u *User) {
	if p == nil || u == nil {
		return
	}
	if JSONHasContent(p.ThemePreferences) {
		u.ThemePreferences = p.ThemePreferences
	}
	if JSONHasContent(p.LayoutSettings) {
		u.LayoutSettings = p.LayoutSettings
	}
	if JSONHasContent(p.TableColumns) {
		u.TableColumns = p.TableColumns
	}
	if JSONHasContent(p.PageVisits) {
		u.PageVisits = p.PageVisits
	}
	if JSONHasContent(p.ViewPreferences) {
		u.ViewPreferences = p.ViewPreferences
	}
	if JSONHasContent(p.AppSettings) {
		u.AppSettings = p.AppSettings
	}
	if JSONHasContent(p.NotificationPreferences) {
		u.NotificationPreferences = p.NotificationPreferences
	}
	if JSONHasContent(p.SecuritySettings) {
		u.SecuritySettings = p.SecuritySettings
	}
	if JSONHasContent(p.ProfileSettings) {
		u.ProfileSettings = p.ProfileSettings
	}
	if JSONHasContent(p.CurrentSession) {
		u.CurrentSession = p.CurrentSession
	}
	if JSONHasContent(p.PosConfig) {
		u.PosConfig = p.PosConfig
	}
}
