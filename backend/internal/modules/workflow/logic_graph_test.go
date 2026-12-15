package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type failedLogicGraphPool struct {
	db.Pool
	err error
	// table limits the failure to the single-row reads of one table; a read of
	// any other table finds no row. Empty fails every single-row read.
	table string
}

func (p failedLogicGraphPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if p.table != "" && !strings.Contains(sql, "FROM "+p.table) {
		return failedLogicGraphRow{err: pgx.ErrNoRows}
	}
	return failedLogicGraphRow{err: p.err}
}

type failedLogicGraphRow struct{ err error }

func (r failedLogicGraphRow) Scan(...any) error { return r.err }

// What a rule runs is resolved from the company's logic workflow (the draft a
// simulate runs) or, for a company without a revision, from the templates it
// inherits. A read that fails fails the resolution; it is never "nothing
// there", which would let the next tier answer.
func TestResolveLogicGraphPropagatesWorkflowLookupError(t *testing.T) {
	lookupFailure := errors.New("workflow database unavailable")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct {
		name             string
		unreadable       string // the one table whose rows cannot be read
		requirePublished bool
	}{
		{"company logic workflow", "workflows", false},
		{"tenant template", "tenant_logic_templates", true},
		{"platform template", "platform_logic_templates", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Nothing is stored and no revision is published.
			svc := &Service{
				repo: NewRepository(failedLogicGraphPool{Pool: emptyPool{}, err: lookupFailure, table: tc.unreadable}),
				revs: coderevision.NewStore(emptyPool{}, testutil.NoOpTxManager{}),
			}
			svc.logic = logicsvc.NewService(logicRepoAdapter{repo: svc.repo}, newLogicHooks(svc))
			src, err := svc.logic.ResolveSource(ctx, "pricing.resolve", tc.requirePublished)
			if src != nil || !errors.Is(err, lookupFailure) {
				t.Fatalf("graph lookup: src=%+v err=%v, want database failure", src, err)
			}
		})
	}
}

func TestFinishLogicBundleRejectsAResolutionWithoutContent(t *testing.T) {
	for name, resolved := range map[string]*ResolvedLogicBundle{"nothing resolved": nil, "no bundle": {}} {
		bundle, err := finishLogicBundle(resolved, "pricing.resolve")
		if bundle != nil || err == nil || !strings.Contains(err.Error(), "pricing.resolve") {
			t.Fatalf("%s: bundle=%+v err=%v, want an error naming the rule", name, bundle, err)
		}
	}
}

func TestCompanyLogicWorkflowTreatsOnlyNotFoundAsAbsent(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &Service{repo: NewRepository(failedLogicGraphPool{err: pgx.ErrNoRows})}
	wf, err := svc.companyLogicWorkflow(ctx, "pricing.resolve")
	if err != nil || wf != nil {
		t.Fatalf("missing workflow: wf=%+v err=%v", wf, err)
	}
	lookupFailure := errors.New("workflow database unavailable")
	svc = &Service{repo: NewRepository(failedLogicGraphPool{err: lookupFailure})}
	if _, err := svc.companyLogicWorkflow(ctx, "pricing.resolve"); !errors.Is(err, lookupFailure) {
		t.Fatalf("lookup error = %v, want %v", err, lookupFailure)
	}
}

func TestPlatformDefaultGraph_AvailableForPublishedHotPath(t *testing.T) {
	g, ok := platformDefaultGraph("pricing.resolve")
	if !ok || len(g.Nodes) < 7 {
		t.Fatalf("expected platform graph for hot-path fallback, got ok=%v nodes=%d", ok, len(g.Nodes))
	}
	entry := LogicCatalogEntryByKey("pricing.resolve")
	if entry == nil || strings.ToLower(entry.Representation) != "hybrid" {
		t.Fatalf("expected hybrid catalog entry, got %+v", entry)
	}
	_ = g
}

func TestCatalogUsesGraph_PricingResolve(t *testing.T) {
	if !catalogUsesGraph("pricing.resolve") {
		t.Fatal("expected pricing.resolve to use graph mode")
	}
}

func TestPlatformDefaultGraph_PricingResolve(t *testing.T) {
	g, ok := platformDefaultGraph("pricing.resolve")
	if !ok || len(g.Nodes) < 7 {
		t.Fatalf("expected platform graph with nodes, got ok=%v nodes=%d", ok, len(g.Nodes))
	}
}

func TestCatalogUsesGraph_PromotionsApply(t *testing.T) {
	if !catalogUsesGraph("promotions.apply") {
		t.Fatal("expected promotions.apply to use graph mode")
	}
}

func TestPlatformDefaultGraph_PromotionsApply(t *testing.T) {
	g, ok := platformDefaultGraph("promotions.apply")
	if !ok || len(g.Nodes) < 5 {
		t.Fatalf("expected platform graph with nodes, got ok=%v nodes=%d", ok, len(g.Nodes))
	}
}

func TestCatalogUsesGraph_LoyaltyCalculate(t *testing.T) {
	if !catalogUsesGraph("loyalty.calculate") {
		t.Fatal("expected loyalty.calculate to use graph mode")
	}
}

func TestPlatformDefaultGraph_LoyaltyCalculate(t *testing.T) {
	g, ok := platformDefaultGraph("loyalty.calculate")
	if !ok || len(g.Nodes) < 5 {
		t.Fatalf("expected platform graph with nodes, got ok=%v nodes=%d", ok, len(g.Nodes))
	}
}
