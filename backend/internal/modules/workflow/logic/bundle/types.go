package bundle

import (
	"encoding/json"
	"time"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// Bundle is the full tenant logic definition (graph + tables + schemas). For a
// company rule it is the draft the editor works on; the publication fields say
// how that draft relates to what production executes.
type Bundle struct {
	Key            string `json:"key"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Representation string `json:"representation"`
	// Status is "published" when production executes exactly this content
	// and "draft" otherwise.
	Status       string                        `json:"status"`
	Source       string                        `json:"source"`
	Graph        wftypes.WorkflowGraph         `json:"graph"`
	Tables       []decisiontable.DecisionTable `json:"tables"`
	InputSchema  json.RawMessage               `json:"inputSchema,omitempty"`
	OutputSchema json.RawMessage               `json:"outputSchema,omitempty"`
	Provenance   wftypes.TemplateProvenance    `json:"provenance,omitempty"`
	Tags         []string                      `json:"tags,omitempty"`

	// The fields of the same names in the catalog: what the table reads and
	// answers, when the rule is asked, whether its standard version is only an
	// example, and the company's switch.
	TableInputSchema  json.RawMessage         `json:"tableInputSchema,omitempty"`
	TableOutputSchema json.RawMessage         `json:"tableOutputSchema,omitempty"`
	Hook              *workflowcatalog.Hook   `json:"hook,omitempty"`
	Example           bool                    `json:"example,omitempty"`
	Switch            *workflowcatalog.Switch `json:"switch,omitempty"`

	// Steps are the steps of the graph in the order they run, for a rule that
	// has more than its table.
	Steps []Step `json:"steps,omitempty"`
	// StandardSteps reports that they are the ERP's own, wired and set up as
	// they were made. MissingSteps are those the ERP's own version has and this
	// one does not: left out, or added to the ERP after the company published.
	StandardSteps *bool  `json:"standardSteps,omitempty"`
	MissingSteps  []Step `json:"missingSteps,omitempty"`

	// GraphVersion identifies the stored draft graph; a graph save names the
	// version it was based on. Empty when the company has no draft graph.
	GraphVersion string `json:"graphVersion,omitempty"`
	// PublishedRevisionID is the company revision production executes; empty
	// when the company has none live. It is set whatever the bundle's source:
	// a company that deleted its draft rows after a publish edits the
	// inherited template again while production still runs its revision.
	PublishedRevisionID string `json:"publishedRevisionId,omitempty"`
	// PendingRevisionID is the company revision awaiting approval, if any.
	PendingRevisionID string `json:"pendingRevisionId,omitempty"`
	// HasUnpublishedChanges reports that this bundle differs from the company
	// revision production executes, or is a company draft that was never
	// published. It is false for an inherited bundle with no company revision.
	HasUnpublishedChanges bool `json:"hasUnpublishedChanges"`
	// DraftChanges lists what differs from the published revision; nil when
	// nothing does or no company revision is live.
	DraftChanges *DraftChanges `json:"draftChanges,omitempty"`
}

// Step is one step of a rule in the words of the people whose rule it is.
type Step struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	What  string `json:"what"`
	// Optional reports that the company may leave the step out. Without is
	// what happens then.
	Optional bool   `json:"optional"`
	Without  string `json:"without,omitempty"`
	// Table is the decision table the step asks.
	Table string `json:"table,omitempty"`
}

// DraftChanges is the difference between a bundle and the company's published
// revision. A table the revision has and the bundle does not is "removed".
type DraftChanges struct {
	Graph  bool          `json:"graph"`
	Tables []TableChange `json:"tables"`
}

// Table change kinds.
const (
	TableAdded    = "added"
	TableRemoved  = "removed"
	TableModified = "modified"
)

// TableChange names one decision table that differs from the published revision.
type TableChange struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Change string `json:"change"`
}

// Template is an installable starter bundle for a logic key.
type Template struct {
	ID          string   `json:"id"`
	LogicKey    string   `json:"logicKey"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Module      string   `json:"module"`
	Tags        []string `json:"tags,omitempty"`
	Source      string   `json:"source"`
	HasGraph    bool     `json:"hasGraph"`
	HasTable    bool     `json:"hasTable"`
	// Installable is false for entries that are listed for reference only:
	// a tenant-tier default already applies to every company that has no
	// override, so there is nothing to install.
	Installable bool `json:"installable"`
}

// RevisionTable is a decision table snapshot inside bundle exports and revisions.
type RevisionTable struct {
	ID          string          `json:"id"`
	Name        string          `json:"name,omitempty"`
	Description string          `json:"description,omitempty"`
	Content     json.RawMessage `json:"content"`
}

// Export is a portable logic bundle snapshot.
type Export struct {
	Version     int                   `json:"version"`
	LogicKey    string                `json:"logicKey"`
	Name        string                `json:"name,omitempty"`
	Description string                `json:"description,omitempty"`
	ExportedAt  time.Time             `json:"exportedAt"`
	Graph       wftypes.WorkflowGraph `json:"graph"`
	Tables      []RevisionTable       `json:"tables"`
}

// RevisionContent is what a logic revision snapshots and production executes.
type RevisionContent struct {
	Graph  wftypes.WorkflowGraph `json:"graph"`
	Tables []RevisionTable       `json:"tables"`
}

// Snapshot returns the stored content of a bundle: its graph and its company
// tables. Template tables (synthetic ids) are inherited, not owned, and stay out.
func Snapshot(b *Bundle) RevisionContent {
	content := RevisionContent{Graph: b.Graph}
	for _, table := range b.Tables {
		if decisiontable.IsSyntheticTableID(table.ID) {
			continue
		}
		content.Tables = append(content.Tables, RevisionTable{
			ID:          table.ID,
			Name:        table.Name,
			Description: table.Description,
			Content:     table.Content,
		})
	}
	return content
}

// UpsertGraphRequest saves the draft graph of a logic rule. Version is the
// GraphVersion the edit is based on; when set, the save is refused with a
// conflict if the stored graph has moved on.
type UpsertGraphRequest struct {
	Graph   wftypes.WorkflowGraph `json:"graph"`
	Version *string               `json:"version,omitempty"`
}

// ResetStepsRequest asks for the ERP's own steps back. LeaveOut names the
// optional ones, by type, that stay out.
type ResetStepsRequest struct {
	LeaveOut []string `json:"leaveOut,omitempty"`
	Version  *string  `json:"version,omitempty"`
}

// UpdateEntityLinksRequest updates entity link tags on a logic graph.
type UpdateEntityLinksRequest struct {
	EntityTypes []string `json:"entityTypes"`
}

// SaveTemplateRequest creates a tenant-shared logic template.
type SaveTemplateRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// UpdateTemplateRequest renames or updates the description of a saved logic template.
type UpdateTemplateRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
}
