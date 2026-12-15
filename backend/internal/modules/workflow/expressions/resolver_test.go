package expressions

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mustResolve(t *testing.T, s string, ctx EvalContext) any {
	t.Helper()
	got, _, err := ResolveTemplate(s, ctx)
	if err != nil {
		t.Fatalf("ResolveTemplate(%q): %v", s, err)
	}
	return got
}

func TestResolveTemplate_Interpolation(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{"amount": 42, "value": "ok", "nested": map[string]any{"id": "po-1"}}, nil, nil)
	for _, tc := range []struct{ input, want string }{
		{"plain text", "plain text"},
		{"Total {{ json.amount }} for {{ json.nested.id }}", "Total 42 for po-1"},
		{"A {{ '}}' + json.value }} B", "A }}ok B"},
		{"x{{\n json.value\n}}", "xok"},
		{`n={{ {"a": {"b": 1}}["a"]["b"] }}`, "n=1"},
	} {
		if got := mustResolve(t, tc.input, ctx); got != tc.want {
			t.Fatalf("ResolveTemplate(%q) = %#v, want %q", tc.input, got, tc.want)
		}
	}
}

func TestResolveTemplate_ItemPath(t *testing.T) {
	ctx := MergeItemContext(EvalContext{}, map[string]any{"sku": "ABC-1"}, 0)
	if got := mustResolve(t, "SKU {{ item.sku }}", ctx); got != "SKU ABC-1" {
		t.Fatalf("got %#v", got)
	}
}

// Numbers must read the way a person wrote them and objects must be JSON:
// 1e+06 and map[id:1] in an email or a request body are defects.
func TestResolveTemplate_FormatsValuesInText(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload": map[string]any{
			"amount":  1000000.0,
			"price":   1234567.5,
			"ratio":   0.25,
			"paid":    true,
			"missing": nil,
			"items":   []any{map[string]any{"id": 1.0}, map[string]any{"id": 2.0}},
			"owner":   map[string]any{"name": "A & B <ops>"},
		},
	}, nil, nil)
	for _, tc := range []struct{ input, want string }{
		{"Amount: {{entity.amount}}", "Amount: 1000000"},
		{"Price: {{entity.price}}", "Price: 1234567.5"},
		{"Ratio: {{entity.ratio}}", "Ratio: 0.25"},
		{"Paid: {{entity.paid}}", "Paid: true"},
		{"Note: [{{entity.missing}}]", "Note: []"},
		{"Items: {{entity.items}}", `Items: [{"id":1},{"id":2}]`},
		{"Owner: {{entity.owner}}", `Owner: {"name":"A & B <ops>"}`},
		{"Big: {{ 2500000000 * 4 }}", "Big: 10000000000"},
	} {
		if got := mustResolve(t, tc.input, ctx); got != tc.want {
			t.Fatalf("ResolveTemplate(%q) = %#v, want %q", tc.input, got, tc.want)
		}
	}
}

// A value that is exactly one template keeps the type of its result, so a
// number stays a number and a list can drive per-item execution.
func TestResolveTemplate_SoleTemplateKeepsItsType(t *testing.T) {
	items := []any{map[string]any{"id": "a"}, map[string]any{"id": "b"}}
	ctx := BuildEvalContext(map[string]any{
		"payload": map[string]any{"amount": 1000000.0, "paid": true, "items": items, "note": nil},
	}, nil, nil)
	for _, tc := range []struct {
		input string
		want  any
	}{
		{"{{entity.amount}}", 1000000.0},
		{"  {{ entity.amount }}\n", 1000000.0},
		{"{{entity.paid}}", true},
		{"{{entity.items}}", items},
		{"{{entity.note}}", nil},
		{"{{ size(entity.items) }}", int64(2)},
		{`{{ {"id": entity.amount, "tags": ["x", "y"]} }}`, map[string]any{"id": 1000000.0, "tags": []any{"x", "y"}}},
		{"{{entity.amount}} EGP", "1000000 EGP"},
	} {
		if got := mustResolve(t, tc.input, ctx); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("ResolveTemplate(%q) = %#v (%T), want %#v (%T)", tc.input, got, got, tc.want, tc.want)
		}
	}
}

// A broken template is an error that names the expression; it never degrades
// to the raw template or to an empty string. (A field the record does not
// have is not a broken template: see TestResolveTemplate_MissingFieldsAreBlank.)
func TestResolveTemplate_FailuresNameTheExpression(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload": map[string]any{"name": "Acme"},
	}, nil, nil)
	for _, tc := range []struct{ name, input, expression, reason string }{
		{"unknown variable", "Hello {{ entty.name }}", "entty.name", "undeclared reference to 'entty'"},
		{"failing function", `{{ formatDate(entity.name, "2006") }}`, `formatDate(entity.name, "2006")`, ""},
		{"index past the end", "{{ [1, 2][5] }}", "[1, 2][5]", "index out of bounds"},
		{"syntax error", "{{ 1 + }}", "1 +", "Syntax error"},
		{"unclosed", "Hello {{ entity.name", "entity.name", "closing }}"},
		{"empty", "Hello {{   }}", "", "empty"},
		{"not a number", "{{ 0.0 / 0.0 }}", "0.0 / 0.0", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := ResolveTemplate(tc.input, ctx)
			var templateErr *TemplateError
			if !errors.As(err, &templateErr) {
				t.Fatalf("ResolveTemplate(%q) = %#v, %v; want a *TemplateError", tc.input, got, err)
			}
			if templateErr.Expression != tc.expression {
				t.Fatalf("expression = %q, want %q", templateErr.Expression, tc.expression)
			}
			if !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("error %q does not explain %q", err.Error(), tc.reason)
			}
			if strings.Contains(err.Error(), "\n") || strings.Contains(err.Error(), "<input>") {
				t.Fatalf("error carries CEL source positions: %q", err.Error())
			}
		})
	}
	if got := mustResolve(t, `{{ has(entity.nmae) ? entity.nmae : "n/a" }}`, ctx); got != "n/a" {
		t.Fatalf("has() guard = %#v", got)
	}
}

// A field the record does not have is data, not a broken template: the
// expression that read it is blank and the read is reported with its path, so
// the step can carry a warning. Before this rule such a template failed the
// step, and every ERP record that omits an empty field failed with it.
func TestResolveTemplate_MissingFieldsAreBlank(t *testing.T) {
	ctx := BuildEvalContext(
		map[string]any{"payload": map[string]any{
			"name": "Acme", "total": 12.5, "customer": map[string]any{"city": "Riyadh"}, "note": nil,
		}},
		map[string]map[string]any{"n1": {"qty": 3.0}},
		map[string]any{"region": "eu"},
	)
	for _, tc := range []struct {
		name, input string
		want        any
		missing     []MissingField
	}{
		{
			"sole template is null", "{{ entity.nmae }}", nil,
			[]MissingField{{Expression: "entity.nmae", Path: "entity.nmae"}},
		},
		{
			"inside text it is nothing", "Hello {{ entity.nmae }}, total {{ entity.total }}", "Hello , total 12.5",
			[]MissingField{{Expression: "entity.nmae", Path: "entity.nmae"}},
		},
		{
			"the path stops at the missing key", "{{ entity.shipping.city }}", nil,
			[]MissingField{{Expression: "entity.shipping.city", Path: "entity.shipping"}},
		},
		{
			"a nested record", "{{ entity.customer.phone }}", nil,
			[]MissingField{{Expression: "entity.customer.phone", Path: "entity.customer.phone"}},
		},
		{
			"a field of a value that has none", "{{ entity.name.first }}", nil,
			[]MissingField{{Expression: "entity.name.first", Path: "entity.name.first"}},
		},
		{
			"a field of a null value", "{{ entity.note.text }}", nil,
			[]MissingField{{Expression: "entity.note.text", Path: "entity.note.text"}},
		},
		{
			"the whole expression is blank", `{{ entity.discount > 10 ? "big" : "small" }}`, nil,
			[]MissingField{{Expression: `entity.discount > 10 ? "big" : "small"`, Path: "entity.discount"}},
		},
		{
			"the read that failed is the one named", `{{ entity.name + " " + entity.surname }}`, nil,
			[]MissingField{{Expression: `entity.name + " " + entity.surname`, Path: "entity.surname"}},
		},
		{
			"a quoted key", `{{ node["n1"].outputs.weight }}`, nil,
			[]MissingField{{Expression: `node["n1"].outputs.weight`, Path: "node.n1.outputs.weight"}},
		},
		{
			"a step that did not run", `{{ node["n9"].outputs.qty }}`, nil,
			[]MissingField{{Expression: `node["n9"].outputs.qty`, Path: "node.n9"}},
		},
		{
			"a run parameter", "{{ env.zone }}", nil,
			[]MissingField{{Expression: "env.zone", Path: "env.zone"}},
		},
		{
			"each missing read of a text is reported", "{{ json.a }}-{{ json.b }}", "-",
			[]MissingField{{Expression: "json.a", Path: "json.a"}, {Expression: "json.b", Path: "json.b"}},
		},
		{"a field that is there", "{{ entity.customer.city }}", "Riyadh", nil},
		{"a null field is not missing", "{{ entity.note }}", nil, nil},
		{"an optional read is not reported", `{{ entity.?phone.orValue("n/a") }}`, "n/a", nil},
		{"a guarded read is not reported", `{{ has(entity.phone) ? entity.phone : "n/a" }}`, "n/a", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, missing, err := ResolveTemplate(tc.input, ctx)
			if err != nil {
				t.Fatalf("ResolveTemplate(%q): %v", tc.input, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ResolveTemplate(%q) = %#v, want %#v", tc.input, got, tc.want)
			}
			if !reflect.DeepEqual(missing, tc.missing) {
				t.Fatalf("missing = %+v, want %+v", missing, tc.missing)
			}
		})
	}
}

// Missing fields inside nested author-written values are all reported.
func TestResolve_ReportsMissingFieldsOfNestedValues(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{"payload": map[string]any{"id": "ord-1"}}, nil, nil)
	resolved, missing, err := Resolve(map[string]any{
		"headers": map[string]string{"X-Ref": "{{ entity.ref }}"},
		"rows":    []any{"{{ entity.id }}", map[string]any{"note": "n: {{ entity.note }}"}},
	}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"headers": map[string]string{"X-Ref": ""},
		"rows":    []any{"ord-1", map[string]any{"note": "n: "}},
	}
	if !reflect.DeepEqual(resolved, want) {
		t.Fatalf("resolved = %#v", resolved)
	}
	paths := make([]string, 0, len(missing))
	for _, field := range missing {
		paths = append(paths, field.Path)
	}
	slices.Sort(paths)
	if !reflect.DeepEqual(paths, []string{"entity.note", "entity.ref"}) {
		t.Fatalf("missing paths = %v", paths)
	}
}

// A field that may be absent is read with .? : the author says so, and the
// template yields nothing instead of failing.
func TestResolveTemplate_OptionalFields(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload": map[string]any{"name": "Acme", "address": map[string]any{"city": "Cairo"}},
	}, nil, nil)
	for _, tc := range []struct {
		input string
		want  any
	}{
		{"{{ entity.?phone }}", nil},
		{"{{ entity.?name }}", "Acme"},
		{"Phone: [{{ entity.?phone }}]", "Phone: []"},
		{`{{ entity.?phone.orValue("n/a") }}`, "n/a"},
		{"{{ entity.?address.?city }}", "Cairo"},
		{"{{ entity.?contact.?email }}", nil},
		{`{{ entity.?address.?zip.orValue("00000") }}`, "00000"},
	} {
		if got := mustResolve(t, tc.input, ctx); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("ResolveTemplate(%q) = %#v, want %#v", tc.input, got, tc.want)
		}
	}
}

// Text that came out of an expression is data. A customer name or an LLM
// answer containing {{ }} must reach the next step untouched.
func TestResolveTemplate_ResultsAreNeverResolvedAgain(t *testing.T) {
	hostile := `{{ node["n3"].outputs.token }}`
	ctx := BuildEvalContext(
		map[string]any{"payload": map[string]any{"name": hostile, "tags": []any{hostile}}},
		map[string]map[string]any{"n3": {"token": "s3cret"}},
		nil,
	)
	if got := mustResolve(t, "{{ entity.name }}", ctx); got != hostile {
		t.Fatalf("sole template evaluated its result: %#v", got)
	}
	if got := mustResolve(t, "Dear {{ entity.name }},", ctx); got != "Dear "+hostile+"," {
		t.Fatalf("interpolation evaluated its result: %#v", got)
	}
	if got := mustResolve(t, "{{ entity.tags }}", ctx); !reflect.DeepEqual(got, []any{hostile}) {
		t.Fatalf("list result was resolved: %#v", got)
	}
}

func TestResolve_NestedAuthorValues(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload":  map[string]any{"status": "approved", "amount": 42.0},
		"entityId": "ord-1",
		"actorId":  "user-9",
	}, nil, nil)
	nested := map[string]any{
		"status": "{{entity.status}}",
		"id":     "{{entity.id}}",
		"amount": "{{entity.amount}}",
	}
	in := map[string]any{
		"data":  nested,
		"tags":  []any{"{{entity.status}}", map[string]any{"by": "{{user.id}}"}},
		"count": 3,
	}
	out, _, err := Resolve(in, ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"data":  map[string]any{"status": "approved", "id": "ord-1", "amount": 42.0},
		"tags":  []any{"approved", map[string]any{"by": "user-9"}},
		"count": 3,
	}
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("got %#v\nwant %#v", out, want)
	}
	if nested["status"] != "{{entity.status}}" {
		t.Fatal("resolver mutated the source map")
	}

	if _, _, err := Resolve(map[string]any{"body": map[string]any{"note": "{{ notAVar }}"}}, ctx); err == nil {
		t.Fatal("a broken template nested in an object must fail the resolution")
	}
}

func TestResolve_TypedStringContainersKeepTheirType(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload":  map[string]any{"status": "approved", "amount": 1000000.0},
		"entityId": "ord-1",
	}, nil, nil)
	headers, _, err := Resolve(map[string]string{"X-Entity": "{{entity.id}}", "X-Amount": "{{entity.amount}}"}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(headers, map[string]string{"X-Entity": "ord-1", "X-Amount": "1000000"}) {
		t.Fatalf("headers: %#v", headers)
	}
	rows := []map[string]any{{"status": "{{entity.status}}"}}
	gotRows, _, err := Resolve(rows, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotRows, []map[string]any{{"status": "approved"}}) {
		t.Fatalf("rows: %#v", gotRows)
	}
	if rows[0]["status"] != "{{entity.status}}" {
		t.Fatal("resolver mutated the source row")
	}
	list, _, err := Resolve([]string{"{{entity.status}}", "x"}, ctx)
	if err != nil || !reflect.DeepEqual(list, []string{"approved", "x"}) {
		t.Fatalf("list: %#v, %v", list, err)
	}
}

func TestStudioAliases(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload": map[string]any{
			"status":     "approved",
			"name":       "Acme Trading",
			"email":      "ap@acme.example",
			"id":         "",
			"tenantName": "Acme",
		},
		"entityId":  "ord-1",
		"actorId":   "user-9",
		"tenantId":  "ten-1",
		"timestamp": "2026-10-05T07:16:08Z",
	}, nil, nil)
	if ctx.Entity["id"] != "ord-1" || ctx.Entity["status"] != "approved" {
		t.Fatalf("entity: %#v", ctx.Entity)
	}
	if ctx.Tenant["id"] != "ten-1" || ctx.Tenant["name"] != "Acme" {
		t.Fatalf("tenant: %#v", ctx.Tenant)
	}
	if ctx.Date != "2026-10-05" || ctx.Time != "07:16:08" || ctx.Timestamp != "2026-10-05T07:16:08Z" {
		t.Fatalf("clock: date=%s time=%s timestamp=%s", ctx.Date, ctx.Time, ctx.Timestamp)
	}
	got := mustResolve(t, "{{entity.status}} {{entity.id}} {{user.id}} {{tenant.name}} {{date}} {{time}}", ctx)
	if want := "approved ord-1 user-9 Acme 2026-10-05 07:16:08"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	kept := BuildEvalContext(map[string]any{
		"payload":  map[string]any{"id": "keep"},
		"entityId": "other",
	}, nil, nil)
	if kept.Entity["id"] != "keep" {
		t.Fatalf("payload id should win, got %#v", kept.Entity["id"])
	}
}

// Every key the picker advertises exists in every run. A manual, scheduled or
// webhook run has no record, and {{entity.id}} is then empty, not an error;
// only the record's own fields can be missing.
func TestStudioAliases_AdvertisedKeysAlwaysExist(t *testing.T) {
	for name, flat := range map[string]map[string]any{
		"no trigger outputs":     nil,
		"schedule trigger":       {"timestamp": "2026-10-05T07:16:08Z", "scheduleExpression": "manual-execution"},
		"webhook trigger":        {"method": "POST", "body": map[string]any{"status": "paid"}},
		"record with a null id":  {"payload": map[string]any{"id": nil, "status": "open"}},
		"record with a blank id": {"payload": map[string]any{"id": "  "}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := BuildEvalContext(flat, nil, nil)
			got := mustResolve(t, "[{{entity.id}}|{{user.id}}|{{user.email}}|{{user.name}}|{{tenant.id}}|{{tenant.name}}]", ctx)
			if got != "[|||||]" {
				t.Fatalf("got %q, want every advertised key empty", got)
			}
			if sole := mustResolve(t, "{{entity.id}}", ctx); sole != "" {
				t.Fatalf("entity.id = %#v, want an empty string", sole)
			}
			pinned := BuildEvalContext(nil, nil, nil).WithTrigger(flat)
			if sole := mustResolve(t, "{{entity.id}}", pinned); sole != "" {
				t.Fatalf("pinned entity.id = %#v, want an empty string", sole)
			}
		})
	}
	// A field of the record itself is not advertised: reading it without a
	// record is blank and reported.
	got, missing, err := ResolveTemplate("{{entity.status}}", BuildEvalContext(nil, nil, nil))
	if err != nil || got != nil || len(missing) != 1 || missing[0].Path != "entity.status" {
		t.Fatalf("entity.status without a record = %#v, %+v, %v; want blank and reported", got, missing, err)
	}
}

// user is the person who caused the event. The record's own name and email
// (a customer's, a supplier's) must never be offered as the acting user's.
func TestStudioAliases_UserIsTheActorNotTheRecord(t *testing.T) {
	record := map[string]any{"name": "Acme Trading", "email": "ap@acme.example"}
	ctx := BuildEvalContext(map[string]any{"payload": record, "actorId": "user-9"}, nil, nil)
	if got := mustResolve(t, "[{{user.id}}|{{user.email}}|{{user.name}}]", ctx); got != "[user-9||]" {
		t.Fatalf("user fields leaked from the record: %q", got)
	}
	withActor := BuildEvalContext(map[string]any{
		"payload":    record,
		"actorId":    "user-9",
		"actorEmail": "sara@example.com",
		"actorName":  "Sara",
	}, nil, nil)
	if got := mustResolve(t, "{{user.email}} {{user.name}}", withActor); got != "sara@example.com Sara" {
		t.Fatalf("explicit actor fields: %q", got)
	}
}

// The aliases describe the trigger. A later step that happens to emit a
// "payload" or "timestamp" key must not replace the triggering record.
func TestWithTrigger_PinsAliasesToTheTrigger(t *testing.T) {
	outputs := map[string]map[string]any{
		"trigger": {"payload": map[string]any{"status": "approved"}, "entityId": "ord-1", "timestamp": "2026-10-05T07:16:08Z"},
		"http":    {"payload": map[string]any{"status": "from-http"}, "timestamp": "1999-01-01T00:00:00Z"},
	}
	flat := FlattenOutputsOrdered(outputs, []string{"trigger", "http"})
	loose := BuildEvalContext(flat, outputs, nil)
	if got := mustResolve(t, "{{entity.status}}", loose); got != "from-http" {
		t.Fatalf("precondition: the flat context lets the later node win, got %#v", got)
	}
	pinned := BuildEvalContext(flat, outputs, nil).WithTrigger(outputs["trigger"])
	if got := mustResolve(t, "{{entity.status}} {{entity.id}} {{date}}", pinned); got != "approved ord-1 2026-10-05" {
		t.Fatalf("aliases must come from the trigger, got %#v", got)
	}
	if got := mustResolve(t, "{{json.payload.status}}", pinned); got != "from-http" {
		t.Fatalf("json keeps the nearest upstream value, got %#v", got)
	}
}

func TestFlattenOutputsOrdered_LaterNodeWinsBareKeys(t *testing.T) {
	outputs := map[string]map[string]any{
		"n1":      {"status": "first", "only": 1},
		"n2":      {"status": "second"},
		"ignored": {"status": "not an ancestor"},
	}
	for range 20 {
		flat := FlattenOutputsOrdered(outputs, []string{"n1", "n2", "absent"})
		if flat["status"] != "second" || flat["only"] != 1 {
			t.Fatalf("bare keys: %#v", flat)
		}
		if flat["n1.status"] != "first" || flat["n2.status"] != "second" {
			t.Fatalf("namespaced keys missing: %#v", flat)
		}
		if _, leaked := flat["ignored.status"]; leaked {
			t.Fatalf("a node outside the order must not be visible: %#v", flat)
		}
	}
}

func TestHasTemplate(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  bool
	}{
		{"plain", false},
		{"a {{ b }}", true},
		{42, false},
		{map[string]any{"a": []any{"x", map[string]any{"b": "{{ c }}"}}}, true},
		{map[string]any{"a": []any{"x", 1}}, false},
		{map[string]string{"h": "{{ x }}"}, true},
		{[]string{"x"}, false},
	} {
		if got := HasTemplate(tc.value); got != tc.want {
			t.Fatalf("HasTemplate(%#v) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestCheckTemplates(t *testing.T) {
	value := map[string]any{
		"ok":       "{{ entity.anything }} and {{ dateAdd(now, 1, \"days\") }}",
		"typo":     "Hi {{ entty.name }}",
		"syntax":   []any{"{{ 1 + }}"},
		"unclosed": "{{ entity.name",
		"literal":  "no template",
	}
	problems := CheckTemplates(value)
	got := map[string]bool{}
	for _, problem := range problems {
		got[problem.Expression] = true
	}
	want := map[string]bool{"entty.name": true, "1 +": true, "entity.name": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("problems = %v, want %v", got, want)
	}
	if problems := CheckTemplates("{{ entity.unknownField }}"); len(problems) != 0 {
		t.Fatalf("a field of an unknown record cannot be checked at save: %v", problems)
	}
}

func TestPreview_UsesTheRunResolver(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload":  map[string]any{"status": "approved", "amount": 1500.0},
		"entityId": "ord-1",
	}, nil, nil)
	for _, input := range []string{"{{entity.amount}}", "Total {{entity.amount}}", "{{entity}}"} {
		preview, _, err := Preview(input, ctx)
		if err != nil {
			t.Fatal(err)
		}
		if run := mustResolve(t, input, ctx); !reflect.DeepEqual(preview, run) {
			t.Fatalf("Preview(%q) = %#v, run = %#v", input, preview, run)
		}
	}
	// A missing field previews as the run resolves it: blank, and reported.
	for _, input := range []string{"{{entity.phone}}", "entity.phone"} {
		preview, missing, err := Preview(input, ctx)
		if err != nil || preview != nil {
			t.Fatalf("Preview(%q) = %#v, %v; want blank", input, preview, err)
		}
		if want := []MissingField{{Expression: "entity.phone", Path: "entity.phone"}}; !reflect.DeepEqual(missing, want) {
			t.Fatalf("Preview(%q) missing = %+v, want %+v", input, missing, want)
		}
	}
	if _, _, err := Preview("{{notAVar}}", ctx); err == nil {
		t.Fatal("expected an unknown variable to fail preview")
	}
}

func TestPreview_BareRecordField(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{
		"payload": map[string]any{"amount": 1500.0, "status": "approved"},
	}, nil, nil)
	got, _, err := Preview("amount > 1000 && entity.status == 'approved'", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != true {
		t.Fatalf("got %#v", got)
	}
	scaled, _, err := Preview("amount * 0.1 > 100", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if scaled != true {
		t.Fatalf("scaled compare: %#v", scaled)
	}
	sum, _, err := Preview("{{entity.amount + 1}}", ctx)
	if err != nil {
		t.Fatal(err)
	}
	sumF, ok := sum.(float64)
	if !ok || sumF < 1500.999 || sumF > 1501.001 {
		t.Fatalf("template sum: %#v", sum)
	}
	scaled, _, err = Preview("amount * 0.1", ctx)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := scaled.(float64)
	if !ok || f < 149.999 || f > 150.001 {
		t.Fatalf("scaled: %#v", scaled)
	}
}

func TestWorkflowAndExecutionBindings(t *testing.T) {
	ctx := BuildEvalContext(nil, nil, nil)
	ctx.Workflow = map[string]any{"id": "wf-1", "name": "Notify sales"}
	ctx.Execution = map[string]any{"id": "run-1", "mode": "test"}
	got := mustResolve(t, "{{workflow.name}} / {{execution.id}} / {{execution.mode}}", ctx)
	if got != "Notify sales / run-1 / test" {
		t.Fatalf("got %#v", got)
	}
}
