//go:build integration

package repository

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestLogicGraphDocument_Integration runs the logic graph store against
// PostgreSQL: the version is computed in SQL from the stored document, so only
// a database can prove what moves it and what a graph save keeps.
func TestLogicGraphDocument_Integration(t *testing.T) {
	base, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	bypass := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, bypass)
	var tenantID, companyID string
	if err := pool.QueryRow(bypass, `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	author, viewer := uuid.NewString(), uuid.NewString()
	as := func(user string) context.Context {
		return tenant.WithScope(bypass, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user, Role: "manager"})
	}
	logicKey := "it.logic." + uuid.NewString()
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM workflows_tags_mapping WHERE workflow_id IN
			(SELECT id FROM workflows WHERE tenant_id = $1 AND logic_key = $2)`, tenantID, logicKey)
		_, _ = pool.Exec(c, `DELETE FROM workflows WHERE tenant_id = $1 AND logic_key = $2`, tenantID, logicKey)
	})
	logic := NewLogicStore(pool)
	documents := NewWorkflowStore(pool)
	graphOf := func(nodeIDs ...string) wftypes.WorkflowGraph {
		graph := wftypes.WorkflowGraph{Edges: []wftypes.Edge{}}
		for _, id := range nodeIDs {
			graph.Nodes = append(graph.Nodes, wftypes.Node{ID: id, Type: "logic-input"})
		}
		return graph
	}
	storedVersion := func() string {
		t.Helper()
		version, err := logic.LogicGraphVersion(as(author), logicKey)
		if err != nil {
			t.Fatalf("read the graph version: %v", err)
		}
		return version
	}

	created, v1, err := logic.SaveLogicGraph(as(author), logicKey, graphOf("in"), "Integration rule", nil)
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	if v1 == "" || storedVersion() != v1 {
		t.Fatalf("the insert returned version %q, a read gives %q", v1, storedVersion())
	}

	// A canvas write that only moves the view (and with it the last editor)
	// leaves the definition, and therefore the version, alone.
	view := map[string]any{"viewport": map[string]any{"x": float64(40), "y": float64(-12), "zoom": 0.75}}
	doc, err := documents.GetWorkflow(as(author), created.ID)
	if err != nil {
		t.Fatalf("read the document: %v", err)
	}
	doc.View, doc.UpdatedBy, doc.UpdatedAt = view, viewer, time.Now().UTC().Truncate(time.Microsecond)
	if err := documents.UpdateWorkflow(as(viewer), doc); err != nil {
		t.Fatalf("view-only write: %v", err)
	}
	if got := storedVersion(); got != v1 {
		t.Fatalf("a view-only write moved the graph version from %q to %q", v1, got)
	}

	// So the editor's next save, based on the version it loaded, is not a
	// conflict, and it keeps the view that was stored in between.
	_, v2, err := logic.SaveLogicGraph(as(author), logicKey, graphOf("in", "out"), "Integration rule", &v1)
	if err != nil {
		t.Fatalf("save based on the loaded version after a view-only write: %v", err)
	}
	if v2 == v1 || storedVersion() != v2 {
		t.Fatalf("a changed definition must move the version: before %q, update returned %q, a read gives %q", v1, v2, storedVersion())
	}
	saved, err := documents.GetWorkflow(as(author), created.ID)
	if err != nil {
		t.Fatalf("read the document after the graph save: %v", err)
	}
	if !reflect.DeepEqual(saved.View, view) {
		t.Fatalf("the graph save lost the view: got %v, want %v", saved.View, view)
	}
	if saved.UpdatedBy != author {
		t.Fatalf("updatedBy = %q after the graph save, want its author %q", saved.UpdatedBy, author)
	}
	if len(saved.Nodes) != 2 {
		t.Fatalf("stored definition has %d nodes, want the 2 that were saved", len(saved.Nodes))
	}

	// Saving the same definition again changes nothing the version covers,
	// and a save based on the superseded version is still refused.
	_, again, err := logic.SaveLogicGraph(as(viewer), logicKey, graphOf("in", "out"), "Integration rule", &v2)
	if err != nil || again != v2 {
		t.Fatalf("re-saving the same definition: version %q (want %q), err %v", again, v2, err)
	}
	if _, _, err := logic.SaveLogicGraph(as(author), logicKey, graphOf("in"), "Integration rule", &v1); !apperr.IsConflict(err) {
		t.Fatalf("a save based on a superseded version must conflict, got %v", err)
	}
}
