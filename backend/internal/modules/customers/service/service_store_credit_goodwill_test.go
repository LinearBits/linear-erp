package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type goodwillAuthz struct {
	authztest.DenyAll
	manager bool
}

func (a goodwillAuthz) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanApproveOrders: a.manager}, nil
}

type goodwillPost struct {
	plugincaps.FinancePostPort
	requests []plugincaps.JournalEntryRequest
	refuse   bool
}

func (p *goodwillPost) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	if p.refuse {
		return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{"period closed"}}, nil
	}
	p.requests = append(p.requests, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-1"}, nil
}

func (p *goodwillPost) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func goodwillTestService(t *testing.T, manager bool, post *goodwillPost) (*DefaultService, *stubCustRepo) {
	t.Helper()
	repo := newStubCustomerRepo()
	r := pluginkit.NewServiceRegistry()
	r.Register(plugincaps.CapAuthorization, goodwillAuthz{manager: manager})
	r.Register(plugincaps.CapFinancePost, post)
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: r, EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}}), repo.custRepo)
	return svc, repo.custRepo
}

func TestIssueGoodwillStoreCredit(t *testing.T) {
	ctx := testutil.AdminContext(t)
	valid := types.IssueGoodwillStoreCreditRequest{CustomerID: "c1", Amount: 25, Reason: "late delivery", IdempotencyKey: "k1"}

	t.Run("a retry needs the idempotency key", func(t *testing.T) {
		svc, repo := goodwillTestService(t, true, &goodwillPost{})
		req := valid
		req.IdempotencyKey = ""
		if _, err := svc.IssueGoodwillStoreCredit(ctx, req); err == nil || !strings.Contains(err.Error(), "idempotency_key") {
			t.Fatalf("error = %v, want idempotency_key required", err)
		}
		if repo.storeCredit["c1"] != 0 {
			t.Fatalf("store credit issued without a key: %v", repo.storeCredit["c1"])
		}
	})

	t.Run("manager books expense against the liability", func(t *testing.T) {
		post := &goodwillPost{}
		svc, repo := goodwillTestService(t, true, post)
		repo.balances["c1"] = 300
		res, err := svc.IssueGoodwillStoreCredit(ctx, valid)
		if err != nil {
			t.Fatal(err)
		}
		if res.StoreCreditBalance != 25 || repo.storeCredit["c1"] != 25 || repo.balances["c1"] != 300 {
			t.Fatalf("store credit 25 and receivable untouched, got %+v store=%v recv=%v", res, repo.storeCredit["c1"], repo.balances["c1"])
		}
		if len(post.requests) != 1 {
			t.Fatalf("expected one journal, got %d", len(post.requests))
		}
		j := post.requests[0]
		if j.DedupeKey != "store-credit-goodwill:k1" || len(j.Lines) != 2 ||
			j.Lines[0].AccountID != acctGoodwillExpense || j.Lines[0].Debit != 25 ||
			j.Lines[1].AccountID != acctCustomerCreditLiability || j.Lines[1].Credit != 25 {
			t.Fatalf("journal mismatch: %+v", j)
		}
		tx := repo.transactions[len(repo.transactions)-1]
		if tx.TransactionType != "goodwill" || tx.ReferenceType != goodwillReferenceType || tx.Notes != "Goodwill: late delivery" {
			t.Fatalf("ledger row mismatch: %+v", tx)
		}
	})

	t.Run("same key and reason replays the credit", func(t *testing.T) {
		svc, repo := goodwillTestService(t, true, &goodwillPost{})
		first, err := svc.IssueGoodwillStoreCredit(ctx, valid)
		if err != nil {
			t.Fatal(err)
		}
		repo.stubTxByRef = repo.transactions[0]
		again, err := svc.IssueGoodwillStoreCredit(ctx, valid)
		if err != nil || again == nil || !again.Idempotent || again.TransactionID != first.TransactionID ||
			repo.storeCredit["c1"] != 25 || len(repo.transactions) != 1 {
			t.Fatalf("same goodwill retry = %+v, %v; balance=%v transactions=%d", again, err, repo.storeCredit["c1"], len(repo.transactions))
		}
	})

	t.Run("key reused with a different amount is rejected", func(t *testing.T) {
		post := &goodwillPost{}
		svc, repo := goodwillTestService(t, true, post)
		if _, err := svc.IssueGoodwillStoreCredit(ctx, valid); err != nil {
			t.Fatal(err)
		}
		repo.stubTxByRef = repo.transactions[len(repo.transactions)-1]
		changed := valid
		changed.Amount = 30
		if _, err := svc.IssueGoodwillStoreCredit(ctx, changed); !apperr.IsConflict(err) {
			t.Fatalf("expected conflict for reused key with different amount, got %v", err)
		}
		if repo.storeCredit["c1"] != 25 || len(repo.transactions) != 1 || len(post.requests) != 1 {
			t.Fatalf("reused key changed credit or journal: balance=%v transactions=%d journals=%d", repo.storeCredit["c1"], len(repo.transactions), len(post.requests))
		}
	})

	t.Run("key reused with a different reason is rejected", func(t *testing.T) {
		post := &goodwillPost{}
		svc, repo := goodwillTestService(t, true, post)
		if _, err := svc.IssueGoodwillStoreCredit(ctx, valid); err != nil {
			t.Fatal(err)
		}
		repo.stubTxByRef = repo.transactions[len(repo.transactions)-1]
		changed := valid
		changed.Reason = "damaged delivery"
		if _, err := svc.IssueGoodwillStoreCredit(ctx, changed); !apperr.IsConflict(err) {
			t.Fatalf("expected conflict for reused key with different reason, got %v", err)
		}
		if repo.storeCredit["c1"] != 25 || len(repo.transactions) != 1 || len(post.requests) != 1 {
			t.Fatalf("reused key changed credit or journal: balance=%v transactions=%d journals=%d", repo.storeCredit["c1"], len(repo.transactions), len(post.requests))
		}
	})

	cases := []struct {
		name    string
		manager bool
		refuse  bool
		req     types.IssueGoodwillStoreCreditRequest
		check   func(error) bool
	}{
		{"cashier", false, false, valid, apperr.IsForbidden},
		{"no reason", true, false, types.IssueGoodwillStoreCreditRequest{CustomerID: "c1", Amount: 25, Reason: "  "}, apperr.IsBadRequest},
		{"zero amount", true, false, types.IssueGoodwillStoreCreditRequest{CustomerID: "c1", Reason: "sorry"}, apperr.IsBadRequest},
		{"ledger refuses", true, true, valid, apperr.IsBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := goodwillTestService(t, tc.manager, &goodwillPost{refuse: tc.refuse})
			_, err := svc.IssueGoodwillStoreCredit(ctx, tc.req)
			if err == nil || !tc.check(err) {
				t.Fatalf("unexpected error %v", err)
			}
			if tc.name != "ledger refuses" && (repo.storeCredit["c1"] != 0 || len(repo.transactions) != 0) {
				t.Fatal("a refused goodwill credit issued store credit")
			}
		})
	}
}
