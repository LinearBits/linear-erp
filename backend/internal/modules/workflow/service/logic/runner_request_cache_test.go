package logic

import (
	"context"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// countedRevisions counts how often the live revision of a rule is looked up.
type countedRevisions struct {
	RevisionStore
	lookups *int
}

func (r countedRevisions) PublishedRef(ctx context.Context, resourceType, resourceID string) (coderevision.PublishedRef, bool, error) {
	*r.lookups++
	return r.RevisionStore.PublishedRef(ctx, resourceType, resourceID)
}

func publishLoyalty(t *testing.T, fake *ruleFake, s *Service, ctx context.Context, multiplier, summary string) *coderevision.Revision {
	t.Helper()
	tables, _ := fake.ListDecisionTables(ctx, loyaltyCalculate)
	if len(tables) == 0 {
		table := fake.addDraftTable(ctx, loyaltyCalculate, "Tiers", loyaltyTable(t, multiplier))
		fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(table.ID))
	} else {
		fake.editDraftTable(ctx, loyaltyCalculate, tables[0].ID, loyaltyTable(t, multiplier))
	}
	rev, err := s.Publish(ctx, loyaltyCalculate, summary)
	if err != nil {
		t.Fatal(err)
	}
	return rev.Revision
}

func evaluatedRevision(t *testing.T, s *Service, ctx context.Context) string {
	t.Helper()
	resp, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{Input: map[string]any{"amount": 10.0}, RequirePublished: true})
	if err != nil || resp.Error != "" {
		t.Fatalf("execute: %+v err=%v", resp, err)
	}
	id, _ := resp.Trace["revision_id"].(string)
	return id
}

// One operation that evaluates a rule many times (a sale line each) reads the
// rule's definition once; outside an operation every evaluation reads it.
func TestResolveSource_ReadsTheDefinitionOncePerOperation(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	v1 := publishLoyalty(t, fake, s, authorCtx(), "2", "v1")
	lookups := 0
	s.hooks.Revisions = countedRevisions{RevisionStore: fake, lookups: &lookups}

	operation := rulecache.With(authorCtx())
	for range 30 {
		if got := evaluatedRevision(t, s, operation); got != v1.ID {
			t.Fatalf("evaluated revision %q, want %q", got, v1.ID)
		}
	}
	if lookups != 1 {
		t.Fatalf("30 evaluations in one operation looked the rule up %d times, want 1", lookups)
	}

	lookups = 0
	for range 3 {
		evaluatedRevision(t, s, authorCtx())
	}
	if lookups != 3 {
		t.Fatalf("outside an operation every evaluation reads the rule: %d lookups, want 3", lookups)
	}
}

// Each evaluation runs its own copy of the remembered graph: what one run
// writes into its nodes is not seen by the next.
func TestResolveSource_EvaluationsDoNotShareAGraph(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	publishLoyalty(t, fake, s, authorCtx(), "2", "v1")
	operation := rulecache.With(authorCtx())

	first, err := s.ResolveSource(operation, loyaltyCalculate, true)
	if err != nil {
		t.Fatal(err)
	}
	node := tableNode(t, first)
	bound := node.Metadata["tableId"]
	node.Metadata["tableId"] = "draft:someone-elses-table"
	first.Tier = "tampered"

	second, err := s.ResolveSource(operation, loyaltyCalculate, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := tableNode(t, second).Metadata["tableId"]; got != bound || bound == "" || second.Tier == "tampered" {
		t.Fatalf("the second evaluation saw the first one's changes: table %q tier %q", got, second.Tier)
	}
}

// A revision published inside the operation is what the evaluations after it
// run.
func TestResolveSource_SeesAPublishInTheSameOperation(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	operation := rulecache.With(authorCtx())
	v1 := publishLoyalty(t, fake, s, operation, "2", "v1")
	if got := evaluatedRevision(t, s, operation); got != v1.ID {
		t.Fatalf("evaluated %q, want v1 %q", got, v1.ID)
	}
	v2 := publishLoyalty(t, fake, s, operation, "3", "v2")
	if got := evaluatedRevision(t, s, operation); got != v2.ID {
		t.Fatalf("after publishing v2 the operation still evaluated %q, want %q", got, v2.ID)
	}
}

// One company's rule is never served to another, even when both are evaluated
// inside one operation (a tenant administrator working across companies).
func TestResolveSource_CompaniesDoNotShareARule(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	v1 := publishLoyalty(t, fake, s, authorCtx(), "2", "v1")

	operation := rulecache.With(context.Background())
	mine := userCtxOn(operation, fakeCompany)
	theirs := userCtxOn(operation, otherCompany)
	if got := evaluatedRevision(t, s, mine); got != v1.ID {
		t.Fatalf("the publishing company evaluated %q, want %q", got, v1.ID)
	}
	src, err := s.ResolveSource(theirs, loyaltyCalculate, true)
	if err != nil {
		t.Fatal(err)
	}
	if src.RevisionID != "" || src.Tier == "company" {
		t.Fatalf("the other company was served the first company's revision: %+v", src)
	}
}

func userCtxOn(ctx context.Context, companyID string) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: fakeTenant, CompanyID: companyID, UserID: "author", Role: "tenant_admin"})
}

func tableNode(t *testing.T, src *Source) *wftypes.Node {
	t.Helper()
	for i := range src.Graph.Nodes {
		if src.Graph.Nodes[i].Type == decisionTableNodeType {
			return &src.Graph.Nodes[i]
		}
	}
	t.Fatal("the source has no decision-table node")
	return nil
}
