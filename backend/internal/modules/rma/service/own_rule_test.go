package service

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// companyRmaRule is a return rule the company wrote.
type companyRmaRule struct{ *stubRmaPolicyRunner }

func (companyRmaRule) Own(context.Context, string) (bool, error) { return true, nil }

func ownRmaRuleSays(t *testing.T, out map[string]any) *stubRmaPolicyRunner {
	t.Helper()
	exec := &stubRmaPolicyRunner{out: out}
	runner.Register(companyRmaRule{exec})
	t.Cleanup(func() { runner.Register(nil) })
	return exec
}

var rmaAskedOn = time.Date(2026, 12, 20, 22, 30, 0, 0, time.UTC)

// rmaRuleFixture is a company in Cairo that sold two lamps on 11 September, as
// its calendar has it, and invoiced a desk on 1 December.
func rmaRuleFixture(t *testing.T, request map[string]any) (*functions.Registry, *Service, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	row := map[string]any{"id": "rma-1", "tenant_id": "t1", "company_id": "c1", "reason": " Wrong colour ", "status": "draft"}
	maps.Copy(row, request)
	deps, repo := depstest.Stored(t, rmatypes.EntityRmaRequest, row)
	deps.Clock = pluginkit.FixedClock{Fixed: rmaAskedOn}
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
	repo.Seed("Sale", map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "sale_date": time.Date(2026, 9, 10, 22, 0, 0, 0, time.UTC)})
	repo.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_date": time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)})
	repo.Seed(rmatypes.EntityRmaItem, map[string]any{
		"id": "i1", "tenant_id": "t1", "company_id": "c1", "rma_request_id": "rma-1", "product_id": "lamp", "quantity": 2, "unit_price": 25.0, "condition": "opened",
	})
	registry, svc := functions.NewRegistry(), New(deps)
	RegisterFunctions(registry, svc)
	return registry, svc, repo, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
}

func runRmaStep(t *testing.T, registry *functions.Registry, ctx context.Context, name string) (map[string]any, error) {
	t.Helper()
	out, err := registry.Dispatch(ctx, name, json.RawMessage(`{"id":"rma-1"}`))
	row, _ := out.(map[string]any)
	return row, err
}

func wantRmaRefusal(t *testing.T, err error, want string) {
	t.Helper()
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if details, _ := refusal.Details.(map[string]any); details["rule"] != rmaEligibilityPolicyLogicKey {
		t.Fatalf("%q does not name the rule: %v", err, refusal.Details)
	}
}

func TestOwnRmaRule_IsToldWhenTheGoodsWereBought(t *testing.T) {
	for name, tc := range map[string]struct {
		request map[string]any
		days    float64
		known   bool
	}{
		// 11 September to 21 December, both days as Cairo has them.
		"on a sale":              {map[string]any{"sale_id": "sale-1"}, 101, true},
		"on an invoice":          {map[string]any{"invoice_id": "inv-1"}, 20, true},
		"nobody says":            {nil, 0, false},
		"on a sale that is gone": {map[string]any{"sale_id": "sale-9"}, 0, false},
		"as the request says":    {map[string]any{"raw_payload": map[string]any{"days_since_purchase": 8.0}}, 8, true},
	} {
		t.Run(name, func(t *testing.T) {
			registry, _, _, ctx := rmaRuleFixture(t, tc.request)
			exec := ownRmaRuleSays(t, map[string]any{"allowed": true})
			if _, err := runRmaStep(t, registry, ctx, "submitRmaRequest"); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{
				"days_since_purchase": tc.days, "purchase_known": tc.known, "item_count": 1.0, "total_amount": 50.0,
				"reason": "Wrong colour", "reason_code": "", "item_condition": "opened",
			}
			if len(exec.inputs) != 1 || !reflect.DeepEqual(exec.inputs[0], want) {
				t.Fatalf("the rule was told %v, want %v", exec.inputs, want)
			}
		})
	}
}

// The platform's table refuses what is over 90 days old, and nobody chose
// that: it goes on hearing 0 days, and nothing it was not told before.
func TestPlatformRmaTable_IsAskedAsBefore(t *testing.T) {
	registry, _, repo, ctx := rmaRuleFixture(t, map[string]any{"sale_id": "sale-1"})
	exec := &stubRmaPolicyRunner{out: map[string]any{"allowed": true, "restocking_fee_pct": 10.0, "resolution": "deny"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	if _, err := runRmaStep(t, registry, ctx, "submitRmaRequest"); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"days_since_purchase": 0.0, "item_count": 1.0, "total_amount": 50.0, "reason_code": "", "item_condition": "opened"}
	if len(exec.inputs) != 1 || !reflect.DeepEqual(exec.inputs[0], want) {
		t.Fatalf("the table was told %v, want %v", exec.inputs, want)
	}
	exec.out = map[string]any{"allowed": false}
	if row, err := runRmaStep(t, registry, ctx, "approveRmaRequest"); err != nil || row["status"] != "approved" || len(exec.inputs) != 1 {
		t.Fatalf("approved = %v, %v; asked %d times", row["status"], err, len(exec.inputs))
	}
	stored, _ := repo.Get(ctx, rmatypes.EntityRmaRequest, "rma-1")
	if fee, word := policyTerms(stored); fee != 10 || word != "deny" {
		t.Fatalf("the request keeps %v%% and %q", fee, word)
	}
}

func TestOwnRmaRule_DecidesAgainAtApproval(t *testing.T) {
	registry, _, repo, ctx := rmaRuleFixture(t, map[string]any{"sale_id": "sale-1"})
	exec := ownRmaRuleSays(t, map[string]any{"allowed": true, "restocking_fee_pct": 5.0})
	if _, err := runRmaStep(t, registry, ctx, "submitRmaRequest"); err != nil {
		t.Fatal(err)
	}
	// Two weeks pass, and a line is changed. The days still end when the
	// customer asked.
	asked := rmaAskedOn.AddDate(0, 0, -14)
	if _, err := repo.Update(ctx, rmatypes.EntityRmaRequest, "rma-1", map[string]any{"submitted_at": asked}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, rmatypes.EntityRmaItem, "i1", map[string]any{"condition": "damaged"}); err != nil {
		t.Fatal(err)
	}
	for _, no := range []map[string]any{{"allowed": false, "reason": "damaged_by_customer"}, {"allowed": true, "resolution": "deny", "reason": "damaged_by_customer"}} {
		exec.out = no
		_, err := runRmaStep(t, registry, ctx, "approveRmaRequest")
		wantRmaRefusal(t, err, "not eligible under company return policy (damaged by customer)")
	}
	if in := exec.inputs[len(exec.inputs)-1]; in["item_condition"] != "damaged" || in["days_since_purchase"] != 87.0 {
		t.Fatalf("approval told the rule %v", in)
	}
	exec.out = map[string]any{"allowed": true, "restocking_fee_pct": 20.0, "auto_approve": true, "resolution": "credit", "reason": "damaged"}
	row, err := runRmaStep(t, registry, ctx, "approveRmaRequest")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := row["raw_payload"].(map[string]any)
	want := map[string]any{"restocking_fee_pct": 20.0, "auto_approve": false, "resolution": "credit", "reason": "damaged"}
	if row["status"] != "approved" || row["approved_by_id"] != "u1" || !reflect.DeepEqual(payload["eligibility_policy"], want) || payload["logic_applied"] == nil {
		t.Fatalf("approved %v by %v with %v", row["status"], row["approved_by_id"], payload)
	}
}

// allowedTo is a caller with these permissions and no others.
type allowedTo struct {
	plugincaps.AuthorizationPort
	may []string
}

func (a allowedTo) CheckPermission(_ context.Context, resource, action string) error {
	for _, may := range a.may {
		if may == resource+":"+action {
			return nil
		}
	}
	return apperr.Forbidden("no")
}

func TestOwnRmaRule_HoldsWhoSettlesToItsTerms(t *testing.T) {
	ownRmaRuleSays(t, nil)
	till := &plugincaps.ReturnDocument{Outcomes: []string{plugincaps.ReturnOutcomeRefund, plugincaps.ReturnOutcomeStoreCredit}}
	invoice := &plugincaps.ReturnDocument{Outcomes: []string{plugincaps.ReturnOutcomeCreditNote, plugincaps.ReturnOutcomeRefund, plugincaps.ReturnOutcomeReplacement}}
	for _, tc := range []struct {
		name    string
		terms   rmaEligibilityResult
		doc     *plugincaps.ReturnDocument
		outcome string
		fee     float64
		want    string
	}{
		{name: "what the rule says", terms: rmaEligibilityResult{restockingFeePct: 15, resolution: "refund"}, doc: till, outcome: "refund", fee: 15},
		{name: "a higher fee", terms: rmaEligibilityResult{restockingFeePct: 15}, doc: till, outcome: "refund", fee: 20},
		{name: "a lower fee", terms: rmaEligibilityResult{restockingFeePct: 12.5}, doc: till, outcome: "refund", want: "keeps a 12.5% restocking fee"},
		{name: "money instead of store credit", terms: rmaEligibilityResult{resolution: "credit"}, doc: till, outcome: "refund", want: "gives store credit here"},
		{name: "money instead of a credit note", terms: rmaEligibilityResult{resolution: "Store credit"}, doc: invoice, outcome: "refund", want: "gives a credit note here"},
		{name: "money instead of new goods", terms: rmaEligibilityResult{resolution: "replace"}, doc: invoice, outcome: "refund", want: "gives a replacement here"},
		{name: "goods the till cannot replace", terms: rmaEligibilityResult{resolution: "replace"}, doc: till, outcome: "refund"},
		{name: "credit instead of money", terms: rmaEligibilityResult{resolution: "refund"}, doc: invoice, outcome: "credit_note"},
		{name: "a word of their own", terms: rmaEligibilityResult{resolution: "ask the boss"}, doc: till, outcome: "refund"},
		{
			name: "goods that may not come back", terms: rmaEligibilityResult{refused: true, reason: "arrived_damaged"}, doc: till, outcome: "refund",
			want: "does not allow this return (arrived damaged)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := (&Service{authz: allowedTo{}}).refuseBetterTerms(context.Background(), tc.terms, tc.doc, tc.outcome, tc.fee)
			if tc.want == "" && err != nil {
				t.Fatal(err)
			}
			if tc.want != "" {
				wantRmaRefusal(t, err, tc.want)
			}
			for _, right := range []string{"pos:approve", "return:void"} {
				boss := &Service{authz: allowedTo{may: []string{right}}}
				if err := boss.refuseBetterTerms(context.Background(), tc.terms, tc.doc, tc.outcome, tc.fee); err != nil {
					t.Fatalf("with %s: %v", right, err)
				}
			}
		})
	}
}

// Before anything came the goods are what the customer asked for, afterwards
// what came, in the worst condition of it.
func TestAsArrived(t *testing.T) {
	lamp := map[string]any{"id": "i1", "quantity": 3.0, "unit_price": 10.0, "line_total": 30.0, "condition": "new"}
	desk := map[string]any{"id": "i2", "quantity": 1.0, "unit_price": 90.0, "line_total": 90.0, "condition": "damaged"}
	asked := []map[string]any{lamp, desk}
	if got, err := asArrived(asked); err != nil || !reflect.DeepEqual(got, asked) {
		t.Fatalf("before anything came: %v, %v", got, err)
	}
	lamp["received"] = []any{
		map[string]any{"quantity": 1.0, "condition": "new", "disposition": "restock"}, map[string]any{"quantity": 1.0, "condition": "opened", "disposition": "restock"},
	}
	got, err := asArrived(asked)
	if err != nil || len(got) != 1 {
		t.Fatalf("what came: %v, %v", got, err)
	}
	if count, amount, condition := summarizeRmaItemsForPolicy(map[string]any{}, nil, got, 0); count != 1 || amount != 20 || condition != "opened" {
		t.Fatalf("what came is %d lines worth %v, %s", count, amount, condition)
	}
	if lamp["condition"] != "new" || lamp["line_total"] != 30.0 {
		t.Fatalf("the request's own line changed: %v", lamp)
	}
}
