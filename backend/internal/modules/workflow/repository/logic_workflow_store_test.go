package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestGetLogicWorkflow_EmptyCompanyIDReturnsNotFoundWithoutQuery(t *testing.T) {
	pool := &workflowRepoFakePool{}
	store := NewLogicStore(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	_, err := store.GetLogicWorkflow(ctx, "sales.discount_approval")
	if err == nil {
		t.Fatal("expected not found for empty company_id")
	}
	if !errors.Is(err, NotFound()) {
		t.Fatalf("expected NotFound, got %v", err)
	}
	if len(pool.queries) != 0 {
		t.Fatalf("expected no DB query, got %d queries", len(pool.queries))
	}
}

func TestBulkGetLogicWorkflows_EmptyCompanyIDReturnsEmptyMapWithoutQuery(t *testing.T) {
	pool := &workflowRepoFakePool{}
	store := NewLogicStore(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	out, err := store.BulkGetLogicWorkflows(ctx, []string{"sales.discount_approval", "sales.credit_check"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("expected empty map, got %v", out)
	}
	if len(pool.queries) != 0 {
		t.Fatalf("expected no DB query, got %d queries", len(pool.queries))
	}
}

// graphTx is a transaction over one stored logic graph row (or none). It
// records the statements it runs in order.
type graphTx struct {
	pgx.Tx
	// storedVersion is the version of the stored draft graph; "" means no row.
	storedVersion string
	// storedData is the data column of the stored row; empty means an empty graph.
	storedData string
	// written is the data column of the last insert or update.
	written    []byte
	statements []string
}

func (tx *graphTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	tx.statements = append(tx.statements, statementKind(sql))
	return pgconn.NewCommandTag("SELECT 1"), nil
}

func (tx *graphTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	kind := statementKind(sql)
	tx.statements = append(tx.statements, kind)
	switch kind {
	case "read":
		if tx.storedVersion == "" {
			return valuesRow{err: pgx.ErrNoRows}
		}
		data := tx.storedData
		if data == "" {
			data = `{"nodes":[],"edges":[]}`
		}
		return valuesRow{values: []any{
			"wf-1", "Credit", "", "logic", "logic", true, []byte(data), "published",
			time.Unix(1, 0), time.Unix(2, 0), "sales.credit_check", tx.storedVersion,
		}}
	default:
		// data is the first argument of the update and the ninth of the insert.
		dataArg := 0
		if kind == "insert" {
			dataArg = 8
		}
		tx.written, _ = args[dataArg].([]byte)
		tx.storedVersion = "v-after-" + kind
		return valuesRow{values: []any{tx.storedVersion}}
	}
}

func statementKind(sql string) string {
	switch {
	case strings.Contains(sql, "pg_advisory_xact_lock"):
		return "lock"
	case strings.Contains(sql, "INSERT INTO workflows"):
		return "insert"
	case strings.Contains(sql, "UPDATE workflows"):
		return "update"
	default:
		return "read"
	}
}

// valuesRow scans fixed values into the destinations.
type valuesRow struct {
	values []any
	err    error
}

func (r valuesRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.values) {
		return fmt.Errorf("scan: %d destinations for %d values", len(dest), len(r.values))
	}
	for i, d := range dest {
		reflect.ValueOf(d).Elem().Set(reflect.ValueOf(r.values[i]))
	}
	return nil
}

func TestSaveLogicGraph_RequiresACompany(t *testing.T) {
	pool := &workflowRepoFakePool{}
	store := NewLogicStore(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "u1"})

	_, _, err := store.SaveLogicGraph(ctx, "sales.credit_check", wftypes.WorkflowGraph{}, "Credit", nil)
	if !errors.Is(err, ErrLogicCompanyRequired) {
		t.Fatalf("a draft written outside a company could never be read back; want ErrLogicCompanyRequired, got %v", err)
	}
	if len(pool.queries)+len(pool.execs) != 0 {
		t.Fatalf("expected no statements, got %v %v", pool.queries, pool.execs)
	}
}

func TestSaveLogicGraph_ChecksTheBaseVersionUnderTheRuleLock(t *testing.T) {
	version := func(v string) *string { return &v }
	tests := []struct {
		name          string
		storedVersion string
		baseVersion   *string
		wantConflict  bool
		wantWrite     string
	}{
		{name: "unconditional save updates the stored graph", storedVersion: "v1", wantWrite: "update"},
		{name: "unconditional first save inserts", wantWrite: "insert"},
		{name: "save based on the stored version updates", storedVersion: "v1", baseVersion: version("v1"), wantWrite: "update"},
		{name: "save based on an older version conflicts", storedVersion: "v2", baseVersion: version("v1"), wantConflict: true},
		{name: "first save based on no draft inserts", baseVersion: version(""), wantWrite: "insert"},
		{name: "save based on no draft conflicts once a draft exists", storedVersion: "v1", baseVersion: version(""), wantConflict: true},
		{name: "save based on a draft that is gone conflicts", baseVersion: version("v1"), wantConflict: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &graphTx{storedVersion: tt.storedVersion}
			store := NewLogicStore(&workflowRepoFakePool{})
			ctx := db.ContextWithTx(tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "tenant-1", CompanyID: "company-1", UserID: "u1",
			}), tx)

			_, saved, err := store.SaveLogicGraph(ctx, "sales.credit_check", wftypes.WorkflowGraph{}, "Credit", tt.baseVersion)

			if len(tx.statements) < 2 || tx.statements[0] != "lock" || tx.statements[1] != "read" {
				t.Fatalf("the stored graph must be read under the rule lock, got %v", tx.statements)
			}
			wrote := tx.statements[len(tx.statements)-1]
			if tt.wantConflict {
				if !errors.Is(err, ErrLogicGraphConflict) && !apperr.IsConflict(err) {
					t.Fatalf("want a conflict, got %v", err)
				}
				if wrote != "read" {
					t.Fatalf("a conflicting save must not write, got %v", tx.statements)
				}
				return
			}
			if err != nil {
				t.Fatalf("save: %v", err)
			}
			if wrote != tt.wantWrite || saved != "v-after-"+tt.wantWrite {
				t.Fatalf("want a %s returning its new version, got statements=%v version=%q", tt.wantWrite, tx.statements, saved)
			}
		})
	}
}

// The row of a logic graph is a document: the canvas view and the last editor
// live in the same column as the definition. A graph save is a write of the
// definition, so it must carry the rest of the document along.
func TestSaveLogicGraph_KeepsTheDocumentAroundTheDefinition(t *testing.T) {
	storedView := map[string]any{"viewport": map[string]any{"x": float64(10), "y": float64(20), "zoom": 0.5}}
	const stored = `{"nodes":[{"id":"old","type":"logic-input"}],"edges":[],"tags":["entity:Invoice"],` +
		`"view":{"viewport":{"x":10,"y":20,"zoom":0.5}},"updatedBy":"u0"}`
	definition := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "new", Type: "logic-input"}}, Edges: []wftypes.Edge{}}
	withView := definition
	withView.View = map[string]any{"viewport": map[string]any{"zoom": float64(2)}}
	forged := definition
	forged.UpdatedBy = "someone-else"

	tests := []struct {
		name          string
		storedVersion string
		graph         wftypes.WorkflowGraph
		wantView      map[string]any
	}{
		{name: "an edit keeps the stored view", storedVersion: "v1", graph: definition, wantView: storedView},
		{name: "an edit that carries a view replaces it", storedVersion: "v1", graph: withView, wantView: withView.View},
		{name: "an edit cannot name its own editor", storedVersion: "v1", graph: forged, wantView: storedView},
		{name: "a first save records its editor", graph: forged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &graphTx{storedVersion: tt.storedVersion, storedData: stored}
			store := NewLogicStore(&workflowRepoFakePool{})
			ctx := db.ContextWithTx(tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "tenant-1", CompanyID: "company-1", UserID: "u1",
			}), tx)

			if _, _, err := store.SaveLogicGraph(ctx, "sales.credit_check", tt.graph, "Credit", nil); err != nil {
				t.Fatalf("save: %v", err)
			}

			var written wftypes.WorkflowGraph
			if err := json.Unmarshal(tx.written, &written); err != nil {
				t.Fatalf("the stored document is not JSON: %v (%s)", err, tx.written)
			}
			if len(written.Nodes) != 1 || written.Nodes[0].ID != "new" {
				t.Fatalf("stored definition = %+v, want the saved graph", written.Nodes)
			}
			if !reflect.DeepEqual(written.View, tt.wantView) {
				t.Fatalf("stored view = %v, want %v", written.View, tt.wantView)
			}
			if written.UpdatedBy != "u1" {
				t.Fatalf("stored updatedBy = %q, want the caller u1", written.UpdatedBy)
			}
		})
	}
}

// The version a graph save is checked against is read by four statements (the
// version read, the locked read, the insert and the update). All of them must
// hash the definition only: one that hashed the whole column would hand the
// editor a version that the next read contradicts.
func TestLogicGraphVersion_IsTakenFromTheDefinitionByEveryStatement(t *testing.T) {
	if !strings.Contains(logicGraphVersion, "- 'view'") || !strings.Contains(logicGraphVersion, "- 'updatedBy'") {
		t.Fatalf("the version must leave the view and the last editor out, got %s", logicGraphVersion)
	}
	pool := &workflowRepoFakePool{}
	scope := tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "u1"}
	ctx := tenant.WithScope(context.Background(), scope)
	if _, err := NewLogicStore(pool).LogicGraphVersion(ctx, "sales.credit_check"); err != nil {
		t.Fatalf("read the version: %v", err)
	}
	// The recording transaction answers every statement with no row; only the
	// statements themselves are of interest here.
	tx := &sqlRecordingTx{}
	doc := &wftypes.Workflow{ID: "wf-1", CreatedBy: "u1"}
	_, _, _ = currentLogicWorkflow(ctx, tx, scope, "sales.credit_check")
	_, _ = insertLogicWorkflow(ctx, tx, doc)
	_, _ = updateLogicWorkflowGraph(ctx, tx, scope, doc)
	statements := append(append([]string(nil), pool.queries...), tx.statements...)
	if len(statements) != 4 {
		t.Fatalf("expected the four version statements, got %d: %v", len(statements), statements)
	}
	for _, sql := range statements {
		if strings.Count(sql, "md5(") != 1 || !strings.Contains(sql, logicGraphVersion) {
			t.Errorf("statement does not take the version from the definition:\n%s", sql)
		}
	}
}

// sqlRecordingTx records the text of every statement and answers each with no row.
type sqlRecordingTx struct {
	pgx.Tx
	statements []string
}

func (tx *sqlRecordingTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	tx.statements = append(tx.statements, sql)
	return valuesRow{err: pgx.ErrNoRows}
}
