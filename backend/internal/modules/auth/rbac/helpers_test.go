package rbac

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestRequireAssignmentID(t *testing.T) {
	id, err := requireAssignmentID("  role-1  ")
	if err != nil || id != "role-1" {
		t.Fatalf("id = %q %v", id, err)
	}
	if _, err := requireAssignmentID(" "); err == nil {
		t.Fatal("expected missing assignment id")
	}
}

func TestIsRoleUniqueViolationRecognizesRepositoryConflict(t *testing.T) {
	if !pgerr.IsUniqueConflict(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("raw PostgreSQL unique violation was not recognized")
	}
	if !pgerr.IsUniqueConflict(apperr.Conflict("active role already exists")) {
		t.Fatal("repository conflict was not recognized")
	}
	if pgerr.IsUniqueConflict(errors.New("unrelated failure")) {
		t.Fatal("unrelated error was treated as a unique violation")
	}
}

func TestSecurityActionToPermission(t *testing.T) {
	res, act := securityActionToPermission("void_sale")
	if res != "sale" || act != platformauth.ActionVoid {
		t.Fatalf("got %s %v", res, act)
	}
	res, act = securityActionToPermission("unknown_action")
	if res != "_unknown" || act != platformauth.ActionAdmin {
		t.Fatalf("got %s %v", res, act)
	}
}

func TestNormalizeRoleType(t *testing.T) {
	if normalizeRoleType("") != "read_only" {
		t.Fatal("empty should default to read_only")
	}
	if normalizeRoleType(" Manager ") != "manager" {
		t.Fatal("should lowercase and trim")
	}
}

func TestCanManageRoles(t *testing.T) {
	for _, role := range []string{"tenant_admin", "owner", "admin"} {
		if !canManageRoles(role) {
			t.Fatalf("%s should manage roles", role)
		}
	}
	if canManageRoles("cashier") {
		t.Fatal("cashier should not manage roles")
	}
	if !canManageRoles("platform_admin") {
		t.Fatal("platform_admin should manage roles")
	}
}
