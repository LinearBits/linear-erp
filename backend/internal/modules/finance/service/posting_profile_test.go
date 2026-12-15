package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A symbol maps only to an active account of its type; an account the
// profile uses cannot be deactivated or deleted; an unmapped symbol names the
// account to set.
func TestPostingProfile(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{"id": "till", "tenant_id": "t1", "company_id": "c1", "account_code": "1000", "account_name": "Till", "account_type": "asset", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "rent", "tenant_id": "t1", "company_id": "c1", "account_code": "6100", "account_name": "Rent", "account_type": "expense", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "old", "tenant_id": "t1", "company_id": "c1", "account_code": "1001", "account_name": "Old", "account_type": "asset", "is_active": false})
	finance := &stubFinanceRepo{}
	svc, ctx := newHookTestService(t, mock, finance)

	if _, err := svc.PostingAccount(ctx, "t1", "c1", "cash"); err == nil {
		t.Fatal("an unmapped symbol must refuse the posting")
	}
	for name, req := range map[string]types.SetPostingAccountRequest{
		"unknown symbol":  {Symbol: "petty", AccountID: "till"},
		"wrong type":      {Symbol: "cash", AccountID: "rent"},
		"inactive":        {Symbol: "cash", AccountID: "old"},
		"missing account": {Symbol: "cash", AccountID: "nope"},
	} {
		if _, err := svc.SetPostingAccount(ctx, req); err == nil {
			t.Errorf("%s: set", name)
		}
	}
	if _, err := svc.SetPostingAccount(ctx, types.SetPostingAccountRequest{Symbol: "cash", AccountID: "till"}); err != nil {
		t.Fatal(err)
	}
	if id, err := svc.PostingAccount(ctx, "t1", "c1", "cash"); err != nil || id != "till" {
		t.Fatalf("cash = %q %v", id, err)
	}
	if _, err := svc.Accounts().Update(ctx, "till", map[string]any{"is_active": false}); err == nil {
		t.Fatal("the cash posting account must not be deactivated")
	}
	if err := svc.Accounts().Delete(ctx, "till"); err == nil {
		t.Fatal("the cash posting account must not be deleted")
	}
	if _, err := svc.Accounts().Update(ctx, "rent", map[string]any{"is_active": false}); err != nil {
		t.Fatalf("an account outside the profile deactivates: %v", err)
	}
}
