package rulehooks

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

func guiding() *Judge {
	cfg := judgeOf(nil).cfg
	cfg.Custom = func(_ context.Context, entity string) ([]recordfields.Field, error) {
		if entity == "salesorder" || entity == "Customer" {
			return []recordfields.Field{{Name: "custom_fields.area", Label: "Area", Kind: recordfields.Text, Options: []string{"North", "South"}}}, nil
		}
		return nil, nil
	}
	return New(cfg)
}

func guideOf(t *testing.T, hook Hook, about About) Guide {
	t.Helper()
	guide, err := guiding().Guide(context.Background(), hook, about)
	if err != nil {
		t.Fatal(err)
	}
	return guide
}

func groupsOf(g Guide) []string {
	var out []string
	for _, group := range g.Reads {
		out = append(out, group.Name)
	}
	return out
}

func checkNames(t *testing.T, what string, can func(string) bool, yes, no []string) {
	t.Helper()
	for _, name := range yes {
		if !can(name) {
			t.Errorf("%s: %q should be there", what, name)
		}
	}
	for _, name := range no {
		if can(name) {
			t.Errorf("%s: %q should not be there", what, name)
		}
	}
}

func TestTheGuideOfARecordRule(t *testing.T) {
	created := guideOf(t, Record("SalesOrder", Create), About{})
	if created.Reads[0].Label != "Sales order" || created.Reads[0].Record != "SalesOrder" {
		t.Errorf("the record is called %q (%s)", created.Reads[0].Label, created.Reads[0].Record)
	}
	checkNames(t, "a new record reads", created.CanRead,
		[]string{"total", "lines", "lines.0.qty", "customer.tier", "customer.credit_limit", "customer", "custom_fields.area", "customer.custom_fields.area", "user.role", "now.hour"},
		[]string{"totl", "customer.teir", "before.total", "changed_fields", "new_status", "request.reason", "custom_fields.aera", "user.credit_limit", "price_list.name", ""})
	checkNames(t, "a new record answers", created.CanAnswer,
		[]string{"allowed", "message", "require_role", "set.priority", "set.custom_fields.area", "set.customer_id"},
		[]string{"priority", "set.id", "set.status", "set.total", "set.missing", "set.custom_fields", "set.", "allow"})

	moved := guideOf(t, Record("SalesOrder", Status), About{})
	checkNames(t, "a move of the status reads", moved.CanRead, []string{"old_status", "new_status", "before.total", "changed_fields"}, nil)
	if field, _ := moved.Field("new_status"); !slices.Equal(field.Options, []string{"draft", "confirmed", "voided"}) {
		t.Errorf("a new status is one of %v", field.Options)
	}

	voided := guideOf(t, Record("SalesOrder", Void), About{})
	checkNames(t, "a void answers", voided.CanAnswer, []string{"allowed"}, []string{"set.priority"})
	readOnly := guideOf(t, Record("BankFile", Create), About{})
	checkNames(t, "a record its module alone writes answers", readOnly.CanAnswer, []string{"allowed"}, []string{"set.name"})
}

// A type without a status of its own is switched on and off.
func TestTheStatusOfARecordThatIsSwitchedOnAndOff(t *testing.T) {
	groups := changeGroups(Record("PriceList", Status), []recordfields.Field{{Name: "name"}, {Name: "is_active", Kind: recordfields.YesNo}})
	if got := groups[0].Fields[1].Options; !slices.Equal(got, []string{"active", "inactive"}) {
		t.Errorf("its new status is one of %v", got)
	}
}

func TestTheGuideOfAnActionRule(t *testing.T) {
	asked := []recordfields.Field{
		{Name: "id", Kind: recordfields.Record, Record: "SalesOrder"},
		{Name: "reason", Kind: recordfields.Text},
		{Name: "tenant_id", Kind: recordfields.Record, Record: "Customer"},
		{Name: "company_id", Kind: recordfields.Text},
		{Name: "idempotency_key", Kind: recordfields.Text},
		{Name: "price_list_id", Kind: recordfields.Record, Record: "PriceList"},
	}
	hook := Action("cancelSalesOrder")

	onRecord := guideOf(t, hook, About{Entity: "SalesOrder", ID: "id", Request: asked})
	checkNames(t, "an action on a record reads", onRecord.CanRead,
		[]string{"total", "customer.tier", "request.reason", "reason", "request.id"},
		[]string{"request.missing", "before.total", "id.total", "tenant.tier"})
	checkNames(t, "an action on a record answers", onRecord.CanAnswer,
		[]string{"allowed", "set.reason", "set.price_list_id"},
		[]string{"set.id", "set.tenant_id", "set.company_id", "set.idempotency_key", "set.total", "set.missing"})

	// It makes an order: there is no stored one to read yet, and a rule on its
	// total would never match.
	fresh := guideOf(t, hook, About{Entity: "SalesOrder", Request: asked[1:]})
	checkNames(t, "an action that makes a record reads", fresh.CanRead,
		[]string{"reason", "request.reason", "price_list.name"}, []string{"total", "customer.tier"})
	if got := groupsOf(fresh); !slices.Equal(got, []string{"request", "price_list", "user", "now"}) {
		t.Errorf("groups %v", got)
	}

	loose := guideOf(t, hook, About{Entity: "SalesOrder", ID: "sale_id", Loose: true})
	checkNames(t, "an action that does not say what it takes reads", loose.CanRead,
		[]string{"total", "request.anything", "request.lines.0"}, []string{"anything"})
	checkNames(t, "an action that does not say what it takes answers", loose.CanAnswer,
		[]string{"set.anything", "set.address.city"},
		[]string{"set.id", "set.sale_id", "set.tenant_id", "set.idempotency_key", "set.approval_token", "set.", "anything"})
}

// Somebody who may not see what a customer owes must not learn it from a rule,
// from what a rule decided earlier, or change it by one.
func TestTheGuideLeavesOutWhatItsReaderMayNotSee(t *testing.T) {
	hidden := func(record string, fields []string) map[string]bool {
		if record == "Customer" {
			return map[string]bool{"credit_limit": true}
		}
		return map[string]bool{"priority": true}
	}
	full := guideOf(t, Record("SalesOrder", Update), About{})
	guide := full.Readable(hidden)
	checkNames(t, "the reader reads", guide.CanRead, []string{"total", "customer.tier", "before.total", "customer"},
		[]string{"customer.credit_limit", "priority", "before.priority"})
	checkNames(t, "the reader answers", guide.CanAnswer, []string{"allowed", "set.due_date"}, []string{"set.priority"})
	if !full.CanRead("customer.credit_limit") {
		t.Error("the guide of one reader changed that of everybody")
	}

	kept := map[string]any{
		"total": 5, "priority": "high", "customer": map[string]any{"tier": "gold", "credit_limit": 500},
		"before": map[string]any{"priority": "low", "total": 4}, "user": map[string]any{"role": "cashier"},
	}
	want := map[string]any{
		"total": 5, "customer": map[string]any{"tier": "gold"}, "before": map[string]any{"total": 4}, "user": map[string]any{"role": "cashier"},
	}
	if got := guide.Show(kept); !reflect.DeepEqual(got, want) {
		t.Errorf("of an earlier decision the reader sees %v, want %v", got, want)
	}

	all := full.Readable(func(record string, fields []string) map[string]bool {
		out := map[string]bool{}
		for _, field := range fields {
			out[field] = true
		}
		return out
	})
	if got := groupsOf(all); !slices.Equal(got, []string{"", "user", "now"}) || all.CanRead("total") || all.CanAnswer("set.priority") {
		t.Errorf("somebody who may see nothing is offered %v", got)
	}
	request := guideOf(t, Action("cancelSalesOrder"), About{Entity: "SalesOrder", ID: "id", Loose: true, Request: []recordfields.Field{{Name: "priority"}}}).Readable(hidden)
	if request.CanRead("request.priority") || request.CanAnswer("set.priority") {
		t.Error("a hidden field can be read or filled in through the request")
	}
}

// The editor builds its fields from the two schemas.
func TestTheSchemasOfAGuide(t *testing.T) {
	input, output, err := guideOf(t, Record("SalesOrder", Status), About{}).Schemas()
	if err != nil {
		t.Fatal(err)
	}
	var reads, answers struct {
		Properties map[string]struct {
			Type, Format string
			Enum         []string
			Properties   map[string]struct{ Type string }
		}
	}
	if json.Unmarshal(input, &reads) != nil || json.Unmarshal(output, &answers) != nil {
		t.Fatalf("%s\n%s", input, output)
	}
	if total := reads.Properties["total"]; total.Type != "number" {
		t.Errorf("total is %+v", total)
	}
	if due := reads.Properties["due_date"]; due.Type != "string" || due.Format != "date" {
		t.Errorf("due_date is %+v", due)
	}
	if customer := reads.Properties["customer"]; customer.Type != "object" || customer.Properties["credit_limit"].Type != "number" {
		t.Errorf("customer is %+v", customer)
	}
	if status := reads.Properties["new_status"]; len(status.Enum) != 3 {
		t.Errorf("new_status is %+v", status)
	}
	if allowed := answers.Properties["allowed"]; allowed.Type != "boolean" {
		t.Errorf("allowed is %+v", allowed)
	}
}

func TestTheGuideSaysWhenFieldsCannotBeRead(t *testing.T) {
	cfg := judgeOf(nil).cfg
	cfg.Custom = func(context.Context, string) ([]recordfields.Field, error) { return nil, errors.New("connection lost") }
	if _, err := New(cfg).Guide(context.Background(), Record("SalesOrder", Create), About{}); err == nil {
		t.Error("a guide without the company's own fields passes for a whole one")
	}
}

func TestSuggestFindsTheNameThatWasMeant(t *testing.T) {
	known := guideOf(t, Record("SalesOrder", Create), About{}).Names()
	for name, want := range map[string]string{
		"totl": "total", "customer.teir": "customer.tier", "custmer.tier": "customer.tier", "due_dat": "due_date", "whatever": "", "x": "",
	} {
		if got := Suggest(name, known); got != want {
			t.Errorf("%q suggests %q, want %q", name, got, want)
		}
	}
}
