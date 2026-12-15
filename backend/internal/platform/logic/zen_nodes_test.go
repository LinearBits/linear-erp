package logic

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func jdmWithMiddle(middle string) string {
	return `{"nodes":[{"id":"in","type":"inputNode","name":"in"},` + middle +
		`,{"id":"out","type":"outputNode","name":"out"}],"edges":[` +
		`{"id":"e1","sourceId":"in","targetId":"mid","type":"edge"},` +
		`{"id":"e2","sourceId":"mid","targetId":"out","type":"edge"}]}`
}

func TestZen_FunctionNodeCannotReachTheNetwork(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	source := "import http from 'http';\nexport const handler = async () => { const r = await http.get('" +
		srv.URL + "'); return {status: r.status}; };"
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(source)
	docs := map[string]string{
		"function node":          jdmWithMiddle(`{"id":"mid","type":"functionNode","name":"f","content":{"source":"` + escaped + `"}}`),
		"escaped type":           jdmWithMiddle(`{"id":"mid","type":"functionNode","name":"f","content":{"source":"` + escaped + `"}}`),
		"case-variant decoy key": jdmWithMiddle(`{"id":"mid","Type":"decisionTableNode","type":"functionNode","name":"f","content":{"source":"` + escaped + `"}}`),
		"custom node":            jdmWithMiddle(`{"id":"mid","type":"customNode","name":"c","content":{}}`),
	}
	for name, doc := range docs {
		if err := NewZen().ValidateJDM([]byte(doc)); !errors.Is(err, ErrJDMNodeNotAllowed) {
			t.Errorf("%s: ValidateJDM err = %v, want ErrJDMNodeNotAllowed", name, err)
		}
		if _, err := NewZen().Evaluate([]byte(doc), map[string]any{}); !errors.Is(err, ErrJDMNodeNotAllowed) {
			t.Errorf("%s: Evaluate err = %v, want ErrJDMNodeNotAllowed", name, err)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("decision documents reached the test server %d times", n)
	}
}

func TestZen_ExpressionNodeStillRuns(t *testing.T) {
	doc := jdmWithMiddle(`{"id":"mid","type":"expressionNode","name":"x","content":{"expressions":[{"id":"1","key":"double","value":"a * 2"}]}}`)
	if err := NewZen().ValidateJDM([]byte(doc)); err != nil {
		t.Fatalf("ValidateJDM: %v", err)
	}
	out, err := NewZen().Evaluate([]byte(doc), map[string]any{"a": 2})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got, _ := out["double"].(float64); got != 4 {
		t.Fatalf("double = %v, want 4", out["double"])
	}
}
