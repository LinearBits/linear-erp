package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TagMatch is one group of tag conditions; a tag satisfies the group when it
// equals one of Exact, or equals one of Family or is a "name:..." child of it.
type TagMatch struct {
	Exact  []string
	Family []string
}

// DocumentFilter narrows the document list. Every set field must hold (AND);
// the values inside one field are alternatives (OR).
type DocumentFilter struct {
	Tags []TagMatch
	// Kinds are document kinds: "workflow" covers automations, any other value
	// is the stored kind.
	Kinds []string
	// Status is the document status as the list reports it (draft, published, archived).
	Status string
	// Query is a case-insensitive substring of the name, the description or a tag.
	Query string
	// Entity keeps the workflows shown on an ERP record or record type.
	Entity *EntityFilter
	// Limit bounds the page (0 = no limit); Offset skips rows.
	Limit, Offset int
}

// EntityFilter selects the workflows shown on an ERP record (ID set) or on a
// record type: the ones linked to the type (tag entity:<Type>), to that record
// (entity:<Type>:<id>) or, without an ID, to any record of the type, and the
// ones that start on an ERP event about the type (wftypes.EventEntityType).
// A workflow linked to another record of the type is not shown on this one.
type EntityFilter struct {
	Type string
	ID   string
}

// DocumentLastRun is the most recent run of a workflow.
type DocumentLastRun struct {
	ID        string
	Status    string
	Mode      string
	StartedAt *time.Time
	EndedAt   *time.Time
	CreatedAt time.Time
}

// DocumentRow is one workflow in the document list: its metadata (no graph)
// with the owner, sharing state and last run resolved in the same query.
type DocumentRow struct {
	Workflow      wftypes.Workflow
	OwnerName     string
	Visibility    string
	LinkEnabled   bool
	Collaborators int
	// CallerRole is the collaborator role the caller holds on the workflow
	// ("editor", "viewer"), or "" when they are not one of its collaborators.
	CallerRole string
	// TriggerEntityType is the record type the ERP-event trigger step is
	// limited to (its entityType input); empty for any record.
	TriggerEntityType string
	LastRun           *DocumentLastRun
	// Runs, Succeeded and Failed count the workflow's runs of the last
	// RunStatsWindow: started, finished as completed, finished as an error.
	Runs, Succeeded, Failed int
}

// RunStatsWindow is how far back a document's run counts reach.
const RunStatsWindow = "7 days"

const (
	// documentStatusExpr mirrors the status the canvas list reports: a logic
	// rule follows its publish state, an automation its stored status, then
	// whether it has a published revision. data_* columns are generated from
	// workflows.data (migration 000213), so no row's graph is read.
	documentStatusExpr = `(CASE
		WHEN COALESCE(workflows.kind,'automation') = 'logic' THEN COALESCE(NULLIF(workflows.logic_status,''),'draft')
		WHEN workflows.data_status <> '' THEN workflows.data_status
		WHEN COALESCE(workflows.published_revision_id,'') <> '' THEN 'published'
		ELSE 'draft' END)`

	// triggerEntityTypeExpr is the entityType input of the workflow's
	// ERP-event trigger step: the record type a generic record trigger
	// (entity.status_changed) is about; '' for any record.
	triggerEntityTypeExpr = `COALESCE((SELECT btrim(v.value #>> '{}') FROM jsonb_path_query(workflows.data,
		'$.nodes[*] ? (@.type == "receive-erp-event").inputs[*] ? (@.name == "entityType").value') AS v(value)
		WHERE jsonb_typeof(v.value) = 'string' LIMIT 1), '')`

	// documentKindExpr maps the stored kind to the document kind.
	documentKindExpr = `(CASE WHEN COALESCE(workflows.kind,'automation') IN ('', 'workflow', 'automation') THEN 'workflow' ELSE workflows.kind END)`

	// documentPage picks the workflows of one page. The filter, documentOrder
	// and LIMIT/OFFSET complete it.
	documentPage = `SELECT workflows.id FROM workflows`

	// documentCallerArg stands in documentColumns for the bind of the calling
	// user's id; listQuery replaces it.
	documentCallerArg = `$CALLER`

	documentOrder = ` ORDER BY workflows.updated_at DESC, workflows.id DESC`

	documentColumns = `SELECT workflows.id, COALESCE(workflows.name,''), COALESCE(workflows.description,''),
			workflows.trigger, workflows.enabled, workflows.created_at, workflows.updated_at,
			COALESCE(workflows.kind,'automation'), COALESCE(workflows.logic_key,''),
			COALESCE(workflows.logic_status,'draft'), COALESCE(workflows.published_revision_id,''),
			workflows.created_by, workflows.data_tags,
			workflows.data_status, workflows.data_representation, workflows.data_updated_by,
			` + triggerEntityTypeExpr + `,
			COALESCE(NULLIF(owner.full_name,''), owner.email, ''),
			COALESCE(share.visibility,'team'), COALESCE(share.link_enabled,false),
			(SELECT COUNT(*) FROM workflow_collaborators c
				WHERE c.workflow_id = workflows.id AND c.tenant_id = workflows.tenant_id
				  AND c.company_id = workflows.company_id),
			COALESCE((SELECT c.role FROM workflow_collaborators c
				WHERE c.workflow_id = workflows.id AND c.tenant_id = workflows.tenant_id
				  AND c.company_id = workflows.company_id AND c.user_id::text = ` + documentCallerArg + ` LIMIT 1), ''),
			last_run.id, last_run.status, last_run.mode, last_run.started_at, last_run.ended_at, last_run.created_at,
			run_stats.runs, run_stats.succeeded, run_stats.failed`

	// documentJoins load the page's workflows with their owner, sharing state
	// and last run. The last run is the first entry of the workflow's
	// newest-first run index (idx_workflow_executions_workflow_recent).
	documentJoins = ` JOIN workflows ON workflows.id = page.id
		LEFT JOIN workspace_members owner ON owner.id::text = workflows.created_by AND owner.tenant_id = workflows.tenant_id
		LEFT JOIN workflow_shares share ON share.workflow_id = workflows.id
			AND share.tenant_id = workflows.tenant_id AND share.company_id = workflows.company_id
		LEFT JOIN LATERAL (
			SELECT e.id, e.status, e.mode, e.started_at, e.ended_at, e.created_at
			FROM workflow_executions e
			WHERE e.workflow_id = workflows.id AND e.tenant_id = workflows.tenant_id
			  AND e.company_id = workflows.company_id AND e.deleted_at IS NULL
			ORDER BY e.created_at DESC, e.id DESC
			LIMIT 1
		) last_run ON true
		LEFT JOIN LATERAL (
			SELECT COUNT(*)::int AS runs,
				COUNT(*) FILTER (WHERE e.status = 'completed')::int AS succeeded,
				COUNT(*) FILTER (WHERE e.status = 'error')::int AS failed
			FROM workflow_executions e
			WHERE e.workflow_id = workflows.id AND e.tenant_id = workflows.tenant_id
			  AND e.company_id = workflows.company_id AND e.deleted_at IS NULL
			  AND e.created_at > now() - interval '` + RunStatsWindow + `'
		) run_stats ON true`
)

// documentWhere builds the WHERE clause shared by the list and its count.
type documentWhere struct {
	sql  strings.Builder
	args []any
	// caller is the user the list is read for.
	caller string
}

func (w *documentWhere) bind(v any) string {
	w.args = append(w.args, v)
	return "$" + strconv.Itoa(len(w.args))
}

func newDocumentWhere(ctx context.Context, f DocumentFilter) *documentWhere {
	scope := tenant.FromContext(ctx)
	w := &documentWhere{caller: scope.UserID}
	w.sql.WriteString(` WHERE workflows.tenant_id = ` + w.bind(scope.TenantID) +
		` AND workflows.company_id = ` + w.bind(scope.CompanyID) + ` AND workflows.deleted_at IS NULL`)

	vis, visArgs := privateVisibilityClause(ctx, len(w.args)+1)
	w.sql.WriteString(vis)
	w.args = append(w.args, visArgs...)

	for _, group := range f.Tags {
		exact, family := nonBlank(group.Exact), nonBlank(group.Family)
		if len(exact) == 0 && len(family) == 0 {
			continue
		}
		w.sql.WriteString(` AND ` + w.tagCondition(exact, family))
	}
	if e := f.Entity; e != nil && strings.TrimSpace(e.Type) != "" {
		w.sql.WriteString(` AND ` + w.entityCondition(strings.TrimSpace(e.Type), strings.TrimSpace(e.ID)))
	}
	if kinds := lowered(f.Kinds); len(kinds) > 0 {
		arg := w.bind(kinds)
		w.sql.WriteString(` AND (` + documentKindExpr + ` = ANY(` + arg + `::text[])
			OR COALESCE(workflows.kind,'automation') = ANY(` + arg + `::text[]))`)
	}
	if status := strings.ToLower(strings.TrimSpace(f.Status)); status != "" {
		w.sql.WriteString(` AND ` + documentStatusExpr + ` = ` + w.bind(status))
	}
	if query := strings.ToLower(strings.TrimSpace(f.Query)); query != "" {
		arg := w.bind(query)
		w.sql.WriteString(` AND (position(` + arg + ` in lower(COALESCE(workflows.name,''))) > 0
			OR position(` + arg + ` in lower(COALESCE(workflows.description,''))) > 0
			OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(workflows.data_tags) AS t(tag)
			           WHERE position(` + arg + ` in lower(t.tag)) > 0))`)
	}
	return w
}

// tagCondition holds when a tag of the workflow equals one of exact, or equals
// one of family or is a "name:..." child of it.
func (w *documentWhere) tagCondition(exact, family []string) string {
	return `EXISTS (SELECT 1 FROM jsonb_array_elements_text(workflows.data_tags) AS t(tag)
			WHERE t.tag = ANY(` + w.bind(exact) + `::text[])
			   OR EXISTS (SELECT 1 FROM unnest(` + w.bind(family) + `::text[]) AS f(tag)
			              WHERE t.tag = f.tag OR starts_with(t.tag, f.tag || ':')))`
}

// entityCondition holds for the workflows an EntityFilter selects: linked by
// tag, or started by an ERP event about the record type: an event the record
// type's events match, or a generic record event (entity.created, .updated,
// .status_changed) whose trigger step is limited to the type.
func (w *documentWhere) entityCondition(entityType, entityID string) string {
	typeTag := "entity:" + entityType
	var linked string
	if entityID != "" {
		linked = w.tagCondition([]string{typeTag, typeTag + ":" + entityID}, []string{})
	} else {
		linked = w.tagCondition([]string{}, []string{typeTag})
	}
	events := wftypes.EntityEventMatchFor(entityType)
	trigger := `lower(workflows.trigger)`
	return `(` + linked + `
		OR ` + trigger + ` = ANY(` + w.bind(events.Events) + `::text[])
		OR (split_part(` + trigger + `, '.', 1) = ANY(` + w.bind(events.Prefixes) + `::text[])
		    AND position('.' in ` + trigger + `) > 0
		    AND ` + trigger + ` <> ALL(` + w.bind(events.Excluded) + `::text[]))
		OR (starts_with(` + trigger + `, 'entity.')
		    AND lower(` + triggerEntityTypeExpr + `) = lower(` + w.bind(entityType) + `)))`
}

// nonBlank trims values and drops empty ones; the result is never nil so it
// binds as an empty array.
func nonBlank(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func lowered(values []string) []string {
	out := nonBlank(values)
	for i := range out {
		out[i] = strings.ToLower(out[i])
	}
	return out
}

// listQuery builds the list statement for one page (limit 0 = every match).
// The page is chosen first: a subquery applies the filter, the order and
// LIMIT/OFFSET. Owner, sharing state and last run are joined onto that page,
// so they are looked up once per returned workflow and not once per matching
// one.
func (w *documentWhere) listQuery(limit, offset int) (string, []any) {
	// The caller is bound before the page window, which stays last.
	args := append(append([]any{}, w.args...), w.caller)
	columns := strings.ReplaceAll(documentColumns, documentCallerArg, "$"+strconv.Itoa(len(args)))
	page := documentPage + w.sql.String() + documentOrder
	if limit > 0 {
		args = append(args, limit, max(offset, 0))
		page += ` LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args))
	}
	return columns + ` FROM (` + page + `) page` + documentJoins + documentOrder, args
}

// ListWorkflowDocuments returns one page of the caller's visible workflows,
// newest first, and the number of workflows the filter matches in total. The
// total is counted only when the page cannot tell it: a short page ends the
// list, so it is the rows before it plus the rows on it.
func (s *WorkflowStore) ListWorkflowDocuments(ctx context.Context, f DocumentFilter) ([]DocumentRow, int, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	where := newDocumentWhere(ctx, f)
	q, args := where.listQuery(f.Limit, f.Offset)
	rows, err := s.querier(ctx).Query(ctx, q, args...)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.list_documents.query_failed", "workflow.repository.WorkflowStore.ListWorkflowDocuments", "query", err)
		return nil, 0, fmt.Errorf("list workflow documents: %w", err)
	}
	defer rows.Close()

	var out []DocumentRow
	for rows.Next() {
		row, err := scanDocumentRow(rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.list_documents.scan_failed", "workflow.repository.WorkflowStore.ListWorkflowDocuments", "scan", err)
			return nil, 0, fmt.Errorf("scan workflow document: %w", err)
		}
		out = append(out, *row)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.list_documents.rows_err", "workflow.repository.WorkflowStore.ListWorkflowDocuments", "rows_err", err)
		return nil, 0, fmt.Errorf("list workflow documents: %w", err)
	}
	offset := max(f.Offset, 0)
	if f.Limit <= 0 || (len(out) < f.Limit && (len(out) > 0 || offset == 0)) {
		return out, offset + len(out), nil
	}
	total, err := s.countWorkflowDocuments(ctx, where)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (s *WorkflowStore) countWorkflowDocuments(ctx context.Context, where *documentWhere) (int, error) {
	var total int
	q := `SELECT COUNT(*) FROM workflows` + where.sql.String()
	if err := s.querier(ctx).QueryRow(ctx, q, where.args...).Scan(&total); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.count_documents.query_failed", "workflow.repository.WorkflowStore.countWorkflowDocuments", "query", err)
		return 0, fmt.Errorf("count workflow documents: %w", err)
	}
	return total, nil
}

func scanDocumentRow(row rowScanner) (*DocumentRow, error) {
	var (
		d       DocumentRow
		tags    []byte
		runID   *string
		status  *string
		mode    *string
		created *time.Time
		last    DocumentLastRun
	)
	w := &d.Workflow
	if err := row.Scan(
		&w.ID, &w.Name, &w.Description, &w.Trigger, &w.Enabled, &w.CreatedAt, &w.UpdatedAt,
		&w.Kind, &w.LogicKey, &w.LogicStatus, &w.PublishedRevisionID, &w.CreatedBy,
		&tags, &w.Status, &w.Representation, &w.UpdatedBy, &d.TriggerEntityType,
		&d.OwnerName, &d.Visibility, &d.LinkEnabled, &d.Collaborators, &d.CallerRole,
		&runID, &status, &mode, &last.StartedAt, &last.EndedAt, &created,
		&d.Runs, &d.Succeeded, &d.Failed,
	); err != nil {
		return nil, err
	}
	if len(tags) > 0 {
		if err := json.Unmarshal(tags, &w.Tags); err != nil {
			return nil, fmt.Errorf("unmarshal workflow tags: %w", err)
		}
	}
	if runID != nil && created != nil {
		last.ID, last.CreatedAt = *runID, *created
		if status != nil {
			last.Status = *status
		}
		if mode != nil {
			last.Mode = *mode
		}
		d.LastRun = &last
	}
	return &d, nil
}
