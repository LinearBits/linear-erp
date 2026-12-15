package types

import (
	"encoding/json"
	"testing"
	"time"
)

func TestUser_JSONRoundTrip(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	u := User{
		ID: "u1", TenantID: "t1", Email: "e@x.com", FullName: "N",
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	b, err := json.Marshal(&u)
	if err != nil {
		t.Fatal(err)
	}
	var out User
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.Email != u.Email {
		t.Fatalf("email: %q", out.Email)
	}
}
