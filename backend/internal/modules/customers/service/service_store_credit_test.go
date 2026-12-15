package service

import (
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	customerstypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func isInsufficient(err error) bool {
	var ae *apperr.AppError
	return errors.As(err, &ae) && ae.ErrorCode == apperr.ErrCodeInsufficientBalance
}

func storeCreditTestService(t *testing.T) (*DefaultService, *stubCustRepo) {
	t.Helper()
	repo := newStubCustomerRepo()
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}), repo.custRepo)
	return svc, repo.custRepo
}

func TestStoreCredit_RedeemNeverTouchesReceivable(t *testing.T) {
	ctx := testutil.AdminContext(t)
	svc, repo := storeCreditTestService(t)
	repo.balances["c1"] = 500 // debt
	repo.storeCredit["c1"] = 20

	if _, err := svc.RedeemStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 30, ReferenceType: "sale", ReferenceID: "s1"}); !isInsufficient(err) {
		t.Fatalf("redeeming more than the store credit must fail with insufficient balance, got %v", err)
	}
	res, err := svc.RedeemStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 15, ReferenceType: "sale", ReferenceID: "s2"})
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if res.BalanceBefore != 20 || res.BalanceAfter != 5 || repo.storeCredit["c1"] != 5 {
		t.Fatalf("store credit 20 - 15 = 5, got %+v (stored %v)", res, repo.storeCredit["c1"])
	}
	if repo.balances["c1"] != 500 {
		t.Fatalf("receivable changed by a store-credit redemption: %v", repo.balances["c1"])
	}
	tx := repo.transactions[len(repo.transactions)-1]
	if tx.TransactionType != StoreCreditRedemptionType || tx.Amount != -15 || tx.BalanceAfter != 5 || tx.PerformedBy == "" {
		t.Fatalf("ledger row mismatch: %+v", tx)
	}
}

func TestStoreCredit_IdempotentReplay(t *testing.T) {
	ctx := testutil.AdminContext(t)
	svc, repo := storeCreditTestService(t)
	repo.stubTxByRef = &customerstypes.CustomerTransaction{BaseModel: store.BaseModel{ID: "tx-1"}, CustomerID: "c1", TransactionType: "return", Amount: 40, BalanceAfter: 40}

	// An issue replayed under another label (return vs store_credit_issue) is the same credit.
	res, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 40, ReferenceType: "return", ReferenceID: "r1"})
	if err != nil || !res.Idempotent || res.TransactionID != "tx-1" {
		t.Fatalf("expected replay of tx-1, got %+v %v", res, err)
	}
	if repo.storeCredit["c1"] != 0 || len(repo.transactions) != 0 {
		t.Fatal("a replay must not move the balance or write a row")
	}
	if res, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 40.004, ReferenceType: "return", ReferenceID: "r1"}); err != nil || !res.Idempotent {
		t.Fatalf("same amount after currency rounding should replay, got %+v %v", res, err)
	}
	if _, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 41, ReferenceType: "return", ReferenceID: "r1"}); !apperr.IsConflict(err) {
		t.Fatalf("expected conflict for a different issue amount, got %v", err)
	}
	// A redemption can never replay an issue row.
	if _, err := svc.RedeemStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 40, ReferenceType: "return", ReferenceID: "r1"}); !apperr.IsConflict(err) {
		t.Fatalf("expected conflict for a reference used by an issue, got %v", err)
	}
	// Another customer's row under the same reference is a conflict, not a replay.
	if _, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c2", Amount: 40, ReferenceType: "return", ReferenceID: "r1"}); !apperr.IsConflict(err) {
		t.Fatalf("expected conflict for another customer's reference, got %v", err)
	}
	repo.stubTxByRef.Amount = -40
	if _, err := svc.RedeemStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 41, ReferenceType: "return", ReferenceID: "r1"}); !apperr.IsConflict(err) {
		t.Fatalf("expected conflict for a different redemption amount, got %v", err)
	}
}

func TestStoreCredit_ExplicitLedgerTypeCannotReplayAnotherOperation(t *testing.T) {
	ctx := testutil.AdminContext(t)
	svc, repo := storeCreditTestService(t)
	repo.stubTxByRef = &customerstypes.CustomerTransaction{
		BaseModel: store.BaseModel{ID: "tx-1"}, CustomerID: "c1",
		TransactionType: "deposit", Amount: 25, BalanceAfter: 25,
	}
	if _, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{
		CustomerID: "c1", Amount: 25, ReferenceType: "payment", ReferenceID: "p1", TransactionType: "goodwill",
	}); !apperr.IsConflict(err) {
		t.Fatalf("expected conflict for reused key with different ledger type, got %v", err)
	}
	if repo.storeCredit["c1"] != 0 || len(repo.transactions) != 0 {
		t.Fatalf("conflicting replay changed credit: balance=%v transactions=%d", repo.storeCredit["c1"], len(repo.transactions))
	}
}

func TestStoreCreditSaleReferenceCoexistsWithAccountCharge(t *testing.T) {
	ctx := testutil.AdminContext(t)
	svc, repo := storeCreditTestService(t)
	repo.storeCredit["c1"] = 20
	repo.transactionsByRef = map[string]*customerstypes.CustomerTransaction{
		"sale:s1": {
			BaseModel: store.BaseModel{ID: "charge-1"}, CustomerID: "c1",
			TransactionType: "charge", Amount: 10, BalanceAfter: 10,
		},
	}
	res, err := svc.RedeemStoreCredit(ctx, plugincaps.StoreCreditRequest{
		CustomerID: "c1", Amount: 15, ReferenceType: plugincaps.StoreCreditSaleReferenceType, ReferenceID: "s1",
	})
	if err != nil || res.Idempotent || repo.storeCredit["c1"] != 5 || len(repo.transactions) != 1 ||
		repo.transactions[0].ReferenceType != plugincaps.StoreCreditSaleReferenceType {
		t.Fatalf("mixed sale redemption result=%+v err=%v balance=%v transactions=%+v", res, err, repo.storeCredit["c1"], repo.transactions)
	}
}

func TestStoreCreditRequiresCompleteReference(t *testing.T) {
	ctx := testutil.AdminContext(t)
	for _, tc := range []struct {
		name, refType, refID string
		redeem               bool
	}{
		{name: "issue without reference"},
		{name: "issue without reference ID", refType: "return"},
		{name: "issue without reference type", refID: "r1"},
		{name: "redeem without reference", redeem: true},
		{name: "redeem without reference ID", refType: "sale", redeem: true},
		{name: "redeem without reference type", refID: "s1", redeem: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := storeCreditTestService(t)
			repo.storeCredit["c1"] = 20
			req := plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 5, ReferenceType: tc.refType, ReferenceID: tc.refID}
			var err error
			if tc.redeem {
				_, err = svc.RedeemStoreCredit(ctx, req)
			} else {
				_, err = svc.IssueStoreCredit(ctx, req)
			}
			if !apperr.IsBadRequest(err) || repo.storeCredit["c1"] != 20 || len(repo.transactions) != 0 {
				t.Fatalf("partial reference changed credit: err=%v balance=%v transactions=%d", err, repo.storeCredit["c1"], len(repo.transactions))
			}
		})
	}
}

// Store credit moves in cents, like the customer_credit_liability journal.
func TestStoreCredit_RoundsToCents(t *testing.T) {
	ctx := testutil.AdminContext(t)
	svc, repo := storeCreditTestService(t)
	res, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 10.005, ReferenceType: "return", ReferenceID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.BalanceAfter != 10.01 || repo.storeCredit["c1"] != 10.01 {
		t.Fatalf("issued %+v (stored %v), want 10.01", res, repo.storeCredit["c1"])
	}
	if _, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{CustomerID: "c1", Amount: 0.004, ReferenceType: "return", ReferenceID: "r2"}); err == nil {
		t.Fatal("an amount that rounds to zero was accepted")
	}
}

func TestStoreCreditRejectsLedgerRangeOverflow(t *testing.T) {
	ctx := testutil.AdminContext(t)
	svc, repo := storeCreditTestService(t)
	if _, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{
		CustomerID: "c1", Amount: 10000000000, ReferenceType: "return", ReferenceID: "r1",
	}); !apperr.IsBadRequest(err) || len(repo.transactions) != 0 {
		t.Fatalf("oversized amount err=%v transactions=%d", err, len(repo.transactions))
	}
	repo.storeCredit["c1"] = 9999999999.99
	if _, err := svc.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{
		CustomerID: "c1", Amount: 0.01, ReferenceType: "return", ReferenceID: "r2",
	}); !apperr.IsBadRequest(err) || len(repo.transactions) != 0 {
		t.Fatalf("oversized resulting balance err=%v transactions=%d", err, len(repo.transactions))
	}
}
