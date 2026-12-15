package repository

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublicGraphDropsNodeInputs(t *testing.T) {
	raw := `{"nodes":[{"id":"n1","name":"Call API","type":"fetch","position":{"x":1,"y":2},
		"credentialId":"cred-1","metadata":{"k":"v"},
		"inputs":[{"name":"headers","value":{"Authorization":"Bearer sk_live_secret"}},{"name":"url","value":"https://h/?token=abc"}]}],
		"edges":[{"source":"n1","target":"n2","sourceOutput":"out","targetInput":"in"}]}`
	var g map[string]any
	if err := json.Unmarshal([]byte(raw), &g); err != nil {
		t.Fatal(err)
	}
	nodes, edges := publicGraph(g)
	b, _ := json.Marshal(map[string]any{"nodes": nodes, "edges": edges})
	out := string(b)
	for _, leaked := range []string{"sk_live_secret", "token=abc", "cred-1", "inputs", "metadata"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("public graph leaks %q: %s", leaked, out)
		}
	}
	if nodes[0]["id"] != "n1" || nodes[0]["type"] != "fetch" || nodes[0]["data"].(map[string]any)["title"] != "Call API" {
		t.Fatalf("node shape lost: %v", nodes[0])
	}
	if edges[0]["sourceHandle"] != "out" || edges[0]["targetHandle"] != "in" || edges[0]["target"] != "n2" {
		t.Fatalf("edge shape lost: %v", edges[0])
	}
}
