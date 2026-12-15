package authcore

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

func TestPermissionRevisionBaseFromClaims(t *testing.T) {
	t.Run("prefers PermissionsHash", func(t *testing.T) {
		got := PermissionRevisionBaseFromClaims(&claims.Claims{
			PermissionsHash: "690a6e89",
			Role:            "tenant_admin",
			RoleID:          "r1",
			BaseRoleType:    "tenant_admin",
		})
		if got != "690a6e89" {
			t.Fatalf("got %q want %q", got, "690a6e89")
		}
	})

	t.Run("empty claims", func(t *testing.T) {
		got := PermissionRevisionBaseFromClaims(&claims.Claims{})
		if got != "" {
			t.Fatalf("got %q want empty", got)
		}
	})
}
