package crud

import (
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type EntityRevision struct {
	store.BaseModel
	EntityName     string          `json:"entity_name"      db:"entity_name"`
	EntityID       string          `json:"entity_id"        db:"entity_id"`
	PreviousData   json.RawMessage `json:"previous_data"    db:"previous_data"`
	NewData        json.RawMessage `json:"new_data"         db:"new_data"`
	ChangedFields  []string        `json:"changed_fields"   db:"changed_fields"`
	EditReason     string          `json:"edit_reason"      db:"edit_reason"`
	EditedBy       string          `json:"edited_by"        db:"edited_by"`
	IsRollback     bool            `json:"is_rollback"      db:"is_rollback"`
	RollbackFromID string          `json:"rollback_from_id" db:"rollback_from_id"`
	Metadata       json.RawMessage `json:"metadata"         db:"metadata"`
}
