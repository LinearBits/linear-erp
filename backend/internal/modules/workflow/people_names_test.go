package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	anna = "0b0f6a3c-1c1f-4c58-9a6f-1d2f3a4b5c6d"
	ben  = "1b0f6a3c-1c1f-4c58-9a6f-1d2f3a4b5c6d"
	gone = "2b0f6a3c-1c1f-4c58-9a6f-1d2f3a4b5c6d"
)

// recordShelf is a record store that lists the rows it was given.
type recordShelf struct {
	plugincaps.CRUDPort
	rows  map[string][]map[string]any
	err   error
	asked [][]any
}

func (r *recordShelf) ListData(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, error) {
	if r.err != nil {
		return nil, r.err
	}
	wanted, byID := filters["id"].(map[string]any)
	if !byID {
		return r.rows[entity], nil
	}
	ids := wanted["$in"].([]any)
	r.asked = append(r.asked, ids)
	var found []map[string]any
	for _, row := range r.rows[entity] {
		if slices.Contains(ids, any(conv.AsString(row["id"]))) {
			found = append(found, row)
		}
	}
	return found, nil
}

func staff() *recordShelf {
	return &recordShelf{rows: map[string][]map[string]any{"User": {
		{"id": anna, "full_name": "Anna Berg", "email": "anna@example.test"},
		{"id": ben, "full_name": " ", "email": "ben@example.test"},
	}}}
}

func TestRevisionsNameThePeopleWhoDecided(t *testing.T) {
	shelf := staff()
	svc := &Service{people: people{crud: shelf}}
	revisions := svc.nameRevisions(t.Context(), []coderevision.Revision{
		{ID: "r1", SubmittedByID: anna, ApprovedByID: ben},
		{ID: "r2", SubmittedByID: anna, RejectedByID: gone},
		{ID: "r3", SubmittedByID: "system"},
	})
	if got := revisions[0]; got.SubmittedByName != "Anna Berg" || got.ApprovedByName != "ben@example.test" || got.RejectedByName != "" {
		t.Errorf("revision = %+v, want the full name, else the address", got)
	}
	if got := revisions[1]; got.SubmittedByName != "Anna Berg" || got.RejectedByName != "" {
		t.Errorf("revision = %+v, want an account that is gone without a name", got)
	}
	if len(shelf.asked) != 1 || len(shelf.asked[0]) != 3 {
		t.Errorf("accounts were asked for %v, want each once and no id that is none", shelf.asked)
	}

	shelf.err = errors.New("the database is away")
	if again := svc.nameRevisions(t.Context(), revisions); len(again) != 3 || again[0].SubmittedByID != anna || again[0].SubmittedByName != "" {
		t.Errorf("revisions = %+v, want them without names", again)
	}
	if named := (&Service{}).nameRevisions(t.Context(), revisions); len(named) != 3 {
		t.Errorf("a service without a record store lists %d revisions", len(named))
	}
}

func TestDecisionsNameWhoAsked(t *testing.T) {
	svc, kept := ruleDesk(t, nil)
	svc.people = people{crud: staff()}
	keepRun(kept, orderUpdated, "so-1", `{}`, `{"allowed":true}`)
	keepRun(kept, orderUpdated, "so-1", `{}`, `{"allowed":true}`)
	(*kept)[0].Trace = json.RawMessage(`{"asked_by":{"userId":"` + anna + `"}}`)

	decisions, err := svc.ListRecordDecisions(deskCtx("manager"), "SalesOrder", "so-1", 10)
	if err != nil || len(decisions) != 2 {
		t.Fatalf("decisions = %+v, %v", decisions, err)
	}
	if decisions[0].AskedBy != nil || decisions[1].AskedBy == nil || decisions[1].AskedBy.Name != "Anna Berg" {
		t.Errorf("asked by %+v and %+v, want nobody and Anna", decisions[0].AskedBy, decisions[1].AskedBy)
	}
	raw, _ := json.Marshal(decisions[1].AskedBy)
	if string(raw) != `{"userId":"`+anna+`","name":"Anna Berg"}` {
		t.Errorf("answered as %s", raw)
	}
}

func TestPeopleNamesStayWithinRelationFilterLimit(t *testing.T) {
	shelf := staff()
	ids := map[string]bool{anna: true, ben: true}
	for i := range 499 {
		ids[fmt.Sprintf("00000000-0000-4000-8000-%012d", i)] = true
	}
	got := (people{crud: shelf}).names(t.Context(), ids)
	if got[anna] != "Anna Berg" || got[ben] != "ben@example.test" ||
		len(shelf.asked) != 2 || len(shelf.asked[0]) != 500 || len(shelf.asked[1]) != 1 {
		t.Fatalf("names %v from %d account queries", got, len(shelf.asked))
	}
}

type askerPool struct {
	emptyPool
	queries int
	sql     string
	args    []any
}

func (p *askerPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.queries++
	p.sql, p.args = sql, args
	return &documentRows{rows: [][]any{{"wf-1", "Dispatch"}, {"wf-2", "Receive"}}}, nil
}

func TestDecisionsReadOnlyVisibleWorkflowNamesOnce(t *testing.T) {
	pool := &askerPool{}
	svc := &Service{repo: NewRepository(pool)}
	runs := svc.nameAskers(unitCompanyCtx(), []logicsvc.LogicExecution{
		{AskedBy: &wftypes.AskedBy{WorkflowID: "wf-1"}},
		{AskedBy: &wftypes.AskedBy{WorkflowID: "wf-2"}},
		{AskedBy: &wftypes.AskedBy{WorkflowID: "wf-1"}},
		{AskedBy: &wftypes.AskedBy{WorkflowID: "private"}},
	})
	if pool.queries != 1 || len(pool.args) != 4 || pool.args[0] != unitTenant || pool.args[1] != unitCompany ||
		!slices.Equal(pool.args[2].([]string), []string{"wf-1", "wf-2", "private"}) || pool.args[3] != "u1" {
		t.Fatalf("workflow name queries %d with args %v", pool.queries, pool.args)
	}
	for _, part := range []string{"tenant_id = $1", "company_id = $2", "deleted_at IS NULL", "workflow_shares", "workflow_collaborators"} {
		if !strings.Contains(pool.sql, part) {
			t.Fatalf("missing %q in query %s", part, pool.sql)
		}
	}
	for i, want := range []string{"Dispatch", "Receive", "Dispatch", ""} {
		if runs[i].AskedBy.WorkflowName != want {
			t.Fatalf("run %d named %q, want %q", i, runs[i].AskedBy.WorkflowName, want)
		}
	}
}

// A workflow keeps its name to itself where the caller may not open it, or
// where it is gone.
func TestDecisionsNameTheWorkflowThatAsked(t *testing.T) {
	svc := newUnitService()
	runs := svc.nameAskers(unitCompanyCtx(), []logicsvc.LogicExecution{
		{ID: "a", AskedBy: &wftypes.AskedBy{UserID: "system", WorkflowID: "wf-gone", RunID: "run-1"}},
	})
	if got := runs[0].AskedBy; got.WorkflowName != "" || got.WorkflowID != "wf-gone" || got.RunID != "run-1" {
		t.Errorf("asked by %+v, want the workflow without a name", got)
	}
}
