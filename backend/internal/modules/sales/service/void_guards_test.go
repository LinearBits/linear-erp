package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// roleAuth grants the caller and approvers exactly the permissions listed.
type roleAuth struct {
	stubAuthPort
	callerLimits plugincaps.RoleLimits
	callerErr    error
	grants       map[string]bool // "user|Resource|action"
}

func (a roleAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return a.callerLimits, a.callerErr
}

func (a roleAuth) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: a.grants[req.UserID+"|"+req.Resource+"|"+req.Action]}
}

func newVoidAuthService(t *testing.T, repo *testutil.MockEntityRepository, auth roleAuth) *DefaultService {
	t.Helper()
	r := pluginkit.NewServiceRegistry()
	crudPort := crud.NewCRUDPort(repo)
	registerTestLookupPortsWithAuth(r, crudPort, auth)
	return newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: r, TxMgr: &stubTxManager{}}), newMockSaleStore(repo)).(*DefaultService)
}

func TestVoidSale_Authority(t *testing.T) {
	supervisor := map[string]bool{"sup|Sale|void": true, "sup|pos|approve": true}
	cases := []struct {
		name       string
		auth       roleAuth
		approver   string
		wantStatus int // 0 = success
		wantReason string
	}{
		{name: "manager voids alone", auth: roleAuth{callerLimits: plugincaps.RoleLimits{CanVoidSale: true}}},
		{name: "cashier without approval is asked for one", auth: roleAuth{callerErr: apperr.Forbidden("no")}, wantStatus: 403, wantReason: "approval_required"},
		{name: "cashier with a supervisor approval", auth: roleAuth{callerErr: apperr.Forbidden("no"), grants: supervisor}, approver: "sup"},
		{name: "approver with sale:void but no pos:approve", auth: roleAuth{callerErr: apperr.Forbidden("no"), grants: map[string]bool{"sup|Sale|void": true}}, approver: "sup", wantStatus: 403},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedVoidableSale(repo, nil)
			seedSaleTenders(repo, "s1", "cash", 100, nil)
			svc := newVoidAuthService(t, repo, tc.auth)
			req := types.VoidSaleRequest{SaleID: "s1"}
			if tc.approver != "" {
				req.ApprovalToken = mintVoidTokenFor(t, tc.approver, "s1")
			}
			_, err := svc.VoidSale(voidCtx(), req)
			if tc.wantStatus == 0 {
				if err != nil {
					t.Fatalf("void: %v", err)
				}
				return
			}
			if got := apperr.HTTPStatus(err); got != tc.wantStatus {
				t.Fatalf("status = %d (%v), want %d", got, err, tc.wantStatus)
			}
			if tc.wantReason != "" {
				var ae *apperr.AppError
				details, _ := func() (map[string]any, bool) {
					if !errors.As(err, &ae) {
						return nil, false
					}
					d, ok := ae.Details.(map[string]any)
					return d, ok
				}()
				if details["reason"] != tc.wantReason {
					t.Fatalf("details = %v, want reason %s", err, tc.wantReason)
				}
			}
			sale, _ := repo.Get(voidCtx(), "Sale", "s1")
			if sale["status"] != "completed" {
				t.Fatalf("refused void changed the sale: %v", sale["status"])
			}
		})
	}
}

func TestVoidSale_RefusesPartlySettledAccountSale(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedVoidableSale(repo, nil)
	seedSaleTenders(repo, "s1", "account_credit", 100, nil)
	repo.Seed("CustomerTransaction", map[string]any{
		"id": "ct1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"transaction_type": "charge", "amount": 100.0,
	})
	repo.Seed("Invoice", map[string]any{
		"id": "inv1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "partially_paid", "total": 100.0, "amount_paid": 30.0, "balance_due": 70.0,
	})
	svc := newVoidTestService(t, repo)
	if _, err := svc.VoidSale(voidCtx(), types.VoidSaleRequest{SaleID: "s1"}); !apperr.IsConflict(err) {
		t.Fatalf("void of a partly settled account sale: err = %v, want conflict", err)
	}
}

func TestVoidSale_UsesThreeDecimalSaleCurrency(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedVoidableSale(repo, map[string]any{"currency": "KWD", "total": 0.002})
	seedSaleTenders(repo, "s1", "account_credit", 0.002, nil)
	repo.Seed("CustomerTransaction", map[string]any{
		"id": "ct1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"transaction_type": "charge", "amount": 0.002,
	})
	repo.Seed("Invoice", map[string]any{
		"id": "inv1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "partially_paid", "total": 0.002, "amount_paid": 0.001, "balance_due": 0.001,
	})
	crudPort := crud.NewCRUDPort(repo)
	r := pluginkit.NewServiceRegistry()
	registerTestLookupPorts(r, crudPort)
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: r, TxMgr: &stubTxManager{}}), newMockSaleStore(repo)).(*DefaultService)
	_, err := svc.VoidSale(voidCtx(), types.VoidSaleRequest{SaleID: "s1"})
	if !apperr.IsConflict(err) || !strings.Contains(err.Error(), "already paid part") {
		t.Fatalf("expected settled invoice conflict for 0.001 KWD payment, got %v", err)
	}
}

func TestVoidSale_PreservesInvoiceNotes(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedVoidableSale(repo, nil)
	seedSaleTenders(repo, "s1", "cash", 100, nil)
	repo.Seed("Invoice", map[string]any{
		"id": "inv1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "open", "total": 100.0, "balance_due": 100.0, "notes": "Keep this note",
	})
	crudPort := crud.NewCRUDPort(repo)
	r := pluginkit.NewServiceRegistry()
	registerTestLookupPorts(r, crudPort)
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: r, TxMgr: &stubTxManager{}}), newMockSaleStore(repo)).(*DefaultService)
	if _, err := svc.VoidSale(voidCtx(), types.VoidSaleRequest{SaleID: "s1", Reason: "duplicate"}); err != nil {
		t.Fatal(err)
	}
	invoice, err := repo.Get(voidCtx(), "Invoice", "inv1")
	if err != nil {
		t.Fatal(err)
	}
	if got := invoice["notes"]; got != "Keep this note\nVoided with sale: duplicate" {
		t.Fatalf("invoice notes = %q", got)
	}
}

func TestVoidSale_ReleasesExchangeCredit(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedVoidableSale(repo, map[string]any{"raw_payload": map[string]any{"payment_details": map[string]any{"exchange_return_id": "r1"}}})
	seedSaleTenders(repo, "s1", "exchange_credit", 100, nil)
	repo.Seed("Return", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"raw_payload": map[string]any{
			"exchange_credit_used": 130.0,
			"exchange_claims": []any{
				map[string]any{"sale_id": "s0", "amount": 30.0},
				map[string]any{"sale_id": "s1", "amount": 100.0},
			},
		},
	})
	svc := newVoidTestService(t, repo)
	if _, err := svc.VoidSale(voidCtx(), types.VoidSaleRequest{SaleID: "s1"}); err != nil {
		t.Fatal(err)
	}
	ret, _ := repo.Get(voidCtx(), "Return", "r1")
	raw := asObject(ret["raw_payload"])
	if claims := exchangeClaims(raw); len(claims) != 1 || claims[0].SaleID != "s0" || conv.ToFloat64(raw["exchange_credit_used"]) != 30 {
		t.Fatalf("after the void the return should keep only the other sale's claim: %v", raw)
	}
}

func mintVoidTokenFor(t *testing.T, approverID, saleID string) string {
	t.Helper()
	mintVoidApprovalToken(t, approverID) // installs the signing secret
	tok, err := approval.Issue(approverID, "t1", "c1", approval.Binding{Action: approval.ActionVoidSale, ResourceID: saleID}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
