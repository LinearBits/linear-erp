package workflow

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// triggerKeyPool answers the trigger-key query with ids and records it.
type triggerKeyPool struct {
	emptyPool
	ids     []string
	queries []string
	args    [][]any
}

func (p *triggerKeyPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.queries = append(p.queries, sql)
	p.args = append(p.args, args)
	rows := &documentRows{}
	for _, id := range p.ids {
		rows.rows = append(rows.rows, []any{id})
	}
	return rows, nil
}

// A cashier closing a POS session fires "pos.session.closed". The workflows
// bound to that trigger are found even when they are another user's private
// workflows, by one narrow query that filters enabled workflows in SQL and
// reads no graph.
func TestResolveWorkflowsByTrigger_IsOneNarrowQuery(t *testing.T) {
	pool := &triggerKeyPool{ids: []string{"wf-private"}}
	svc := newUnitService()
	svc.repo = NewRepository(pool)
	cashier := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1", UserID: "cashier-9", Role: "cashier",
	})

	matched, err := svc.ResolveWorkflowsByTrigger(cashier, " pos.session.closed ")
	if err != nil {
		t.Fatalf("ResolveWorkflowsByTrigger: %v", err)
	}
	if !slices.Equal(matched, []string{"wf-private"}) {
		t.Fatalf("matched = %v", matched)
	}
	if len(pool.queries) != 1 {
		t.Fatalf("queries = %d, want one", len(pool.queries))
	}
	q := pool.queries[0]
	if !strings.Contains(q, "w.enabled") || strings.Contains(q, "ws.visibility") || strings.Contains(q, "SELECT w.id, w.data") {
		t.Fatalf("trigger query must filter enabled workflows, skip visibility and read only ids:\n%s", q)
	}
	if args := pool.args[0]; len(args) != 3 || args[2] != "pos.session.closed" {
		t.Fatalf("args = %v, want tenant, company and the trimmed key", args)
	}
	if got, err := svc.ResolveWorkflowsByTrigger(cashier, "  "); err != nil || got != nil || len(pool.queries) != 1 {
		t.Fatalf("a blank key must resolve nothing without a query, got %v %v", got, err)
	}
}

// A user who names a trigger key reaches only the workflows they may see: a
// workflow the visibility-filtered read cannot find is dropped.
func TestResolveVisibleWorkflowsByTrigger_DropsWhatTheUserCannotSee(t *testing.T) {
	pool := &triggerKeyPool{ids: []string{"wf-hidden"}}
	svc := newUnitService()
	svc.repo = NewRepository(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1", UserID: "u-1"})

	matched, err := svc.ResolveVisibleWorkflowsByTrigger(ctx, "stock.low")
	if err != nil {
		t.Fatalf("ResolveVisibleWorkflowsByTrigger: %v", err)
	}
	if len(matched) != 0 {
		t.Fatalf("matched = %v, want the workflow the user cannot read dropped", matched)
	}
}
