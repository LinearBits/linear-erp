package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestNormalizeServerlessFunction_ComputesAndProtectsContentHash(t *testing.T) {
	ctx := context.Background()

	create := map[string]any{
		"name":         "fn-one",
		"script_body":  "return 1;",
		"content_hash": "spoofed-hash",
	}
	if err := NormalizeServerlessFunctionCreate(ctx, create); err != nil {
		t.Fatalf("create: %v", err)
	}
	wantCreateHash := scriptHash("return 1;")
	if create["content_hash"] != wantCreateHash {
		t.Fatalf("create content_hash = %v, want %s", create["content_hash"], wantCreateHash)
	}

	updateMetaOnly := map[string]any{
		"description":  "updated",
		"content_hash": "spoofed-hash",
	}
	if err := NormalizeServerlessFunctionUpdate(ctx, updateMetaOnly); err != nil {
		t.Fatalf("update meta: %v", err)
	}
	if _, has := updateMetaOnly["content_hash"]; has {
		t.Fatalf("spoofed content_hash survived metadata-only update: %v", updateMetaOnly["content_hash"])
	}

	updateScript := map[string]any{
		"script_body":  "return 2;",
		"content_hash": "spoofed-hash",
	}
	if err := NormalizeServerlessFunctionUpdate(ctx, updateScript); err != nil {
		t.Fatalf("update script: %v", err)
	}
	wantUpdateHash := scriptHash("return 2;")
	if updateScript["content_hash"] != wantUpdateHash {
		t.Fatalf("update content_hash = %v, want %s", updateScript["content_hash"], wantUpdateHash)
	}
}

func TestNormalizeServerlessFunctionCreate_NormalizesStringActiveBool(t *testing.T) {
	unapproved := map[string]any{
		"name":        "fn-staff",
		"script_body": "return 1;",
		"active":      "true",
	}
	if err := NormalizeServerlessFunctionCreate(context.Background(), unapproved); err != nil {
		t.Fatalf("unapproved create: %v", err)
	}
	if got, ok := unapproved["active"].(bool); !ok || got {
		t.Fatalf("unapproved active = %#v (%T), want bool(false)", unapproved["active"], unapproved["active"])
	}

	approverCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "u-admin", Role: "tenant_admin",
	})
	approved := map[string]any{
		"name":        "fn-admin",
		"script_body": "return 1;",
		"active":      "true",
	}
	if err := NormalizeServerlessFunctionCreate(approverCtx, approved); err != nil {
		t.Fatalf("approver create: %v", err)
	}
	if got, ok := approved["active"].(bool); !ok || !got {
		t.Fatalf("approver string active = %#v (%T), want bool(true)", approved["active"], approved["active"])
	}
}
