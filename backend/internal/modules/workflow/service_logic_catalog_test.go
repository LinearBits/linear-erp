package workflow

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func catalogEntry(t *testing.T, entries []workflowcatalog.Entry, logicKey string) workflowcatalog.Entry {
	t.Helper()
	for _, entry := range entries {
		if entry.Key == logicKey {
			return entry
		}
	}
	t.Fatalf("logic key %q is not in the catalog", logicKey)
	return workflowcatalog.Entry{}
}

// A company that published a rule and then deleted its draft rows has nothing
// in workflows or decision_tables, but production still runs its revision.
// The catalog must list the rule as the company's, not as an untouched
// platform rule.
func TestListLogicCatalog_ListsARuleWhoseOnlyTraceIsItsLiveRevision(t *testing.T) {
	const published, untouched = "sales.credit_check", "pos.return.policy"
	s := newUnitServiceWithRevisions(publishedLogicRevision(t, "rev-1", published, workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{ID: "t1", Name: "Credit", Content: constantTableJDM(1, "live")}},
	}))

	entries, err := s.ListLogicCatalog(unitCompanyCtx())
	if err != nil {
		t.Fatal(err)
	}

	live := catalogEntry(t, entries, published)
	if live.Source != wftypes.LogicSourceCompany || !live.Published || live.Status != "draft" || !live.HasUnpublishedChanges {
		t.Fatalf("a live company revision must be listed as a company rule with unpublished changes, got source=%q published=%v status=%q changes=%v",
			live.Source, live.Published, live.Status, live.HasUnpublishedChanges)
	}
	other := catalogEntry(t, entries, untouched)
	if other.Source == wftypes.LogicSourceCompany || other.HasUnpublishedChanges {
		t.Fatalf("a rule the company never touched stays inherited, got source=%q changes=%v", other.Source, other.HasUnpublishedChanges)
	}
}

func TestListLogicCatalog_WithoutACompanyNothingIsOverridden(t *testing.T) {
	s := newUnitServiceWithRevisions(publishedLogicRevision(t, "rev-1", "sales.credit_check", workflowbundle.RevisionContent{}))

	entries, err := s.ListLogicCatalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Source == wftypes.LogicSourceCompany {
			t.Fatalf("%s is listed as a company rule without a company in scope", entry.Key)
		}
	}
}

type catalogTemplateRow struct {
	id         string
	logicKey   string
	variantKey *string
}

type multiSliceRows struct {
	sliceRows
	idx   int
	scans []func(dest ...any) error
}

func (m *multiSliceRows) Next() bool {
	if m.idx >= len(m.scans) {
		return false
	}
	m.idx++
	return true
}

func (m *multiSliceRows) Scan(dest ...any) error {
	return m.scans[m.idx-1](dest...)
}

type countingCatalogPool struct {
	emptyPool
	tenantQueries   atomic.Int32
	platformQueries atomic.Int32
	pointQueries    atomic.Int32
	tenantRows      []catalogTemplateRow
	platformRows    []catalogTemplateRow
}

func (p *countingCatalogPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	now := time.Now().UTC()
	emptyJSON := []byte("{}")
	emptyTags := []byte("[]")
	switch {
	case strings.Contains(sql, "FROM tenant_logic_templates"):
		p.tenantQueries.Add(1)
		// Respect OFFSET so SelectPage batch loop terminates cleanly.
		if len(args) >= 3 {
			if off, ok := args[len(args)-1].(int32); ok && off > 0 {
				return &multiSliceRows{}, nil
			}
		}
		scans := make([]func(dest ...any) error, len(p.tenantRows))
		for i, row := range p.tenantRows {
			r := row
			scans[i] = func(dest ...any) error {
				*(dest[0].(*string)) = r.id
				*(dest[1].(*string)) = unitTenant
				*(dest[2].(*string)) = r.logicKey
				*(dest[3].(**string)) = r.variantKey
				*(dest[4].(*string)) = r.logicKey
				*(dest[5].(*string)) = ""
				*(dest[6].(*[]byte)) = emptyTags
				*(dest[7].(*string)) = "decision_table"
				*(dest[8].(*[]byte)) = emptyJSON
				*(dest[9].(*[]byte)) = emptyJSON
				*(dest[10].(*[]byte)) = emptyJSON
				*(dest[11].(*[]byte)) = emptyJSON
				*(dest[12].(**string)) = nil
				*(dest[13].(**int)) = nil
				*(dest[14].(*int)) = 1
				*(dest[15].(*string)) = "published"
				*(dest[16].(*time.Time)) = now
				*(dest[17].(*time.Time)) = now
				return nil
			}
		}
		return &multiSliceRows{scans: scans}, nil
	case strings.Contains(sql, "FROM platform_logic_templates"):
		p.platformQueries.Add(1)
		if len(args) >= 2 {
			if off, ok := args[len(args)-1].(int32); ok && off > 0 {
				return &multiSliceRows{}, nil
			}
		}
		scans := make([]func(dest ...any) error, len(p.platformRows))
		for i, row := range p.platformRows {
			r := row
			scans[i] = func(dest ...any) error {
				*(dest[0].(*string)) = r.id
				*(dest[1].(*string)) = r.logicKey
				*(dest[2].(**string)) = r.variantKey
				*(dest[3].(*string)) = r.logicKey
				*(dest[4].(*string)) = ""
				*(dest[5].(*[]byte)) = emptyTags
				*(dest[6].(*string)) = "decision_table"
				*(dest[7].(*[]byte)) = emptyJSON
				*(dest[8].(*[]byte)) = emptyJSON
				*(dest[9].(*[]byte)) = emptyJSON
				*(dest[10].(*[]byte)) = emptyJSON
				*(dest[11].(*int)) = 1
				*(dest[12].(*string)) = "published"
				*(dest[13].(*time.Time)) = now
				*(dest[14].(*time.Time)) = now
				return nil
			}
		}
		return &multiSliceRows{scans: scans}, nil
	default:
		return &sliceRows{done: true}, nil
	}
}

func (p *countingCatalogPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "tenant_logic_templates") || strings.Contains(sql, "platform_logic_templates") {
		p.pointQueries.Add(1)
	}
	return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
}

func TestListLogicCatalog_BulkLoadsTemplatesOnceIgnoringCallerPageLimit(t *testing.T) {
	variant := "strict"
	pool := &countingCatalogPool{
		tenantRows: []catalogTemplateRow{
			{id: "tt-1", logicKey: "pos.return.policy", variantKey: nil},
			{id: "tt-2", logicKey: "promotions.stack_policy", variantKey: &variant}, // variant only, not default
		},
		platformRows: []catalogTemplateRow{
			{id: "pt-1", logicKey: "promotions.stack_policy", variantKey: nil},
			{id: "pt-2", logicKey: "pricing.resolve", variantKey: nil},
			{id: "pt-3", logicKey: "loyalty.calculate", variantKey: &variant}, // variant only
		},
	}
	s := &Service{
		repo:    NewRepository(pool),
		flagSvc: features.NewService(testutil.NewMockEntityRepository()),
		revs:    coderevision.NewStore(emptyPool{}, testutil.NoOpTxManager{}),
	}
	store := liveRevisions{byKey: map[string]*coderevision.Revision{
		"sales.credit_check": publishedLogicRevision(t, "rev-1", "sales.credit_check", workflowbundle.RevisionContent{
			Tables: []workflowbundle.RevisionTable{{ID: "t1", Name: "Credit", Content: constantTableJDM(1, "live")}},
		}),
	}}
	hooks := newLogicHooks(s)
	hooks.Revisions = store
	s.logic = logicsvc.NewService(logicRepoAdapter{repo: s.repo}, hooks)

	// Attach an explicit tiny page=1, size=1 to verify ListLogicCatalog strips caller pagination.
	ctx := pagination.WithResolved(unitCompanyCtx(), 1, 1)
	entries, err := s.ListLogicCatalog(ctx)
	if err != nil {
		t.Fatalf("ListLogicCatalog: %v", err)
	}

	// CompanyRuleStates checks InheritedBundle for the 1 overridden rule ("sales.credit_check");
	// all ~85 non-overridden catalog entries must make 0 per-entry point queries.
	if got := pool.pointQueries.Load(); got > 2 {
		t.Fatalf("expected at most 2 point queries (for the single company-overridden key), got %d", got)
	}
	if got := pool.tenantQueries.Load(); got != 1 {
		t.Fatalf("expected 1 bulk tenant_logic_templates query, got %d", got)
	}
	if got := pool.platformQueries.Load(); got != 1 {
		t.Fatalf("expected 1 bulk platform_logic_templates query, got %d", got)
	}

	// Without any company override, 0 point queries must occur across the entire catalog.
	pool.pointQueries.Store(0)
	pool.tenantQueries.Store(0)
	pool.platformQueries.Store(0)
	sNoOverride := &Service{
		repo:    NewRepository(pool),
		flagSvc: features.NewService(testutil.NewMockEntityRepository()),
		revs:    coderevision.NewStore(emptyPool{}, testutil.NoOpTxManager{}),
	}
	noOverrideHooks := newLogicHooks(sNoOverride)
	noOverrideHooks.Revisions = liveRevisions{byKey: map[string]*coderevision.Revision{}}
	sNoOverride.logic = logicsvc.NewService(logicRepoAdapter{repo: sNoOverride.repo}, noOverrideHooks)
	if _, err := sNoOverride.ListLogicCatalog(ctx); err != nil {
		t.Fatalf("ListLogicCatalog (no overrides): %v", err)
	}
	if got := pool.pointQueries.Load(); got != 0 {
		t.Fatalf("expected 0 point queries across full catalog with no overrides, got %d", got)
	}
	if got := pool.tenantQueries.Load(); got != 1 || pool.platformQueries.Load() != 1 {
		t.Fatalf("expected 1 tenant + 1 platform bulk query, got tenant=%d platform=%d",
			pool.tenantQueries.Load(), pool.platformQueries.Load())
	}

	companyEntry := catalogEntry(t, entries, "sales.credit_check")
	if companyEntry.Source != wftypes.LogicSourceCompany || !companyEntry.Published {
		t.Fatalf("expected company override for sales.credit_check, got %+v", companyEntry)
	}
	tenantEntry := catalogEntry(t, entries, "pos.return.policy")
	if tenantEntry.Source != logicSourceTenant || !tenantEntry.Published || tenantEntry.Status != "published" {
		t.Fatalf("expected tenant default published for pos.return.policy, got %+v", tenantEntry)
	}
	platformEntry := catalogEntry(t, entries, "pricing.resolve")
	if platformEntry.Source != logicSourcePlatform || !platformEntry.Published || platformEntry.Status != "published" {
		t.Fatalf("expected platform default published for pricing.resolve, got %+v", platformEntry)
	}
	// promotions.stack_policy had only a variant row in tenant templates, so it falls back to platform default.
	fallbackEntry := catalogEntry(t, entries, "promotions.stack_policy")
	if fallbackEntry.Source != logicSourcePlatform || !fallbackEntry.Published || fallbackEntry.Status != "published" {
		t.Fatalf("expected variant-only tenant key to fall back to platform default, got %+v", fallbackEntry)
	}
	// loyalty.calculate had only a variant row in platform templates, so its platform default is draft/unpublished.
	missingPlatform := catalogEntry(t, entries, "loyalty.calculate")
	if missingPlatform.Source != logicSourcePlatform || missingPlatform.Published || missingPlatform.Status != "draft" {
		t.Fatalf("expected missing non-variant platform default to remain draft, got %+v", missingPlatform)
	}
}
