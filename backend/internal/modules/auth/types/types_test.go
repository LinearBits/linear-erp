package types

import (
	"encoding/json"
	"testing"
)

func TestLoginRequest_JSON(t *testing.T) {
	b, err := json.Marshal(LoginRequest{Email: "a@b.com", Password: "p", TenantWorkspace: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	var out LoginRequest
	if err := json.Unmarshal(b, &out); err != nil || out.Email != "a@b.com" || out.TenantWorkspace != "acme" {
		t.Fatal(err, out)
	}
}

func TestUpdateCurrentUserRequest_JSON(t *testing.T) {
	in := UpdateCurrentUserRequest{
		FullName:     "d",
		PageVisits:   json.RawMessage(`{"home":3}`),
		TableColumns: json.RawMessage(`{"t":["a"]}`),
		PosConfig:    json.RawMessage(`{"products_per_page":30}`),
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out UpdateCurrentUserRequest
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.FullName != "d" ||
		string(out.PageVisits) != `{"home":3}` ||
		string(out.TableColumns) != `{"t":["a"]}` ||
		string(out.PosConfig) != `{"products_per_page":30}` {
		t.Fatalf("round-trip mismatch: %+v", out)
	}
}
