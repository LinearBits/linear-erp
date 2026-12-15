package http

import (
	"encoding/json"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

func TestHasExplicitPolicy(t *testing.T) {
	tests := []struct {
		name string
		p    functions.Permission
		want bool
	}{
		{"zero value", functions.Permission{}, false},
		{"allow all", functions.Permission{AllowAll: true}, true},
		{"resource set", functions.Permission{Resource: "sales", Action: "view"}, true},
		{"whitespace resource", functions.Permission{Resource: "  "}, false},
	}
	for _, tc := range tests {
		if got := hasExplicitPolicy(tc.p); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestMissingFunctionRPCPolicies(t *testing.T) {
	reg := functions.NewRegistry()
	reg.Register("fn_ok", nil, functions.WithPermission("sales", platformauth.ActionView))
	reg.Register("fn_missing", nil)

	missing := MissingFunctionRPCPolicies(reg)
	if len(missing) != 1 || missing[0] != "fn_missing" {
		t.Fatalf("missing=%v", missing)
	}
}

func TestWsStringField(t *testing.T) {
	if wsStringField("  hello ") != "hello" {
		t.Fatal()
	}
	if wsStringField(json.Number("42")) != "42" {
		t.Fatal()
	}
	if wsStringField(99) != "" {
		t.Fatal()
	}
}

func TestWsMessageDataMap(t *testing.T) {
	if wsMessageDataMap(WSMessage{}) != nil {
		t.Fatal("nil data")
	}
	m := wsMessageDataMap(WSMessage{Data: map[string]any{"tenant_id": "t1"}})
	if m["tenant_id"] != "t1" {
		t.Fatalf("got %#v", m)
	}
	structData := struct {
		Topic string `json:"topic"`
	}{Topic: "tenant:t1:events"}
	converted := wsMessageDataMap(WSMessage{Data: structData})
	if converted["topic"] != "tenant:t1:events" {
		t.Fatalf("got %#v", converted)
	}
}
