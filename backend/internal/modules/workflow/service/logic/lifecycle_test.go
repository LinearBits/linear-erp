package logic

import (
	"context"
	"errors"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const creditCheck = "sales.credit_check"

// creditTable is a sales.credit_check table that rejects every order with the
// given reason, so a test can tell which version of the rule answered.
func creditTable(t *testing.T, reason string) []byte {
	t.Helper()
	return constantJDM(t, map[string]string{
		"approved": "false", "limit_remaining": "0", "rejection_reason": `"` + reason + `"`,
	})
}

func production(t *testing.T, s *Service, ctx context.Context, logicKey string) *SimulateLogicResponse {
	t.Helper()
	resp, err := s.ExecuteLogic(ctx, logicKey, ExecuteLogicRequest{Input: map[string]any{}, RequirePublished: true})
	if err != nil {
		t.Fatalf("execute %s: %v", logicKey, err)
	}
	return resp
}

func simulate(t *testing.T, s *Service, ctx context.Context, logicKey string) *SimulateLogicResponse {
	t.Helper()
	resp, err := s.ExecuteLogic(ctx, logicKey, ExecuteLogicRequest{Input: map[string]any{}})
	if err != nil {
		t.Fatalf("simulate %s: %v", logicKey, err)
	}
	return resp
}

func wantReason(t *testing.T, what string, resp *SimulateLogicResponse, reason string) {
	t.Helper()
	if resp.Error != "" || resp.Output["rejection_reason"] != reason {
		t.Fatalf("%s: want rejection_reason %q, got output=%v error=%q", what, reason, resp.Output, resp.Error)
	}
}

// publishedCreditRule is a company credit rule whose v1 is live.
func publishedCreditRule(t *testing.T) (*ruleFake, *Service, *decisiontable.DecisionTable) {
	t.Helper()
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	table := fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))
	if _, err := s.Publish(authorCtx(), creditCheck, "v1"); err != nil {
		t.Fatalf("publish v1: %v", err)
	}
	return fake, s, table
}

func TestLifecycle_DraftEditsDoNotChangeProduction(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	wantReason(t, "after publish", production(t, s, authorCtx(), creditCheck), "v1")

	fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v2 draft"))

	wantReason(t, "production after a draft edit", production(t, s, authorCtx(), creditCheck), "v1")
	wantReason(t, "simulate after a draft edit", simulate(t, s, authorCtx(), creditCheck), "v2 draft")

	bundle, err := s.EditorBundle(authorCtx(), creditCheck)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Status != "draft" || !bundle.HasUnpublishedChanges || bundle.PublishedRevisionID == "" {
		t.Fatalf("an edited draft must report unpublished changes over a live revision, got status=%q changes=%v published=%q",
			bundle.Status, bundle.HasUnpublishedChanges, bundle.PublishedRevisionID)
	}
	if bundle.DraftChanges == nil || bundle.DraftChanges.Graph || len(bundle.DraftChanges.Tables) != 1 ||
		bundle.DraftChanges.Tables[0].ID != table.ID || bundle.DraftChanges.Tables[0].Change != workflowbundle.TableModified {
		t.Fatalf("expected exactly the edited table as modified, got %+v", bundle.DraftChanges)
	}
}

func TestLifecycle_PublishReportsACleanDraft(t *testing.T) {
	_, s, _ := publishedCreditRule(t)

	bundle, err := s.EditorBundle(authorCtx(), creditCheck)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Status != "published" || bundle.HasUnpublishedChanges || bundle.DraftChanges != nil {
		t.Fatalf("a draft equal to the live revision is published and clean, got status=%q changes=%v diff=%+v",
			bundle.Status, bundle.HasUnpublishedChanges, bundle.DraftChanges)
	}
}

func TestLifecycle_ApprovalGateKeepsTheLiveRevisionUntilApproved(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	fake.gate = true

	fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v2"))
	result, err := s.Publish(authorCtx(), creditCheck, "v2")
	if err != nil {
		t.Fatalf("submit v2: %v", err)
	}
	if result.Revision.Status != coderevision.StatusPendingApproval {
		t.Fatalf("with the gate on the revision must wait for approval, got %q", result.Revision.Status)
	}
	wantReason(t, "production while v2 is pending", production(t, s, authorCtx(), creditCheck), "v1")

	// The author keeps editing after the submit.
	fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v3 draft"))

	if _, err := s.Approve(authorCtx(), creditCheck, result.Revision.ID); !apperr.IsForbidden(err) {
		t.Fatalf("the author cannot approve their own revision, got %v", err)
	}
	approved, err := s.Approve(reviewerCtx(), creditCheck, result.Revision.ID)
	if err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	wantReason(t, "production after approval", production(t, s, authorCtx(), creditCheck), "v2")
	wantReason(t, "draft after approval", simulate(t, s, authorCtx(), creditCheck), "v3 draft")
	if !approved.Bundle.HasUnpublishedChanges || approved.Bundle.PublishedRevisionID != result.Revision.ID {
		t.Fatalf("edits made after the submit stay unpublished, got changes=%v published=%q",
			approved.Bundle.HasUnpublishedChanges, approved.Bundle.PublishedRevisionID)
	}
}

func TestLifecycle_RejectLeavesProductionAndDraftAlone(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	fake.gate = true

	fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v2"))
	rev, err := s.SubmitForApproval(authorCtx(), creditCheck, "v2")
	if err != nil {
		t.Fatalf("submit v2: %v", err)
	}
	rejected, err := s.Reject(reviewerCtx(), creditCheck, rev.ID, "not yet")
	if err != nil || rejected.Status != coderevision.StatusRejected {
		t.Fatalf("reject: rev=%+v err=%v", rejected, err)
	}

	wantReason(t, "production after a rejection", production(t, s, authorCtx(), creditCheck), "v1")
	wantReason(t, "draft after a rejection", simulate(t, s, authorCtx(), creditCheck), "v2")
}

func TestLifecycle_FailedDirectPublishDoesNotBlockTheRule(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))

	fake.publishOwnErr = errors.New("connection reset")
	if _, err := s.Publish(authorCtx(), creditCheck, "v1"); err == nil {
		t.Fatal("expected the publish to fail")
	}
	pending, err := s.ListPendingRevisions(authorCtx())
	if err != nil || len(pending) != 0 {
		t.Fatalf("a failed direct publish must not leave a pending revision behind, got %d (err=%v)", len(pending), err)
	}
	if _, err := s.Publish(authorCtx(), creditCheck, "v1"); err != nil {
		t.Fatalf("the rule must be publishable again: %v", err)
	}
	wantReason(t, "production", production(t, s, authorCtx(), creditCheck), "v1")
}

func TestLifecycle_ProductionFollowsTheInheritedTemplateUntilTheCompanyPublishes(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	ctx := authorCtx()
	input := map[string]any{"order_total": 10.0, "credit_limit": 100.0, "open_balance": 0.0}

	inherited, err := s.ExecuteLogic(ctx, creditCheck, ExecuteLogicRequest{Input: input, RequirePublished: true})
	if err != nil || inherited.Output["approved"] != true || inherited.Trace["source"] != wftypes.TemplateScopePlatform {
		t.Fatalf("without a company rule the platform template answers: resp=%+v err=%v", inherited, err)
	}

	fake.addDraftTable(ctx, creditCheck, "Credit", creditTable(t, "company"))
	draftOnly, err := s.ExecuteLogic(ctx, creditCheck, ExecuteLogicRequest{Input: input, RequirePublished: true})
	if err != nil || draftOnly.Output["approved"] != true {
		t.Fatalf("an unpublished company draft must not run in production: resp=%+v err=%v", draftOnly, err)
	}

	if _, err := s.Publish(ctx, creditCheck, "v1"); err != nil {
		t.Fatal(err)
	}
	live := production(t, s, ctx, creditCheck)
	wantReason(t, "production after publish", live, "company")
	if live.Trace["source"] != wftypes.TemplateScopeCompany || live.Trace["revision_id"] == nil {
		t.Fatalf("the trace must name the company revision, got %v", live.Trace)
	}

	// A reset to the inherited template retires the revision.
	fake.retirePublished(ctx, creditCheck)
	reset, err := s.ExecuteLogic(ctx, creditCheck, ExecuteLogicRequest{Input: input, RequirePublished: true})
	if err != nil || reset.Output["approved"] != true {
		t.Fatalf("after a reset the platform template answers again: resp=%+v err=%v", reset, err)
	}
}

func TestLifecycle_UnknownOrUnpublishedRule(t *testing.T) {
	fake := newRuleFake(t)
	s := fake.service()

	if _, err := s.ExecuteLogic(authorCtx(), "no.such.rule", ExecuteLogicRequest{RequirePublished: true}); !errors.Is(err, errRuleNotFound) {
		t.Fatalf("unknown key: want not found, got %v", err)
	}
	// A catalog rule with neither a company revision nor a template.
	if _, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{RequirePublished: true}); !apperr.IsConflict(err) {
		t.Fatalf("a rule with nothing published is a conflict, got %v", err)
	}
}

// tableOnlyRules are the rules that are one decision table and nothing else:
// they have no graph and no default entity links, so the company has no
// workflows row for them. Each case is a company table with one recognisable
// answer.
var tableOnlyRules = []struct {
	key   string
	then  map[string]string
	field string
	want  any
}{
	{"promotions.stack_policy", map[string]string{"allowed": "false", "rejection_reason": `"company"`}, "rejection_reason", "company"},
	{"loyalty.validate_redemption", map[string]string{"valid": "false", "reason": `"company"`}, "reason", "company"},
	{"sales.credit_check", map[string]string{"approved": "false", "limit_remaining": "0", "rejection_reason": `"company"`}, "rejection_reason", "company"},
	{"pos.checkout.validate", map[string]string{"valid": "false", "rejection_reason": `"company"`}, "rejection_reason", "company"},
	{"pos.return.policy", map[string]string{"allowed": "false", "restocking_fee_pct": "0", "rejection_reason": `"company"`}, "rejection_reason", "company"},
	{"pos.session.open", map[string]string{"allowed": "false", "require_manager": "true", "rejection_reason": `"company"`}, "rejection_reason", "company"},
	{"pos.overring.policy", map[string]string{"requires_manager_pin": "true", "rejection_reason": `"company"`}, "rejection_reason", "company"},
	{"sales.discount_approval", map[string]string{"requires_manager": "true", "auto_approve": "false", "rejection_reason": `"company"`}, "rejection_reason", "company"},
}

func TestLifecycle_TableOnlyRulesExecuteThePublishedCompanyTable(t *testing.T) {
	for _, tc := range tableOnlyRules {
		t.Run(tc.key, func(t *testing.T) {
			if fakeUsesGraph(tc.key) {
				t.Fatalf("%s is expected to be a table-only rule", tc.key)
			}
			fake := newRuleFake(t)
			fake.setTemplate(tc.key)
			s := fake.service()
			ctx := authorCtx()

			table := fake.addDraftTable(ctx, tc.key, "Company table", constantJDM(t, tc.then))
			if got := production(t, s, ctx, tc.key); got.Output[tc.field] == tc.want {
				t.Fatalf("an unpublished company table ran in production: %v", got.Output)
			}
			if got := simulate(t, s, ctx, tc.key); got.Error != "" || got.Output[tc.field] != tc.want {
				t.Fatalf("simulate must evaluate the company draft, got output=%v error=%q", got.Output, got.Error)
			}

			if _, err := s.Publish(ctx, tc.key, "company table"); err != nil {
				t.Fatalf("publish: %v", err)
			}
			got := production(t, s, ctx, tc.key)
			if got.Error != "" || got.Output[tc.field] != tc.want {
				t.Fatalf("production must evaluate the published company table, got output=%v error=%q", got.Output, got.Error)
			}
			if len(fake.audits) == 0 || fake.audits[len(fake.audits)-1].DecisionTableID != table.ID {
				t.Fatalf("the audit row must name the evaluated table %q", table.ID)
			}
		})
	}
}

const loyaltyCalculate = "loyalty.calculate"

func loyaltyTable(t *testing.T, multiplier string) []byte {
	t.Helper()
	return constantJDM(t, map[string]string{"multiplier": multiplier, "tier": `"gold"`})
}

func TestLifecycle_HybridRuleUsesTheDraftTableInSimulateAndThePublishedTableInExecute(t *testing.T) {
	tests := []struct {
		name string
		// nodeRef builds the table reference the graph node stores.
		nodeRef func(tableID string) string
	}{
		{name: "node names the company table", nodeRef: func(tableID string) string { return tableID }},
		{name: "node still carries the template placeholder", nodeRef: func(string) string { return decisiontable.PlatformDefaultTableID }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newRuleFake(t)
			fake.setTemplate(loyaltyCalculate)
			s := fake.service()
			ctx := authorCtx()
			input := map[string]any{"amount": 100.0}

			table := fake.addDraftTable(ctx, loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
			fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(tt.nodeRef(table.ID)))
			if _, err := s.Publish(ctx, loyaltyCalculate, "v1"); err != nil {
				t.Fatalf("publish: %v", err)
			}
			fake.editDraftTable(ctx, loyaltyCalculate, table.ID, loyaltyTable(t, "5"))

			live, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{Input: input, RequirePublished: true})
			if err != nil || live.Error != "" || live.Output["multiplier"] != 2.0 {
				t.Fatalf("execute must use the published table (x2), got %+v err=%v", live, err)
			}
			draft, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{Input: input})
			if err != nil || draft.Error != "" || draft.Output["multiplier"] != 5.0 {
				t.Fatalf("simulate must use the draft table (x5), got %+v err=%v", draft, err)
			}
			if len(fake.graphRefs) != 2 || !strings.HasPrefix(fake.graphRefs[0], publishedTableRef) || fake.graphRefs[1] != draftTableRef+table.ID {
				t.Fatalf("execute must bind the node to the revision and simulate to the draft row, got %v", fake.graphRefs)
			}
		})
	}
}

func TestLifecycle_EveryDecisionTableNodeEvaluatesItsOwnTable(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	ctx := authorCtx()

	first := fake.addDraftTable(ctx, loyaltyCalculate, "First", loyaltyTable(t, "2"))
	second := fake.addDraftTable(ctx, loyaltyCalculate, "Second", loyaltyTable(t, "3"))
	fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(first.ID, second.ID))
	if _, err := s.Publish(ctx, loyaltyCalculate, "two tables"); err != nil {
		t.Fatal(err)
	}

	resp, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{Input: map[string]any{"amount": 10.0}, RequirePublished: true})
	if err != nil || resp.Error != "" {
		t.Fatalf("execute: %+v err=%v", resp, err)
	}
	if len(fake.graphRefs) != 2 || !strings.HasSuffix(fake.graphRefs[0], "/"+first.ID) || !strings.HasSuffix(fake.graphRefs[1], "/"+second.ID) {
		t.Fatalf("each node must load the table it names, got %v", fake.graphRefs)
	}
	if resp.Output["multiplier"] != 3.0 {
		t.Fatalf("the second node's table decides the result, got %v", resp.Output)
	}
}

func TestLifecycle_InheritedGraphEvaluatesTheTemplateTable(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()

	resp, err := s.ExecuteLogic(authorCtx(), loyaltyCalculate, ExecuteLogicRequest{
		Input: map[string]any{"amount": 100.0, "customer_tier": "gold"}, RequirePublished: true,
	})
	if err != nil || resp.Error != "" {
		t.Fatalf("execute: %+v err=%v", resp, err)
	}
	if len(fake.graphRefs) != 1 || fake.graphRefs[0] != inheritedTableRef+loyaltyCalculate {
		t.Fatalf("an inherited graph must evaluate the resolved template table, got %v", fake.graphRefs)
	}
}

func TestExecuteLogic_GraphFailure(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	ctx := authorCtx()
	table := fake.addDraftTable(ctx, loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
	fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(table.ID))
	if _, err := s.Publish(ctx, loyaltyCalculate, "v1"); err != nil {
		t.Fatal(err)
	}
	fake.graphError = "price lookup failed"
	input := map[string]any{"amount": 100.0}

	live, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{Input: input, RequirePublished: true})
	if err != nil {
		t.Fatal(err)
	}
	if live.Error != "price lookup failed" || len(live.Output) != 0 || live.FallbackUsed {
		t.Fatalf("a failed published graph is the result, never a table answer: %+v", live)
	}
	if last := fake.audits[len(fake.audits)-1]; last.Status != logicStatusError {
		t.Fatalf("the failure must be audited as an error, got %q", last.Status)
	}

	draft, err := s.ExecuteLogic(ctx, loyaltyCalculate, ExecuteLogicRequest{Input: input})
	if err != nil {
		t.Fatal(err)
	}
	if !draft.FallbackUsed || draft.Output["multiplier"] != 2.0 || draft.Trace["graph_error"] != "price lookup failed" {
		t.Fatalf("simulate may answer from the rule's table but must say so: %+v", draft)
	}
}

func TestExecuteLogic_PinnedTableMustBelongToTheRule(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	other := fake.addDraftTable(authorCtx(), "pos.return.policy", "Returns", constantJDM(t, map[string]string{"allowed": "true"}))

	resp, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{TableID: table.ID, RequirePublished: true})
	if err != nil {
		t.Fatal(err)
	}
	wantReason(t, "pinned table", resp, "v1")

	if _, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{TableID: other.ID, RequirePublished: true}); !apperr.IsBadRequest(err) {
		t.Fatalf("a table of another rule is a client error, got %v", err)
	}
}

func TestGuardRules_FailClosedWhenNoRowDecides(t *testing.T) {
	approveSmallOrders := decisionJDM(t, "first", []string{"order_total"}, []string{"approved", "rejection_reason"},
		jdmRule{when: map[string]string{"order_total": "< 100"}, then: map[string]string{"approved": "true", "rejection_reason": `""`}},
	)
	collectTable := decisionJDM(t, "collect", []string{"order_total"}, []string{"approved"},
		jdmRule{then: map[string]string{"approved": "true"}},
	)
	tests := []struct {
		name  string
		table []byte
		total float64
		// wantApproved is nil when the evaluation must fail.
		wantApproved any
	}{
		{name: "a matching row decides", table: approveSmallOrders, total: 50, wantApproved: true},
		{name: "no matching row is an error, not an approval", table: approveSmallOrders, total: 5000},
		{name: "a collect table has no single decision", table: collectTable, total: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newRuleFake(t)
			fake.setTemplate(creditCheck)
			s := fake.service()
			fake.addDraftTable(authorCtx(), creditCheck, "Credit", tt.table)
			if _, err := s.Publish(authorCtx(), creditCheck, "v1"); err != nil {
				t.Fatal(err)
			}

			resp, err := s.ExecuteLogic(authorCtx(), creditCheck, ExecuteLogicRequest{
				Input: map[string]any{"order_total": tt.total}, RequirePublished: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantApproved != nil {
				if resp.Error != "" || resp.Output["approved"] != tt.wantApproved {
					t.Fatalf("want approved=%v, got %+v", tt.wantApproved, resp)
				}
				return
			}
			if resp.Error == "" || len(resp.Output) != 0 {
				t.Fatalf("an undecided guard must fail with no output, got %+v", resp)
			}
		})
	}
}

func TestWorkflowTableJDM_ServesOnlyThePublishedCopyOfAStoredTable(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	ctx := authorCtx()
	v1 := creditTable(t, "v1")
	table := fake.addDraftTable(ctx, creditCheck, "Credit", v1)

	if _, err := s.WorkflowTableJDM(ctx, table.ID); !apperr.IsConflict(err) {
		t.Fatalf("a table that was never published cannot run in a workflow, got %v", err)
	}
	if _, err := s.Publish(ctx, creditCheck, "v1"); err != nil {
		t.Fatal(err)
	}
	fake.editDraftTable(ctx, creditCheck, table.ID, creditTable(t, "v2 draft"))

	jdm, err := s.WorkflowTableJDM(ctx, table.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(t, jdm, v1) {
		t.Fatal("a workflow node must evaluate the published copy, not the edited draft")
	}
	if _, err := s.WorkflowTableJDM(ctx, decisiontable.PlatformDefaultTableID); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("a template placeholder outside a logic graph is not a table, got %v", err)
	}
}

// A workflow's table id is user input. The references a resolved logic graph
// carries must not work there: "draft:<id>" would run an unpublished table.
func TestTableLoaders_ResolvedReferencesWorkOnlyForLogicGraphRuns(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	ctx := authorCtx()
	draft := creditTable(t, "v2 draft")
	fake.editDraftTable(ctx, creditCheck, table.ID, draft)
	bundle, err := s.EditorBundle(ctx, creditCheck)
	if err != nil {
		t.Fatal(err)
	}
	unpublished := fake.addDraftTable(ctx, "pos.return.policy", "Returns", constantJDM(t, map[string]string{"allowed": "true"}))

	refs := map[string]string{
		"draft row of a published table": draftTableRef + table.ID,
		"draft row never published":      draftTableRef + unpublished.ID,
		"table inside a revision":        publishedTableRef + bundle.PublishedRevisionID + "/" + table.ID,
		"inherited template table":       inheritedTableRef + creditCheck,
	}
	for name, ref := range refs {
		t.Run(name, func(t *testing.T) {
			if jdm, err := s.WorkflowTableJDM(ctx, ref); apperr.ToCode(err) != apperr.CodeValidation || jdm != nil {
				t.Fatalf("an automation workflow must be refused %q with a validation error, got jdm=%s err=%v", ref, jdm, err)
			}
			if _, err := s.GraphTableJDM(ctx, ref); err != nil {
				t.Fatalf("a logic-graph run loads %q: %v", ref, err)
			}
		})
	}

	jdm, err := s.GraphTableJDM(ctx, draftTableRef+table.ID)
	if err != nil || !sameJSON(t, jdm, draft) {
		t.Fatalf("a draft reference loads the draft row, got %s (err=%v)", jdm, err)
	}
}

// A stored graph names tables by id. One whose node carries a resolved
// reference was written to reach a table its source does not give it.
func TestResolveSource_RefusesAStoredGraphThatCarriesAResolvedReference(t *testing.T) {
	const smuggled = draftTableRef + "some-table"
	tests := []struct {
		name             string
		requirePublished bool
		arrange          func(fake *ruleFake)
	}{
		{name: "company draft", arrange: func(fake *ruleFake) {
			fake.addDraftTable(authorCtx(), loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
			fake.setDraftGraph(authorCtx(), loyaltyCalculate, tableGraph(smuggled))
		}},
		{name: "published revision", requirePublished: true, arrange: func(fake *ruleFake) {
			fake.addDraftTable(authorCtx(), loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
			fake.setDraftGraph(authorCtx(), loyaltyCalculate, tableGraph(smuggled))
			// The fake skips publish validation, so the graph reaches a revision.
			fake.revisions = append(fake.revisions, &coderevision.Revision{
				ID: "rev-smuggled", TenantID: fakeTenant, CompanyID: fakeCompany, ScopeLevel: coderevision.ScopeCompany,
				ResourceType: coderevision.ResourceLogic, ResourceID: loyaltyCalculate, RevisionNumber: 1,
				Content: mustJSON(t, workflowbundle.RevisionContent{Graph: tableGraph(smuggled)}), Status: coderevision.StatusPublished,
			})
		}},
		{name: "inherited template", requirePublished: true, arrange: func(fake *ruleFake) {
			fake.templates[loyaltyCalculate].Graph = tableGraph(smuggled)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newRuleFake(t)
			fake.setTemplate(loyaltyCalculate)
			s := fake.service()
			tt.arrange(fake)

			_, err := s.ResolveSource(authorCtx(), loyaltyCalculate, tt.requirePublished)
			if apperr.ToCode(err) != apperr.CodeValidation {
				t.Fatalf("want a validation error, got %v", err)
			}
			if len(fake.graphRefs) != 0 {
				t.Fatalf("no table may be loaded for a refused source, got %v", fake.graphRefs)
			}
		})
	}
}

// A decision-table node evaluates the table its settings name, and the source
// binds that name to a table of its own. A graph that hands the node a
// reference over an edge would have it evaluate whatever the step before it
// produced, so no source resolves such a graph: not for a simulation, and not
// for production, where the reference could name a draft row.
func TestExecuteLogic_RefusesAGraphThatFeedsANodeItsTableOverAnEdge(t *testing.T) {
	// wired is tableGraph with a step whose output is delivered to the tableId
	// input of the table node.
	wired := func(tableID string) wftypes.WorkflowGraph {
		graph := tableGraph(tableID)
		graph.Nodes = append(graph.Nodes, wftypes.Node{ID: "pick", Type: "cel-expression"})
		graph.Edges = append(graph.Edges, wftypes.Edge{Source: "pick", SourceOutput: "output", Target: "table-1", TargetInput: "tableId"})
		return graph
	}
	tests := []struct {
		name             string
		requirePublished bool
		arrange          func(t *testing.T, fake *ruleFake, s *Service)
	}{
		{name: "company draft", arrange: func(t *testing.T, fake *ruleFake, _ *Service) {
			table := fake.addDraftTable(authorCtx(), loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
			fake.setDraftGraph(authorCtx(), loyaltyCalculate, wired(table.ID))
		}},
		{name: "published revision", requirePublished: true, arrange: func(t *testing.T, fake *ruleFake, s *Service) {
			table := fake.addDraftTable(authorCtx(), loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
			fake.setDraftGraph(authorCtx(), loyaltyCalculate, wired(table.ID))
			// The fake skips publish validation, so the graph reaches a revision.
			if _, err := s.Publish(authorCtx(), loyaltyCalculate, "v1"); err != nil {
				t.Fatalf("publish: %v", err)
			}
		}},
		{name: "inherited template", requirePublished: true, arrange: func(_ *testing.T, fake *ruleFake, _ *Service) {
			fake.templates[loyaltyCalculate].Graph = wired(decisiontable.PlatformDefaultTableID)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newRuleFake(t)
			fake.setTemplate(loyaltyCalculate)
			s := fake.service()
			tt.arrange(t, fake, s)

			resp, err := s.ExecuteLogic(authorCtx(), loyaltyCalculate, ExecuteLogicRequest{
				Input: map[string]any{"amount": 10.0}, RequirePublished: tt.requirePublished,
			})

			if apperr.ToCode(err) != apperr.CodeValidation || resp != nil {
				t.Fatalf("want a validation error and no answer, got resp=%+v err=%v", resp, err)
			}
			if message := apperr.ClientMessage(err); !strings.Contains(message, `"table-1"`) || !strings.Contains(message, `"pick"`) {
				t.Fatalf("the refusal must name the table node and the node wired into it, got %q", message)
			}
			if len(fake.graphRefs) != 0 {
				t.Fatalf("no table may be loaded for a refused source, got %v", fake.graphRefs)
			}
		})
	}
}

// An evaluation is served the tables its source bound and no other, whoever
// asks for one while the graph runs. Production is bound to the tables of its
// revision: the draft row of its own table, the table by its plain id, the
// inherited template and the draft of another rule are all refused. A
// simulation is bound to the draft rows of its rule and gets no other either.
func TestBoundTables_ServeOnlyTheTablesTheSourceBound(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	ctx := authorCtx()
	table := fake.addDraftTable(ctx, loyaltyCalculate, "Tiers", loyaltyTable(t, "2"))
	fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(table.ID))
	published, err := s.Publish(ctx, loyaltyCalculate, "v1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	fake.editDraftTable(ctx, loyaltyCalculate, table.ID, loyaltyTable(t, "5"))
	other := fake.addDraftTable(ctx, "pos.return.policy", "Returns", constantJDM(t, map[string]string{"allowed": "true"}))

	inRevision := publishedTableRef + published.Revision.ID + "/" + table.ID
	tests := []struct {
		name             string
		requirePublished bool
		ref              string
		// want is the document served; nil when the reference is refused.
		want []byte
	}{
		{name: "production: the table of its revision", requirePublished: true, ref: " " + inRevision + " ", want: loyaltyTable(t, "2")},
		{name: "production: the draft row of its own table", requirePublished: true, ref: draftTableRef + table.ID},
		{name: "production: its table by its plain id", requirePublished: true, ref: table.ID},
		{name: "production: the inherited template", requirePublished: true, ref: inheritedTableRef + loyaltyCalculate},
		{name: "production: the draft of another rule", requirePublished: true, ref: draftTableRef + other.ID},
		{name: "simulation: the draft row of its own table", ref: draftTableRef + table.ID, want: loyaltyTable(t, "5")},
		{name: "simulation: the draft of another rule", ref: draftTableRef + other.ID},
		{name: "simulation: the table of the live revision", ref: inRevision},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, err := s.ResolveSource(ctx, loyaltyCalculate, tt.requirePublished)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}

			jdm, err := s.BoundTables(src).DecisionTableJDM(ctx, tt.ref)

			if tt.want == nil {
				if apperr.ToCode(err) != apperr.CodeValidation || jdm != nil {
					t.Fatalf("%q must be refused with a validation error, got jdm=%s err=%v", tt.ref, jdm, err)
				}
				return
			}
			if err != nil || !sameJSON(t, jdm, tt.want) {
				t.Fatalf("%q must be served as the source bound it, got jdm=%s err=%v", tt.ref, jdm, err)
			}
		})
	}
}

func TestCheckTableInputs(t *testing.T) {
	graphNodes := []wftypes.Node{
		{ID: "in", Type: "logic-input"},
		{ID: "pick", Type: "cel-expression"},
		{ID: "route", Type: decisionTableNodeType, Metadata: map[string]string{"tableId": "tbl-1"}},
		{ID: "out", Type: "logic-output"},
	}
	record := wftypes.Edge{Source: "in", SourceOutput: "payload", Target: "route", TargetInput: "input"}
	tests := []struct {
		name    string
		edges   []wftypes.Edge
		refused bool
	}{
		{name: "a graph without edges"},
		{name: "the record a table evaluates arrives over an edge", edges: []wftypes.Edge{record}},
		{name: "an edge that only orders the table after a step", edges: []wftypes.Edge{record, {Source: "pick", Target: "route"}}},
		{name: "an input of that name on another kind of node", edges: []wftypes.Edge{record, {Source: "in", SourceOutput: "payload", Target: "pick", TargetInput: "tableId"}}},
		{name: "the table reference arrives over an edge", edges: []wftypes.Edge{record, {Source: "pick", SourceOutput: "output", Target: "route", TargetInput: "tableId"}}, refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckTableInputs(wftypes.WorkflowGraph{Nodes: graphNodes, Edges: tt.edges})
			if !tt.refused {
				if err != nil {
					t.Fatalf("the graph must be accepted, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), `"route"`) || !strings.Contains(err.Error(), `"pick"`) {
				t.Fatalf("want an error that names the table node and the node wired into it, got %v", err)
			}
		})
	}
}

func TestGraphTableJDM_RevisionReferencesAreCompanyScoped(t *testing.T) {
	_, s, table := publishedCreditRule(t)
	bundle, err := s.EditorBundle(authorCtx(), creditCheck)
	if err != nil {
		t.Fatal(err)
	}
	ref := publishedTableRef + bundle.PublishedRevisionID + "/" + table.ID

	if _, err := s.GraphTableJDM(authorCtx(), ref); err != nil {
		t.Fatalf("the owning company reads its revision: %v", err)
	}
	if _, err := s.GraphTableJDM(userCtx(otherCompany, "intruder"), ref); !apperr.IsNotFound(err) {
		t.Fatalf("another company must not read the revision, even once cached, got %v", err)
	}
}

func TestRestoreDraft_IsAFullRestoreOfTheRevision(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(loyaltyCalculate)
	s := fake.service()
	ctx := authorCtx()

	kept := fake.addDraftTable(ctx, loyaltyCalculate, "Kept", loyaltyTable(t, "2"))
	dropped := fake.addDraftTable(ctx, loyaltyCalculate, "Dropped later", loyaltyTable(t, "3"))
	fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(kept.ID, dropped.ID))
	v1, err := s.Publish(ctx, loyaltyCalculate, "v1")
	if err != nil {
		t.Fatal(err)
	}

	// The draft moves on: one table edited, one deleted, one added, graph rewired.
	fake.editDraftTable(ctx, loyaltyCalculate, kept.ID, loyaltyTable(t, "9"))
	if err := fake.DeleteDecisionTable(ctx, dropped.ID); err != nil {
		t.Fatal(err)
	}
	added := fake.addDraftTable(ctx, loyaltyCalculate, "Added later", loyaltyTable(t, "7"))
	fake.setDraftGraph(ctx, loyaltyCalculate, tableGraph(added.ID))

	bundle, err := s.RestoreDraft(ctx, loyaltyCalculate, v1.Revision.ID)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	ids := map[string]bool{}
	for _, table := range bundle.Tables {
		ids[table.ID] = true
	}
	if len(ids) != 2 || !ids[kept.ID] || !ids[dropped.ID] {
		t.Fatalf("the draft must hold exactly the revision's tables (deleted one back, added one gone), got %v", ids)
	}
	if bundle.HasUnpublishedChanges || bundle.Status != "published" {
		t.Fatalf("a draft restored from the live revision equals it, got status=%q diff=%+v", bundle.Status, bundle.DraftChanges)
	}
	draft := simulate(t, s, ctx, loyaltyCalculate)
	if draft.Error != "" || draft.Output["multiplier"] != 3.0 {
		t.Fatalf("the restored graph and tables must run as in v1, got %+v", draft)
	}
}

func TestRestoreDraft_RejectsARevisionOfAnotherCompanyOrRule(t *testing.T) {
	_, s, _ := publishedCreditRule(t)
	bundle, err := s.EditorBundle(authorCtx(), creditCheck)
	if err != nil {
		t.Fatal(err)
	}
	revisionID := bundle.PublishedRevisionID

	if _, err := s.RestoreDraft(userCtx(otherCompany, "intruder"), creditCheck, revisionID); !apperr.IsNotFound(err) {
		t.Fatalf("a revision of another company must be not found, got %v", err)
	}
	if _, err := s.RestoreDraft(authorCtx(), "pos.return.policy", revisionID); !errors.Is(err, errRuleNotFound) {
		t.Fatalf("a revision of another rule must be not found, got %v", err)
	}
	other, err := s.EditorBundle(userCtx(otherCompany, "intruder"), creditCheck)
	if err != nil {
		t.Fatal(err)
	}
	if other.Provenance.Source != wftypes.TemplateScopePlatform {
		t.Fatalf("the other company's rule must be untouched, got source %q", other.Provenance.Source)
	}
}

func TestDiffContent(t *testing.T) {
	table := func(id, name, content string) workflowbundle.RevisionTable {
		return workflowbundle.RevisionTable{ID: id, Name: name, Content: []byte(content)}
	}
	published := workflowbundle.RevisionContent{
		Graph:  tableGraph("t1"),
		Tables: []workflowbundle.RevisionTable{table("t1", "One", `{"a":1,"b":[]}`), table("t2", "Two", `{"x":1}`)},
	}
	linked := tableGraph("t1")
	linked.Tags = []string{"entity:SalesOrder", "entity:Invoice"}
	tests := []struct {
		name       string
		draft      workflowbundle.RevisionContent
		wantGraph  bool
		wantTables map[string]string
	}{
		{
			name: "same content in another encoding is no change",
			draft: workflowbundle.RevisionContent{
				Graph:  tableGraph("t1"),
				Tables: []workflowbundle.RevisionTable{table("t1", "One", `{ "b": [], "a": 1 }`), table("t2", "Two", `{"x":1}`)},
			},
		},
		{
			name:  "listed on other records",
			draft: workflowbundle.RevisionContent{Graph: linked, Tables: published.Tables},
		},
		{
			name: "graph rewired",
			draft: workflowbundle.RevisionContent{
				Graph:  tableGraph("t2"),
				Tables: published.Tables,
			},
			wantGraph: true,
		},
		{
			name: "table modified, removed and added",
			draft: workflowbundle.RevisionContent{
				Graph:  tableGraph("t1"),
				Tables: []workflowbundle.RevisionTable{table("t1", "One", `{"a":2}`), table("t3", "Three", `{}`)},
			},
			wantTables: map[string]string{"t1": workflowbundle.TableModified, "t2": workflowbundle.TableRemoved, "t3": workflowbundle.TableAdded},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changes, err := diffContent(tt.draft, published)
			if err != nil {
				t.Fatal(err)
			}
			if !tt.wantGraph && len(tt.wantTables) == 0 {
				if changes != nil {
					t.Fatalf("expected no changes, got %+v", changes)
				}
				return
			}
			if changes == nil || changes.Graph != tt.wantGraph || len(changes.Tables) != len(tt.wantTables) {
				t.Fatalf("changes = %+v, want graph=%v tables=%v", changes, tt.wantGraph, tt.wantTables)
			}
			for _, change := range changes.Tables {
				if tt.wantTables[change.ID] != change.Change {
					t.Fatalf("table %s: got %q, want %q", change.ID, change.Change, tt.wantTables[change.ID])
				}
			}
		})
	}
}
