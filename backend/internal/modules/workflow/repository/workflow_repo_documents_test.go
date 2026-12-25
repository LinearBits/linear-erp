package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// queryCapturePool records the list query and its arguments.
type queryCapturePool struct {
	workflowRepoFakePool
	sql  string
	args []any
}

func (p *queryCapturePool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.sql, p.args = sql, args
	return emptyWorkflowRows{}, nil
}

// recordingTx is an ambient transaction that records what is executed on it.
// Methods a test does not need are left to the nil embedded interface.
type recordingTx struct {
	pgx.Tx
	execs    []string
	execArgs [][]any
	affected func(sql string) int64
}

func (t *recordingTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.execs = append(t.execs, sql)
	t.execArgs = append(t.execArgs, args)
	n := int64(1)
	if t.affected != nil {
		n = t.affected(sql)
	}
	return pgconn.NewCommandTag("UPDATE " + string(rune('0'+n))), nil
}

func (t *recordingTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return workflowScalarRow{err: pgx.ErrNoRows}
}

func userContext(userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: userID})
}

func documentArgsContain(args []any, want any) bool {
	for _, a := range args {
		switch v := a.(type) {
		case []string:
			if w, ok := want.([]string); ok && strings.Join(v, "|") == strings.Join(w, "|") {
				return true
			}
		default:
			if a == want {
				return true
			}
		}
	}
	return false
}

func TestListWorkflowDocuments_FiltersAndPagesInSQL(t *testing.T) {
	// The page is past the end, so the total comes from the count query.
	pool := &queryCapturePool{workflowRepoFakePool: workflowRepoFakePool{row: workflowScalarRow{n: 120}}}
	store := NewWorkflowStore(pool)

	rows, total, err := store.ListWorkflowDocuments(userContext(""), DocumentFilter{
		Tags: []TagMatch{
			{Family: []string{"approvals"}},
			{Exact: []string{"entity:SalesOrder", "entity:SalesOrder:so-1"}},
		},
		Kinds:  []string{"Workflow"},
		Status: "Archived",
		Query:  "  Re'order%  ",
		Limit:  25,
		Offset: 50,
	})
	if err != nil {
		t.Fatalf("ListWorkflowDocuments: %v", err)
	}
	if len(rows) != 0 || total != 120 {
		t.Fatalf("rows=%d total=%d, want an empty page that still reports the 120 matches", len(rows), total)
	}

	for _, fragment := range []string{
		"workflows.tenant_id = $1", "workflows.company_id = $2",
		"jsonb_array_elements_text", "starts_with(t.tag, f.tag || ':')",
		"= ANY(", "position(", "LIMIT $", "OFFSET $",
		"LEFT JOIN LATERAL", "workflow_executions", "workflow_shares",
	} {
		if !strings.Contains(pool.sql, fragment) {
			t.Errorf("list SQL is missing %q", fragment)
		}
	}
	for _, want := range []any{
		"tenant-1", "company-1",
		[]string{"approvals"},
		[]string{"entity:SalesOrder", "entity:SalesOrder:so-1"},
		[]string{"workflow"},
		"archived",
		"re'order%",
		25, 50,
	} {
		if !documentArgsContain(pool.args, want) {
			t.Errorf("list arguments %v are missing %v", pool.args, want)
		}
	}
	// Every user value is bound, never spliced into the statement.
	for _, literal := range []string{"approvals", "SalesOrder", "archived", "order"} {
		if strings.Contains(pool.sql, literal) {
			t.Errorf("list SQL contains the user value %q", literal)
		}
	}
}

// The list reads the list fields from the columns generated out of the graph,
// never the graph itself, and counts nothing a short page already tells.
func TestListWorkflowDocuments_ReadsNoGraphAndCountsOnlyWhenNeeded(t *testing.T) {
	pool := &queryCapturePool{workflowRepoFakePool: workflowRepoFakePool{row: workflowScalarRow{n: 99}}}
	_, total, err := NewWorkflowStore(pool).ListWorkflowDocuments(userContext(""), DocumentFilter{Limit: 5000})
	if err != nil {
		t.Fatalf("ListWorkflowDocuments: %v", err)
	}
	if total != 0 {
		t.Fatalf("total = %d, want the 0 rows of a short first page, not a count", total)
	}
	if strings.Contains(pool.sql, "workflows.data->") || strings.Contains(pool.sql, "OVER()") {
		t.Fatalf("list SQL reads the stored graph or counts every match: %s", pool.sql)
	}
	for _, column := range []string{"workflows.data_tags", "workflows.data_status", "workflows.data_representation", "workflows.data_updated_by"} {
		if !strings.Contains(pool.sql, column) {
			t.Errorf("list SQL does not read %s", column)
		}
	}
}

// An entity filter keeps the workflows linked to the record or its type by
// tag, and the ones started by an event about the type.
func TestListWorkflowDocuments_EntityFilter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		entity EntityFilter
		args   []any
	}{
		{"record", EntityFilter{Type: "Product", ID: "p-1"}, []any{
			[]string{"entity:Product", "entity:Product:p-1"}, []string{},
		}},
		{"type", EntityFilter{Type: "Product"}, []any{
			[]string{}, []string{"entity:Product"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := &queryCapturePool{}
			entity := tc.entity
			if _, _, err := NewWorkflowStore(pool).ListWorkflowDocuments(userContext(""), DocumentFilter{Entity: &entity}); err != nil {
				t.Fatalf("ListWorkflowDocuments: %v", err)
			}
			for _, want := range append(tc.args, []string{"product"}) {
				if !documentArgsContain(pool.args, want) {
					t.Errorf("arguments %v are missing %v", pool.args, want)
				}
			}
			for _, fragment := range []string{"lower(workflows.trigger) = ANY(", "split_part(lower(workflows.trigger), '.', 1) = ANY(", "<> ALL("} {
				if !strings.Contains(pool.sql, fragment) {
					t.Errorf("list SQL is missing %q", fragment)
				}
			}
			if strings.Contains(pool.sql, "Product") {
				t.Errorf("list SQL contains the entity type instead of binding it")
			}
		})
	}
}

// documentPageSubquery splits the list SQL into the subquery that picks the
// page, the text between "FROM (" and ") page", and the statement around it.
func documentPageSubquery(t *testing.T, sql string) (page, around string) {
	t.Helper()
	end := strings.Index(sql, ") page")
	if end < 0 {
		t.Fatalf("list SQL has no page subquery: %s", sql)
	}
	depth := 0
	for i := end; i >= 0; i-- {
		switch sql[i] {
		case ')':
			depth++
		case '(':
			if depth--; depth == 0 {
				return sql[i+1 : end], sql[:i] + sql[end+1:]
			}
		}
	}
	t.Fatalf("list SQL has an unbalanced page subquery: %s", sql)
	return "", ""
}

// The filter and the row limit belong to the subquery that picks the page; owner, sharing and last run are joined onto
// its rows. Joined before the limit, the last-run lookup runs for every
// matching workflow to return one page (TestWorkflowDocuments_Integration
// measures the same on PostgreSQL).
func TestListWorkflowDocuments_JoinsOntoThePageOnly(t *testing.T) {
	pool := &queryCapturePool{}
	filter := DocumentFilter{Query: "reorder", Limit: 20}
	if _, _, err := NewWorkflowStore(pool).ListWorkflowDocuments(userContext("user-b"), filter); err != nil {
		t.Fatalf("ListWorkflowDocuments: %v", err)
	}
	page, around := documentPageSubquery(t, pool.sql)

	for _, fragment := range []string{
		"FROM workflows WHERE workflows.tenant_id = $1 AND workflows.company_id = $2",
		"ws.visibility = 'private'", "position(",
		"ORDER BY workflows.updated_at DESC, workflows.id DESC", "LIMIT $", "OFFSET $",
	} {
		if !strings.Contains(page, fragment) {
			t.Errorf("the page subquery is missing %q", fragment)
		}
	}
	for _, fragment := range []string{"LATERAL", "workflow_executions", "workspace_members owner", "workflow_shares share"} {
		if strings.Contains(page, fragment) {
			t.Errorf("the page subquery contains %q: that lookup would run for every matching workflow", fragment)
		}
	}
	for _, fragment := range []string{
		"JOIN workflows ON workflows.id = page.id", "LEFT JOIN workspace_members owner", "LEFT JOIN workflow_shares share",
		"LEFT JOIN LATERAL", "FROM workflow_executions e",
		"ORDER BY workflows.updated_at DESC, workflows.id DESC",
	} {
		if !strings.Contains(around, fragment) {
			t.Errorf("the statement around the page subquery is missing %q", fragment)
		}
	}
	for _, fragment := range []string{"LIMIT $", "OFFSET $", "OVER()"} {
		if strings.Contains(around, fragment) {
			t.Errorf("%q is applied after the joins instead of inside the page subquery", fragment)
		}
	}
}

func TestListWorkflowDocuments_VisibilityFollowsTheCaller(t *testing.T) {
	const privateFilter = "ws.visibility = 'private'"
	cases := []struct {
		name        string
		ctx         context.Context
		wantFilter  bool
		wantUserArg string
	}{
		{name: "signed-in user", ctx: userContext("user-b"), wantFilter: true, wantUserArg: "user-b"},
		{name: "system", ctx: userContext(""), wantFilter: false},
		{name: "trigger resolution for a user", ctx: WithAutomationRead(userContext("user-b")), wantFilter: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := &queryCapturePool{}
			if _, _, err := NewWorkflowStore(pool).ListWorkflowDocuments(tc.ctx, DocumentFilter{}); err != nil {
				t.Fatalf("ListWorkflowDocuments: %v", err)
			}
			if got := strings.Contains(pool.sql, privateFilter); got != tc.wantFilter {
				t.Fatalf("private-visibility filter present = %v, want %v", got, tc.wantFilter)
			}
			if tc.wantUserArg != "" && !documentArgsContain(pool.args, tc.wantUserArg) {
				t.Fatalf("arguments %v do not bind the caller %q", pool.args, tc.wantUserArg)
			}
		})
	}
}

func TestGetWorkflow_AutomationReadSkipsPrivateVisibility(t *testing.T) {
	const privateFilter = "ws.visibility = 'private'"
	for name, tc := range map[string]struct {
		ctx  context.Context
		want bool
	}{
		"user read":       {ctx: userContext("cashier-1"), want: true},
		"automation read": {ctx: WithAutomationRead(userContext("cashier-1")), want: false},
	} {
		t.Run(name, func(t *testing.T) {
			pool := &workflowRepoFakePool{}
			_, _ = NewWorkflowStore(pool).GetWorkflow(tc.ctx, "wf-1")
			if len(pool.queries) != 1 {
				t.Fatalf("queries = %d, want 1", len(pool.queries))
			}
			if got := strings.Contains(pool.queries[0], privateFilter); got != tc.want {
				t.Fatalf("private-visibility filter present = %v, want %v", got, tc.want)
			}
		})
	}
}

// documentRowValues is one row of the document list in column order.
type documentRowValues struct {
	tags    string
	status  string
	lastRun bool
}

func (r documentRowValues) Scan(dest ...any) error {
	now := time.Date(2026, 10, 5, 9, 30, 0, 123456000, time.UTC)
	runID, runStatus, runMode := "exec-9", "completed", "manual"
	values := []any{
		"wf-1", "Reorder", "Restock low items", "manual", true, now, now,
		"automation", "", "draft", "", "user-a",
		[]byte(r.tags), r.status, "graph", "user-b", "Product",
		"Aisha Owner", "private", true, 2, "editor",
		(*string)(nil), (*string)(nil), (*string)(nil), (*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
		0, 0, 0,
	}
	if r.lastRun {
		values[22], values[23], values[24] = &runID, &runStatus, &runMode
		values[25], values[26], values[27] = &now, &now, &now
		values[28], values[29], values[30] = 12, 10, 1
	}
	if len(dest) != len(values) {
		return errors.New("scan destination count mismatch")
	}
	for i, d := range dest {
		switch ptr := d.(type) {
		case *string:
			*ptr = values[i].(string)
		case *bool:
			*ptr = values[i].(bool)
		case *int:
			*ptr = values[i].(int)
		case *[]byte:
			*ptr = values[i].([]byte)
		case *time.Time:
			*ptr = values[i].(time.Time)
		case **string:
			*ptr = values[i].(*string)
		case **time.Time:
			*ptr = values[i].(*time.Time)
		default:
			return errors.New("unsupported scan destination")
		}
	}
	return nil
}

func TestScanDocumentRow(t *testing.T) {
	row, err := scanDocumentRow(documentRowValues{tags: `["entity:SalesOrder","approvals"]`, status: "archived", lastRun: true})
	if err != nil {
		t.Fatalf("scanDocumentRow: %v", err)
	}
	wf := row.Workflow
	if len(wf.Tags) != 2 || wf.Tags[0] != "entity:SalesOrder" || wf.Status != "archived" || wf.Representation != "graph" {
		t.Fatalf("document fields stored in data were not read: %+v", wf)
	}
	if row.TriggerEntityType != "Product" {
		t.Fatalf("trigger record type not read: %q", row.TriggerEntityType)
	}
	if wf.CreatedBy != "user-a" || wf.UpdatedBy != "user-b" || row.OwnerName != "Aisha Owner" {
		t.Fatalf("owner/editor not read: createdBy=%q updatedBy=%q owner=%q", wf.CreatedBy, wf.UpdatedBy, row.OwnerName)
	}
	if row.Visibility != "private" || !row.LinkEnabled || row.Collaborators != 2 {
		t.Fatalf("sharing summary not read: %+v", row)
	}
	if row.CallerRole != "editor" {
		t.Fatalf("the caller's collaborator role was not read: %q", row.CallerRole)
	}
	if row.LastRun == nil || row.LastRun.ID != "exec-9" || row.LastRun.Status != "completed" || row.LastRun.StartedAt == nil {
		t.Fatalf("last run not read: %+v", row.LastRun)
	}
	if row.Runs != 12 || row.Succeeded != 10 || row.Failed != 1 {
		t.Fatalf("run counts not read: runs=%d succeeded=%d failed=%d", row.Runs, row.Succeeded, row.Failed)
	}

	never, err := scanDocumentRow(documentRowValues{tags: `[]`})
	if err != nil {
		t.Fatalf("scanDocumentRow without a run: %v", err)
	}
	if never.LastRun != nil {
		t.Fatalf("a workflow that never ran reports a last run: %+v", never.LastRun)
	}
	if _, err := scanDocumentRow(documentRowValues{tags: `{`}); err == nil {
		t.Fatal("malformed tags must fail the scan, not read as untagged")
	}
}

func TestDeleteWorkflow_RemovesTriggerRowsInTheSameTransaction(t *testing.T) {
	tx := &recordingTx{}
	ctx := db.ContextWithTx(userContext("user-a"), tx)

	if err := NewWorkflowStore(&workflowRepoFakePool{}).DeleteWorkflow(ctx, "wf-1"); err != nil {
		t.Fatalf("DeleteWorkflow: %v", err)
	}
	if len(tx.execs) != 1+len(workflowTriggerTables) {
		t.Fatalf("statements = %d, want the soft delete and one delete per trigger table: %v", len(tx.execs), tx.execs)
	}
	if !strings.Contains(tx.execs[0], "UPDATE workflows SET deleted_at") {
		t.Fatalf("first statement = %q, want the soft delete", tx.execs[0])
	}
	for i, table := range workflowTriggerTables {
		sql, args := tx.execs[i+1], tx.execArgs[i+1]
		if !strings.Contains(sql, "DELETE FROM "+table) || !strings.Contains(sql, "tenant_id = $2 AND company_id = $3") {
			t.Errorf("statement %d = %q, want a scoped delete from %s", i+1, sql, table)
		}
		if len(args) != 3 || args[0] != "wf-1" || args[1] != "tenant-1" || args[2] != "company-1" {
			t.Errorf("delete from %s bound %v, want workflow, tenant, company", table, args)
		}
	}
}

func TestDeleteWorkflow_UnknownWorkflowTouchesNoTriggerRows(t *testing.T) {
	tx := &recordingTx{affected: func(string) int64 { return 0 }}
	ctx := db.ContextWithTx(userContext("user-a"), tx)

	err := NewWorkflowStore(&workflowRepoFakePool{}).DeleteWorkflow(ctx, "wf-404")
	if !errors.Is(err, NotFound()) {
		t.Fatalf("DeleteWorkflow error = %v, want not found", err)
	}
	if len(tx.execs) != 1 {
		t.Fatalf("statements = %v, want only the soft delete attempt", tx.execs)
	}
}

func TestUpdateWorkflow_StoresViewAndEditorWithTheGraph(t *testing.T) {
	tx := &recordingTx{}
	ctx := db.ContextWithTx(userContext("user-b"), tx)
	now := time.Now().UTC()
	wf := &wftypes.Workflow{
		ID: "wf-1", Name: "Reorder", Trigger: wftypes.TriggerManual, UpdatedAt: now,
		Nodes:     []wftypes.Node{{ID: "n1", Type: "receive-erp-event"}},
		Edges:     []wftypes.Edge{},
		View:      map[string]any{"viewport": map[string]any{"x": 10.0, "y": -4.0, "zoom": 0.75}},
		UpdatedBy: "user-b",
	}
	if err := NewWorkflowStore(&workflowRepoFakePool{}).UpdateWorkflow(ctx, wf); err != nil {
		t.Fatalf("UpdateWorkflow: %v", err)
	}
	data, ok := tx.execArgs[0][5].([]byte)
	if !ok {
		t.Fatalf("data argument type = %T, want JSON bytes", tx.execArgs[0][5])
	}
	var stored wftypes.WorkflowGraph
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("stored data: %v", err)
	}
	viewport, _ := stored.View["viewport"].(map[string]any)
	if viewport["zoom"] != 0.75 || stored.UpdatedBy != "user-b" || len(stored.Nodes) != 1 {
		t.Fatalf("stored document = %+v, want the graph with its view and editor", stored)
	}
}

func TestUpdateWorkflow_StaleVersionIsAConflict(t *testing.T) {
	tx := &recordingTx{affected: func(string) int64 { return 0 }}
	ctx := db.ContextWithTx(userContext("user-b"), tx)
	stale := time.Now().Add(-time.Minute)

	err := NewWorkflowStore(&workflowRepoFakePool{}).UpdateWorkflow(ctx, &wftypes.Workflow{ID: "wf-1", ExpectedUpdatedAt: &stale})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("UpdateWorkflow error = %v, want the version conflict", err)
	}
	err = NewWorkflowStore(&workflowRepoFakePool{}).UpdateWorkflow(ctx, &wftypes.Workflow{ID: "wf-1"})
	if !errors.Is(err, NotFound()) {
		t.Fatalf("unversioned UpdateWorkflow on a missing row = %v, want not found", err)
	}
}

func TestSetEnabled_RecordsTheEditor(t *testing.T) {
	now := time.Now().UTC()
	pool := &setEnabledPool{workflowRepoFakePool: workflowRepoFakePool{row: workflowTimeRow{t: now}}}
	if _, err := NewWorkflowStore(pool).SetEnabled(userContext("user-b"), "wf-1", true, &now); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	if !strings.Contains(pool.sql, "jsonb_set(data, '{updatedBy}'") {
		t.Fatalf("SetEnabled SQL does not record the editor: %q", pool.sql)
	}
	if !documentArgsContain(pool.args, "user-b") {
		t.Fatalf("SetEnabled arguments %v do not bind the caller", pool.args)
	}
}

type setEnabledPool struct {
	workflowRepoFakePool
	sql  string
	args []any
}

func (p *setEnabledPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.sql, p.args = sql, args
	return p.row
}
