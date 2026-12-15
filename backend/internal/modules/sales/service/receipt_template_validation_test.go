package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestNormalizeReceiptTemplateCreate(t *testing.T) {
	ctx := context.Background()
	blank := map[string]any{"name": " Till ", "template_type": "Thermal", "paper_size": "80", "font_size": "Medium", "status": "active"}
	if err := NormalizeReceiptTemplateCreate(ctx, blank); err != nil {
		t.Fatal(err)
	}
	if blank["name"] != "Till" || blank["template_type"] != nil || blank["font_size"] != "medium" || blank["is_active"] != true {
		t.Fatalf("blank create = %#v", blank)
	}
	if _, ok := blank["status"]; ok {
		t.Fatal("status must be dropped; a template uses is_active")
	}
	def := map[string]any{"name": "Main", "is_default": true, "is_active": false}
	if err := NormalizeReceiptTemplateCreate(ctx, def); err != nil {
		t.Fatal(err)
	}
	if def["is_default"] != true || def["is_active"] != true {
		t.Fatalf("default must stay active: %#v", def)
	}
	off := map[string]any{"name": "Old", "is_active": false}
	if err := NormalizeReceiptTemplateCreate(ctx, off); err != nil {
		t.Fatal(err)
	}
	if off["is_active"] != false || off["is_default"] != false {
		t.Fatalf("inactive template cannot stay the default: %#v", off)
	}
	if err := NormalizeReceiptTemplateCreate(ctx, map[string]any{"name": "Bad", "paper_size": "100"}); err == nil {
		t.Fatal("expected an unknown paper size to be rejected")
	}
	if err := NormalizeReceiptTemplateCreate(ctx, map[string]any{"name": " "}); err == nil {
		t.Fatal("expected a missing name to be rejected")
	}
}

func TestClearOtherDefaultReceiptTemplates(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("ReceiptTemplate",
		map[string]any{"id": "old", "tenant_id": "t1", "company_id": "c1", "is_default": true},
		map[string]any{"id": "other-co", "tenant_id": "t1", "company_id": "c2", "is_default": true},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := clearOtherDefaultReceiptTemplates(ctx, crud.NewCRUDPort(repo), "new"); err != nil {
		t.Fatal(err)
	}
	old, _ := repo.Get(ctx, "ReceiptTemplate", "old")
	if old["is_default"] != false {
		t.Fatalf("previous default = %#v", old["is_default"])
	}
	other, _ := repo.Get(ctx, "ReceiptTemplate", "other-co")
	if other["is_default"] != true {
		t.Fatalf("another company's default changed: %#v", other["is_default"])
	}
}
