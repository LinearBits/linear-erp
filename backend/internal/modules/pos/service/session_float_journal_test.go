package service

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The opening float is journaled against the cash the drawer was left with at
// the last close, so the ledger's drawer follows the physical drawer.
func TestOpenSession_JournalsTheFloat(t *testing.T) {
	cases := []struct {
		name         string
		leftInDrawer any
		opening      float64
		debit        string
		credit       string
		amount       float64
	}{
		{name: "empty drawer takes the float from the safe", leftInDrawer: 0, opening: 100, debit: cashAcctDrawer, credit: cashAcctSafe, amount: 100},
		{name: "numeric string balance takes the remaining float", leftInDrawer: "50.00", opening: 100, debit: cashAcctDrawer, credit: cashAcctSafe, amount: 50},
		{name: "cash above the float goes back to the safe", leftInDrawer: 150, opening: 100, debit: cashAcctSafe, credit: cashAcctDrawer, amount: 50},
		{name: "a drawer kept at the float moves nothing", leftInDrawer: 100, opening: 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedCashierEmployee(repo, "emp-u1", "u1")
			repo.Seed("Register", map[string]any{
				"id": "reg-f", "tenant_id": "t1", "company_id": "c1", "status": "closed", "current_balance": tc.leftInDrawer,
			})
			svc := newPOSTestService(repo).(*DefaultService)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
			ledger := recordedJournals(t, svc)

			out, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-f", CashierID: "emp-u1", OpeningBalance: tc.opening})
			if err != nil {
				t.Fatalf("OpenSession: %v", err)
			}
			if tc.amount == 0 {
				if len(ledger.entries) != 0 {
					t.Fatalf("journals = %+v, want none", ledger.entries)
				}
				return
			}
			if len(ledger.entries) != 1 {
				t.Fatalf("journals = %+v, want 1", ledger.entries)
			}
			e := ledger.entries[0]
			if e.DedupeKey != "session_float:"+out.Session.ID || e.Lines[0].AccountID != tc.debit || e.Lines[1].AccountID != tc.credit ||
				e.Lines[0].Debit != tc.amount || e.Lines[1].Credit != tc.amount {
				t.Fatalf("journal = %+v, want Dr %s Cr %s %v", e, tc.debit, tc.credit, tc.amount)
			}
		})
	}
}

func TestPostCashJournalRejectsInvalidAmounts(t *testing.T) {
	svc := newPOSTestService(testutil.NewMockEntityRepository()).(*DefaultService)
	ledger := recordedJournals(t, svc)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, amount := range []float64{math.NaN(), math.Inf(1), -1, -0.00001, 1e10} {
		err := svc.postCashJournal(ctx, "c1", cashJournal{
			key: "invalid-cash", source: "pos_session_float", referenceID: "sess-1",
			debit: cashAcctDrawer, credit: cashAcctSafe, amount: amount, at: time.Now(),
		})
		if !apperr.IsBadRequest(err) {
			t.Errorf("cash journal amount %v returned %v, want validation error", amount, err)
		}
	}
	if len(ledger.entries) != 0 {
		t.Fatalf("invalid amounts posted %d journals", len(ledger.entries))
	}
}

func TestOpenSessionRejectsUnrepresentableOpeningBalance(t *testing.T) {
	for _, opening := range []float64{0.00001, 1e10} {
		repo := testutil.NewMockEntityRepository()
		seedCashierEmployee(repo, "emp-u1", "u1")
		repo.Seed("Register", map[string]any{"id": "reg-f", "tenant_id": "t1", "company_id": "c1", "status": "closed", "current_balance": 0.0})
		svc := newPOSTestService(repo).(*DefaultService)
		ledger := recordedJournals(t, svc)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
		_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-f", CashierID: "emp-u1", OpeningBalance: opening})
		if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "opening_balance") {
			t.Errorf("opening_balance %v returned %v, want range validation", opening, err)
		}
		if len(ledger.entries) != 0 {
			t.Errorf("opening_balance %v posted %d journals", opening, len(ledger.entries))
		}
		sessions, _, listErr := repo.List(ctx, "CashierSession", map[string]any{"register_id": "reg-f"}, 10, 0)
		if listErr != nil {
			t.Fatal(listErr)
		}
		register, getErr := repo.Get(ctx, "Register", "reg-f")
		if getErr != nil {
			t.Fatal(getErr)
		}
		if len(sessions) != 0 || register["status"] != "closed" {
			t.Errorf("opening_balance %v changed register or created a session", opening)
		}
	}
}

func TestOpenSessionRejectsInvalidStoredRegisterBalance(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{"id": "reg-f", "tenant_id": "t1", "company_id": "c1", "status": "closed", "current_balance": math.NaN()})
	svc := newPOSTestService(repo).(*DefaultService)
	ledger := recordedJournals(t, svc)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-f", CashierID: "emp-u1", OpeningBalance: 100})
	if !apperr.IsConflict(err) {
		t.Fatalf("invalid stored register balance returned %v, want conflict", err)
	}
	if len(ledger.entries) != 0 {
		t.Fatalf("invalid stored balance posted %d journals", len(ledger.entries))
	}
}
