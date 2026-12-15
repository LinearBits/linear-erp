package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCustomerTransactionGenericWriteIsRefused(t *testing.T) {
	svc := NewService(customersPushDeps(testutil.NewMockEntityRepository()))
	ctx := context.Background()
	if _, err := svc.Transactions().Create(ctx, map[string]any{"customer_id": "c1", "amount": 10}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.Transactions().Update(ctx, "t1", map[string]any{"amount": 4}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.Transactions().Delete(ctx, "t1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	if _, err := svc.Transactions().Archive(ctx, "t1"); err == nil {
		t.Fatal("a generic archive must be refused")
	}
	if _, err := svc.Transactions().Void(ctx, "t1"); err == nil {
		t.Fatal("a generic void must be refused")
	}
}
