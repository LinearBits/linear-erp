package logicinvoke

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func resolveWith(t *testing.T, ctx context.Context, key string, res *runner.Result) {
	t.Helper()
	runner.Register(&stubResolveExecutor{result: res})
	t.Cleanup(func() { runner.Register(nil) })
	Resolve(ctx, key, nil, Options{})
}

func TestDecisions_RecordsPublishedRulesOnly(t *testing.T) {
	ctx, decisions := WithDecisions(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))

	resolveWith(t, ctx, "pos.checkout.validate", &runner.Result{
		Output: map[string]any{"valid": true},
		Trace:  map[string]any{"source": "company", "revision": 3},
	})
	resolveWith(t, ctx, "promotions.apply", &runner.Result{
		Output: map[string]any{"auto_apply": true},
		Trace:  map[string]any{"source": "platform"},
	})
	resolveWith(t, ctx, "pos.return.policy", &runner.Result{
		Output: map[string]any{"allowed": false},
		Trace:  map[string]any{"source": "tenant"},
	})
	resolveWith(t, ctx, "pricing.resolve", &runner.Result{
		Trace: map[string]any{"source": "company", "revision": 1},
		Error: "boom",
	})

	got := decisions.List()
	want := []Decision{
		{Key: "pos.checkout.validate", Source: "company", Revision: 3, Outcome: "valid"},
		{Key: "pos.return.policy", Source: "tenant", Outcome: "refused"},
	}
	if len(got) != len(want) {
		t.Fatalf("decisions = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("decision %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestDecisions_SameKeyKeepsLatestOutcome(t *testing.T) {
	ctx, decisions := WithDecisions(context.Background())
	resolveWith(t, ctx, "pos.session.open", &runner.Result{Output: map[string]any{"allowed": true, "require_manager": true}, Trace: map[string]any{"source": "company", "revision": 1}})
	resolveWith(t, ctx, "pos.session.open", &runner.Result{Output: map[string]any{"allowed": true}, Trace: map[string]any{"source": "company", "revision": 1}})
	got := decisions.List()
	if len(got) != 1 || got[0].Outcome != "allowed" {
		t.Fatalf("decisions = %+v", got)
	}
}

func TestDecisions_NoCollectorRecordsNothing(t *testing.T) {
	resolveWith(t, context.Background(), "pos.checkout.validate", &runner.Result{Output: map[string]any{"valid": true}, Trace: map[string]any{"source": "company"}})
	var d *Decisions
	if d.List() != nil {
		t.Fatal("nil collector must list nothing")
	}
}

func TestPayloadWithDecisions_MergesIntoStoredPayload(t *testing.T) {
	stored := json.RawMessage(`{"tax_breakdown":[1],"logic_applied":[{"key":"pos.session.open","source":"company","revision":1,"outcome":"allowed"}]}`)
	out, ok := PayloadWithDecisions(stored, []Decision{{Key: "pos.session.close", Source: "company", Revision: 2, Outcome: "warn"}})
	if !ok {
		t.Fatal("expected a payload to write")
	}
	if out["tax_breakdown"] == nil {
		t.Fatal("other payload keys must be kept")
	}
	got := DecisionsFromPayload(out)
	if len(got) != 2 || got[0].Key != "pos.session.open" || got[1].Key != "pos.session.close" || got[1].Outcome != "warn" {
		t.Fatalf("merged = %+v", got)
	}
	if _, ok := PayloadWithDecisions(stored, nil); ok {
		t.Fatal("nothing to add must write nothing")
	}
}
