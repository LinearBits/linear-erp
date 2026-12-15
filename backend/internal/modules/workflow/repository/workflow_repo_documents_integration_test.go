//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// planNode is the part of an EXPLAIN (ANALYZE, FORMAT JSON) plan node the
// document list test reads.
type planNode struct {
	Relation string     `json:"Relation Name"`
	Loops    float64    `json:"Actual Loops"`
	Plans    []planNode `json:"Plans"`
}

// scans returns how often the plan under n scanned the relation, or -1 when it
// never appears in the plan.
func (n planNode) scans(relation string) int {
	loops := -1
	if n.Relation == relation {
		loops = int(n.Loops)
	}
	for _, child := range n.Plans {
		loops = max(loops, child.scans(relation))
	}
	return loops
}

// lastRunLookups executes the document list for f and returns how many times
// PostgreSQL searched workflow_executions for a last run.
func lastRunLookups(ctx context.Context, t *testing.T, pool *pgxpool.Pool, f DocumentFilter) int {
	t.Helper()
	q, args := newDocumentWhere(ctx, f).listQuery(f.Limit, f.Offset)
	var raw []byte
	if err := pool.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+q, args...).Scan(&raw); err != nil {
		t.Fatalf("explain the document list: %v", err)
	}
	var plans []struct {
		Plan planNode `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &plans); err != nil || len(plans) != 1 {
		t.Fatalf("read the document list plan (%d plans): %v", len(plans), err)
	}
	return plans[0].Plan.scans("workflow_executions")
}

// TestWorkflowDocuments_Integration runs the document list, the versioned
// writes and the delete against PostgreSQL: the list's filters, visibility,
// paging and joins live in SQL, so only a database can prove them.
func TestWorkflowDocuments_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	bypass := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, bypass)
	var tenantID, companyID string
	if err := pool.QueryRow(bypass, `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	owner, other := uuid.NewString(), uuid.NewString()
	as := func(user string) context.Context {
		return tenant.WithScope(bypass, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user, Role: "manager"})
	}
	store := NewWorkflowStore(pool)

	// Every workflow of this run carries runTag, so the assertions hold in a
	// database that already has other workflows.
	runTag := "it-" + uuid.NewString()
	scoped := func(f DocumentFilter) DocumentFilter {
		f.Tags = append(f.Tags, TagMatch{Exact: []string{runTag}})
		return f
	}
	var created []string
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		for _, id := range created {
			_, _ = pool.Exec(c, `DELETE FROM workflow_executions WHERE workflow_id = $1`, id)
			_, _ = pool.Exec(c, `DELETE FROM workflow_scheduled_triggers WHERE workflow_id = $1`, id)
			_, _ = pool.Exec(c, `DELETE FROM workflows_tags_mapping WHERE workflow_id = $1`, id)
			_, _ = pool.Exec(c, `DELETE FROM workflow_shares WHERE workflow_id = $1`, id)
			_, _ = pool.Exec(c, `DELETE FROM workflows WHERE id = $1`, id)
		}
		_, _ = pool.Exec(c, `DELETE FROM workflow_tags WHERE tenant_id = $1 AND company_id = $2 AND name = $3`, tenantID, companyID, runTag)
	})
	base0 := time.Now().UTC().Truncate(time.Microsecond)
	create := func(name, status string, age time.Duration, tags ...string) *wftypes.Workflow {
		t.Helper()
		wf := &wftypes.Workflow{
			ID: uuid.NewString(), Name: name, Description: "integration " + name, Trigger: wftypes.TriggerManual,
			Kind: "automation", Status: status, Tags: append([]string{runTag}, tags...),
			Nodes: []wftypes.Node{}, Edges: []wftypes.Edge{},
			View:     map[string]any{"viewport": map[string]any{"zoom": 0.5}},
			TenantID: tenantID, CompanyID: companyID, CreatedBy: owner, UpdatedBy: owner,
			CreatedAt: base0.Add(-age), UpdatedAt: base0.Add(-age),
		}
		if err := store.CreateWorkflow(as(owner), wf); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		created = append(created, wf.ID)
		return wf
	}
	typeLinked := create("Order Approvals", "draft", 3*time.Minute, "entity:SalesOrder", "approvals")
	recordOne := create("Order one reminder", "archived", 2*time.Minute, "entity:SalesOrder:so-1")
	recordTwo := create("Order two reminder", "draft", time.Minute, "entity:SalesOrder:so-2")
	for _, wf := range []*wftypes.Workflow{recordOne, recordTwo} {
		if err := store.UpsertShare(as(owner), uuid.NewString(), wf.ID, "team", false, ""); err != nil {
			t.Fatalf("share %s: %v", wf.Name, err)
		}
	}

	names := func(ctx context.Context, f DocumentFilter) ([]string, int) {
		t.Helper()
		rows, total, err := store.ListWorkflowDocuments(ctx, scoped(f))
		if err != nil {
			t.Fatalf("ListWorkflowDocuments(%+v): %v", f, err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.Workflow.Name)
		}
		return out, total
	}
	expect := func(label string, ctx context.Context, f DocumentFilter, want ...string) {
		t.Helper()
		got, total := names(ctx, f)
		sort.Strings(got)
		sort.Strings(want)
		if len(got) != len(want) || total != len(want) {
			t.Fatalf("%s: got %v (total %d), want %v", label, got, total, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v, want %v", label, got, want)
			}
		}
	}

	expect("no filter", as(owner), DocumentFilter{}, typeLinked.Name, recordOne.Name, recordTwo.Name)
	expect("entity type", as(owner), DocumentFilter{Tags: []TagMatch{{Family: []string{"entity:SalesOrder"}}}},
		typeLinked.Name, recordOne.Name, recordTwo.Name)
	expect("entity record", as(owner), DocumentFilter{Tags: []TagMatch{{Exact: []string{"entity:SalesOrder", "entity:SalesOrder:so-1"}}}},
		typeLinked.Name, recordOne.Name)
	expect("tag", as(owner), DocumentFilter{Tags: []TagMatch{{Family: []string{"approvals"}}}}, typeLinked.Name)
	expect("tag and entity are both required", as(owner), DocumentFilter{Tags: []TagMatch{
		{Family: []string{"approvals"}}, {Exact: []string{"entity:SalesOrder:so-1"}},
	}})
	expect("status", as(owner), DocumentFilter{Status: "archived"}, recordOne.Name)
	expect("kind", as(owner), DocumentFilter{Kinds: []string{"workflow"}}, typeLinked.Name, recordOne.Name, recordTwo.Name)
	expect("other kind", as(owner), DocumentFilter{Kinds: []string{"logic"}})
	expect("query on the name, any case", as(owner), DocumentFilter{Query: "ORDER ONE"}, recordOne.Name)
	expect("query on a tag", as(owner), DocumentFilter{Query: "so-2"}, recordTwo.Name)
	expect("query with LIKE wildcards is literal", as(owner), DocumentFilter{Query: "%"})
	expect("another user does not get the private workflow", as(other), DocumentFilter{}, recordOne.Name, recordTwo.Name)
	expect("a trigger read ignores the caller's visibility", WithAutomationRead(as(other)), DocumentFilter{},
		typeLinked.Name, recordOne.Name, recordTwo.Name)

	// Paging: newest first, the total is the whole match on every page.
	page1, total := names(as(owner), DocumentFilter{Limit: 2})
	if total != 3 || len(page1) != 2 || page1[0] != recordTwo.Name || page1[1] != recordOne.Name {
		t.Fatalf("page 1 = %v (total %d), want the two newest of 3", page1, total)
	}
	page2, total := names(as(owner), DocumentFilter{Limit: 2, Offset: 2})
	if total != 3 || len(page2) != 1 || page2[0] != typeLinked.Name {
		t.Fatalf("page 2 = %v (total %d), want the oldest of 3", page2, total)
	}
	if past, total := names(as(owner), DocumentFilter{Limit: 2, Offset: 10}); len(past) != 0 || total != 3 {
		t.Fatalf("a page past the end = %v (total %d), want no rows and total 3", past, total)
	}
	// The last-run lookup follows the page, not the match: two of the three
	// matching workflows are returned, so it runs twice.
	if got := lastRunLookups(as(owner), t, pool, scoped(DocumentFilter{Limit: 2})); got != 2 {
		t.Fatalf("last-run lookups for a page of 2 out of 3 matches = %d, want 2 (one per returned workflow)", got)
	}

	// Last run, sharing and editor come back with the row.
	for i, status := range []string{"completed", "error"} {
		if _, err := pool.Exec(bypass, `INSERT INTO workflow_executions
			(id, tenant_id, company_id, workflow_id, status, mode, started_at, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,'manual',$6,$6,$6)`,
			uuid.NewString(), tenantID, companyID, typeLinked.ID, status, base0.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("seed execution: %v", err)
		}
	}
	rows, _, err := store.ListWorkflowDocuments(as(owner), scoped(DocumentFilter{Tags: []TagMatch{{Family: []string{"approvals"}}}}))
	if err != nil || len(rows) != 1 {
		t.Fatalf("list the approvals workflow: rows=%d err=%v", len(rows), err)
	}
	doc := rows[0]
	if doc.LastRun == nil || doc.LastRun.Status != "error" || doc.LastRun.Mode != "manual" || doc.LastRun.StartedAt == nil {
		t.Fatalf("last run = %+v, want the newest run (error)", doc.LastRun)
	}
	if doc.Visibility != "private" || doc.Collaborators != 0 || doc.Workflow.UpdatedBy != owner || doc.Workflow.CreatedBy != owner {
		t.Fatalf("document = %+v, want a private workflow owned and last edited by its creator", doc)
	}
	if len(doc.Workflow.Tags) != 3 || doc.Workflow.Status != "draft" {
		t.Fatalf("tags/status = %v/%q, want them read from the stored document", doc.Workflow.Tags, doc.Workflow.Status)
	}

	// The view round-trips; a toggle records its editor and moves the version.
	loaded, err := store.GetWorkflow(as(owner), typeLinked.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if viewport, _ := loaded.View["viewport"].(map[string]any); viewport["zoom"] != 0.5 {
		t.Fatalf("view after load = %v, want the saved viewport", loaded.View)
	}
	toggledAt, err := store.SetEnabled(as(other), typeLinked.ID, true, &loaded.UpdatedAt)
	if err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	toggled, err := store.GetWorkflow(as(owner), typeLinked.ID)
	if err != nil || !toggled.Enabled || toggled.UpdatedBy != other || !toggled.UpdatedAt.Equal(toggledAt) {
		t.Fatalf("after toggle: %+v err=%v, want enabled, edited by the toggling user", toggled, err)
	}
	if viewport, _ := toggled.View["viewport"].(map[string]any); viewport["zoom"] != 0.5 {
		t.Fatalf("the toggle damaged the stored document: view=%v", toggled.View)
	}

	// Writes based on the version before the toggle are conflicts.
	if _, err := store.SetEnabled(as(owner), typeLinked.ID, false, &loaded.UpdatedAt); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale SetEnabled = %v, want the version conflict", err)
	}
	stale := *toggled
	stale.Name = "stale write"
	stale.ExpectedUpdatedAt = &loaded.UpdatedAt
	stale.UpdatedAt = time.Now().UTC()
	if err := store.UpdateWorkflow(as(owner), &stale); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale UpdateWorkflow = %v, want the version conflict", err)
	}

	// Deleting a workflow removes its trigger rows with it.
	if _, err := pool.Exec(bypass, `INSERT INTO workflow_scheduled_triggers
		(workflow_id, tenant_id, company_id, schedule_expression, active) VALUES ($1,$2,$3,'0 0 * * 0',true)`,
		typeLinked.ID, tenantID, companyID); err != nil {
		t.Fatalf("seed schedule row: %v", err)
	}
	if err := store.DeleteWorkflow(as(owner), typeLinked.ID); err != nil {
		t.Fatalf("DeleteWorkflow: %v", err)
	}
	var left int
	if err := pool.QueryRow(bypass, `SELECT COUNT(*) FROM workflow_scheduled_triggers WHERE workflow_id = $1`, typeLinked.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("schedule rows after delete = %d (err %v), want none", left, err)
	}
	expect("after delete", as(owner), DocumentFilter{}, recordOne.Name, recordTwo.Name)
}
