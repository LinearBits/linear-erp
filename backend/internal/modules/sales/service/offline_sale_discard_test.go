package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type voidApproverAuth struct{ returnCashierAuth }

func (voidApproverAuth) RoleLimitsForUser(context.Context, plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanVoidSale: true}, nil
}

func discardSaleToken(t *testing.T, action, key string, amount *float64) string {
	t.Helper()
	tok, err := approval.Issue("sup-1", "t1", "c1", approval.Binding{Action: action, ResourceID: key, Amount: amount}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func useTestApprovals(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
}

func TestDiscardOfflineSale_Refusals(t *testing.T) {
	useTestApprovals(t)
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	total := 42.5
	cases := []struct {
		name       string
		auth       plugincaps.AuthorizationPort
		req        func() DiscardOfflineSaleRequest
		wantReason string
		badRequest bool
	}{
		{
			name: "no amount", auth: voidApproverAuth{}, badRequest: true,
			req: func() DiscardOfflineSaleRequest {
				return DiscardOfflineSaleRequest{IdempotencyKey: "k1", ApprovalToken: discardSaleToken(t, approval.ActionDiscardOfflineSale, "k1", &total)}
			},
		},
		{
			name: "no approval", auth: voidApproverAuth{}, wantReason: "approval_required",
			req: func() DiscardOfflineSaleRequest {
				return DiscardOfflineSaleRequest{IdempotencyKey: "k1", Amount: &total}
			},
		},
		{
			name: "approval for another sale", auth: voidApproverAuth{}, wantReason: "approval_refused",
			req: func() DiscardOfflineSaleRequest {
				return DiscardOfflineSaleRequest{IdempotencyKey: "k1", Amount: &total, ApprovalToken: discardSaleToken(t, approval.ActionDiscardOfflineSale, "k2", &total)}
			},
		},
		{
			name: "approval for a return", auth: voidApproverAuth{}, wantReason: "approval_refused",
			req: func() DiscardOfflineSaleRequest {
				return DiscardOfflineSaleRequest{IdempotencyKey: "k1", Amount: &total, ApprovalToken: discardSaleToken(t, approval.ActionResolveOfflineReturn, "k1", &total)}
			},
		},
		{
			name: "approver is the cashier asking", auth: voidApproverAuth{}, wantReason: "approval_refused",
			req: func() DiscardOfflineSaleRequest {
				tok, err := approval.Issue("cashier-1", "t1", "c1", approval.Binding{Action: approval.ActionDiscardOfflineSale, ResourceID: "k1", Amount: &total}, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				return DiscardOfflineSaleRequest{IdempotencyKey: "k1", Amount: &total, ApprovalToken: tok}
			},
		},
		{
			name: "approver who may not void", auth: noRefundApproverAuth{}, wantReason: "approval_refused",
			req: func() DiscardOfflineSaleRequest {
				return DiscardOfflineSaleRequest{IdempotencyKey: "k1", Amount: &total, ApprovalToken: discardSaleToken(t, approval.ActionDiscardOfflineSale, "k1", &total)}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, tc.auth)
			_, err := h.svc.DiscardOfflineSale(ctx, tc.req())
			if tc.badRequest {
				if !apperr.IsBadRequest(err) {
					t.Fatalf("err = %v, want validation", err)
				}
				return
			}
			if !apperr.IsForbidden(err) || appErrReason(err) != tc.wantReason {
				t.Fatalf("err = %v (reason %q), want forbidden %s", err, appErrReason(err), tc.wantReason)
			}
			if rows, _, _ := h.repo.List(ctx, "IdempotencyRecord", map[string]any{"tenant_id": "t1"}, 10, 0); len(rows) != 0 {
				t.Fatalf("a refused discard wrote %v", rows)
			}
		})
	}
}

// A discard marks the sale's key: a later replay of that sale is refused, and
// a second discard answers the same.
func TestDiscardOfflineSale_BlocksReplay(t *testing.T) {
	useTestApprovals(t)
	h := newReturnHarness(t, voidApproverAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	total := 42.5

	out, err := h.svc.DiscardOfflineSale(ctx, DiscardOfflineSaleRequest{
		IdempotencyKey: "k1", Amount: &total, Reason: "price changed",
		ApprovalToken: discardSaleToken(t, approval.ActionDiscardOfflineSale, "k1", &total),
	})
	if err != nil || out.Status != OfflineSaleDiscarded || out.ApprovedBy != "sup-1" {
		t.Fatalf("discard = %+v, %v", out, err)
	}
	if err := h.svc.refuseDiscardedOfflineSale(ctx, "t1", "c1", "k1"); !apperr.IsConflict(err) {
		t.Fatalf("replay of a discarded sale = %v, want conflict", err)
	}
	if err := h.svc.refuseDiscardedOfflineSale(ctx, "t1", "c1", "k2"); err != nil {
		t.Fatalf("another sale = %v, want it booked", err)
	}
	again, err := h.svc.DiscardOfflineSale(ctx, DiscardOfflineSaleRequest{
		IdempotencyKey: "k1", Amount: &total,
		ApprovalToken: discardSaleToken(t, approval.ActionDiscardOfflineSale, "k1", &total),
	})
	if err != nil || again.Status != OfflineSaleDiscarded {
		t.Fatalf("second discard = %+v, %v", again, err)
	}
	if rows, _, _ := h.repo.List(ctx, "IdempotencyRecord", map[string]any{"tenant_id": "t1"}, 10, 0); len(rows) != 1 {
		t.Fatalf("idempotency records %v, want one discard marker", rows)
	}
}

// A sale the server booked after all is never discarded: the answer names it.
func TestDiscardOfflineSale_AlreadySynced(t *testing.T) {
	useTestApprovals(t)
	h := newReturnHarness(t, voidApproverAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	total := 42.5
	id := saleID("t1", "c1", "k9")
	h.repo.Seed("Sale", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-00000009"})

	out, err := h.svc.DiscardOfflineSale(ctx, DiscardOfflineSaleRequest{
		IdempotencyKey: "k9", Amount: &total,
		ApprovalToken: discardSaleToken(t, approval.ActionDiscardOfflineSale, "k9", &total),
	})
	if err != nil || out.Status != OfflineSaleAlreadySynced || out.SaleID != id || out.SaleNumber != "INV-00000009" {
		t.Fatalf("discard = %+v, %v", out, err)
	}
	if rows, _, _ := h.repo.List(ctx, "IdempotencyRecord", map[string]any{"tenant_id": "t1"}, 10, 0); len(rows) != 0 {
		t.Fatalf("a booked sale was marked discarded: %v", rows)
	}
}
