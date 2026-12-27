//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// decisionScopes are two companies of one workspace and one of another, each
// with nothing decided yet.
func decisionScopes(t *testing.T) (store *LogicStore, shop, branch, stranger context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	ctx = tenant.BypassContext(ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)
	company := func(tenantID, name string) context.Context {
		companyID := uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, name, name)
		t.Cleanup(func() {
			after := context.WithoutCancel(ctx)
			_, _ = pool.Exec(after, `DELETE FROM logic_executions WHERE company_id = $1`, companyID)
			_, _ = pool.Exec(after, `DELETE FROM tenants WHERE id = $1`, tenantID)
		})
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString(), Role: "manager"})
	}
	home := uuid.NewString()
	return NewLogicStore(pool), company(home, "Shop"), company(home, "Branch"), company(uuid.NewString(), "Stranger")
}

func decision(entity, id, key string, at time.Time) *LogicExecution {
	return &LogicExecution{
		ID: uuid.NewString(), LogicKey: key, EntityType: entity, EntityID: id, Status: "ok",
		Input: json.RawMessage(`{"total": 5}`), Output: json.RawMessage(`{"allowed": true}`), CreatedAt: at,
	}
}

func decided(t *testing.T, runs []LogicExecution, err error) []string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, run := range runs {
		keys = append(keys, run.LogicKey)
	}
	return keys
}

// The page of a record shows what was decided about it, by whichever rule, and
// nothing of another record, another company or another workspace that has a
// record of the same number.
func TestRecordDecisionsStayWithTheirRecord_Integration(t *testing.T) {
	store, shop, branch, stranger := decisionScopes(t)
	at := time.Now().UTC().Truncate(time.Microsecond)
	if err := store.CreateLogicExecutionsBatch(shop, []*LogicExecution{
		decision("salesorder", "so-1", "record.salesorder.create", at.Add(-2*time.Minute)),
		decision("salesorder", "so-1", "record.salesorder.status", at),
		decision("salesorder", "so-1", "action.createSalesOrder", at.Add(-time.Minute)),
		decision("salesorder", "so-2", "record.salesorder.delete", at),
		decision("invoice", "so-1", "record.invoice.create", at),
		decision("", "", "sales.credit_check", at),
	}); err != nil {
		t.Fatal(err)
	}
	for _, other := range []context.Context{branch, stranger} {
		if err := store.CreateLogicExecution(other, decision("salesorder", "so-1", "record.salesorder.archive", at)); err != nil {
			t.Fatal(err)
		}
	}

	runs, err := store.ListRecordDecisions(shop, "salesorder", "so-1", 0)
	if got, want := decided(t, runs, err), []string{"record.salesorder.status", "action.createSalesOrder", "record.salesorder.create"}; !slices.Equal(got, want) {
		t.Fatalf("decisions = %v, want %v, the newest first", got, want)
	}
	if first := runs[0]; first.EntityType != "salesorder" || first.EntityID != "so-1" || first.WorkflowID != "" || first.Error != "" ||
		!first.CreatedAt.Equal(at) || !strings.Contains(string(first.Output), "allowed") {
		t.Fatalf("read back %+v", first)
	}
	runs, err = store.ListRecordDecisions(shop, "salesorder", "so-1", 1)
	if got := decided(t, runs, err); !slices.Equal(got, []string{"record.salesorder.status"}) {
		t.Fatalf("one decision = %v, want the latest", got)
	}
	runs, err = store.ListRecordDecisions(shop, "salesorder", "so-3", 10)
	if got := decided(t, runs, err); len(got) != 0 {
		t.Fatalf("a record nobody decided about has %v", got)
	}
	runs, err = store.ListLogicExecutions(shop, "sales.credit_check", 10)
	if got := decided(t, runs, err); !slices.Equal(got, []string{"sales.credit_check"}) || runs[0].EntityType != "" || runs[0].EntityID != "" {
		t.Fatalf("a run about no record = %+v", runs)
	}

	mine, err := store.ListRecordDecisions(branch, "salesorder", "so-1", 10)
	if err != nil || len(mine) != 1 {
		t.Fatalf("the branch has %d decisions, %v", len(mine), err)
	}
	if _, err := store.GetLogicExecution(shop, mine[0].ID); !errors.Is(err, NotFound()) {
		t.Fatalf("the shop reads a decision of its branch: %v", err)
	}
}

// A decision that cannot be stored fails the whole batch: the writer sends the
// rows again one by one and knows which of them is lost.
func TestADecisionBatchIsStoredWholeOrNotAtAll_Integration(t *testing.T) {
	store, shop, _, _ := decisionScopes(t)
	at := time.Now().UTC()
	twice := decision("salesorder", "so-1", "record.salesorder.create", at)
	if err := store.CreateLogicExecutionsBatch(shop, []*LogicExecution{twice, twice}); err == nil {
		t.Fatal("one decision was stored twice")
	}
	runs, err := store.ListRecordDecisions(shop, "salesorder", "so-1", 10)
	if got := decided(t, runs, err); len(got) != 0 {
		t.Fatalf("a refused batch left %v", got)
	}
}

// The list is read each time somebody opens the page of a record, in a table
// that grows with every write of the workspace.
func TestRecordDecisionsAreFoundByAnIndex_Integration(t *testing.T) {
	store, shop, _, _ := decisionScopes(t)
	at := time.Now().UTC()
	var batch []*LogicExecution
	for i := range 2000 {
		batch = append(batch, decision("salesorder", fmt.Sprintf("so-%d", i), "record.salesorder.create", at))
	}
	if err := store.CreateLogicExecutionsBatch(shop, batch); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(shop, `ANALYZE logic_executions`); err != nil {
		t.Skipf("this role may not analyze: %v", err)
	}
	scope := tenant.FromContext(shop)
	rows, err := store.pool.Query(shop, `EXPLAIN SELECT id FROM logic_executions
		WHERE tenant_id = $1 AND company_id = $2 AND entity_type = $4 AND entity_id = $5 ORDER BY created_at DESC LIMIT $3`,
		scope.TenantID, scope.CompanyID, 50, "salesorder", "so-7")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	if !strings.Contains(plan.String(), "idx_logic_executions_record") {
		t.Fatalf("the decisions of one record are read with\n%s", plan.String())
	}
}
