package mfa

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

func TestStatus_Enrolled(t *testing.T) {
	svc := newTestService(newTestRepo(&types.User{
		ID: "u1",
		SecuritySettings: mustJSON(map[string]any{
			"two_factor_enabled": true,
			"totp_secret":        sealTestSecret("u1", "SECRET123"),
		}),
	}))
	out, err := svc.Status(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || !out.Enrolled {
		t.Fatalf("out=%+v", out)
	}
}

func TestStatus_NotEnrolled(t *testing.T) {
	svc := newTestService(newTestRepo(&types.User{ID: "u2", SecuritySettings: json.RawMessage(`{}`)}))
	out, err := svc.Status(context.Background(), "u2")
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Enrolled {
		t.Fatalf("out=%+v", out)
	}
}
