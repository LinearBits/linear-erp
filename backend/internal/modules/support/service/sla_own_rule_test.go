package service

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// slaRule answers support.sla_policy from a function, as a rule written in
// source.
type slaRule struct {
	source string
	answer func(in map[string]any) map[string]any
	asked  []map[string]any
}

func (r *slaRule) Execute(_ context.Context, _ string, in map[string]any, _ string) (*runner.Result, error) {
	r.asked = append(r.asked, in)
	return &runner.Result{Output: r.answer(in), Trace: map[string]any{"source": r.source, "revision": 2}}, nil
}
func (*slaRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*slaRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (r *slaRule) Own(context.Context, string) (bool, error)       { return r.source == "company", nil }

func publishSLA(t *testing.T, source string, answer func(map[string]any) map[string]any) *slaRule {
	t.Helper()
	rule := &slaRule{source: source, answer: answer}
	runner.Register(rule)
	t.Cleanup(func() { runner.Register(nil) })
	return rule
}

// byUrgency gives an urgent request four hours, a VIP eight and the others
// three days.
func byUrgency(in map[string]any) map[string]any {
	switch {
	case in["priority"] == "urgent":
		return map[string]any{"resolution_hours": 4.0, "escalation_role": "Floor manager"}
	case in["customer_status"] == "vip":
		return map[string]any{"first_response_hours": 2.0, "resolution_hours": 8.0, "escalation_role": "supervisor"}
	}
	return map[string]any{"first_response_hours": 24.0, "resolution_hours": 72.0, "escalation_role": "supervisor"}
}

const slaEntity = "SupportCase"

// storedCase is an open case of a VIP customer, kept with the targets an
// earlier rule gave it.
func storedCase(t *testing.T, sla map[string]any) (*Service, *testutil.MockEntityRepository) {
	t.Helper()
	deps, repo := depstest.Stored(t, slaEntity, map[string]any{
		"id": "t-1", "status": "open", "priority": "normal", "customer_id": "cu-1", "subject": "Till jams",
		"opened_at": "2026-12-16T10:00:00Z", "raw_payload": map[string]any{"source": "phone", "sla_policy": sla},
	})
	repo.Seed("Customer", map[string]any{"id": "cu-1", "status": "VIP"})
	return New(deps), repo
}

func TestSLARuleReadsTheCustomersStatus(t *testing.T) {
	svc, _ := storedCase(t, nil)
	rule := publishSLA(t, "company", byUrgency)
	doc := map[string]any{"customer_id": "cu-1", "opened_at": "2026-12-16T10:00:00Z"}
	svc.applySLAPolicy(context.Background(), doc)
	if len(rule.asked) != 1 || rule.asked[0]["customer_status"] != "vip" || rule.asked[0]["customer_tier"] != "" || rule.asked[0]["priority"] != "normal" {
		t.Fatalf("asked %+v", rule.asked)
	}
	if sla := storedSLA(doc); sla["resolution_due_at"] != "2026-12-16T18:00:00Z" || sla["own_rule"] != true {
		t.Fatalf("sla = %+v", sla)
	}
}

// A save that changes what the company's own rule reads moves the targets of
// an open request, and leaves nothing of the earlier answer behind.
func TestASaveMovesTheTargetsOfAnOpenRequest(t *testing.T) {
	early := map[string]any{"first_response_hours": 2.0, "first_response_due_at": "2026-12-16T12:00:00Z", "resolution_hours": 8.0, "note": "kept"}
	svc, repo := storedCase(t, early)
	rule := publishSLA(t, "company", byUrgency)
	save := func(ctx context.Context, patch map[string]any) map[string]any {
		t.Helper()
		if err := svc.NormalizeSupportCaseChange(ctx, "t-1", patch); err != nil {
			t.Fatal(err)
		}
		return patch
	}

	patch := save(context.Background(), map[string]any{"priority": "Urgent"})
	sla := storedSLA(patch)
	if sla["resolution_due_at"] != "2026-12-16T14:00:00Z" || sla["escalation_role"] != "Floor manager" || sla["note"] != "kept" || sla["first_response_hours"] != nil || sla["first_response_due_at"] != nil {
		t.Fatalf("sla = %+v", sla)
	}
	if patch["raw_payload"].(map[string]any)["source"] != "phone" {
		t.Fatalf("raw_payload = %+v", patch["raw_payload"])
	}
	rows, err := repo.Get(context.Background(), slaEntity, "t-1")
	if err != nil || storedSLA(rows)["resolution_hours"] != 8.0 {
		t.Fatalf("the stored row changed before the save: %+v, %v", rows, err)
	}

	rule.asked = nil
	for name, c := range map[string]struct {
		ctx   context.Context
		patch map[string]any
	}{
		"a note":                {context.Background(), map[string]any{"description": "It jams at noon"}},
		"the same priority":     {context.Background(), map[string]any{"priority": "NORMAL", "customer_id": "cu-1"}},
		"the save of an action": {crud.WithLifecyclePersist(context.Background()), map[string]any{"priority": "urgent"}},
	} {
		if patch := save(c.ctx, c.patch); patch["raw_payload"] != nil {
			t.Errorf("%s: %+v", name, patch)
		}
	}
	if len(rule.asked) != 0 {
		t.Fatalf("asked %+v", rule.asked)
	}

	repo.Seed(slaEntity, map[string]any{"id": "t-2", "status": "resolved", "priority": "normal"})
	patch = map[string]any{"priority": "urgent"}
	if err := svc.NormalizeSupportCaseChange(context.Background(), "t-2", patch); err != nil || patch["raw_payload"] != nil {
		t.Fatalf("a resolved request keeps its targets: %v %+v", err, patch)
	}
}

// The example every company starts with leaves the targets of a stored request
// alone, unless a rule of the company's own had set them.
func TestTheExampleMovesNoStoredTargets(t *testing.T) {
	svc, _ := storedCase(t, map[string]any{"resolution_hours": 72.0})
	example := publishSLA(t, "platform", byUrgency)
	patch := map[string]any{"priority": "urgent"}
	if err := svc.NormalizeSupportCaseChange(context.Background(), "t-1", patch); err != nil || patch["raw_payload"] != nil || len(example.asked) != 0 {
		t.Fatalf("%v %+v, asked %v", err, patch, example.asked)
	}

	svc, _ = storedCase(t, map[string]any{"resolution_hours": 9.0, "own_rule": true})
	patch = map[string]any{"priority": "urgent"}
	if err := svc.NormalizeSupportCaseChange(context.Background(), "t-1", patch); err != nil {
		t.Fatal(err)
	}
	if sla := storedSLA(patch); sla["resolution_hours"] != 4.0 || sla["own_rule"] != nil {
		t.Fatalf("a rule that was turned off still counts: %+v", sla)
	}
}

// peopleOf is an authorization port that knows who may see requests. A
// supervisor may do no more than that.
type peopleOf struct {
	plugincaps.AuthorizationPort
	holders []plugincaps.PermissionHolder
}

func (p peopleOf) PermissionHolders(_ context.Context, req plugincaps.AuthorizeRequest) ([]plugincaps.PermissionHolder, error) {
	return slices.DeleteFunc(slices.Clone(p.holders), func(h plugincaps.PermissionHolder) bool {
		return req.Action == plugincaps.ActionEdit && tenant.FromContext(h.Ctx).Role == "supervisor"
	}), nil
}

func (peopleOf) PassesDataScope(ctx context.Context, _ string, _ map[string]any) bool {
	return tenant.FromContext(ctx).UserID != "elsewhere"
}

func TestEscalatingReachesTheRoleOfTheRule(t *testing.T) {
	var people peopleOf
	for user, scope := range map[string]tenant.Scope{
		"floor":     {Role: "floor_manager"},
		"lead":      {Role: "Team lead", BaseRoleType: "floor_manager"},
		"elsewhere": {Role: "floor_manager"},
		"boss":      {Role: "floor_manager"},
		"clerk":     {Role: "support_agent"},
		"eve":       {Role: "supervisor"},
	} {
		scope.UserID, scope.CompanyID = user, "co-1"
		people.holders = append(people.holders, plugincaps.PermissionHolder{UserID: user, Ctx: tenant.WithScope(context.Background(), scope)})
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "te-1", CompanyID: "co-1", UserID: "boss"})
	told := func(source string, row map[string]any) []string {
		t.Helper()
		svc, repo := storedCase(t, nil)
		pluginkit.RegisterCapabilityBindings(svc.deps.Registry, pluginkit.BindCapability(plugincaps.CapAuthorization, plugincaps.AuthorizationPort(people)))
		crud.Register("Notification", crud.NewEntityService("Notification", "test", svc.deps))
		publishSLA(t, source, byUrgency)
		if err := svc.EscalateSupportCase(ctx, row); err != nil {
			t.Fatal(err)
		}
		notes, _, err := repo.List(ctx, "Notification", nil, 50, 0)
		if err != nil {
			t.Fatal(err)
		}
		var users []string
		for _, n := range notes {
			if n["type"] != "ticket_assigned" || n["message"] != "It needs the role "+conv.AsString(storedSLA(row)["escalation_role"])+". Nobody has it yet." {
				t.Fatalf("notice = %+v", n)
			}
			users = append(users, conv.AsString(n["auth_user_id"]))
		}
		slices.Sort(users)
		return users
	}
	high := func() map[string]any {
		return map[string]any{"id": "t-1", "status": "open", "priority": "high", "subject": "Till jams", "opened_at": "2026-12-16T10:00:00Z"}
	}
	if got := told("company", high()); !slices.Equal(got, []string{"floor", "lead"}) {
		t.Fatalf("told %v", got)
	}
	// Who holds the role a normal request goes to may only look at it: whoever
	// works on it hears too.
	normal := high()
	normal["priority"] = "low"
	if got := told("company", normal); !slices.Equal(got, []string{"clerk", "eve", "floor", "lead"}) {
		t.Fatalf("told %v", got)
	}
	if got := told("platform", high()); len(got) != 0 {
		t.Fatalf("the example told %v", got)
	}
}
