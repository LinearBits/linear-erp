package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type emptyWorkflowRows struct{ err error }

func (r emptyWorkflowRows) Close()                                       {}
func (r emptyWorkflowRows) Err() error                                   { return r.err }
func (r emptyWorkflowRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT 0") }
func (r emptyWorkflowRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r emptyWorkflowRows) Next() bool                                   { return false }
func (r emptyWorkflowRows) Scan(...any) error                            { return errors.New("no row") }
func (r emptyWorkflowRows) Values() ([]any, error)                       { return nil, errors.New("no row") }
func (r emptyWorkflowRows) RawValues() [][]byte                          { return nil }
func (r emptyWorkflowRows) Conn() *pgx.Conn                              { return nil }
func (r emptyWorkflowRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

type workflowScalarRow struct {
	n   int
	err error
}

type workflowTimeRow struct{ t time.Time }

func (r workflowTimeRow) Scan(dest ...any) error {
	*(dest[0].(*time.Time)) = r.t
	return nil
}

func (r workflowScalarRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > 0 {
		*(dest[0].(*int)) = r.n
	}
	return nil
}

type workflowRepoFakePool struct {
	rows    pgx.Rows
	row     pgx.Row
	execTag pgconn.CommandTag
	execErr error
	queries []string
	execs   []string
}

func (p *workflowRepoFakePool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	p.queries = append(p.queries, sql)
	if p.rows != nil {
		return p.rows, nil
	}
	return emptyWorkflowRows{}, nil
}

func (p *workflowRepoFakePool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	p.queries = append(p.queries, sql)
	if p.row != nil {
		return p.row
	}
	return workflowScalarRow{err: pgx.ErrNoRows}
}

func (p *workflowRepoFakePool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execs = append(p.execs, sql)
	if p.execErr != nil {
		return pgconn.CommandTag{}, p.execErr
	}
	if p.execTag != (pgconn.CommandTag{}) {
		return p.execTag, nil
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (p *workflowRepoFakePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("transactions not implemented")
}

func (p *workflowRepoFakePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("transactions not implemented")
}

func workflowRepoTestContext() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
}

func TestWorkflowStoreReadMethodsEmptyResults(t *testing.T) {
	ctx := workflowRepoTestContext()
	pool := &workflowRepoFakePool{rows: emptyWorkflowRows{}, row: workflowScalarRow{n: 3}}
	store := NewWorkflowStore(pool)

	count, err := store.CountWorkflows(ctx)
	if err != nil || count != 3 {
		t.Fatalf("CountWorkflows count=%d err=%v", count, err)
	}
	if got, err := store.ListWorkflows(ctx, 0, 0); err != nil || len(got) != 0 {
		t.Fatalf("ListWorkflows got=%+v err=%v", got, err)
	}
	if got, err := store.ListAllWorkflowsForTriggerSync(ctx, -1, -1); err != nil || len(got) != 0 {
		t.Fatalf("ListAllWorkflowsForTriggerSync got=%+v err=%v", got, err)
	}
	if got, total, err := store.ListWorkflowDocuments(ctx, DocumentFilter{}); err != nil || len(got) != 0 || total != 0 {
		t.Fatalf("ListWorkflowDocuments got=%+v total=%d err=%v", got, total, err)
	}
	if got, err := store.ListExecutions(ctx, wftypes.ExecutionListFilter{}); err != nil || len(got.Executions) != 0 || got.Total != 3 {
		t.Fatalf("ListExecutions got=%+v err=%v", got, err)
	}
	if got, err := store.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: "wf-1", Page: 1, Size: 5}); err != nil || len(got.Executions) != 0 {
		t.Fatalf("ListExecutions filtered got=%+v err=%v", got, err)
	}
	if got, err := store.ListTemplates(ctx, "ops"); err != nil || len(got) != 0 {
		t.Fatalf("ListTemplates got=%+v err=%v", got, err)
	}
}

func TestWorkflowStoreNotFoundMapping(t *testing.T) {
	ctx := workflowRepoTestContext()
	store := NewWorkflowStore(&workflowRepoFakePool{row: workflowScalarRow{err: pgx.ErrNoRows}})
	if _, err := store.GetWorkflow(ctx, "wf-404"); err == nil {
		t.Fatal("expected GetWorkflow not found")
	}
	if _, err := store.GetExecution(ctx, "exec-404"); err == nil {
		t.Fatal("expected GetExecution not found")
	}
	if _, err := store.GetTemplate(ctx, "tpl-404"); err == nil {
		t.Fatal("expected GetTemplate not found")
	}
}

func TestWorkflowStoreDirectMutationMethods(t *testing.T) {
	ctx := workflowRepoTestContext()
	now := time.Now().UTC()
	pool := &workflowRepoFakePool{execTag: pgconn.NewCommandTag("UPDATE 1"), row: workflowTimeRow{t: now}}
	store := NewWorkflowStore(pool)

	if got, err := store.SetEnabled(ctx, "wf-1", false, nil); err != nil || !got.Equal(now) {
		t.Fatalf("SetEnabled updatedAt=%v err=%v", got, err)
	}
	cancelled, err := store.CancelExecution(ctx, "exec-1")
	if err != nil || !cancelled {
		t.Fatalf("CancelExecution cancelled=%v err=%v", cancelled, err)
	}
	tpl := &wftypes.WorkflowTemplate{
		ID: "tpl-1", TenantID: "tenant-1", CompanyID: "company-1", Name: "Template",
		Tags: []string{"ops"}, Nodes: []wftypes.Node{{ID: "n1", Type: "manual"}},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateTemplate(ctx, tpl); err != nil {
		t.Fatalf("CreateTemplate: %v", err)
	}
	if err := store.UpdateTemplate(ctx, tpl); err != nil {
		t.Fatalf("UpdateTemplate: %v", err)
	}
	if err := store.DeleteTemplate(ctx, tpl.ID); err != nil {
		t.Fatalf("DeleteTemplate: %v", err)
	}

	zero := NewWorkflowStore(&workflowRepoFakePool{execTag: pgconn.NewCommandTag("UPDATE 0")})
	if _, err := zero.SetEnabled(ctx, "wf-404", true, nil); err == nil {
		t.Fatal("expected SetEnabled not found on zero rows")
	}
	if _, err := zero.SetEnabled(ctx, "wf-1", true, &now); !apperr.IsConflict(err) {
		t.Fatalf("expected stale SetEnabled conflict, got %v", err)
	}
	if err := zero.DeleteTemplate(ctx, "tpl-404"); err == nil {
		t.Fatal("expected DeleteTemplate not found on zero rows")
	}
}

func TestTemplateLineageWritesRequireMatchingRow(t *testing.T) {
	ctx := workflowRepoTestContext()
	now := time.Now().UTC()
	prov := wftypes.TemplateProvenance{SourceVersion: 3, PlatformTemplateID: "source-1"}
	for _, tc := range []struct {
		name string
		run  func(*TemplateStore) error
	}{
		{"decision table", func(s *TemplateStore) error {
			return s.SetDecisionTableLineage(ctx, "table-1", "source-1", "platform", 3, now)
		}},
		{"logic workflow", func(s *TemplateStore) error {
			return s.SetLogicWorkflowLineage(ctx, "wf-1", prov, "pricing.resolve")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			missing := NewTemplateStore(&workflowRepoFakePool{execTag: pgconn.NewCommandTag("UPDATE 0")})
			if err := tc.run(missing); !errors.Is(err, NotFound()) {
				t.Fatalf("zero-row lineage write = %v, want not found", err)
			}
			matched := NewTemplateStore(&workflowRepoFakePool{execTag: pgconn.NewCommandTag("UPDATE 1")})
			if err := tc.run(matched); err != nil {
				t.Fatalf("matched lineage write: %v", err)
			}
		})
	}
}

type workflowCreateCaptureTx struct {
	pgx.Tx
	insertSQL  string
	insertArgs []any
	updates    int
}

func (tx *workflowCreateCaptureTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO workflows\n") {
		tx.insertSQL = sql
		tx.insertArgs = append([]any(nil), args...)
	}
	if strings.HasPrefix(sql, "UPDATE workflows") {
		tx.updates++
	}
	return pgconn.NewCommandTag("INSERT 1"), nil
}

func TestWorkflowCreateWritesTemplateLineageInInitialInsert(t *testing.T) {
	for _, tc := range []struct {
		name     string
		workflow wftypes.Workflow
		wantArgs []any
	}{
		{"template", wftypes.Workflow{
			ID: "wf-template", TenantID: "tenant-1", CompanyID: "company-1", CreatedBy: "user-1",
			Name: "Starter", Trigger: "manual", Enabled: false,
			TemplateKey: "starter-key", SourcePlatformTemplateID: "platform-1",
			SourceTenantTemplateID: "tenant-template-1", SourceTemplateVersion: 4,
		}, []any{"platform-1", "tenant-template-1", 4, "starter-key"}},
		{"plain", wftypes.Workflow{
			ID: "wf-plain", TenantID: "tenant-1", CompanyID: "company-1", CreatedBy: "user-1",
			Name: "Plain", Trigger: "manual", Enabled: true,
		}, []any{nil, nil, nil, nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &workflowCreateCaptureTx{}
			ctx := db.ContextWithTx(workflowRepoTestContext(), tx)
			if err := NewWorkflowStore(nil).CreateWorkflow(ctx, &tc.workflow); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(tx.insertSQL, "source_template_version, template_key") || len(tx.insertArgs) != 17 || tx.insertArgs[7] != tc.workflow.Enabled || tx.updates != 0 {
				t.Fatalf("workflow insert omitted initial state: sql=%q args=%v updates=%d", tx.insertSQL, tx.insertArgs, tx.updates)
			}
			for i, want := range tc.wantArgs {
				if got := tx.insertArgs[13+i]; got != want {
					t.Errorf("lineage argument %d = %v, want %v", i, got, want)
				}
			}
		})
	}
}
