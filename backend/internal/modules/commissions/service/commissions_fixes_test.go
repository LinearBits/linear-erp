package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fakeCRUD struct {
	plugincaps.CRUDPort
	rows      map[string][]map[string]any
	listErr   error
	createErr error
	created   []map[string]any
	updated   map[string]map[string]any
}

func newFakeCRUD() *fakeCRUD {
	return &fakeCRUD{
		rows: map[string][]map[string]any{
			"Company": {{"id": "c1", "currency": "USD"}},
		},
		updated: map[string]map[string]any{},
	}
}

func (f *fakeCRUD) Get(_ context.Context, entity, id string) (map[string]any, error) {
	for _, r := range f.rows[entity] {
		if r["id"] == id {
			return r, nil
		}
	}
	return nil, apperr.NotFound(entity, id)
}

func (f *fakeCRUD) List(_ context.Context, entity string, filters map[string]any, limit, _ int32) ([]map[string]any, int64, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	var out []map[string]any
	for _, r := range f.rows[entity] {
		match := true
		for k, v := range filters {
			if !matchesCommissionFilter(entity, k, r[k], v) {
				match = false
				break
			}
		}
		if match {
			out = append(out, r)
		}
		if limit > 0 && int32(len(out)) >= limit {
			break
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return f.List(ctx, entity, filters, limit, offset)
}

func (f *fakeCRUD) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	row := map[string]any{"id": fmt.Sprintf("new-%d", len(f.created)+1)}
	for k, v := range payload {
		row[k] = v
	}
	f.created = append(f.created, row)
	f.rows[entity] = append(f.rows[entity], row)
	return row, nil
}

func (f *fakeCRUD) Update(_ context.Context, entity string, id string, payload map[string]any) (map[string]any, error) {
	f.updated[id] = payload
	for _, r := range f.rows[entity] {
		if r["id"] == id {
			for k, v := range payload {
				r[k] = v
			}
		}
	}
	return payload, nil
}

func testService(f *fakeCRUD) *Service {
	return &Service{
		deps: depstest.Complete(pluginkit.ServiceDeps{CRUD: f, Clock: pluginkit.FixedClock{Fixed: time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)}}),
	}
}

func scopedCtx(userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID})
}

func withLogic(t *testing.T, res logicinvoke.ResolveResult, ok bool) {
	t.Helper()
	prev := resolveCommissionLogic
	resolveCommissionLogic = func(context.Context, string, map[string]any) (logicinvoke.ResolveResult, bool) {
		return res, ok
	}
	t.Cleanup(func() { resolveCommissionLogic = prev })
}

func rule(id string, fields map[string]any) map[string]any {
	r := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "status": "active", "commission_type": "percentage"}
	for k, v := range fields {
		r[k] = v
	}
	return r
}

func TestSaleCommissionBase(t *testing.T) {
	cases := []struct {
		name    string
		payload map[string]any
		want    float64
	}{
		{"net amount, never the taxed totals", map[string]any{"net_amount": 100.0, "total": 115.0, "grand_total": 115.0}, 100},
		{"zero net does not fall back to total", map[string]any{"net_amount": 0.0, "total": 115.0}, 0},
		{"no net amount is no base", map[string]any{"subtotal": 200.0, "discount": 50.0, "total": 150.0}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := saleCommissionBase(tc.payload); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSelectCommissionRule(t *testing.T) {
	now := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	rows := []map[string]any{
		rule("generic", map[string]any{"rate_percent": 2.0}),
		rule("role", map[string]any{"rate_percent": 5.0, "role_id": "r-sales"}),
		rule("role-pos", map[string]any{"rate_percent": 7.0, "role_id": "r-sales", "sales_channel": "POS"}),
		rule("future", map[string]any{"rate_percent": 50.0, "effective_from": "2027-01-01"}),
		rule("draft", map[string]any{"rate_percent": 50.0, "status": "draft"}),
		rule("archived", map[string]any{"rate_percent": 50.0, "archived": true}),
	}
	rules := parseActiveRules(rows, now)
	if len(rules) != 3 {
		t.Fatalf("expected 3 active rules, got %d", len(rules))
	}
	cases := []struct {
		name    string
		roles   map[string]struct{}
		channel string
		want    string
	}{
		{"no role falls back to generic", nil, "pos", "generic"},
		{"role match", map[string]struct{}{"r-sales": {}}, "web", "role"},
		{"role and channel is most specific", map[string]struct{}{"r-sales": {}}, "pos", "role-pos"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := selectCommissionRule(rules, tc.roles, tc.channel)
			if !ok || got.ID != tc.want {
				t.Fatalf("got %q (%v), want %q", got.ID, ok, tc.want)
			}
		})
	}
}

func TestCalculatePrecedence(t *testing.T) {
	defaultLogic := logicinvoke.ResolveResult{Output: map[string]any{"commission_amount": 8.0, "tier": "gold"}, UsedLogic: true, Source: logicinvoke.SourceEmbed}
	publishedLogic := logicinvoke.ResolveResult{Output: map[string]any{"commission_amount": 3.0}, UsedLogic: true, Source: logicinvoke.SourceCompany}
	platformLogic := logicinvoke.ResolveResult{Output: map[string]any{"commission_amount": 2.0, "tier": "bronze"}, UsedLogic: true, Source: logicinvoke.SourcePlatform}
	cases := []struct {
		name   string
		logic  logicinvoke.ResolveResult
		ok     bool
		rules  []map[string]any
		want   float64
		source string
	}{
		{"published logic overrides rules", publishedLogic, true, []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}, 3, commissionSourceLogic},
		{"rules beat built-in default", defaultLogic, true, []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}, 10, commissionSourceRule},
		{"rules beat the platform default", platformLogic, true, []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}, 10, commissionSourceRule},
		{"no rules uses the platform default", platformLogic, true, nil, 2, commissionSourceLogicDefault},
		{"fixed amount rule", logicinvoke.ResolveResult{}, false, []map[string]any{rule("r", map[string]any{"commission_type": "fixed_amount", "rate_percent": 4.5})}, 4.5, commissionSourceRule},
		{"no rules uses built-in default", defaultLogic, true, nil, 8, commissionSourceLogicDefault},
		{"no rules and no logic is zero", logicinvoke.ResolveResult{}, false, nil, 0, ""},
		{"rules exist but none match is zero", defaultLogic, true, []map[string]any{rule("r", map[string]any{"rate_percent": 10.0, "sales_channel": "web"})}, 0, ""},
		{"tiered rule defers to logic tiers", defaultLogic, true, []map[string]any{rule("r", map[string]any{"commission_type": "tiered"})}, 8, commissionSourceRule},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withLogic(t, tc.logic, tc.ok)
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionRule] = tc.rules
			got, err := testService(f).calculate(scopedCtx(""), commissionCalcInput{EmployeeID: "u1", SaleID: "s1", SalesChannel: "pos", Base: 100, Decimals: 2})
			if err != nil {
				t.Fatal(err)
			}
			if got.Amount != tc.want || got.Source != tc.source {
				t.Fatalf("got %+v, want amount %v source %q", got, tc.want, tc.source)
			}
		})
	}
}

func TestCalculateMatchesRoleThroughEmployeeUser(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{
		rule("generic", map[string]any{"rate_percent": 1.0}),
		rule("role", map[string]any{"rate_percent": 6.0, "role_id": "r-sales"}),
	}
	f.rows["Employee"] = []map[string]any{{"id": "emp-1", "user_id": "u1"}}
	f.rows["UserRole"] = []map[string]any{
		{"id": "ur1", "tenant_id": "t1", "member_id": "u1", "role_id": "r-sales", "is_active": true},
		{"id": "ur2", "tenant_id": "t1", "member_id": "u1", "role_id": "r-other-co", "company_id": "c2"},
	}
	got, err := testService(f).calculate(scopedCtx(""), commissionCalcInput{EmployeeID: "emp-1", Base: 200, Decimals: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.Amount != 12 || got.CommissionRuleID != "role" {
		t.Fatalf("got %+v", got)
	}
}

// Built-in roles are held by type (user_roles.role_type, no role_id): a rule
// for the Sales Representative role matches a user holding sales_rep.
func TestCalculateMatchesRoleByRoleType(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{
		rule("generic", map[string]any{"rate_percent": 1.0}),
		rule("reps", map[string]any{"rate_percent": 6.0, "role_id": "r-sales-rep"}),
		rule("cashiers", map[string]any{"rate_percent": 9.0, "role_id": "r-cashier"}),
	}
	f.rows["Role"] = []map[string]any{
		{"id": "r-sales-rep", "role_code": "sales_rep"},
		{"id": "r-cashier", "role_code": "cashier"},
	}
	f.rows["Employee"] = []map[string]any{{"id": "emp-1", "user_id": "u1"}}
	f.rows["UserRole"] = []map[string]any{
		{"id": "ur1", "tenant_id": "t1", "member_id": "u1", "role_type": "sales_rep", "is_active": true},
	}
	got, err := testService(f).calculate(scopedCtx(""), commissionCalcInput{EmployeeID: "emp-1", Base: 200, Decimals: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.Amount != 12 || got.CommissionRuleID != "reps" {
		t.Fatalf("got %+v", got)
	}
}

// A custom role has no code, only the base type it is derived from: its rule
// matches the users assigned that role, not everyone holding the base type.
func TestCalculateCustomRoleRuleDoesNotMatchItsBaseType(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{
		rule("generic", map[string]any{"rate_percent": 1.0}),
		rule("senior", map[string]any{"rate_percent": 9.0, "role_id": "r-senior"}),
	}
	f.rows["Role"] = []map[string]any{{"id": "r-senior", "role_code": "", "base_role_type": "sales_rep"}}
	f.rows["Employee"] = []map[string]any{{"id": "emp-1", "user_id": "u1"}, {"id": "emp-2", "user_id": "u2"}}
	f.rows["UserRole"] = []map[string]any{
		{"id": "ur1", "tenant_id": "t1", "member_id": "u1", "role_type": "sales_rep", "is_active": true},
		{"id": "ur2", "tenant_id": "t1", "member_id": "u2", "role_type": "sales_rep", "role_id": "r-senior", "is_active": true},
	}
	got, err := testService(f).calculate(scopedCtx(""), commissionCalcInput{EmployeeID: "emp-1", Base: 100, Decimals: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.CommissionRuleID != "generic" {
		t.Fatalf("a plain sales rep got rule %q, want generic", got.CommissionRuleID)
	}
	got, err = testService(f).calculate(scopedCtx(""), commissionCalcInput{EmployeeID: "emp-2", Base: 100, Decimals: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.CommissionRuleID != "senior" {
		t.Fatalf("the senior rep got rule %q, want senior", got.CommissionRuleID)
	}
}

func saleEvent(payload map[string]any) events.Event {
	if payload == nil {
		payload = map[string]any{}
	}
	if _, ok := payload[events.CheckoutPayloadKey]; !ok {
		payload[events.CheckoutPayloadKey] = true
	}
	return events.Event{Type: events.SaleCreated, TenantID: "t1", CompanyID: "c1", EntityID: "sale-1", Payload: payload}
}

func TestOnSaleCreated(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	payload := map[string]any{"employee_id": "u1", "net_amount": 100.0, "total": 115.0}
	cases := []struct {
		name        string
		setup       func(f *fakeCRUD)
		wantErr     bool
		wantCreated int
	}{
		{"creates pending sale entry on pre-tax base", nil, false, 1},
		{"existing entry is a no-op even when calculation data is unavailable", func(f *fakeCRUD) {
			f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{{"id": "e1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "employee_id": "u1", "entry_type": "sale"}}
			delete(f.rows, "Company")
		}, false, 0},
		{"list error is returned, not ignored", func(f *fakeCRUD) { f.listErr = errors.New("db down") }, true, 0},
		{"unique conflict is success", func(f *fakeCRUD) { f.createErr = apperr.Conflict("duplicate") }, false, 0},
		{"other create error is returned", func(f *fakeCRUD) { f.createErr = errors.New("boom") }, true, 0},
		{"sale voided before a redelivery earns nothing", func(f *fakeCRUD) {
			f.rows["Sale"] = []map[string]any{{"id": "sale-1", "status": "voided"}}
		}, false, 0},
		{"completed sale earns commission", func(f *fakeCRUD) {
			f.rows["Sale"] = []map[string]any{{"id": "sale-1", "status": "completed"}}
		}, false, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}
			if tc.setup != nil {
				tc.setup(f)
			}
			err := testService(f).onSaleCreated(context.Background(), saleEvent(payload))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if len(f.created) != tc.wantCreated {
				t.Fatalf("created %d, want %d", len(f.created), tc.wantCreated)
			}
			if tc.wantCreated == 1 {
				e := f.created[0]
				if e["commission_amount"] != 10.0 || e["commission_base"] != 100.0 || e["status"] != "pending" ||
					e["entry_type"] != "sale" || e["tenant_id"] != "t1" || e["company_id"] != "c1" || e["commission_rule_id"] != "r" {
					t.Fatalf("unexpected entry %+v", e)
				}
				if _, bad := e["used_logic"]; bad {
					t.Fatalf("used_logic is not a column: %+v", e)
				}
			}
		})
	}
}

func TestOnSaleCreatedUsesCheckoutDateForEffectiveCommissionRules(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	f := newFakeCRUD()
	f.rows["Company"][0]["timezone"] = "Asia/Riyadh"
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{
		rule("checkout-rate", map[string]any{"rate_percent": 5.0, "effective_from": "2026-10-01"}),
		rule("delivery-rate", map[string]any{"rate_percent": 10.0, "effective_from": "2026-10-07"}),
	}
	svc := testService(f)
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 10, 6, 22, 30, 0, 0, time.UTC)}
	event := saleEvent(map[string]any{"employee_id": "u1", "net_amount": 100.0})
	event.Timestamp = time.Date(2026, 10, 6, 20, 30, 0, 0, time.UTC)
	if err := svc.onSaleCreated(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 || f.created[0]["commission_amount"] != 5.0 || f.created[0]["commission_rule_id"] != "checkout-rate" {
		t.Fatalf("delayed sale created %v, want 5 from the checkout date's rule", f.created)
	}
}

func TestOnSaleCreatedIgnoresGenericSale(t *testing.T) {
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}
	err := testService(f).onSaleCreated(context.Background(), events.Event{
		Type: events.SaleCreated, TenantID: "t1", CompanyID: "c1", EntityID: "sale-1",
		Payload: map[string]any{"employee_id": "u1", "net_amount": 100.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 {
		t.Fatalf("generic sale created %d commission entries", len(f.created))
	}
}

func entry(id, typ, status string, amount float64, extra map[string]any) map[string]any {
	r := map[string]any{"id": id, "entry_type": typ, "status": status, "commission_amount": amount, "employee_id": "u1", "sale_id": "sale-1"}
	for k, v := range extra {
		r[k] = v
	}
	return r
}

func takeBackAll(entryView, float64) float64 { return 100 }

func TestPlanSaleVoid(t *testing.T) {
	cases := []struct {
		name       string
		rows       []map[string]any
		wantVoid   []string
		wantClawbk map[string]float64
	}{
		{"pending and approved are voided, no clawback", []map[string]any{
			entry("a", "sale", "pending", 10, nil),
			entry("b", "sale", "approved", 5, map[string]any{"employee_id": "u2"}),
		}, []string{"a", "b"}, nil},
		{"paid entry is kept and clawed back", []map[string]any{
			entry("a", "sale", "paid", 10, nil),
		}, nil, map[string]float64{"a": -10}},
		{"paid return clawback reduces the void clawback; pending one is voided", []map[string]any{
			entry("a", "sale", "paid", 10, nil),
			entry("r1", "return_clawback", "paid", -4, map[string]any{"source_entry_id": "a"}),
			entry("r2", "return_clawback", "pending", -2, map[string]any{"source_entry_id": "a"}),
		}, []string{"r2"}, map[string]float64{"a": -6}},
		{"what payroll is paying is clawed back, not voided", []map[string]any{
			entry("a", "sale", "approved", 10, map[string]any{"payroll_item_id": "p1"}),
			entry("r1", "return_clawback", "approved", -4, map[string]any{"source_entry_id": "a", "payroll_item_id": "p1"}),
		}, nil, map[string]float64{"a": -6}},
		{"existing void clawback makes it idempotent", []map[string]any{
			entry("a", "sale", "paid", 10, nil),
			entry("v", "void_clawback", "pending", -10, map[string]any{"source_entry_id": "a"}),
		}, nil, nil},
		{"manual and already voided rows untouched", []map[string]any{
			entry("m", "manual", "pending", 3, nil),
			entry("x", "sale", "voided", 10, nil),
		}, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := planSaleVoid(tc.rows, 2, takeBackAll)
			if strings.Join(plan.voidIDs, ",") != strings.Join(tc.wantVoid, ",") {
				t.Fatalf("void = %v, want %v", plan.voidIDs, tc.wantVoid)
			}
			if len(plan.clawbacks) != len(tc.wantClawbk) {
				t.Fatalf("clawbacks = %+v, want %v", plan.clawbacks, tc.wantClawbk)
			}
			for _, c := range plan.clawbacks {
				if tc.wantClawbk[c.SourceEntryID] != c.Amount {
					t.Fatalf("clawback %+v, want %v", c, tc.wantClawbk)
				}
			}
		})
	}
}

func TestOnSaleVoidedWritesClawbackAndVoids(t *testing.T) {
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		entry("paid", "sale", "paid", 10, map[string]any{"tenant_id": "t1", "company_id": "c1"}),
		entry("pend", "sale", "pending", 4, map[string]any{"tenant_id": "t1", "company_id": "c1", "employee_id": "u2"}),
	}
	evt := events.Event{Type: events.SaleVoided, TenantID: "t1", CompanyID: "c1", EntityID: "sale-1", Payload: map[string]any{"reason": "mistake"}}
	if err := testService(f).onSaleVoided(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.updated["paid"]; ok {
		t.Fatal("paid entry must not be rewritten")
	}
	if f.updated["pend"]["status"] != "voided" {
		t.Fatalf("pending entry not voided: %+v", f.updated)
	}
	if len(f.created) != 1 || f.created[0]["commission_amount"] != -10.0 || f.created[0]["entry_type"] != "void_clawback" || f.created[0]["source_entry_id"] != "paid" {
		t.Fatalf("unexpected clawbacks %+v", f.created)
	}
}

func TestPlanReturnClawbacks(t *testing.T) {
	cases := []struct {
		name string
		rows []map[string]any
		net  float64
		want map[string]float64
	}{
		{"pro-rata on recorded base", []map[string]any{
			entry("a", "sale", "paid", 10, map[string]any{"commission_base": 200.0}),
		}, 50, map[string]float64{"a": -2.5}},
		{"capped at what is left after earlier returns", []map[string]any{
			entry("a", "sale", "paid", 10, map[string]any{"commission_base": 100.0}),
			entry("r0", "return_clawback", "pending", -8, map[string]any{"source_entry_id": "a", "return_id": "ret-0"}),
		}, 100, map[string]float64{"a": -2}},
		{"same return already applied is skipped", []map[string]any{
			entry("a", "sale", "paid", 10, map[string]any{"commission_base": 100.0}),
			entry("r1", "return_clawback", "pending", -5, map[string]any{"source_entry_id": "a", "return_id": "ret-1"}),
		}, 50, nil},
		{"voided sale is skipped", []map[string]any{
			entry("a", "sale", "paid", 10, map[string]any{"commission_base": 100.0}),
			entry("v", "void_clawback", "pending", -10, map[string]any{"source_entry_id": "a"}),
		}, 50, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := planReturnClawbacks(tc.rows, "ret-1", tc.net, 2)
			if len(got) != len(tc.want) {
				t.Fatalf("got %+v, want %v", got, tc.want)
			}
			for _, c := range got {
				if tc.want[c.SourceEntryID] != c.Amount {
					t.Fatalf("got %+v, want %v", c, tc.want)
				}
			}
		})
	}
}

func TestOnReturnCompleted(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Return"] = []map[string]any{
		{"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "subtotal": 50.0, "tax": 7.5, "total": 57.5, "return_number": "R-1"},
		{"id": "ret-x", "tenant_id": "t1", "company_id": "c2", "sale_id": "sale-1", "subtotal": 50.0},
	}
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		entry("a", "sale", "paid", 10, map[string]any{"tenant_id": "t1", "company_id": "c1", "commission_base": 100.0}),
	}
	svc := testService(f)
	evt := events.Event{Type: events.ReturnCompleted, TenantID: "t1", CompanyID: "c1", EntityID: "ret-1", Payload: map[string]any{"return_id": "ret-1"}}
	if err := svc.onReturnCompleted(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 {
		t.Fatalf("created %+v", f.created)
	}
	c := f.created[0]
	if c["commission_amount"] != -5.0 || c["entry_type"] != "return_clawback" || c["return_id"] != "ret-1" || c["source_entry_id"] != "a" || c["status"] != "pending" {
		t.Fatalf("unexpected clawback %+v", c)
	}
	// Redelivery is idempotent.
	if err := svc.onReturnCompleted(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 {
		t.Fatalf("redelivery created another clawback: %+v", f.created)
	}
	// A return from another company is ignored.
	evt.EntityID = "ret-x"
	if err := svc.onReturnCompleted(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 {
		t.Fatalf("cross-company return created a clawback: %+v", f.created)
	}
}

func TestPrepareManualEntryCreate(t *testing.T) {
	cases := []struct {
		name    string
		user    string
		data    map[string]any
		wantErr string
	}{
		{"valid adjustment", "mgr", map[string]any{"employee_id": "emp-2", "commission_amount": 5.0, "adjustment_reason": "bonus"}, ""},
		{"negative adjustment", "mgr", map[string]any{"employee_id": "emp-2", "commission_amount": -5.0, "adjustment_reason": "overpaid in May"}, ""},
		{"negative adjustment needs a reason", "mgr", map[string]any{"employee_id": "emp-2", "commission_amount": -5.0}, "adjustment_reason"},
		{"reason required", "mgr", map[string]any{"employee_id": "emp-2", "commission_amount": 5.0}, "adjustment_reason"},
		{"cannot start approved", "mgr", map[string]any{"employee_id": "emp-2", "status": "approved", "adjustment_reason": "x"}, "pending"},
		{"cannot pay yourself by user id", "u1", map[string]any{"employee_id": "u1", "adjustment_reason": "x"}, "own commission"},
		{"cannot pay yourself via employee record", "u1", map[string]any{"employee_id": "emp-1", "adjustment_reason": "x"}, "own commission"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows["Employee"] = []map[string]any{{"id": "emp-1", "user_id": "u1"}, {"id": "emp-2", "user_id": "u2"}}
			tc.data["entry_type"] = "sale"
			tc.data["source_entry_id"] = "forged"
			err := testService(f).PrepareManualEntryCreate(scopedCtx(tc.user), tc.data)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				if tc.data["status"] != "pending" || tc.data["entry_type"] != "manual" || tc.data["source_entry_id"] != nil {
					t.Fatalf("not normalized: %+v", tc.data)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestCheckEntryUpdate(t *testing.T) {
	systemRow := map[string]any{"id": "e1", "entry_type": "sale", "status": "pending", "employee_id": "emp-2", "sale_id": "sale-1", "commission_amount": 10.0}
	manualRow := map[string]any{"id": "e2", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": 10.0, "created_by_id": "u1"}
	othersRow := map[string]any{"id": "e6", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": 10.0, "created_by_id": "u3"}
	reasonedRow := map[string]any{"id": "e5", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": 10.0, "adjustment_reason": "bonus"}
	ownRow := map[string]any{"id": "e3", "entry_type": "manual", "status": "pending", "employee_id": "emp-1", "commission_amount": 10.0}
	voidedRow := map[string]any{"id": "e4", "entry_type": "sale", "status": "voided", "employee_id": "emp-2", "commission_amount": 10.0}
	merge := func(existing, patch map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range existing {
			out[k] = v
		}
		for k, v := range patch {
			out[k] = v
		}
		return out
	}
	cases := []struct {
		name     string
		existing map[string]any
		patch    map[string]any
		wantErr  bool
	}{
		{"system entry amount is locked", systemRow, map[string]any{"commission_amount": 99.0}, true},
		{"system entry echo of same amount passes", systemRow, map[string]any{"commission_amount": "10", "description": "note"}, false},
		{"system entry employee is locked", systemRow, map[string]any{"employee_id": "emp-9"}, true},
		{"manual entry amount editable by its creator", manualRow, map[string]any{"commission_amount": 12.0}, false},
		{"someone else's manual entry amount is locked", othersRow, map[string]any{"commission_amount": 12.0}, true},
		{"someone else's manual entry employee is locked", othersRow, map[string]any{"employee_id": "emp-9"}, true},
		{"someone else's manual entry description is editable", othersRow, map[string]any{"description": "typo"}, false},
		{"own entry amount not editable", ownRow, map[string]any{"commission_amount": 12.0}, true},
		{"reassigning to yourself is blocked", manualRow, map[string]any{"employee_id": "emp-1"}, true},
		{"own entry description is editable", ownRow, map[string]any{"description": "typo"}, false},
		{"voided entry cannot be reopened", voidedRow, map[string]any{"status": "pending"}, true},
		{"manual entry keeps a reason", reasonedRow, map[string]any{"adjustment_reason": " "}, true},
		{"manual entry reason can be reworded", reasonedRow, map[string]any{"adjustment_reason": "quarterly bonus"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeCRUD()
			f.rows["Employee"] = []map[string]any{{"id": "emp-1", "user_id": "u1"}, {"id": "emp-2", "user_id": "u2"}}
			doc := merge(tc.existing, tc.patch)
			doc["entry_type"] = "manual"
			err := testService(f).checkEntryUpdate(scopedCtx("u1"), tc.existing, doc)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if doc["entry_type"] != tc.existing["entry_type"] {
				t.Fatalf("entry_type not restored: %v", doc["entry_type"])
			}
		})
	}
}

func TestGuardEntryUpdateAmountValidation(t *testing.T) {
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		{"id": "claw", "entry_type": "return_clawback", "status": "pending", "employee_id": "emp-2", "commission_amount": -5.0},
		{"id": "man", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": 5.0, "created_by_id": "mgr"},
	}
	svc := testService(f)
	ctx := scopedCtx("mgr")
	doc := map[string]any{"id": "claw", "entry_type": "return_clawback", "status": "pending", "employee_id": "emp-2", "commission_amount": -5.0, "description": "note"}
	if err := svc.GuardEntryUpdate(ctx, "claw", doc); err != nil {
		t.Fatalf("editing a clawback note must pass: %v", err)
	}
	doc = map[string]any{"id": "claw", "entry_type": "return_clawback", "status": "voided", "employee_id": "emp-2", "commission_amount": -5.0}
	if err := svc.GuardEntryUpdate(ctx, "claw", doc); err == nil {
		t.Fatal("voiding a clawback by a direct update must fail")
	}
	doc = map[string]any{"id": "man", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": -1.0}
	if err := svc.GuardEntryUpdate(ctx, "man", doc); err != nil {
		t.Fatalf("a manual adjustment may take commission back: %v", err)
	}
	doc = map[string]any{"id": "man", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": 0.0}
	if err := svc.GuardEntryUpdate(ctx, "man", doc); err == nil {
		t.Fatal("a zero manual amount must be rejected")
	}
}

// A rule's effective_from is a date in the company's timezone, not UTC.
func TestLoadActiveRulesUsesCompanyDate(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Company"] = []map[string]any{{"id": "c1", "currency": "SAR", "timezone": "Asia/Riyadh"}}
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{
		rule("r1", map[string]any{"rate_percent": 5.0, "effective_from": "2026-10-07"}),
	}
	svc := testService(f)
	for _, tc := range []struct {
		name string
		now  time.Time
		want int
	}{
		{"01:30 on the 7th in Riyadh, still the 6th in UTC", time.Date(2026, 10, 6, 22, 30, 0, 0, time.UTC), 1},
		{"23:30 on the 6th in Riyadh", time.Date(2026, 10, 6, 20, 30, 0, 0, time.UTC), 0},
	} {
		svc.deps.Clock = pluginkit.FixedClock{Fixed: tc.now}
		rules, err := svc.loadActiveRules(scopedCtx("u1"))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(rules) != tc.want {
			t.Fatalf("%s: %d effective rule(s), want %d", tc.name, len(rules), tc.want)
		}
	}
}

func TestGuardEntryDeleteOwnEntry(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = []map[string]any{{"id": "emp-1", "user_id": "u1"}, {"id": "emp-2", "user_id": "u2"}}
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		{"id": "own-claw", "entry_type": "return_clawback", "status": "pending", "employee_id": "emp-1", "commission_amount": -5.0},
		{"id": "other", "entry_type": "manual", "status": "pending", "employee_id": "emp-2", "commission_amount": 5.0},
		{"id": "approved", "entry_type": "sale", "status": "approved", "employee_id": "emp-2", "commission_amount": 5.0},
	}
	svc := testService(f)
	ctx := scopedCtx("u1")
	if err := svc.GuardEntryDelete(ctx, "own-claw"); !apperr.IsForbidden(err) {
		t.Fatalf("deleting your own pending clawback must be forbidden, got %v", err)
	}
	if err := svc.GuardEntryDelete(ctx, "approved"); !apperr.IsForbidden(err) {
		t.Fatalf("deleting an approved entry must be forbidden, got %v", err)
	}
	if err := svc.GuardEntryDelete(ctx, "other"); err != nil {
		t.Fatalf("deleting another employee's pending entry: %v", err)
	}
}

// Commission amounts round to the company currency's decimals.
func TestCommissionRoundsToCurrencyDecimals(t *testing.T) {
	rule := commissionRule{Type: "percentage", Rate: 3.333}
	if got := rule.amount(1000, 0); got != 33 {
		t.Fatalf("JPY commission = %v, want 33", got)
	}
	if got := rule.amount(1.234, 3); got != 0.041 {
		t.Fatalf("KWD commission = %v, want 0.041", got)
	}
	plan := planSaleVoid([]map[string]any{
		{"id": "e1", "entry_type": "sale", "status": "paid", "commission_amount": 12.3456, "employee_id": "u1", "sale_id": "s1"},
	}, 3, takeBackAll)
	if len(plan.clawbacks) != 1 || plan.clawbacks[0].Amount != -12.346 {
		t.Fatalf("void clawback = %+v, want -12.346", plan.clawbacks)
	}
}

// companyCommissionExecutor answers commissions.calculate as a rule the company published.
type companyCommissionExecutor struct{}

func (companyCommissionExecutor) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != "commissions.calculate" {
		return &runner.Result{}, nil
	}
	return &runner.Result{
		Output: map[string]any{"commission_amount": 12.0, "tier": "gold"},
		Trace:  map[string]any{"source": "company", "revision": 1},
	}, nil
}
func (companyCommissionExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (companyCommissionExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The rule that decided an entry is stored on it (raw_payload.logic_applied),
// as on sales and invoices, so the entry's page shows it.
func TestOnSaleCreated_StoresTheRuleThatDecidedTheEntry(t *testing.T) {
	runner.Register(companyCommissionExecutor{})
	t.Cleanup(func() { runner.Register(nil) })
	f := newFakeCRUD()
	if err := testService(f).onSaleCreated(context.Background(), saleEvent(map[string]any{"employee_id": "u1", "net_amount": 100.0, "total": 115.0})); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 {
		t.Fatalf("created %d entries, want 1", len(f.created))
	}
	e := f.created[0]
	if e["commission_amount"] != 12.0 || e["logic_tier"] != "gold" {
		t.Fatalf("entry = %+v, want the rule's amount and tier", e)
	}
	want := []logicinvoke.Decision{{Key: "commissions.calculate", Source: "company", Revision: 1, Outcome: "applied"}}
	if got := logicinvoke.DecisionsFromPayload(e["raw_payload"]); !reflect.DeepEqual(got, want) {
		t.Fatalf("decisions = %+v, want %+v", got, want)
	}
}

func TestVoidCommissionEntriesRejectsSelfVoidByEmployeeScope(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	row := scopedEntry("e1", "sale", "pending", 25, map[string]any{"employee_id": "emp-1", "created_by_id": "mgr"})
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{row}
	svc := actionService(f, &fakeFinance{}, true)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u-other", EmployeeID: "emp-1", Role: "manager",
	})
	_, err := svc.VoidCommissionEntries(ctx, VoidCommissionEntriesInput{
		ID: "e1", Reason: "trying to void my own entry",
	})
	if err == nil || !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden error on self-void via EmployeeID, got %v", err)
	}
	if row["status"] != "pending" {
		t.Fatalf("entry status mutated on refused self-void: %v", row["status"])
	}
}
