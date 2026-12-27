package logic

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestSourceCache_CrossRequestHitAndPublishInvalidation(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	s.EnableCrossRequestCache(5 * time.Second)
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	v1 := publishLoyalty(t, fake, s, authorCtx(), "2", "v1")
	lookups := 0
	s.hooks.Revisions = countedRevisions{RevisionStore: fake, lookups: &lookups}

	// Separate requests (no per-request rulecache.With) reuse the cross-request TTL cache.
	for range 10 {
		if got := evaluatedRevision(t, s, authorCtx()); got != v1.ID {
			t.Fatalf("evaluated revision %q, want %q", got, v1.ID)
		}
	}
	if lookups != 1 {
		t.Fatalf("10 separate requests looked up PublishedRef %d times, want 1", lookups)
	}

	// Publishing v2 triggers rulecache.Forget, which immediately invalidates the scope.
	v2 := publishLoyalty(t, fake, s, authorCtx(), "3", "v2")
	if got := evaluatedRevision(t, s, authorCtx()); got != v2.ID {
		t.Fatalf("after publish v2, evaluated %q, want %q", got, v2.ID)
	}
	if lookups < 2 {
		t.Fatalf("expected cache miss after publish invalidation, got %d lookups", lookups)
	}

	// Another company keeps its own cache namespace and never sees company 1's rule.
	otherCtx := userCtxOn(context.Background(), otherCompany)
	src, err := s.ResolveSource(otherCtx, loyaltyCalculate, true)
	if err != nil {
		t.Fatal(err)
	}
	if src.RevisionID != "" || src.Tier == "company" {
		t.Fatalf("other company saw company 1 revision: %+v", src)
	}
}

func TestSourceCache_PublishedTableJDMCachedAndInvalidated(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	s.EnableCrossRequestCache(5 * time.Second)
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	ctx := authorCtx()
	table := fake.addDraftTable(ctx, loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
	fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(table.ID))
	if _, err := s.Publish(ctx, loyaltyCalculate, "v1"); err != nil {
		t.Fatal(err)
	}

	var findCalls atomic.Int32
	s.hooks.Revisions = &countedFindRevisions{RevisionStore: fake, calls: &findCalls}

	for range 8 {
		jdm, err := s.WorkflowTableJDM(ctx, table.ID)
		if err != nil || len(jdm) == 0 {
			t.Fatalf("WorkflowTableJDM failed: err=%v len=%d", err, len(jdm))
		}
	}
	if got := findCalls.Load(); got != 1 {
		t.Fatalf("8 WorkflowTableJDM calls ran FindPublishedContaining %d times, want 1", got)
	}

	rulecache.Forget(ctx)
	if _, err := s.WorkflowTableJDM(ctx, table.ID); err != nil {
		t.Fatal(err)
	}
	if got := findCalls.Load(); got != 2 {
		t.Fatalf("after Forget expected FindPublishedContaining call #2, got %d", got)
	}
}

type countedFindRevisions struct {
	RevisionStore
	calls *atomic.Int32
}

func (c *countedFindRevisions) FindPublishedContaining(ctx context.Context, resourceType string, fragment json.RawMessage) (coderevision.PublishedRef, bool, error) {
	c.calls.Add(1)
	return c.RevisionStore.FindPublishedContaining(ctx, resourceType, fragment)
}

func TestSourceCache_SingleflightDeduplicatesConcurrentColdReads(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	s.EnableCrossRequestCache(5 * time.Second)
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	publishLoyalty(t, fake, s, authorCtx(), "2", "v1")
	var calls atomic.Int32
	s.hooks.Revisions = &slowCountedRevisions{RevisionStore: fake, calls: &calls}

	const goroutines = 12
	var wg sync.WaitGroup
	errs := make(chan error, goroutines)
	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.ResolveSource(authorCtx(), loyaltyCalculate, true)
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("singleflight expected 1 PublishedRef call across %d concurrent callers, got %d", goroutines, got)
	}
}

type slowCountedRevisions struct {
	RevisionStore
	calls *atomic.Int32
}

func (r *slowCountedRevisions) PublishedRef(ctx context.Context, resourceType, resourceID string) (coderevision.PublishedRef, bool, error) {
	r.calls.Add(1)
	time.Sleep(15 * time.Millisecond)
	return r.RevisionStore.PublishedRef(ctx, resourceType, resourceID)
}

func TestSnapshotCache_LRUEvictionPreservesHotEntry(t *testing.T) {
	c := newSnapshotCache(2)
	c.put("r1", &snapshot{workflowID: "w1"})
	c.put("r2", &snapshot{workflowID: "w2"})
	// Touch r1 so r2 becomes least-recently-used.
	if _, ok := c.get("r1"); !ok {
		t.Fatal("expected r1 hit")
	}
	c.put("r3", &snapshot{workflowID: "w3"})
	if _, ok := c.get("r1"); !ok {
		t.Fatal("hot entry r1 should have been retained")
	}
	if _, ok := c.get("r2"); ok {
		t.Fatal("cold entry r2 should have been evicted")
	}
}

func TestSourceCache_TenantLevelInvalidationClearsAllCompaniesOfTenant(t *testing.T) {
	sc := newSourceCache(5*time.Second, 32)
	defer sc.close()

	ctx1 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	ctx2 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	ctxOther := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t2", CompanyID: "c1"})

	loads := 0
	load := func() (*Source, error) {
		loads++
		return &Source{Tier: "platform"}, nil
	}
	_, _ = sc.getOrLoadSource(ctx1, "k", load)
	_, _ = sc.getOrLoadSource(ctx2, "k", load)
	_, _ = sc.getOrLoadSource(ctxOther, "k", load)
	if loads != 3 {
		t.Fatalf("loads = %d, want 3", loads)
	}

	// Tenant-level forget clears c1 and c2 of t1, leaving t2 untouched.
	rulecache.Forget(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"}))
	_, _ = sc.getOrLoadSource(ctxOther, "k", load)
	if loads != 3 {
		t.Fatalf("t2 should remain cached, loads=%d", loads)
	}
	_, _ = sc.getOrLoadSource(ctx1, "k", load)
	_, _ = sc.getOrLoadSource(ctx2, "k", load)
	if loads != 5 {
		t.Fatalf("both companies of t1 should reload after tenant Forget, loads=%d", loads)
	}
}

type benchExecRepo struct {
	Repository
	delay time.Duration
}

func (r benchExecRepo) CreateLogicExecution(_ context.Context, _ *workflowrepo.LogicExecution) error {
	if r.delay > 0 {
		time.Sleep(r.delay)
	}
	return nil
}

func (r benchExecRepo) CreateLogicExecutionsBatch(_ context.Context, _ []*workflowrepo.LogicExecution) error {
	if r.delay > 0 {
		time.Sleep(r.delay)
	}
	return nil
}

type benchRevStore struct {
	RevisionStore
	rev   *coderevision.Revision
	delay time.Duration
}

func (r benchRevStore) PublishedRef(_ context.Context, _, _ string) (coderevision.PublishedRef, bool, error) {
	if r.delay > 0 {
		time.Sleep(r.delay)
	}
	return coderevision.PublishedRef{ID: r.rev.ID, RevisionNumber: r.rev.RevisionNumber}, true, nil
}

func (r benchRevStore) GetScoped(_ context.Context, _ string) (*coderevision.Revision, error) {
	return r.rev, nil
}

type benchDrafts struct {
	DraftStore
}

func (benchDrafts) GetLogicWorkflow(_ context.Context, _ string) (*wftypes.Workflow, error) {
	return nil, context.Canceled
}

func BenchmarkExecuteLogic_CachedAndAsyncAuditVsUncached(b *testing.B) {
	const key = "sales.credit_check"
	tableJDM := json.RawMessage(`{
		"nodes": [
			{"id": "in", "type": "inputNode", "name": "Request", "position": {"x": 0, "y": 0}},
			{"id": "dt", "type": "decisionTableNode", "name": "Credit Check", "position": {"x": 200, "y": 0}, "content": {
				"hitPolicy": "first",
				"inputs": [{"id": "i1", "field": "order_total", "name": "Order Total", "type": "expression"}],
				"outputs": [{"id": "o1", "field": "approved", "name": "Approved", "type": "expression"}],
				"rules": [
					{"_id": "r1", "i1": "> 10000", "o1": "false"},
					{"_id": "r2", "i1": "", "o1": "true"}
				]
			}},
			{"id": "out", "type": "outputNode", "name": "Response", "position": {"x": 400, "y": 0}}
		],
		"edges": [
			{"id": "e1", "type": "edge", "sourceId": "in", "targetId": "dt"},
			{"id": "e2", "type": "edge", "sourceId": "dt", "targetId": "out"}
		]
	}`)
	content, err := json.Marshal(workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{ID: "dt-bench-1", Name: "Credit Check", Content: tableJDM}},
	})
	if err != nil {
		b.Fatal(err)
	}
	rev := &coderevision.Revision{
		ID: "rev-bench-1", TenantID: "t1", CompanyID: "c1",
		ResourceType: coderevision.ResourceLogic, ResourceID: key,
		RevisionNumber: 1, Status: coderevision.StatusPublished, Content: content,
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	runBench := func(b *testing.B, cached bool, dbDelay time.Duration) {
		svc := NewService(benchExecRepo{delay: dbDelay}, Hooks{
			CatalogEntryByKey: func(string) *CatalogEntry {
				return &CatalogEntry{Title: "Credit", Kind: "logic", Representation: "table"}
			},
			ErrNotFound:         func() error { return context.Canceled },
			ValidateLogicInput:  func(string, map[string]any) error { return nil },
			ValidateLogicOutput: func(string, map[string]any) error { return nil },
			CatalogUsesGraph:    func(string) bool { return false },
			Revisions:           benchRevStore{rev: rev, delay: dbDelay},
			Drafts:              benchDrafts{},
		})
		if cached {
			svc.EnableCrossRequestCache(15 * time.Second)
			svc.EnableAsyncAudit(DefaultAsyncAuditConfig())
			defer func() { _ = svc.Close(context.Background()) }()
		}
		req := ExecuteLogicRequest{
			Input:            map[string]any{"order_total": 500},
			RequirePublished: true,
		}
		if resp, err := svc.ExecuteLogic(ctx, key, req); err != nil || resp.Error != "" {
			b.Fatalf("warmup failed: err=%v respErr=%q", err, resp.Error)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if resp, err := svc.ExecuteLogic(ctx, key, req); err != nil || resp.Error != "" {
				b.Fatalf("eval failed: err=%v respErr=%q", err, resp.Error)
			}
		}
		b.StopTimer()
	}

	b.Run("inmem_uncached_sync_audit", func(b *testing.B) { runBench(b, false, 0) })
	b.Run("inmem_cached_async_audit", func(b *testing.B) { runBench(b, true, 0) })
	b.Run("db1ms_uncached_sync_audit", func(b *testing.B) { runBench(b, false, time.Millisecond) })
	b.Run("db1ms_cached_async_audit", func(b *testing.B) { runBench(b, true, time.Millisecond) })
}
