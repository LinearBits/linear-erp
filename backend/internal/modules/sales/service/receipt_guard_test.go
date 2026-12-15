package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenericReceiptWritesAreGuarded(t *testing.T) {
	if err := rejectSaleReceiptCreate(context.Background(), map[string]any{"receipt_number": "RCT-1"}); err == nil {
		t.Fatal("create must be refused")
	}
	if err := rejectSaleReceiptUpdate(context.Background(), "rc1", map[string]any{"reprint_count": 9}); err == nil {
		t.Fatal("update must be refused")
	}
	if err := rejectSaleReceiptDelete(context.Background(), "rc1"); err == nil {
		t.Fatal("delete must be refused")
	}

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Receipt", map[string]any{
		"id": "rc1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"receipt_number": "RCT-1", "reprint_count": 1, "archived": false,
	})
	svc := newVoidTestService(t, repo).SaleReceipts()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if _, err := svc.Create(ctx, map[string]any{"sale_id": "s1", "receipt_number": "RCT-2"}); err == nil {
		t.Fatal("generic create of a receipt must be refused")
	}
	if _, err := svc.Update(ctx, "rc1", map[string]any{"reprint_count": 9}); err == nil {
		t.Fatal("generic update of a receipt must be refused")
	}
	if err := svc.Delete(ctx, "rc1"); err == nil {
		t.Fatal("generic delete of a receipt must be refused")
	}
	if _, err := svc.Archive(ctx, "rc1"); err == nil {
		t.Fatal("generic archive of a receipt must be refused")
	}
	if _, err := svc.Void(ctx, "rc1"); err == nil {
		t.Fatal("generic void of a receipt must be refused")
	}
	row, _ := repo.Get(ctx, "Receipt", "rc1")
	if row["reprint_count"] != 1 || row["archived"] != false {
		t.Fatalf("receipt changed to %#v", row)
	}
}
