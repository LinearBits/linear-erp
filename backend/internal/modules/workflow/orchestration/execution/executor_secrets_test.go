package execution

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// tokenNode notes the inputs it was really given and builds its result from
// the "token" among them, the way a request node builds a header.
type tokenNode struct {
	got  *map[string]any
	fail bool
}

func (n tokenNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	*n.got = maps.Clone(nc.Inputs)
	token, _ := nc.Inputs["token"].(string)
	if n.fail {
		return nodes.NodeResult{Error: "the service rejected the key " + token}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{
		"header": "Bearer " + token,
		"echo":   token,
		"length": float64(len(token)),
		"nested": map[string]any{"list": []any{token, "plain"}},
	}}, nil
}

// secretRegistry has a "vault" whose value output is secret-typed, a "call"
// that uses a token, and an "echo".
func secretRegistry(secret string, call nodes.ExecutableNode) *nodes.Registry {
	reg := testRegistry(map[string]nodes.ExecutableNode{"call": call, "echo": echoNode{}})
	reg.MustRegister(nodes.NodeType{ID: "vault", Type: "vault", Outputs: []nodes.Parameter{
		{Name: "value", Type: "secret"}, {Name: "name", Type: "string"},
	}}, func() nodes.ExecutableNode {
		return constNode{outputs: map[string]any{"value": secret, "name": "stripe"}}
	})
	return reg
}

func secretWorkflow() *wftypes.Workflow {
	return &wftypes.Workflow{
		ID: "wf-secret",
		Nodes: []wftypes.Node{
			{ID: "vault", Type: "vault"},
			{ID: "call", Type: "call", Inputs: []wftypes.Parameter{input("url", "https://api.example.com")}},
			{ID: "after", Type: "echo"},
		},
		Edges: []wftypes.Edge{
			{Source: "vault", Target: "call", SourceOutput: "value", TargetInput: "token"},
			{Source: "call", Target: "after", SourceOutput: "header", TargetInput: "authorization"},
			{Source: "call", Target: "after", SourceOutput: "length", TargetInput: "size"},
		},
	}
}

// What a secret-typed port carries is masked in the run's records by the type
// of the port, whatever the inputs it reaches are called: on the node that
// produced it, on the input it is wired into, and wherever the same value
// turns up again in the run (built into a header, echoed, quoted in an
// error). The nodes themselves keep working with the real value. Before, only
// a key that looked like a credential was masked, so the secret was stored in
// clear on an input named "token"-less things such as "value" or "header".
func TestExecutor_SecretPortsAreMaskedInRunRecords(t *testing.T) {
	const secret = "sk_live_fake-workflow-fixture"
	var got map[string]any
	exec, byID := mustExecute(t, NewExecutor(secretRegistry(secret, tokenNode{got: &got}), nil), context.Background(), secretWorkflow())
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s (%s)", exec.Status, exec.Error)
	}
	if got["token"] != secret {
		t.Fatalf("the node must receive the real secret, got %#v", got["token"])
	}

	if vault := byID["vault"].Outputs; vault["value"] != redact.Placeholder || vault["name"] != "stripe" {
		t.Fatalf("vault outputs = %#v", vault)
	}
	call := byID["call"]
	if call.Inputs["token"] != redact.Placeholder || call.Inputs["url"] != "https://api.example.com" {
		t.Fatalf("call inputs = %#v", call.Inputs)
	}
	wantOutputs := map[string]any{
		"header": "Bearer " + redact.Placeholder,
		"echo":   redact.Placeholder,
		"length": float64(len(secret)),
		"nested": map[string]any{"list": []any{redact.Placeholder, "plain"}},
	}
	if encoded, want := mustJSON(t, call.Outputs), mustJSON(t, wantOutputs); encoded != want {
		t.Fatalf("call outputs = %s\nwant           %s", encoded, want)
	}
	after := byID["after"]
	if after.Inputs["authorization"] != "Bearer "+redact.Placeholder || after.Inputs["size"] != float64(len(secret)) {
		t.Fatalf("after inputs = %#v", after.Inputs)
	}
	if record := mustJSON(t, exec.NodeExecutions); strings.Contains(record, secret) {
		t.Fatalf("the secret is in the run record: %s", record)
	}
}

// The error of a node that quotes the secret is masked too, on the node and
// on the run.
func TestExecutor_SecretIsMaskedInErrors(t *testing.T) {
	const secret = "sk_live_fake-workflow-fixture"
	var got map[string]any
	exec, byID := mustExecute(t, NewExecutor(secretRegistry(secret, tokenNode{got: &got, fail: true}), nil), context.Background(), secretWorkflow())
	want := "the service rejected the key " + redact.Placeholder
	if exec.Status != wftypes.StatusError || exec.Error != want || byID["call"].Error != want {
		t.Fatalf("status = %s, run error = %q, node error = %q", exec.Status, exec.Error, byID["call"].Error)
	}
}

// A short secret (a PIN) is masked on its port, on the input it is wired
// into and wherever it is a whole value: an input a template filled with it,
// a node that echoes it. It is not searched for inside other text, where it
// would blank out every number that happens to contain it. Before, it was
// masked on its ports only, so a step that read it through a template
// recorded it in clear.
func TestExecutor_ShortSecretIsMaskedAsAWholeValue(t *testing.T) {
	var got map[string]any
	exec, byID := mustExecute(t, NewExecutor(secretRegistry("4711", tokenNode{got: &got}), nil), context.Background(), secretWorkflow())
	if exec.Status != wftypes.StatusCompleted || got["token"] != "4711" {
		t.Fatalf("status = %s, token = %#v", exec.Status, got["token"])
	}
	if byID["vault"].Outputs["value"] != redact.Placeholder || byID["call"].Inputs["token"] != redact.Placeholder {
		t.Fatalf("ports: vault=%#v call=%#v", byID["vault"].Outputs, byID["call"].Inputs)
	}
	wantOutputs := map[string]any{
		"header": "Bearer 4711",
		"echo":   redact.Placeholder,
		"length": float64(4),
		"nested": map[string]any{"list": []any{redact.Placeholder, "plain"}},
	}
	if encoded, want := mustJSON(t, byID["call"].Outputs), mustJSON(t, wantOutputs); encoded != want {
		t.Fatalf("call outputs = %s\nwant           %s", encoded, want)
	}
	// The node's item record mirrors its recorded outputs, mask included.
	if item := byID["vault"].Items[0].JSON; item["value"] != redact.Placeholder || item["name"] != "stripe" {
		t.Fatalf("vault item = %#v", item)
	}

	// Read through a template instead of an edge, into an input no edge marks.
	wf := &wftypes.Workflow{
		ID: "wf-secret-template",
		Nodes: []wftypes.Node{
			{ID: "vault", Type: "vault"},
			{ID: "call", Type: "call", Inputs: []wftypes.Parameter{input("token", `{{ node["vault"].outputs.value }}`)}},
		},
		Edges: []wftypes.Edge{{Source: "vault", Target: "call"}},
	}
	_, byID = mustExecute(t, NewExecutor(secretRegistry("4711", tokenNode{got: &got}), nil), context.Background(), wf)
	if got["token"] != "4711" || byID["call"].Inputs["token"] != redact.Placeholder {
		t.Fatalf("the step got %#v and recorded %#v", got["token"], byID["call"].Inputs["token"])
	}
}

// A secret-typed port may carry a structured secret (a credential object).
// Every text inside it is kept out of the rest of the run's records.
func TestExecutor_StructuredSecretIsMaskedPartByPart(t *testing.T) {
	const password = "p4ssw0rd-for-the-erp"
	reg := testRegistry(map[string]nodes.ExecutableNode{"echo": echoNode{}})
	reg.MustRegister(nodes.NodeType{ID: "vault", Type: "vault", Outputs: []nodes.Parameter{{Name: "login", Type: "secret"}}}, func() nodes.ExecutableNode {
		return constNode{outputs: map[string]any{"login": map[string]any{"user": "svc-erp", "password": password}}}
	})
	wf := &wftypes.Workflow{
		ID: "wf-secret-object",
		Nodes: []wftypes.Node{
			{ID: "vault", Type: "vault"},
			{ID: "show", Type: "echo", Inputs: []wftypes.Parameter{
				input("who", `{{ node["vault"].outputs.login.user }}`),
				input("line", `Authorization: {{ node["vault"].outputs.login.password }}`),
			}},
		},
		Edges: []wftypes.Edge{{Source: "vault", Target: "show"}},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if byID["vault"].Outputs["login"] != redact.Placeholder {
		t.Fatalf("vault outputs = %#v", byID["vault"].Outputs)
	}
	if show := byID["show"].Inputs; show["who"] != redact.Placeholder || show["line"] != "Authorization: "+redact.Placeholder {
		t.Fatalf("show inputs = %#v", show)
	}
	if record := mustJSON(t, exec.NodeExecutions); strings.Contains(record, password) || strings.Contains(record, "svc-erp") {
		t.Fatalf("the credential is in the run record: %s", record)
	}
}

// secretReader reads the company secret named by its "name" input into its
// secret-typed "value" output, the way an integration step would.
type secretReader struct{}

var secretReaderType = nodes.NodeType{ID: "secret-reader", Type: "secret-reader",
	Inputs:  []nodes.Parameter{{Name: "name", Type: "string"}, {Name: "items", Type: "json"}},
	Outputs: []nodes.Parameter{{Name: "name", Type: "string"}, {Name: "value", Type: "secret"}},
}

func (secretReader) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	name, _ := nc.Inputs["name"].(string)
	env, _ := nc.Env.(nodes.Env)
	value, ok := env.Secrets[name]
	if !ok {
		return nodes.NodeResult{Error: "secret " + name + " is not stored for this company"}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"name": "secret/" + name, "value": value}}, nil
}

// withSecretReader registers the secret-reader node on reg.
func withSecretReader(reg *nodes.Registry) *nodes.Registry {
	reg.MustRegister(secretReaderType, func() nodes.ExecutableNode { return secretReader{} })
	return reg
}

// itemSecretsWorkflow reads two company secrets with a secret-reading node
// run once per item, and hands the items to a step that uses them.
func itemSecretsWorkflow() *wftypes.Workflow {
	return &wftypes.Workflow{
		ID: "wf-secret-items",
		Nodes: []wftypes.Node{
			{ID: "vault", Type: "secret-reader", Metadata: map[string]string{"executePerItem": "true"}, Inputs: []wftypes.Parameter{
				input("items", []any{map[string]any{"n": "webhook"}, map[string]any{"n": "pin"}}),
				input("name", "{{ item.n }}"),
			}},
			{ID: "use", Type: "call"},
		},
		Edges: []wftypes.Edge{{Source: "vault", Target: "use", SourceOutput: "items", TargetInput: "rows"}},
	}
}

// A node that runs once per item has its outputs inside the items of its
// "items" output. The secret-typed ones were looked for at the top of the
// outputs only, so a secret-reading node, run per item, recorded, stored
// and broadcast the company's secrets in clear. They are masked in every item
// of the node's record and kept out of the records of the steps the items
// reach, while those steps still receive the real values.
func TestExecutor_PerItemSecretOutputsAreMasked(t *testing.T) {
	const webhook, pin = "whsec_9f8e7d6c5b4a39281706", "4711"
	env := nodes.Env{Secrets: map[string]string{"webhook": webhook, "pin": pin}}
	var got map[string]any
	reg := withSecretReader(testRegistry(map[string]nodes.ExecutableNode{"call": tokenNode{got: &got}}))

	exec, byID := mustExecute(t, NewExecutor(reg, env), context.Background(), itemSecretsWorkflow())
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s (%s)", exec.Status, exec.Error)
	}
	wantItems := []any{
		map[string]any{"n": "webhook", "name": "secret/webhook", "value": redact.Placeholder},
		map[string]any{"n": "pin", "name": "secret/pin", "value": redact.Placeholder},
	}
	vault := byID["vault"]
	if encoded, want := mustJSON(t, vault.Outputs["items"]), mustJSON(t, wantItems); encoded != want {
		t.Fatalf("vault outputs.items = %s\nwant                 %s", encoded, want)
	}
	if len(vault.Items) != 2 {
		t.Fatalf("vault item records = %d", len(vault.Items))
	}
	for i, item := range vault.Items {
		if encoded, want := mustJSON(t, item.JSON), mustJSON(t, wantItems[i]); encoded != want {
			t.Fatalf("vault item %d = %s, want %s", i, encoded, want)
		}
	}

	rows, _ := got["rows"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["value"] != webhook || rows[1].(map[string]any)["value"] != pin {
		t.Fatalf("the next step must receive the real secrets, got %#v", got["rows"])
	}
	if encoded, want := mustJSON(t, byID["use"].Inputs["rows"]), mustJSON(t, wantItems); encoded != want {
		t.Fatalf("the next step recorded %s\nwant                   %s", encoded, want)
	}
	record := mustJSON(t, exec.NodeExecutions)
	if strings.Contains(record, webhook) || strings.Contains(record, `"`+pin+`"`) {
		t.Fatalf("a secret is in the run record: %s", record)
	}
}

// A secret that is not text (a one-time code kept as a number) cannot be
// found again by its value, so its port is what masks it: on the node that
// produced it, on the input an edge carries it to, and in every item of a
// node that runs once per item.
func TestExecutor_SecretThatIsNotTextIsMaskedByItsPort(t *testing.T) {
	var got map[string]any
	reg := testRegistry(map[string]nodes.ExecutableNode{"call": tokenNode{got: &got}})
	reg.MustRegister(nodes.NodeType{ID: "otp", Type: "otp", Outputs: []nodes.Parameter{{Name: "code", Type: "secret"}}}, func() nodes.ExecutableNode {
		return constNode{outputs: map[string]any{"code": 471100, "digits": 6}}
	})

	t.Run("wired into the next step", func(t *testing.T) {
		wf := &wftypes.Workflow{
			ID:    "wf-secret-number",
			Nodes: []wftypes.Node{{ID: "otp", Type: "otp"}, {ID: "use", Type: "call"}},
			Edges: []wftypes.Edge{{Source: "otp", Target: "use", SourceOutput: "code", TargetInput: "pin"}},
		}
		_, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
		if got["pin"] != float64(471100) {
			t.Fatalf("the next step must receive the real code, got %#v", got["pin"])
		}
		if byID["otp"].Outputs["code"] != redact.Placeholder || byID["use"].Inputs["pin"] != redact.Placeholder {
			t.Fatalf("recorded: otp=%#v use=%#v", byID["otp"].Outputs, byID["use"].Inputs)
		}
	})

	t.Run("inside the items of a per-item step", func(t *testing.T) {
		wf := &wftypes.Workflow{
			ID: "wf-secret-number-items",
			Nodes: []wftypes.Node{{ID: "otp", Type: "otp", Metadata: map[string]string{"executePerItem": "true"}, Inputs: []wftypes.Parameter{
				input("items", []any{map[string]any{"user": "u-1"}}),
			}}},
		}
		_, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
		want := map[string]any{"user": "u-1", "code": redact.Placeholder, "digits": float64(6)}
		otp := byID["otp"]
		if encoded := mustJSON(t, otp.Outputs["items"]); encoded != mustJSON(t, []any{want}) {
			t.Fatalf("outputs.items = %s", encoded)
		}
		if len(otp.Items) != 1 || mustJSON(t, otp.Items[0].JSON) != mustJSON(t, want) {
			t.Fatalf("item records = %s", mustJSON(t, otp.Items))
		}
	})
}

// A secret-typed input of a per-item node is resolved once per item. What it
// resolves to is kept out of the node's record: its outputs carry each item
// along, and its inputs list them.
func TestExecutor_PerItemSecretInputIsKeptOutOfTheRecord(t *testing.T) {
	const token = "tok_live_51H8sample9Zk2"
	var got map[string]any
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "sign", Type: "sign", Inputs: []nodes.Parameter{{Name: "token", Type: "secret"}}}, func() nodes.ExecutableNode {
		return tokenNode{got: &got}
	})
	wf := &wftypes.Workflow{
		ID: "wf-secret-item-input",
		Nodes: []wftypes.Node{{ID: "sign", Type: "sign", Metadata: map[string]string{"executePerItem": "true"}, Inputs: []wftypes.Parameter{
			input("items", []any{map[string]any{"account": "acme", "key": token}}),
			input("token", "{{ item.key }}"),
		}}},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted || got["token"] != token {
		t.Fatalf("status = %s (%s), the step got %#v", exec.Status, exec.Error, got["token"])
	}
	sign := byID["sign"]
	first, _ := sign.Outputs["items"].([]any)[0].(map[string]any)
	if first["account"] != "acme" || first["key"] != redact.Placeholder || first["header"] != "Bearer "+redact.Placeholder {
		t.Fatalf("recorded item = %#v", first)
	}
	if record := mustJSON(t, sign); strings.Contains(record, token) {
		t.Fatalf("the secret is in the step's record: %s", record)
	}
}

// The record of a run is what the run shows. What its steps produced is
// handed back beside it, for the caller that answers with a step's result (the
// reply of a webhook run, the output of a rule evaluation): when the record
// became the only thing a run returned, those answers carried its masks. The
// results stay out of everything that is serialized.
func TestExecutor_RunHandsBackWhatItsStepsProducedBesideTheMaskedRecord(t *testing.T) {
	t.Run("a step that ran once", func(t *testing.T) {
		const secret = "sk_live_fake-workflow-fixture"
		var got map[string]any
		exec, byID := mustExecute(t, NewExecutor(secretRegistry(secret, tokenNode{got: &got}), nil), context.Background(), secretWorkflow())

		if byID["vault"].Outputs["value"] != redact.Placeholder || byID["call"].Outputs["echo"] != redact.Placeholder {
			t.Fatalf("the record must stay masked: vault=%#v call=%#v", byID["vault"].Outputs, byID["call"].Outputs)
		}
		if vault := exec.Result(byID["vault"]); vault["value"] != secret || vault["name"] != "stripe" {
			t.Fatalf("vault produced %#v", vault)
		}
		if call := exec.Result(byID["call"]); call["echo"] != secret || call["header"] != "Bearer "+secret {
			t.Fatalf("call produced %#v", call)
		}
		if encoded := mustJSON(t, exec); strings.Contains(encoded, secret) {
			t.Fatalf("the secret is in the serialized run: %s", encoded)
		}
	})

	t.Run("a step that ran once per item", func(t *testing.T) {
		const webhook = "whsec_9f8e7d6c5b4a39281706"
		env := nodes.Env{Secrets: map[string]string{"webhook": webhook, "pin": "4711"}}
		var got map[string]any
		reg := withSecretReader(testRegistry(map[string]nodes.ExecutableNode{"call": tokenNode{got: &got}}))
		exec, byID := mustExecute(t, NewExecutor(reg, env), context.Background(), itemSecretsWorkflow())

		want := []any{
			map[string]any{"n": "webhook", "name": "secret/webhook", "value": webhook},
			map[string]any{"n": "pin", "name": "secret/pin", "value": "4711"},
		}
		if encoded := mustJSON(t, exec.Result(byID["vault"])["items"]); encoded != mustJSON(t, want) {
			t.Fatalf("vault produced items %s\nwant                 %s", encoded, mustJSON(t, want))
		}
		if encoded := mustJSON(t, exec); strings.Contains(encoded, webhook) || strings.Contains(encoded, `"4711"`) {
			t.Fatalf("a secret is in the serialized run: %s", encoded)
		}
	})
}

// A run without secret-typed ports records its values as they are.
func TestExecutor_RecordsWithoutSecretPortsAreUntouched(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"value": "plain-value-123", "apiKey": "looks-secret"}},
		"echo":   echoNode{},
	})
	wf := &wftypes.Workflow{
		ID:    "wf-plain",
		Nodes: []wftypes.Node{{ID: "source", Type: "source"}, {ID: "next", Type: "echo"}},
		Edges: []wftypes.Edge{{Source: "source", Target: "next", SourceOutput: "value", TargetInput: "value"}},
	}
	_, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	// Masking by key name stays where it was: when the record is stored or broadcast.
	if byID["source"].Outputs["value"] != "plain-value-123" || byID["source"].Outputs["apiKey"] != "looks-secret" ||
		byID["next"].Inputs["value"] != "plain-value-123" {
		t.Fatalf("records = %#v / %#v", byID["source"].Outputs, byID["next"].Inputs)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	encoded, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
