package rulehooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// columns are the fields of the record types of these tests.
var columns = map[string][]recordfields.Field{
	"salesorder": {
		{Name: "id", Label: "ID", Kind: recordfields.Text},
		{Name: "status", Label: "Status", Kind: recordfields.Text, Options: []string{"draft", "confirmed", "voided"}},
		{Name: "total", Label: "Total", Kind: recordfields.Number},
		{Name: "priority", Label: "Priority", Kind: recordfields.Text},
		{Name: "due_date", Label: "Due date", Kind: recordfields.Date},
		{Name: "rush", Label: "Rush", Kind: recordfields.YesNo},
		{Name: "lines", Label: "Lines", Kind: recordfields.Data},
		{Name: "customer_id", Label: "Customer", Kind: recordfields.Record, Record: "Customer"},
		{Name: "user_id", Label: "User", Kind: recordfields.Record, Record: "Customer"},
		{Name: "price_list", Label: "Price list", Kind: recordfields.Text},
		{Name: "price_list_id", Label: "Price list", Kind: recordfields.Record, Record: "PriceList"},
		{Name: "custom_fields", Label: "Custom fields", Kind: recordfields.Data},
	},
	"customer": {
		{Name: "id", Label: "ID", Kind: recordfields.Text},
		{Name: "tier", Label: "Tier", Kind: recordfields.Text},
		{Name: "credit_limit", Label: "Credit limit", Kind: recordfields.Number},
	},
	"pricelist": {{Name: "name", Label: "Name", Kind: recordfields.Text}},
}

// shelf is the stored records of a company. It notes what is read.
type shelf struct {
	rows map[string]map[string]any
	read []string
}

func (s *shelf) Get(_ context.Context, entity, id string) (map[string]any, error) {
	key := entitypolicy.NormalizeEntity(entity) + "/" + id
	s.read = append(s.read, key)
	if id == "unreachable" {
		return nil, errors.New("connection lost")
	}
	if row, ok := s.rows[key]; ok {
		return maps.Clone(row), nil
	}
	return nil, apperr.NotFound(entity, id)
}

func stored() *shelf {
	return &shelf{rows: map[string]map[string]any{
		"customer/c1":  {"id": "c1", "tier": "gold", "credit_limit": decimal.RequireFromString("500.50"), "password_hash": "x"},
		"pricelist/p1": {"id": "p1", "name": "Summer"},
	}}
}

func judgeOf(records Records) *Judge {
	return New(Config{
		Records: records,
		Fields: func(_ context.Context, entity string) ([]recordfields.Field, error) {
			return columns[entitypolicy.NormalizeEntity(entity)], nil
		},
	})
}

func factsOf(t *testing.T, j *Judge, ctx context.Context, hook Hook, s Subject, reads ...string) map[string]any {
	t.Helper()
	facts, err := j.Facts(ctx, hook, Rule{Reads: reads}, s)
	if err != nil {
		t.Fatal(err)
	}
	return facts
}

// A caller sends a total as text and the database gives a decimal. The engine
// compares by type, so either would never be more than 100.
func TestARuleReadsAValueInTheKindOfItsColumn(t *testing.T) {
	amount := decimal.RequireFromString("120.50")
	for name, tc := range map[string]struct {
		field      string
		sent, want any
	}{
		"a number as text":       {"total", "120.50", 120.5},
		"a decimal":              {"total", amount, 120.5},
		"a pointer to a decimal": {"total", &amount, 120.5},
		"a whole number":         {"total", int64(7), 7.0},
		"text that is no number": {"total", "a lot", "a lot"},
		"an empty number":        {"total", nil, nil},
		"yes as text":            {"rush", "true", true},
		"a time as a day":        {"due_date", time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), "2026-12-31"},
		"a day with a time":      {"due_date", "2026-12-31T00:00:00Z", "2026-12-31"},
		"a list as text":         {"lines", `[{"qty":2}]`, []any{map[string]any{"qty": 2.0}}},
		"a list of rows":         {"lines", []map[string]any{{"qty": decimal.NewFromInt(2)}}, []any{map[string]any{"qty": 2.0}}},
		"a list as it is stored": {"lines", []byte(`[{"qty":2}]`), []any{map[string]any{"qty": 2.0}}},
		"a list nobody decoded":  {"lines", json.RawMessage(`[{"qty":2}]`), []any{map[string]any{"qty": 2.0}}},
		"a number as JSON":       {"total", json.Number("120.50"), 120.5},
		"a number of the driver": {"total", pgtype.Numeric{Int: big.NewInt(12050), Exp: -2, Valid: true}, 120.5},
		"no number":              {"total", (*decimal.Decimal)(nil), nil},
		"no day":                 {"due_date", time.Time{}, nil},
	} {
		facts := factsOf(t, judgeOf(nil), context.Background(), Record("SalesOrder", Create), Subject{Record: map[string]any{tc.field: tc.sent}}, tc.field)
		if got := facts[tc.field]; !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v (%T), want %v (%T)", name, got, got, tc.want, tc.want)
		}
	}
}

// What a rule is given is what is kept of its decision, so it is no more than
// what the rule reads, and never a secret.
func TestARuleIsGivenWhatItReadsAndNothingElse(t *testing.T) {
	order := map[string]any{"id": "o1", "total": 80, "customer_id": "c1", "notes": "call first", "password_hash": "secret"}
	subject := Subject{Record: order, Before: map[string]any{"total": 50, "status": "draft"}, Changed: []string{"total"}}
	facts := factsOf(t, judgeOf(stored()), context.Background(), Record("SalesOrder", Update), subject,
		"total", "customer.tier", "customer.credit_limit", "before.total", "missing", "customer.missing", "password_hash")
	want := map[string]any{
		"total": 80.0, "customer": map[string]any{"tier": "gold", "credit_limit": 500.5}, "before": map[string]any{"total": 50.0},
	}
	if !reflect.DeepEqual(facts, want) {
		t.Fatalf("the rule is given %v, want %v", facts, want)
	}
	open, err := judgeOf(stored()).Facts(context.Background(), Record("SalesOrder", Update), Rule{Open: true}, subject)
	if err != nil {
		t.Fatal(err)
	}
	if open["notes"] != "call first" || open["changed_fields"] == nil || open["now"] == nil {
		t.Errorf("a rule that may read anything is given %v", open)
	}
	if _, told := open["password_hash"]; told {
		t.Error("a rule that may read anything is given a secret")
	}
}

func TestAConnectedRecord(t *testing.T) {
	order := Record("SalesOrder", Create)
	gold := map[string]any{"tier": "gold"}
	for name, tc := range map[string]struct {
		record map[string]any
		reads  []string
		want   map[string]any
		read   int
	}{
		"is read once, for all its fields": {
			map[string]any{"customer_id": "c1"}, []string{"customer.tier", "customer.credit_limit", "customer.missing"},
			map[string]any{"customer": map[string]any{"tier": "gold", "credit_limit": 500.5}}, 1,
		},
		"is read when the rule names all of it": {
			map[string]any{"customer_id": "c1"}, []string{"customer"},
			map[string]any{"customer": map[string]any{"id": "c1", "tier": "gold", "credit_limit": 500.5}}, 1,
		},
		"is not there when the record has none": {map[string]any{"customer_id": nil}, []string{"customer.tier"}, map[string]any{}, 0},
		"is not there when it was deleted":      {map[string]any{"customer_id": "gone"}, []string{"customer.tier"}, map[string]any{}, 1},
		"counts before what an event says of it": {
			map[string]any{"customer_id": "c1", "customer": map[string]any{"tier": "none"}}, []string{"customer.tier"},
			map[string]any{"customer": gold}, 1,
		},
		"does not hide a field of the record itself": {
			map[string]any{"price_list_id": "p1", "price_list": "Winter"}, []string{"price_list"}, map[string]any{"price_list": "Winter"}, 0,
		},
		"is not looked for without a field that names it": {map[string]any{"total": 5}, []string{"total", "status"}, map[string]any{"total": 5.0}, 0},
	} {
		records := stored()
		facts := factsOf(t, judgeOf(records), context.Background(), order, Subject{Record: tc.record}, tc.reads...)
		if !reflect.DeepEqual(facts, tc.want) {
			t.Errorf("a connected record %s: %v, want %v", name, facts, tc.want)
		}
		if len(records.read) != tc.read {
			t.Errorf("a connected record %s: read %v, want %d reads", name, records.read, tc.read)
		}
	}
	_, err := judgeOf(stored()).Facts(context.Background(), order, Rule{Reads: []string{"customer.tier"}}, Subject{Record: map[string]any{"customer_id": "unreachable"}})
	if err == nil {
		t.Error("a rule is asked although the customer it decides by could not be read")
	}
}

// A user_id on the record is no reason to take the record's user for the one
// who makes the change: a rule on user.role would let anybody through.
func TestTheUserOfARuleIsWhoMakesTheChange(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	records := stored()
	facts := factsOf(t, judgeOf(records), ctx, Record("SalesOrder", Create), Subject{Record: map[string]any{"user_id": "c1"}}, "user.role", "user.id", "user.tier")
	if want := map[string]any{"user": map[string]any{"role": "cashier", "id": "u1"}}; !reflect.DeepEqual(facts, want) || len(records.read) != 0 {
		t.Fatalf("the rule is given %v (read %v), want %v", facts, records.read, want)
	}
}

func TestWhereAChangeComesFrom(t *testing.T) {
	as := func(scope tenant.Scope) context.Context {
		scope.TenantID, scope.CompanyID = "t1", "c1"
		return tenant.WithScope(context.Background(), scope)
	}
	run := events.WithWorkflowOrigin(as(tenant.Scope{UserID: "u1", Role: "manager"}), events.WorkflowOrigin{WorkflowID: "w1", Depth: 1})
	for name, tc := range map[string]struct {
		ctx  context.Context
		want string
	}{
		"a person at a screen":         {as(tenant.Scope{UserID: "u1", Role: "manager"}), ViaScreen},
		"a till":                       {as(tenant.Scope{UserID: "u1", Role: "manager", TillRegisterID: "r1"}), ViaTill},
		"a cashier's own till role":    {as(tenant.Scope{UserID: "u1", Role: "pos_cashier"}), ViaTill},
		"an API key":                   {as(tenant.Scope{UserID: "apikey:k1", Role: "api_key"}), ViaAPI},
		"a customer who signed in":     {as(tenant.Scope{UserID: "u1", Role: "customer"}), ViaOnline},
		"a run of a workflow":          {run, ViaWorkflow},
		"a job of the server":          {as(tenant.Scope{}), ViaJob},
		"a job that says who it is":    {as(tenant.Scope{UserID: "system", Role: "system"}), ViaJob},
		"a visitor of a public page":   {WithVia(as(tenant.Scope{}), ViaOnline), ViaOnline},
		"an import somebody uploaded":  {WithVia(as(tenant.Scope{UserID: "u1", Role: "manager"}), ViaImport), ViaImport},
		"a role that is called a till": {as(tenant.Scope{UserID: "u1", Role: "POS_Manager"}), ViaTill},
	} {
		got := userFacts(tc.ctx)["via"]
		if got != tc.want || !slices.Contains(Vias(), tc.want) {
			t.Errorf("%s: via %v, want %s", name, got, tc.want)
		}
	}
}

// Late in the evening it is another day in the company's own country.
func TestNowIsTheCompanysOwnClock(t *testing.T) {
	zones := 0
	j := New(Config{
		Now: func() time.Time { return time.Date(2026, 12, 31, 22, 30, 0, 0, time.UTC) },
		Zone: func(context.Context) *time.Location {
			zones++
			return time.FixedZone("Gulf", 4*3600)
		},
	})
	facts := factsOf(t, j, context.Background(), Record("SalesOrder", Create), Subject{}, "now.date", "now.weekday", "now.hour", "now.time")
	want := map[string]any{"now": map[string]any{"date": "2027-01-01", "weekday": "friday", "hour": 2, "time": "02:30"}}
	if !reflect.DeepEqual(facts, want) {
		t.Fatalf("now is %v, want %v", facts, want)
	}
	factsOf(t, j, context.Background(), Record("SalesOrder", Create), Subject{}, "total")
	if zones != 1 {
		t.Errorf("the time zone was read %d times, want once: the second rule does not read the time", zones)
	}
}

// A form sends "5" for a number field the company added, and the choice in
// small letters. The record keeps 5 and the company's own spelling, so the
// rule on a new record has to see those as well.
func TestARuleReadsACustomValueAsItWillBeKept(t *testing.T) {
	asked := 0
	cfg := judgeOf(nil).cfg
	cfg.Stored = func(_ context.Context, entity string, values map[string]any) (map[string]any, error) {
		asked++
		if values["area"] == "nowhere" {
			return nil, errors.New("connection lost")
		}
		return map[string]any{"area": strings.ToUpper(fmt.Sprint(values["area"])), "stops": 5.0}, nil
	}
	j := New(cfg)
	sent := Subject{Record: map[string]any{"custom_fields": map[string]any{"area": "north", "stops": "5"}}}
	facts := factsOf(t, j, context.Background(), Record("SalesOrder", Create), sent, "custom_fields.area", "custom_fields.stops")
	if want := map[string]any{"custom_fields": map[string]any{"area": "NORTH", "stops": 5.0}}; !reflect.DeepEqual(facts, want) {
		t.Fatalf("the rule is given %v, want %v", facts, want)
	}
	factsOf(t, j, context.Background(), Record("SalesOrder", Create), sent, "total")
	if asked != 1 {
		t.Errorf("the custom fields were looked up %d times, want once: the second rule reads none", asked)
	}
	if _, err := j.Facts(context.Background(), Record("SalesOrder", Create), Rule{Reads: []string{"custom_fields.area"}},
		Subject{Record: map[string]any{"custom_fields": map[string]any{"area": "nowhere"}}}); err == nil {
		t.Error("a rule is asked although the custom fields it decides by could not be read")
	}
}

// What a rule is given is kept with its decision, where whoever looks after the
// rules reads it.
func TestARuleNeverReadsWhatSomebodyProvesOrPaysWith(t *testing.T) {
	facts, err := judgeOf(stored()).Facts(context.Background(), Action("takePayment"), Rule{Open: true}, Subject{
		Entity: "SalesOrder",
		Record: map[string]any{"id": "o1", "approval_token": "secret-1"},
		Request: map[string]any{
			"id": "o1", "amount": 5, "manager_pin": "secret-2", "cash_refund_approval_token": "secret-3",
			"payments": []any{map[string]any{"method": "gift_card", "card_number": "secret-4", "amount": 5}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(raw); strings.Contains(text, "secret") || !strings.Contains(text, "gift_card") {
		t.Fatalf("the rule is given %s", text)
	}
}

// What an action is asked with stands beside the record it is about: the record
// wins where both have a name, and request.<name> is always the request.
func TestAnActionReadsItsRecordAndItsRequest(t *testing.T) {
	subject := Subject{
		Entity:  "SalesOrder",
		Record:  map[string]any{"id": "o1", "status": "confirmed", "total": "900"},
		Request: map[string]any{"id": "o1", "status": "voided", "reason": "a mistake", "amount": "12.50", "customer_id": "c1", "approval_token": "t"},
		Asked:   []recordfields.Field{{Name: "amount", Kind: recordfields.Number}},
	}
	facts := factsOf(t, judgeOf(stored()), context.Background(), Action("cancelSalesOrder"), subject,
		"status", "total", "request.status", "reason", "request.reason", "request.amount", "customer.tier", "request.approval_token")
	want := map[string]any{
		"status": "confirmed", "total": 900.0, "reason": "a mistake",
		"request":  map[string]any{"status": "voided", "reason": "a mistake", "amount": 12.5},
		"customer": map[string]any{"tier": "gold"},
	}
	if !reflect.DeepEqual(facts, want) {
		t.Fatalf("the rule is given %v, want %v", facts, want)
	}
}
