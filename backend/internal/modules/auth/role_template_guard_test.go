package auth

import (
	"context"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRoleTemplateRefusesGenericWrites(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{}
	svc := NewServices(
		testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)),
		userRepo,
	)
	ctx := context.Background()
	payload := map[string]any{
		"name": "Planted admin",
		"permissions": []any{
			map[string]any{"resource": "user", "action": "admin", "granted": true},
		},
	}
	if _, err := svc.RoleTemplateCRUD.Create(ctx, payload); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.RoleTemplateCRUD.Update(ctx, "tpl-1", payload); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.RoleTemplateCRUD.Delete(ctx, "tpl-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	rows, _, err := repo.List(ctx, "RoleTemplate", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("templates stored = %d, want 0", len(rows))
	}
}
