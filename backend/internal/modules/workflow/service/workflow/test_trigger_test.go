package workflowsvc

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func testTriggerCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", UserID: "u-1"})
}

func TestTakeTestTrigger_RemovesItFromTheParameters(t *testing.T) {
	params := map[string]any{
		"note":                   "kept",
		wftypes.TestTriggerParam: map[string]any{"kind": "erp_event", "eventType": "sale.created"},
	}
	trigger, rest, err := takeTestTrigger(params)
	if err != nil {
		t.Fatal(err)
	}
	if trigger == nil || trigger.EventType != "sale.created" {
		t.Fatalf("trigger = %+v", trigger)
	}
	if _, left := rest[wftypes.TestTriggerParam]; left || rest["note"] != "kept" {
		t.Fatalf("rest = %v", rest)
	}
	if _, still := params[wftypes.TestTriggerParam]; !still {
		t.Fatal("the caller's map must not be modified")
	}
	if trigger, _, _ := takeTestTrigger(map[string]any{"a": 1}); trigger != nil {
		t.Fatal("no test trigger expected")
	}
	if _, _, err := takeTestTrigger(map[string]any{wftypes.TestTriggerParam: "text"}); err == nil {
		t.Fatal("a test trigger that is not an object must be refused")
	}
}

func TestApplyTestTrigger_ERPEventTakesScopeFromTheCaller(t *testing.T) {
	env := nodes.Env{TenantName: "Noor Shop"}
	err := applyTestTrigger(testTriggerCtx(), &env, &testTrigger{
		Kind: wftypes.TriggerKindERPEvent, EventType: "sale.created", EntityID: "sample-sale-1",
		Payload: map[string]any{"total": 250.0, "customer_name": "منى حسن", "tenant_id": "someone-else", "full_name": "Mona"},
	})
	if err != nil {
		t.Fatal(err)
	}
	td := env.ERPTrigger
	if td == nil || td.EventType != "sale.created" || td.EntityID != "sample-sale-1" {
		t.Fatalf("trigger = %+v", td)
	}
	if td.TenantID != "t-1" || td.CompanyID != "c-1" || td.ActorID != "u-1" || td.TenantName != "Noor Shop" {
		t.Fatalf("scope must come from the caller: %+v", td)
	}
	if td.Payload["entity_id"] != "sample-sale-1" || td.Payload["actor_id"] != "u-1" || td.Payload["name"] != "Mona" {
		t.Fatalf("payload must carry the keys every ERP trigger carries: %v", td.Payload)
	}
	if env.Parameters[RunRecordNameParam] != "Mona" {
		t.Fatalf("the run lists must know the record's name: %v", env.Parameters)
	}
	if err := applyTestTrigger(testTriggerCtx(), &nodes.Env{}, &testTrigger{Kind: wftypes.TriggerKindERPEvent}); err == nil {
		t.Fatal("an ERP test event without an event type must be refused")
	}
}

func TestApplyTestTrigger_OtherKinds(t *testing.T) {
	env := nodes.Env{Timezone: "Africa/Cairo"}
	ctx := testTriggerCtx()
	if err := applyTestTrigger(ctx, &env, &testTrigger{Kind: wftypes.TriggerKindHTTP, Body: `{"a":1}`}); err != nil {
		t.Fatal(err)
	}
	if td, ok := env.HTTPTrigger.(*wfhttp.HTTPTriggerData); !ok || td.Method != "POST" || td.Body != `{"a":1}` {
		t.Fatalf("http trigger = %+v", env.HTTPTrigger)
	}
	if err := applyTestTrigger(ctx, &env, &testTrigger{Kind: wftypes.TriggerKindSchedule, Expression: "0 9 * * *"}); err != nil {
		t.Fatal(err)
	}
	if env.CronTrigger == nil || env.CronTrigger.ScheduledAt == "" || env.CronTrigger.Timezone != "Africa/Cairo" {
		t.Fatalf("cron trigger = %+v", env.CronTrigger)
	}
	if err := applyTestTrigger(ctx, &env, &testTrigger{Kind: "carrier-pigeon"}); err == nil {
		t.Fatal("an unknown kind must be refused")
	}
}

func TestEnvWithParameters_OnlyATestRunTakesTheSample(t *testing.T) {
	s := &Service{cfg: Config{EnvForContext: func(context.Context) nodes.Env { return nodes.Env{} }}}
	params := map[string]any{wftypes.TestTriggerParam: map[string]any{"kind": "erp_event", "eventType": "stock.low"}}

	env, err := s.envWithParameters(params, true)(testTriggerCtx())
	if err != nil || env.ERPTrigger == nil || env.ERPTrigger.EventType != "stock.low" {
		t.Fatalf("test run: env=%+v err=%v", env.ERPTrigger, err)
	}
	if _, left := env.Parameters[wftypes.TestTriggerParam]; left {
		t.Fatal("the sample must not stay a parameter")
	}
	env, err = s.envWithParameters(params, false)(testTriggerCtx())
	if err != nil || env.ERPTrigger != nil {
		t.Fatalf("a production run must ignore the sample: env=%+v err=%v", env.ERPTrigger, err)
	}
}
