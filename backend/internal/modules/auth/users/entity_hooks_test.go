package users

import (
	"context"
	"testing"
)

func TestNormalizeUserCreate_requiresTenantAndEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	if err := NormalizeUserCreate(ctx, nil); err == nil {
		t.Fatal("expected error for nil data")
	}
	if err := NormalizeUserCreate(ctx, map[string]any{"email": "a@b.com"}); err == nil {
		t.Fatal("expected error when tenant_id missing")
	}
	if err := NormalizeUserCreate(ctx, map[string]any{"tenant_id": "t1"}); err == nil {
		t.Fatal("expected error when email missing")
	}

	data := map[string]any{"tenantId": " t1 ", "email": "  A@B.Com "}
	if err := NormalizeUserCreate(ctx, data); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data["tenant_id"] != "t1" {
		t.Fatalf("tenant_id=%v", data["tenant_id"])
	}
	if data["email"] != "a@b.com" {
		t.Fatalf("email=%v", data["email"])
	}
}

func TestNormalizeUserUpdate_rejectsEmptyTenant(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	if err := NormalizeUserUpdate(ctx, map[string]any{"tenant_id": "  "}); err == nil {
		t.Fatal("expected error for empty tenant_id")
	}
	data := map[string]any{"tenant_id": " t2 ", "email": " X@Y.Z "}
	if err := NormalizeUserUpdate(ctx, data); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data["tenant_id"] != "t2" || data["email"] != "x@y.z" {
		t.Fatalf("got %#v", data)
	}
}
