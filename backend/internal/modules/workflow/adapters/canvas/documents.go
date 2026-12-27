package canvas

import (
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// documentTimeLayout keeps the stored microseconds: a document's updatedAt is
// the version a client sends back with its next write.
const documentTimeLayout = time.RFC3339Nano

// maxDocumentsPageSize caps the size query parameter.
const maxDocumentsPageSize = 200

// maxDocumentsPage caps the page query parameter. No list has that many pages,
// so a larger number asks for the same thing: a page past the end.
const maxDocumentsPage = math.MaxInt32

// CanvasDocumentsFilter holds the query constraints of GET /canvas/documents.
// Every set field must hold; the values inside one field are alternatives.
type CanvasDocumentsFilter struct {
	// Tags each match themselves and their "tag:..." children.
	Tags   []string
	Kinds  []string
	Query  string
	Status string
	// EntityType keeps the workflows shown on records of that type and, with
	// EntityID, on that record (repository.EntityFilter has the rule).
	EntityType string
	EntityID   string
	// Page and Size select one page. Size 0 asks for every match.
	Page, Size int
}

// DocumentSharing summarises who can open a document.
type DocumentSharing struct {
	Visibility    string `json:"visibility"`
	Collaborators int    `json:"collaborators"`
	LinkEnabled   bool   `json:"linkEnabled"`
}

// DocumentLastRun is the most recent run of a document's workflow.
type DocumentLastRun struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Mode      string `json:"mode"`
	StartedAt string `json:"startedAt,omitempty"`
	EndedAt   string `json:"endedAt,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// DocumentRunStats counts a document's runs of the last seven days.
type DocumentRunStats struct {
	Runs      int `json:"runs"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

// CanvasDocumentSummary is one row in the unified document list.
type CanvasDocumentSummary struct {
	ID                  string   `json:"id"`
	Kind                string   `json:"kind"`
	Name                string   `json:"name"`
	Description         string   `json:"description,omitempty"`
	Tags                []string `json:"tags,omitempty"`
	Status              string   `json:"status,omitempty"`
	PublishedRevisionID string   `json:"publishedRevisionId,omitempty"`
	Enabled             bool     `json:"enabled"`
	Trigger             string   `json:"trigger,omitempty"`
	// TriggerEntityType is the record type the ERP-event trigger step is
	// limited to; a generic record trigger (entity.status_changed) is about it.
	TriggerEntityType string           `json:"triggerEntityType,omitempty"`
	UpdatedAt         string           `json:"updatedAt"`
	LogicKey          string           `json:"logicKey,omitempty"`
	Representation    string           `json:"representation,omitempty"`
	OwnerID           string           `json:"ownerId,omitempty"`
	OwnerName         string           `json:"ownerName,omitempty"`
	Sharing           *DocumentSharing `json:"sharing,omitempty"`
	LastRun           *DocumentLastRun `json:"lastRun,omitempty"`
	// RunStats is absent for a document that has no runs of its own (a
	// decision table).
	RunStats *DocumentRunStats `json:"runStats,omitempty"`
	// CanChange and CanShare say what the caller may do with a workflow:
	// change it (steps, on/off, delete) and decide who it is shared with.
	// Absent for a document that is not a workflow (a rule, a decision table).
	CanChange *bool `json:"canChange,omitempty"`
	CanShare  *bool `json:"canShare,omitempty"`
}

// CanvasDocumentsPage is the body of GET /canvas/documents.
type CanvasDocumentsPage struct {
	Documents []CanvasDocumentSummary   `json:"documents"`
	Meta      wftypes.ListWorkflowsMeta `json:"meta"`
}

// DecisionTableSummaryInput carries decision-table fields for document list mapping.
type DecisionTableSummaryInput struct {
	ID, LogicKey, Name, DraftStatus string
	UpdatedAt                       time.Time
}

// ParseCanvasDocumentsFilter builds list constraints from query parameters.
func ParseCanvasDocumentsFilter(values url.Values) CanvasDocumentsFilter {
	filter := CanvasDocumentsFilter{
		Tags:       values["tag"],
		Query:      values.Get("q"),
		Status:     values.Get("status"),
		EntityType: values.Get("entityType"),
		EntityID:   values.Get("entityId"),
	}
	for _, part := range strings.Split(values.Get("kind"), ",") {
		if part = strings.TrimSpace(part); part != "" {
			filter.Kinds = append(filter.Kinds, part)
		}
	}
	if size, ok := positiveInt(values.Get("size")); ok {
		filter.Size = min(size, maxDocumentsPageSize)
		filter.Page = 1
		if page, ok := positiveInt(values.Get("page")); ok {
			filter.Page = min(page, maxDocumentsPage)
		}
	}
	return filter
}

// positiveInt reads a whole number above zero from a query value. A number too
// large for an int reads as the largest one, so the caller's cap applies to it
// like to any other oversized value.
func positiveInt(raw string) (int, bool) {
	n, err := strconv.Atoi(raw)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return n, n > 0
}

// WorkflowSummaryStatus derives the canvas list status from workflow fields.
func WorkflowSummaryStatus(wf wftypes.Workflow) string {
	if wf.Kind == "logic" {
		switch wf.LogicStatus {
		case "published":
			return "published"
		case "archived":
			return "archived"
		case "":
			return "draft"
		default:
			return wf.LogicStatus
		}
	}
	if wf.Status != "" {
		return wf.Status
	}
	if wf.PublishedRevisionID != "" {
		return "published"
	}
	return "draft"
}

// WorkflowToSummary maps a workflow to a CanvasDocumentSummary.
func WorkflowToSummary(wf wftypes.Workflow) CanvasDocumentSummary {
	return CanvasDocumentSummary{
		ID:                  wf.ID,
		Kind:                canvasDocumentKind(wf.Kind),
		Name:                wf.Name,
		Description:         wf.Description,
		Tags:                wf.Tags,
		Status:              WorkflowSummaryStatus(wf),
		Enabled:             wf.Enabled,
		Trigger:             wf.Trigger,
		PublishedRevisionID: wf.PublishedRevisionID,
		UpdatedAt:           FormatDocumentTime(wf.UpdatedAt),
		LogicKey:            wf.LogicKey,
		Representation:      wf.Representation,
		OwnerID:             wf.CreatedBy,
	}
}

// FormatDocumentTime renders a timestamp of the document list.
func FormatDocumentTime(t time.Time) string {
	return t.UTC().Format(documentTimeLayout)
}

// DecisionTableToSummary maps a decision table to a CanvasDocumentSummary.
func DecisionTableToSummary(dt DecisionTableSummaryInput) CanvasDocumentSummary {
	name := dt.Name
	if name == "" {
		name = dt.LogicKey
	}
	return CanvasDocumentSummary{
		ID:             dt.ID,
		Kind:           "decision_table",
		Name:           name,
		Status:         dt.DraftStatus,
		UpdatedAt:      FormatDocumentTime(dt.UpdatedAt),
		LogicKey:       dt.LogicKey,
		Representation: "table_only",
	}
}

// IncludesDecisionTables reports whether the filter asks for table-only rules.
// They are listed only on request (kind=decision_table) and carry no tags, so
// a tag or entity filter excludes them.
func (f CanvasDocumentsFilter) IncludesDecisionTables() bool {
	if len(f.Tags) > 0 || strings.TrimSpace(f.EntityType) != "" {
		return false
	}
	for _, k := range f.Kinds {
		switch strings.TrimSpace(strings.ToLower(k)) {
		case "decision_table", "decision-table":
			return true
		}
	}
	return false
}

// DecisionTableMatchesFilter applies canvas list constraints to a table-only rule.
// Kind "logic" means process graphs (workflows.kind=logic), not decision tables.
func DecisionTableMatchesFilter(dt DecisionTableSummaryInput, filter CanvasDocumentsFilter) bool {
	if !filter.IncludesDecisionTables() {
		return false
	}
	if status := strings.TrimSpace(filter.Status); status != "" && !strings.EqualFold(status, dt.DraftStatus) {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(filter.Query))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(dt.Name), q) {
		return true
	}
	return strings.Contains(strings.ToLower(dt.LogicKey), q)
}

func canvasDocumentKind(kind string) string {
	switch kind {
	case "", "workflow", "automation":
		return "workflow"
	default:
		return kind
	}
}
