package logic

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const (
	orderRule   = "record.salesorder.create"
	invoiceRule = "record.invoice.update"
)

// refusingTable is a rule that stops every change with the given message.
func refusingTable(t *testing.T, message string) []byte {
	t.Helper()
	return constantJDM(t, map[string]string{"allowed": "false", "message": `"` + message + `"`})
}

func publishOwnRule(t *testing.T, fake *ruleFake, s *Service, ctx context.Context, logicKey, message string) {
	t.Helper()
	if tables, _ := fake.ListDecisionTables(ctx, logicKey); len(tables) == 0 {
		fake.addDraftTable(ctx, logicKey, "Own rule", refusingTable(t, message))
	} else {
		fake.editDraftTable(ctx, logicKey, tables[0].ID, refusingTable(t, message))
	}
	if _, err := s.Publish(ctx, logicKey, message); err != nil {
		t.Fatalf("publish %s: %v", logicKey, err)
	}
}

// countedRefs counts how often the published rules of a company are listed.
type countedRefs struct {
	RevisionStore
	reads atomic.Int32
	err   error
}

func (r *countedRefs) ListPublishedRefs(ctx context.Context, resourceType string) (map[string]coderevision.PublishedRef, error) {
	r.reads.Add(1)
	if r.err != nil {
		return nil, r.err
	}
	return r.RevisionStore.ListPublishedRefs(ctx, resourceType)
}

func whileOn(context.Context) (bool, error) { return true, nil }

func liveRules(t *testing.T, s *Service, ctx context.Context, on func(context.Context) (bool, error)) []string {
	t.Helper()
	live, err := s.LiveKeys(ctx, "hooks", on, rulehooks.Is)
	if err != nil {
		t.Fatalf("list the live rules: %v", err)
	}
	return slices.Sorted(maps.Keys(live))
}

// ownRules is a service with the cache of a running server. The store it
// counts the reads of holds what the fake holds.
func ownRules(t *testing.T) (*ruleFake, *Service, *countedRefs) {
	t.Helper()
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	store := &countedRefs{RevisionStore: fake}
	s.hooks.Revisions = store
	s.EnableCrossRequestCache(time.Minute)
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return fake, s, store
}

func TestLiveKeysAreTheRulesOfTheAskedKindAlone(t *testing.T) {
	fake, s, _ := ownRules(t)
	publishOwnRule(t, fake, s, authorCtx(), orderRule, "no orders")
	fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))
	if _, err := s.Publish(authorCtx(), creditCheck, "v1"); err != nil {
		t.Fatal(err)
	}
	fake.addDraftTable(authorCtx(), invoiceRule, "Only a draft", refusingTable(t, "draft"))

	if got := liveRules(t, s, authorCtx(), whileOn); !slices.Equal(got, []string{orderRule}) {
		t.Fatalf("live = %v, want the published rule on a record alone: a draft and a rule of the catalog decide no change", got)
	}
	if got := liveRules(t, s, userCtx(otherCompany, "author"), whileOn); len(got) != 0 {
		t.Fatalf("another company of the workspace has %v live, want nothing", got)
	}
}

// Every write of the ERP asks what is live, so the list is read once until a
// rule is published or turned off, and the next write then sees the change.
func TestLiveKeysAreReadAgainOnlyAfterAChange(t *testing.T) {
	fake, s, store := ownRules(t)
	for range 5 {
		if got := liveRules(t, s, authorCtx(), whileOn); len(got) != 0 {
			t.Fatalf("live = %v before anything is published", got)
		}
	}
	if got := store.reads.Load(); got != 1 {
		t.Fatalf("five writes of a company without rules read the list %d times, want 1", got)
	}

	publishOwnRule(t, fake, s, authorCtx(), orderRule, "no orders")
	if got := liveRules(t, s, reviewerCtx(), whileOn); !slices.Equal(got, []string{orderRule}) {
		t.Fatalf("live right after the publish = %v", got)
	}
	publishOwnRule(t, fake, s, authorCtx(), invoiceRule, "no invoices")
	if _, err := s.Unpublish(authorCtx(), orderRule); err != nil {
		t.Fatal(err)
	}
	if got := liveRules(t, s, reviewerCtx(), whileOn); !slices.Equal(got, []string{invoiceRule}) {
		t.Fatalf("live right after one was turned off = %v, want the other", got)
	}
}

// A list that could not be read is an error to every asker, not an empty list,
// and is asked for again.
func TestLiveKeysFailureIsNotReadAsNoRules(t *testing.T) {
	fake, s, store := ownRules(t)
	publishOwnRule(t, fake, s, authorCtx(), orderRule, "no orders")
	store.err = errors.New("connection reset")
	if live, err := s.LiveKeys(authorCtx(), "hooks", whileOn, rulehooks.Is); err == nil {
		t.Fatalf("live = %v without an error while the list cannot be read", live)
	}
	unsure := func(context.Context) (bool, error) { return false, errors.New("connection reset") }
	if live, err := s.LiveKeys(authorCtx(), "hooks", unsure, rulehooks.Is); err == nil {
		t.Fatalf("live = %v without an error while nobody knows whether rules count", live)
	}
	store.err = nil
	if got := liveRules(t, s, authorCtx(), whileOn); !slices.Equal(got, []string{orderRule}) {
		t.Fatalf("live once the list can be read again = %v", got)
	}
}

func TestLiveKeysAreNoneWhileTheKindIsOff(t *testing.T) {
	fake, s, _ := ownRules(t)
	asked := 0
	off := func(context.Context) (bool, error) { asked++; return false, nil }
	if got := liveRules(t, s, authorCtx(), off); len(got) != 0 || asked != 0 {
		t.Fatalf("live = %v, asked %d times whether rules count: a company without rules has nothing to turn off", got, asked)
	}
	publishOwnRule(t, fake, s, authorCtx(), orderRule, "no orders")
	if got := liveRules(t, s, authorCtx(), off); len(got) != 0 || asked != 1 {
		t.Fatalf("live = %v in a workspace that turned rules off (asked %d times)", got, asked)
	}
}

func TestUnpublishStopsTheRuleAndKeepsItsDraft(t *testing.T) {
	fake, s, _ := ownRules(t)
	publishOwnRule(t, fake, s, authorCtx(), orderRule, "no orders")
	if got := production(t, s, authorCtx(), orderRule); got.Output["message"] != "no orders" {
		t.Fatalf("the live rule answers %v", got.Output)
	}

	result, err := s.Unpublish(authorCtx(), orderRule)
	if err != nil {
		t.Fatalf("turn the rule off: %v", err)
	}
	if result.Bundle.PublishedRevisionID != "" || len(result.Bundle.Tables) != 1 ||
		!strings.Contains(string(result.Bundle.Tables[0].Content), "no orders") {
		t.Fatalf("after turning it off the editor gets %+v, want the draft and nothing live", result.Bundle)
	}
	if _, err := s.ExecuteLogic(authorCtx(), orderRule, ExecuteLogicRequest{RequirePublished: true}); !errors.Is(err, ErrNotPublished) {
		t.Fatalf("the rule still decides: err = %v, want not published", err)
	}

	publishOwnRule(t, fake, s, authorCtx(), orderRule, "closed today")
	if got := production(t, s, authorCtx(), orderRule); got.Output["message"] != "closed today" {
		t.Fatalf("published again the rule answers %v", got.Output)
	}
}

// Turning off the company's version of a rule of the catalog gives the rule
// it inherits, and closes a version that waits for approval: approved later, it
// would turn the rule on again.
func TestUnpublishFallsBackAndClosesAWaitingVersion(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	fake.gate = true
	fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v2"))
	waiting, err := s.SubmitForApproval(authorCtx(), creditCheck, "v2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Unpublish(authorCtx(), creditCheck); err != nil {
		t.Fatalf("turn the rule off: %v", err)
	}
	input := map[string]any{"order_total": 10.0, "credit_limit": 100.0, "open_balance": 0.0}
	resp, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{Input: input, RequirePublished: true})
	if err != nil || resp.Output["approved"] != true {
		t.Fatalf("the inherited rule answers %+v, %v", resp, err)
	}
	if _, err := s.Approve(reviewerCtx(), creditCheck, waiting.ID); err == nil {
		t.Fatal("a version that waited when the rule was turned off was approved afterwards")
	}
}

func TestUnpublishKnowsOnlyRulesOfTheERP(t *testing.T) {
	_, s, _ := ownRules(t)
	if _, err := s.Unpublish(authorCtx(), "no.such.rule"); !errors.Is(err, errRuleNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
	if _, err := s.ExecuteLogic(authorCtx(), orderRule, ExecuteLogicRequest{RequirePublished: true}); !apperr.IsConflict(err) || !errors.Is(err, ErrNotPublished) {
		t.Fatalf("a rule the company never published: err = %v, want a conflict that says so", err)
	}
}
