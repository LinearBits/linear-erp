package logic

import (
	"context"
	"errors"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestExecuteLogic_notFoundAndValidation(t *testing.T) {
	s := NewService(nil, Hooks{
		CatalogEntryByKey: func(string) *CatalogEntry { return nil },
		ErrNotFound:       func() error { return errRuleNotFound },
	})
	if _, err := s.ExecuteLogic(context.Background(), "missing.key", ExecuteLogicRequest{}); !errors.Is(err, errRuleNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	s = NewService(nil, Hooks{
		CatalogEntryByKey:  func(string) *CatalogEntry { return &CatalogEntry{Kind: "table"} },
		ValidateLogicInput: func(string, map[string]any) error { return errors.New("bad input") },
	})
	if _, err := s.ExecuteLogic(context.Background(), "pricing.resolve", ExecuteLogicRequest{Input: map[string]any{"x": 1}}); !apperr.IsBadRequest(err) {
		t.Fatalf("invalid input must be a client error, got %v", err)
	}
}

// failingRevisions makes the published-revision lookup fail.
type failingRevisions struct {
	RevisionStore
	err error
}

func (r failingRevisions) PublishedRef(context.Context, string, string) (coderevision.PublishedRef, bool, error) {
	return coderevision.PublishedRef{}, false, r.err
}

func TestExecuteLogic_RevisionLookupFailureIsNotReadAsUnpublished(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	lookupErr := errors.New("connection reset")
	s.hooks.Revisions = failingRevisions{RevisionStore: fake, err: lookupErr}

	_, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{RequirePublished: true})
	if !errors.Is(err, lookupErr) {
		t.Fatalf("a failed lookup must fail the evaluation instead of running the inherited template, got %v", err)
	}
}

func TestExecuteLogic_GraphRunIsAuditedWithItsSource(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	ctx := authorCtx()
	table := fake.addDraftTable(ctx, loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
	fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(table.ID))
	published, err := s.Publish(ctx, loyaltyCalculate, "v1")
	if err != nil {
		t.Fatal(err)
	}

	resp, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{Input: map[string]any{"amount": 10.0}, RequirePublished: true})
	if err != nil || resp.Error != "" {
		t.Fatalf("execute: %+v err=%v", resp, err)
	}
	if resp.Trace["source"] != wftypes.TemplateScopeCompany || resp.Trace["revision_id"] != published.Revision.ID {
		t.Fatalf("trace must name the company revision, got %v", resp.Trace)
	}
	audit := fake.audits[len(fake.audits)-1]
	workflow, err := fake.GetLogicWorkflow(ctx, loyaltyCalculate)
	if err != nil {
		t.Fatal(err)
	}
	if audit.Status != logicStatusOK || audit.WorkflowID != workflow.ID || audit.DecisionTableID != "" {
		t.Fatalf("a graph run is audited against the rule's workflow, got %+v", audit)
	}
}

// The three tests below: a lookup that fails while the source of an evaluation
// is resolved fails the evaluation. Nothing else answers in its place (no
// table instead of the graph, no inherited template instead of the company
// rule) and nothing is audited.

func TestExecuteLogic_graphLookupFailureDoesNotFallback(t *testing.T) {
	lookupFailure := errors.New("graph template lookup failed")
	failing := func(context.Context, string) (*workflowbundle.Bundle, error) { return nil, lookupFailure }
	for name, requirePublished := range map[string]bool{"simulate": false, "production": true} {
		t.Run(name, func(t *testing.T) {
			fake := newRuleFake(t)
			fake.setTemplate(loyaltyCalculate)
			s := fake.service()
			s.hooks.DraftBundle, s.hooks.InheritedBundle = failing, failing

			resp, err := s.ExecuteLogic(authorCtx(), loyaltyCalculate, ExecuteLogicRequest{RequirePublished: requirePublished})
			if resp != nil || !errors.Is(err, lookupFailure) || len(fake.audits) != 0 {
				t.Fatalf("graph lookup fallback: resp=%+v err=%v executions=%d", resp, err, len(fake.audits))
			}
		})
	}
}

// failingRevisionContent makes the content of a published revision, which
// holds the company's tables, unreadable.
type failingRevisionContent struct {
	RevisionStore
	err error
}

func (r failingRevisionContent) GetScoped(context.Context, string) (*coderevision.Revision, error) {
	return nil, r.err
}

func TestExecuteLogic_tableSelectionLookupFailureDoesNotFallback(t *testing.T) {
	lookupFailure := errors.New("company tables unavailable")
	fake, _, _ := publishedCreditRule(t)
	// A second instance over the same data starts with a cold cache, so it has
	// to load the tables of the live revision.
	s := fake.service()
	s.hooks.Revisions = failingRevisionContent{RevisionStore: fake, err: lookupFailure}
	audited := len(fake.audits)

	resp, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{RequirePublished: true})
	if resp != nil || !errors.Is(err, lookupFailure) || len(fake.audits) != audited {
		t.Fatalf("table selection fallback: resp=%+v err=%v executions=%d", resp, err, len(fake.audits)-audited)
	}
}

func TestExecuteLogic_companyPublicationLookupFailureDoesNotFallback(t *testing.T) {
	lookupFailure := errors.New("company logic unavailable")
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	s.hooks.Revisions = failingRevisions{RevisionStore: fake, err: lookupFailure}

	resp, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{RequirePublished: true})
	if resp != nil || !errors.Is(err, lookupFailure) || len(fake.audits) != 0 {
		t.Fatalf("publication lookup fallback: resp=%+v err=%v executions=%d", resp, err, len(fake.audits))
	}
}

func TestEnrichLogicTableInputDefaults(t *testing.T) {
	keys := []string{
		"pricing.resolve",
		"loyalty.calculate",
		"sales.credit_check",
		"loyalty.validate_redemption",
		"promotions.apply",
		"pos.checkout.validate",
		"pos.return.policy",
		"unknown.key",
	}
	for _, key := range keys {
		out := EnrichLogicTableInput(key, nil)
		if out == nil {
			t.Fatalf("%s returned nil", key)
		}
	}
	out := EnrichLogicTableInput("sales.credit_check", map[string]any{"credit_limit": 100.0, "open_balance": 40.0})
	if out["available_credit"] != 60.0 {
		t.Fatalf("available_credit=%v", out["available_credit"])
	}
}

// countingRevisions counts the revision reads of the evaluation hot path.
type countingRevisions struct {
	RevisionStore
	refLookups, contentLoads int
}

func (r *countingRevisions) PublishedRef(ctx context.Context, resourceType, resourceID string) (coderevision.PublishedRef, bool, error) {
	r.refLookups++
	return r.RevisionStore.PublishedRef(ctx, resourceType, resourceID)
}

func (r *countingRevisions) GetScoped(ctx context.Context, id string) (*coderevision.Revision, error) {
	r.contentLoads++
	return r.RevisionStore.GetScoped(ctx, id)
}

func TestExecuteLogic_PublishedRevisionContentIsLoadedOnce(t *testing.T) {
	fake, _, table := publishedCreditRule(t)
	// A second instance over the same data starts with a cold cache.
	s := fake.service()
	counter := &countingRevisions{RevisionStore: fake}
	s.hooks.Revisions = counter

	const runs = 5
	for i := 0; i < runs; i++ {
		wantReason(t, "production", production(t, s, authorCtx(), creditCheck), "v1")
	}
	if counter.refLookups != runs || counter.contentLoads != 1 {
		t.Fatalf("each run looks up the live revision id once and the content is cached: lookups=%d loads=%d",
			counter.refLookups, counter.contentLoads)
	}

	// A new publish is picked up at once: the cache is keyed by revision id.
	fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v2"))
	if _, err := s.Publish(authorCtx(), creditCheck, "v2"); err != nil {
		t.Fatal(err)
	}
	wantReason(t, "production after a new publish", production(t, s, authorCtx(), creditCheck), "v2")
}

func TestSnapshotCache_EvictsTheOldestEntry(t *testing.T) {
	cache := newSnapshotCache(2)
	cache.put("a", &snapshot{companyID: "a"})
	cache.put("b", &snapshot{companyID: "b"})
	cache.put("c", &snapshot{companyID: "c"})

	if _, ok := cache.get("a"); ok {
		t.Fatal("the oldest entry must be evicted when the cache is full")
	}
	for _, id := range []string{"b", "c"} {
		if snap, ok := cache.get(id); !ok || snap.companyID != id {
			t.Fatalf("entry %q must be kept", id)
		}
	}
}
