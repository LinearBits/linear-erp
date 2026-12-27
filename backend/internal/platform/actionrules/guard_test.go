package actionrules

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// oneRule is the only rule of a company: it stands before one action and
// answers from what it is given.
type oneRule struct {
	action  string
	answer  func(facts map[string]any) (map[string]any, error)
	broken  error
	asked   []map[string]any
	about   []rulehooks.RecordRef
	again   []bool
	liveFor int
}

func (r *oneRule) Live(context.Context) (map[string]struct{}, error) {
	r.liveFor++
	return map[string]struct{}{rulehooks.Action(r.action).Key(): {}}, r.broken
}

func (r *oneRule) Describe(_ context.Context, key string) (rulehooks.Rule, error) {
	return rulehooks.Rule{Key: key, Title: "Large payments", Open: true, Sets: []string{"any"}}, nil
}

func (r *oneRule) Run(_ context.Context, _ string, q rulehooks.Question) (map[string]any, error) {
	r.asked, r.about, r.again = append(r.asked, q.Facts), append(r.about, q.About), append(r.again, q.Again)
	return r.answer(q.Facts)
}

type orders map[string]map[string]any

func (o orders) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if id == "unreachable" {
		return nil, errors.New("connection lost")
	}
	if row, ok := o[strings.ToLower(entity)+"/"+id]; ok {
		return row, nil
	}
	return nil, apperr.NotFound(entity, id)
}

type payment struct {
	ID      string          `json:"id"`
	Amount  decimal.Decimal `json:"amount"`
	Method  string          `json:"method,omitempty"`
	Branch  string          `json:"warehouse_id,omitempty"`
	Address struct {
		Street  string `json:"street,omitempty"`
		Country string `json:"country,omitempty"`
	} `json:"address,omitempty"`
}

// calls is a registry with one action behind the guard. ran is the payload the
// action ran with, "" when it did not run.
func calls(t *testing.T, rule *oneRule, scope functions.CallGuard) (run func(name, payload string) error, ran *string) {
	t.Helper()
	r := functions.NewRegistry()
	ran = new(string)
	take := func(_ context.Context, req payment) (any, error) {
		raw, err := json.Marshal(req)
		*ran = string(raw)
		return nil, err
	}
	functions.RegisterTyped(r, "takePayment", take, on("SalesOrder", "edit"))
	functions.RegisterTyped(r, "previewPayment", take, on("SalesOrder", "view"), functions.WithReadOnly())
	r.RegisterFunc("quickPayment", func(_ context.Context, payload json.RawMessage) (any, error) {
		*ran = string(payload)
		return nil, nil
	}, on("SalesOrder", "edit"))
	records := orders{"salesorder/o1": {"id": "o1", "status": "confirmed", "total": 900}}
	judge := rulehooks.New(rulehooks.Config{
		Records: records,
		Fields: func(context.Context, string) ([]recordfields.Field, error) {
			return []recordfields.Field{{Name: "total", Kind: recordfields.Number}}, nil
		},
	})
	judge.Use(rule)
	if scope == nil {
		scope = func(_ context.Context, call functions.Call) (json.RawMessage, error) { return call.Payload, nil }
	}
	r.SetCallGuard(Guard(scope, judge, records, r))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	return func(name, payload string) error {
		*ran = ""
		_, err := r.Dispatch(ctx, name, json.RawMessage(payload))
		return err
	}, ran
}

func answers(output map[string]any) func(map[string]any) (map[string]any, error) {
	return func(map[string]any) (map[string]any, error) { return output, nil }
}

func TestARuleStandsBeforeAnAction(t *testing.T) {
	rule := &oneRule{action: "takePayment", answer: func(facts map[string]any) (map[string]any, error) {
		request, _ := facts["request"].(map[string]any)
		if amount, isNumber := request["amount"].(float64); isNumber && amount > 500 {
			return map[string]any{"allowed": false, "message": "Ask Dana first."}, nil
		}
		return map[string]any{"allowed": true}, nil
	}}
	run, ran := calls(t, rule, nil)
	err := run("takePayment", `{"id":"o1","amount":"750.00"}`)
	if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity || apperr.ClientMessage(err) != "Ask Dana first." || *ran != "" {
		t.Errorf("a payment of 750 as text: %v, ran with %q", err, *ran)
	}
	if got := rule.asked[0]; got["total"] != 900.0 || got["status"] != "confirmed" || rule.about[0] != (rulehooks.RecordRef{Entity: "salesorder", ID: "o1"}) {
		t.Errorf("the rule is given %v about %v, want the stored order", got, rule.about[0])
	}
	if err := run("takePayment", `{"id":"o1","amount":20}`); err != nil || *ran != `{"id":"o1","amount":"20","address":{}}` {
		t.Errorf("a payment of 20: %v, ran with %q", err, *ran)
	}
	for name, function := range map[string]string{"only reads": "previewPayment", "has no rule": "quickPayment"} {
		asked := len(rule.asked)
		if err := run(function, `{"id":"o1","amount":750}`); err != nil || *ran == "" || len(rule.asked) != asked {
			t.Errorf("a function that %s: %v, asked %d times", name, err, len(rule.asked)-asked)
		}
	}
	live := rule.liveFor
	if err := run("previewPayment", `{"id":"o1","amount":1}`); err != nil || rule.liveFor != live {
		t.Error("a function that only reads looks up the company's rules")
	}
}

// The function reports a record that is not there in its own words; a rule
// that cannot see one it decides by must not wave the action through.
func TestARuleNeedsTheRecordItDecidesBy(t *testing.T) {
	rule := &oneRule{action: "takePayment", answer: answers(map[string]any{})}
	run, ran := calls(t, rule, nil)
	if err := run("takePayment", `{"id":"gone","amount":1}`); err != nil || *ran == "" || rule.about[0] != (rulehooks.RecordRef{}) {
		t.Errorf("an order that is not there: %v, ran with %q, kept with %v", err, *ran, rule.about)
	}
	if err := run("takePayment", `{"id":"unreachable","amount":1}`); err == nil || *ran != "" {
		t.Errorf("an order that could not be read: %v, ran with %q", err, *ran)
	}
	if err := run("takePayment", `{"amount":1}`); err != nil || *ran == "" {
		t.Errorf("a request without an id is the function's to answer: %v", err)
	}
	rule.broken = errors.New("connection lost")
	if err := run("takePayment", `{"id":"o1","amount":1}`); apperr.HTTPStatus(err) != http.StatusServiceUnavailable || *ran != "" {
		t.Errorf("rules that cannot be read: %v, ran with %q", err, *ran)
	}
	rule.broken, rule.answer = nil, func(map[string]any) (map[string]any, error) { return nil, errors.New("engine: opcode compare") }
	err := run("takePayment", `{"id":"o1","amount":1}`)
	if apperr.HTTPStatus(err) != http.StatusServiceUnavailable || !strings.Contains(apperr.ClientMessage(err), `"Large payments"`) || *ran != "" {
		t.Errorf("a rule that breaks: %v, ran with %q", err, *ran)
	}
}

// What a rule fills in is part of the request from then on: the caller's own
// roles are held to it and the rule sees it once more.
func TestARuleFillsInARequest(t *testing.T) {
	branchOnly := func(_ context.Context, call functions.Call) (json.RawMessage, error) {
		if strings.Contains(string(call.Payload), "branch-b") {
			return nil, apperr.Forbidden("You do not work in this branch.")
		}
		return call.Payload, nil
	}
	for name, tc := range map[string]struct {
		set    map[string]any
		sent   string
		ran    string
		status int
		says   string
		asked  int
	}{
		"a word": {map[string]any{"method": "card"}, `{"id":"o1","amount":5}`,
			`{"id":"o1","amount":"5","method":"card","address":{}}`, 0, "", 2},
		"in place of what was sent": {map[string]any{"method": "card"}, `{"id":"o1","amount":5,"METHOD":"cash"}`,
			`{"id":"o1","amount":"5","method":"card","address":{}}`, 0, "", 2},
		"a part of an address": {map[string]any{"address": map[string]any{"country": "JO"}}, `{"id":"o1","amount":5,"address":{"street":"Rainbow"}}`,
			`{"id":"o1","amount":"5","address":{"street":"Rainbow","country":"JO"}}`, 0, "", 2},
		"what was sent already": {map[string]any{"amount": 5.0}, `{"id":"o1","amount":"5.00"}`,
			`{"id":"o1","amount":"5","address":{}}`, 0, "", 1},
		"another record": {map[string]any{"id": "o2"}, `{"id":"o1","amount":5}`, "", http.StatusServiceUnavailable, `"id" is nothing a rule fills in`, 1},
		"what the action does not take": {map[string]any{"discount": 5}, `{"id":"o1","amount":5}`,
			"", http.StatusServiceUnavailable, `"Large payments" fills in something that cannot be saved here: "discount"`, 1},
		"what is no amount": {map[string]any{"amount": "plenty"}, `{"id":"o1","amount":5}`,
			"", http.StatusServiceUnavailable, `plenty is no value for "amount"`, 1},
		"a branch of somebody else": {map[string]any{"warehouse_id": "branch-b"}, `{"id":"o1","amount":5}`,
			"", http.StatusServiceUnavailable, "You do not work in this branch", 1},
	} {
		rule := &oneRule{action: "takePayment", answer: answers(map[string]any{"set": tc.set})}
		run, ran := calls(t, rule, branchOnly)
		err := run("takePayment", tc.sent)
		if (err == nil) != (tc.status == 0) || (err != nil && (apperr.HTTPStatus(err) != tc.status || !strings.Contains(apperr.ClientMessage(err), tc.says))) {
			t.Errorf("%s: %v, want %d %q", name, err, tc.status, tc.says)
		}
		if *ran != tc.ran || len(rule.asked) != tc.asked {
			t.Errorf("%s: ran with %s after %d questions, want %s after %d", name, *ran, len(rule.asked), tc.ran, tc.asked)
		}
		if tc.asked == 2 && !rule.again[1] {
			t.Errorf("%s: the second look is kept as a decision of its own", name)
		}
	}
}

// A person's own roles come first: a rule never learns of a call they may not
// make.
func TestARuleIsNotAskedAboutACallSomebodyMayNotMake(t *testing.T) {
	rule := &oneRule{action: "takePayment", answer: answers(map[string]any{})}
	refuse := func(context.Context, functions.Call) (json.RawMessage, error) { return nil, apperr.Forbidden("No.") }
	run, ran := calls(t, rule, refuse)
	if err := run("takePayment", `{"id":"o1","amount":5}`); apperr.HTTPStatus(err) != http.StatusForbidden || *ran != "" || len(rule.asked) != 0 {
		t.Errorf("%v, ran with %q after %d questions", err, *ran, len(rule.asked))
	}
}

// Such a function says nothing of its fields. The rule is given them as they
// were sent, under small letters, and can fill in any that is not fixed.
func TestARuleBeforeAFunctionThatReadsItsRequestItself(t *testing.T) {
	rule := &oneRule{action: "quickPayment", answer: answers(map[string]any{"set": map[string]any{"method": "card"}})}
	run, ran := calls(t, rule, nil)
	if err := run("quickPayment", `{"id":"o1","Amount":5}`); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(*ran), &got); err != nil || !reflect.DeepEqual(got, map[string]any{"id": "o1", "Amount": 5.0, "method": "card"}) {
		t.Errorf("ran with %s", *ran)
	}
	if request := rule.asked[0]["request"].(map[string]any); request["amount"] != 5.0 || rule.asked[0]["total"] != 900.0 {
		t.Errorf("the rule is given %v", rule.asked[0])
	}
	rule.answer = answers(map[string]any{"set": map[string]any{"idempotency_key": "x"}})
	if err := run("quickPayment", `{"id":"o1"}`); apperr.HTTPStatus(err) != http.StatusServiceUnavailable || *ran != "" {
		t.Errorf("a rule that changes which call this is: %v, ran with %q", err, *ran)
	}
}
