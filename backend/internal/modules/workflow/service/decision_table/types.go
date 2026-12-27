package decision_table

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/platform/logic"
)

// Ids carried by tables that come from an inherited or installable template
// instead of a stored company row.
const (
	PlatformDefaultTableID = "platform-default"
	TenantDefaultTableID   = "tenant-default"
	TemplateTableID        = "template-table"
)

// IsSyntheticTableID reports whether id names a template table rather than a
// stored company table. A decision-table node that references one means "this
// rule's own table"; snapshots and exports leave such tables out.
func IsSyntheticTableID(id string) bool {
	id = strings.TrimSpace(id)
	return id == "" || id == TenantDefaultTableID || id == TemplateTableID || strings.HasPrefix(id, "platform-")
}

// DecisionTable is a JDM document scoped to a logic_key. The stored row is the
// company draft; production evaluates the copy inside the published revision.
type DecisionTable struct {
	ID          string          `json:"id"`
	LogicKey    string          `json:"logicKey"`
	Name        string          `json:"name,omitempty"`
	Description string          `json:"description,omitempty"`
	Content     json.RawMessage `json:"content"`
	// DraftStatus is "published" while the draft still equals the copy in
	// PublishedRevisionID and "draft" once it was edited.
	DraftStatus         string `json:"draftStatus,omitempty"`
	PublishedRevisionID string `json:"publishedRevisionId,omitempty"`
	// Version counts the writes to the draft; an update names the version it
	// was based on.
	Version   int64     `json:"version,omitempty"`
	TenantID  string    `json:"-"`
	CompanyID string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// UpsertDecisionTableRequest creates or updates a draft table. Version is the
// table version an update is based on; when set, the update is refused with a
// conflict if the stored table has moved on.
type UpsertDecisionTableRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Content     json.RawMessage `json:"content"`
	Version     *int64          `json:"version,omitempty"`
}

type EvaluateDecisionTableRequest struct {
	Input map[string]any `json:"input"`
}

type EvaluateDecisionTableResponse struct {
	Result map[string]any `json:"result"`
	// Trace is the path the engine took: each node it ran, the rows that
	// matched and the switch branches taken.
	Trace    []logic.TraceStep `json:"trace"`
	Duration string            `json:"duration,omitempty"`
}

// TablesPublished reports whether every draft table of a rule still equals its
// published copy.
func TablesPublished(tables []DecisionTable) bool {
	if len(tables) == 0 {
		return false
	}
	for _, table := range tables {
		if table.DraftStatus != "published" {
			return false
		}
	}
	return true
}

// CompanyDecisionTableSummary describes a stored company decision table for
// pickers (such as the Workflow Designer decision-table step) with publication
// state and extracted input/output columns.
type CompanyDecisionTableSummary struct {
	ID                    string `json:"id"`
	LogicKey              string `json:"logicKey"`
	Name                  string `json:"name"`
	Description           string `json:"description,omitempty"`
	DraftStatus           string `json:"draftStatus"`
	Published             bool   `json:"published"`
	HasUnpublishedChanges bool   `json:"hasUnpublishedChanges"`
	IsCustom              bool   `json:"isCustom"`
	// When says where a rule on a record or an action stands: "When a sales
	// order is created".
	When                string               `json:"when,omitempty"`
	PublishedRevisionID string               `json:"publishedRevisionId,omitempty"`
	Version             int64                `json:"version"`
	Inputs              []catalog.ColumnMeta `json:"inputs"`
	Outputs             []catalog.ColumnMeta `json:"outputs"`
	UpdatedAt           time.Time            `json:"updatedAt"`
}
