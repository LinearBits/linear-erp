package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

const dependencyGraph = `{"nodes":[{"id":"send","type":"edge-function","inputs":[{"name":"functionName","value":"notify"}]}]}`

type dependencyPool struct {
	emptyPool
	pages   int
	batches []int
	failure error
}

func (p *dependencyPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	if len(args) < 3 || args[0] != unitTenant || args[1] != unitCompany {
		return nil, fmt.Errorf("missing caller scope: %v", args)
	}
	rows := &documentRows{}
	switch {
	case strings.Contains(sql, "FROM workflows"):
		p.pages++
		if args[3] != 0 || p.pages > 2 {
			return nil, fmt.Errorf("unexpected workflow page %d, offset %v", p.pages, args[3])
		}
		offset := 0
		if p.pages == 2 {
			if !strings.Contains(sql, "(updated_at, id) < ($5, $6)") || len(args) < 6 || args[4] != time.Unix(801, 0) || args[5] != "wf-199" {
				return nil, fmt.Errorf("unexpected workflow cursor: %v", args)
			}
			offset = 200
		}
		for i := offset; i < min(202, offset+args[2].(int)); i++ {
			kind, raw := "automation", "{}"
			if i == 0 {
				raw = dependencyGraph
			}
			if i == 200 {
				kind = "logic"
			}
			rows.rows = append(rows.rows, []any{
				fmt.Sprintf("wf-%d", i), "Notify", "", "manual", "", true, []byte(raw), time.Time{}, time.Unix(int64(1000-i), 0),
				kind, "logic-key", "published", fmt.Sprintf("r-%d", i), "u1",
			})
		}
	case strings.Contains(sql, "FROM code_revisions"):
		if !strings.Contains(sql, "tenant_id = $1 AND company_id = $2") {
			return nil, errors.New("unscoped revision query")
		}
		ids := args[2].([]string)
		p.batches = append(p.batches, len(ids))
		if p.failure != nil {
			return nil, p.failure
		}
		for _, id := range ids {
			switch id {
			case "r-0":
				rows.rows = append(rows.rows, []any{id, coderevision.ResourceWorkflow, "wf-0", json.RawMessage(dependencyGraph)})
			case "r-200":
				rows.rows = append(rows.rows, []any{id, coderevision.ResourceLogic, "logic-key", json.RawMessage(`{"graph":` + dependencyGraph + `}`)})
			case "r-201":
				rows.rows = append(rows.rows, []any{id, coderevision.ResourceWorkflow, "not-visible", json.RawMessage(dependencyGraph)})
			}
		}
	default:
		return nil, fmt.Errorf("unexpected query %s", sql)
	}
	return rows, nil
}

func TestFindDependenciesBatchesVisibleRevisionsPerPage(t *testing.T) {
	pool := &dependencyPool{}
	svc := &Service{repo: NewRepository(pool), revs: coderevision.NewStore(pool, nil)}
	impact, err := svc.FindDependencies(unitCompanyCtx(), "edge_function", "notify")
	if err != nil || pool.pages != 2 || !slices.Equal(pool.batches, []int{200, 2}) {
		t.Fatalf("pages %d, revision batches %v, error %v", pool.pages, pool.batches, err)
	}
	if len(impact.Workflows) != 2 {
		t.Fatalf("matches %v", impact.Workflows)
	}
	for i, id := range []string{"wf-0", "wf-200"} {
		got := impact.Workflows[i]
		if got.WorkflowID != id || !got.InPublished || got.InDraft != (i == 0) || !slices.Equal(got.NodeIDs, []string{"send"}) {
			t.Fatalf("match %d = %+v", i, got)
		}
	}
}

func TestFindDependenciesPropagatesRevisionErrors(t *testing.T) {
	pool := &dependencyPool{failure: errors.New("revision read failed")}
	svc := &Service{repo: NewRepository(pool), revs: coderevision.NewStore(pool, nil)}
	if _, err := svc.FindDependencies(unitCompanyCtx(), "edge_function", "notify"); !errors.Is(err, pool.failure) {
		t.Fatalf("revision error = %v", err)
	}
}
