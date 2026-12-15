package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type noRefundApproverAuth struct{ returnCashierAuth }

func (noRefundApproverAuth) RoleLimitsForUser(context.Context, plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}

func offlineResolveToken(t *testing.T, key string, amount *float64) string {
	t.Helper()
	tok, err := approval.Issue("sup-1", "t1", "c1", approval.Binding{
		Action: approval.ActionResolveOfflineReturn, ResourceID: key, Amount: amount,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func appErrReason(err error) string {
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		return ""
	}
	d, _ := appErr.Details.(map[string]any)
	r, _ := d["reason"].(string)
	return r
}

func TestResolveOfflineReturn_Refusals(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	big := 600.0
	small := 20.0

	cases := []struct {
		name       string
		auth       plugincaps.AuthorizationPort
		req        func() ResolveOfflineReturnRequest
		wantReason string
		badRequest bool
	}{
		{
			name: "unknown action", auth: supervisorApproverAuth{}, badRequest: true,
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: "delete", IdempotencyKey: "k1", Amount: &small, ApprovalToken: offlineResolveToken(t, "k1", &small)}
			},
		},
		{
			name: "no amount", auth: supervisorApproverAuth{}, badRequest: true,
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", ApprovalToken: offlineResolveToken(t, "k1", &small)}
			},
		},
		{
			name: "approval without an amount", auth: supervisorApproverAuth{}, wantReason: "approval_refused",
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &small, ApprovalToken: offlineResolveToken(t, "k1", nil)}
			},
		},
		{
			name: "no approval", auth: supervisorApproverAuth{}, wantReason: "approval_required",
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &small}
			},
		},
		{
			name: "approval for another return", auth: supervisorApproverAuth{}, wantReason: "approval_refused",
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &small, ApprovalToken: offlineResolveToken(t, "k2", &small)}
			},
		},
		{
			name: "approval for another action", auth: supervisorApproverAuth{}, wantReason: "approval_refused",
			req: func() ResolveOfflineReturnRequest {
				tok, _ := approval.Issue("sup-1", "t1", "c1", approval.Binding{Action: approval.ActionProcessReturn, ResourceID: "k1"}, time.Now())
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &small, ApprovalToken: tok}
			},
		},
		{
			name: "approval for a smaller amount", auth: supervisorApproverAuth{}, wantReason: "approval_refused",
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &big, ApprovalToken: offlineResolveToken(t, "k1", &small)}
			},
		},
		{
			name: "approver without refund authority", auth: noRefundApproverAuth{}, wantReason: "approval_refused",
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &small, ApprovalToken: offlineResolveToken(t, "k1", &small)}
			},
		},
		{
			name: "above the approver's refund limit", auth: supervisorApproverAuth{}, wantReason: "approver_limit_exceeded",
			req: func() ResolveOfflineReturnRequest {
				return ResolveOfflineReturnRequest{Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &big, ApprovalToken: offlineResolveToken(t, "k1", &big)}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, tc.auth)
			_, err := h.svc.ResolveOfflineReturn(ctx, tc.req())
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
				t.Fatalf("a refused resolution wrote %v", rows)
			}
		})
	}
}

// A discard leaves a marker under the key: the approval is single use, a later
// replay of that return is refused, and a retry of it is refused.
func TestResolveOfflineReturn_DiscardBlocksReplay(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	h := newReturnHarness(t, supervisorApproverAuth{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	amount := 55.0
	small := amount

	tok := offlineResolveToken(t, "k1", &amount)
	out, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnDiscard, IdempotencyKey: "k1", ApprovalToken: tok, Amount: &amount, SaleID: "s1", Reason: "customer left",
	})
	if err != nil || out.Status != OfflineReturnDiscarded || out.ApprovedBy != "sup-1" {
		t.Fatalf("discard = %+v, %v", out, err)
	}
	if _, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnDiscard, IdempotencyKey: "k1", ApprovalToken: tok, Amount: &amount,
	}); appErrReason(err) != "approval_refused" {
		t.Fatalf("reused approval = %v, want approval_refused", err)
	}

	h.returns.resp = oneLineValidation(55, 5)
	if _, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "k1", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	}); !apperr.IsConflict(err) {
		t.Fatalf("replay of a discarded return = %v, want conflict", err)
	}
	if rows, _, _ := h.repo.List(ctx, "Return", map[string]any{"tenant_id": "t1"}, 10, 0); len(rows) != 0 {
		t.Fatalf("a discarded return was processed: %v", rows)
	}

	if _, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnRetry, IdempotencyKey: "k1", Amount: &small, ApprovalToken: offlineResolveToken(t, "k1", &small),
	}); !apperr.IsConflict(err) {
		t.Fatalf("retry of a discarded return = %v, want conflict", err)
	}
	again, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnDiscard, IdempotencyKey: "k1", Amount: &small, ApprovalToken: offlineResolveToken(t, "k1", &small),
	})
	if err != nil || again.Status != OfflineReturnDiscarded {
		t.Fatalf("second discard = %+v, %v", again, err)
	}
	wrongSale, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnDiscard, IdempotencyKey: "k1", SaleID: "s2", Amount: &small,
		ApprovalToken: offlineResolveToken(t, "k1", &small),
	})
	if wrongSale != nil || !apperr.IsConflict(err) {
		t.Fatalf("discard marker for another sale = %+v, %v; want conflict", wrongSale, err)
	}
}

// A return the server already took is never discarded: the answer names it.
func TestResolveOfflineReturn_AlreadySynced(t *testing.T) {
	small := 20.0
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	h := newReturnHarness(t, supervisorApproverAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	h.repo.Seed("Return", map[string]any{"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "return_number": "RET-00000001", "total": 10.0})
	h.repo.Seed("IdempotencyRecord", map[string]any{
		"id": "idem-1", "tenant_id": "t1", "company_id": "c1", "key": "process-return:k9", "sale_id": "s1",
		"response_payload": map[string]any{"return_id": "ret-1"},
	})

	for _, action := range []string{OfflineReturnDiscard, OfflineReturnRetry} {
		out, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
			Action: action, IdempotencyKey: "k9", Amount: &small, ApprovalToken: offlineResolveToken(t, "k9", &small),
		})
		if err != nil || out.Status != OfflineReturnAlreadySynced || out.ReturnID != "ret-1" || out.ReturnNumber != "RET-00000001" {
			t.Fatalf("%s = %+v, %v", action, out, err)
		}
	}
	wrongSale, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnDiscard, IdempotencyKey: "k9", SaleID: "s2", Amount: &small,
		ApprovalToken: offlineResolveToken(t, "k9", &small),
	})
	if wrongSale != nil || !apperr.IsConflict(err) {
		t.Fatalf("different sale replay = %+v, %v; want conflict", wrongSale, err)
	}
	rows, _, _ := h.repo.List(ctx, "IdempotencyRecord", map[string]any{"tenant_id": "t1"}, 10, 0)
	if len(rows) != 1 {
		t.Fatalf("idempotency records %v, want only the return's", rows)
	}
}

func TestResolveOfflineReturn_RejectsOutOfScopeSyncedReturn(t *testing.T) {
	small := 20.0
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	h := newReturnHarness(t, supervisorApproverAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	h.repo.Seed("Return", map[string]any{"id": "ret-foreign", "tenant_id": "t1", "company_id": "c2", "return_number": "RET-00000002"})
	h.repo.Seed("IdempotencyRecord", map[string]any{
		"id": "idem-1", "tenant_id": "t1", "company_id": "c1", "key": "process-return:k-foreign", "sale_id": "s1",
		"response_payload": map[string]any{"return_id": "ret-foreign"},
	})
	for _, action := range []string{OfflineReturnDiscard, OfflineReturnRetry} {
		out, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
			Action: action, IdempotencyKey: "k-foreign", Amount: &small, ApprovalToken: offlineResolveToken(t, "k-foreign", &small),
		})
		if out != nil || !apperr.IsNotFound(err) {
			t.Fatalf("%s out-of-scope return = %+v, %v; want not found", action, out, err)
		}
	}
}

func TestResolveOfflineReturn_RejectsSyncedRecordWithoutReturn(t *testing.T) {
	small := 20.0
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	h := newReturnHarness(t, supervisorApproverAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	h.repo.Seed("IdempotencyRecord", map[string]any{
		"id": "idem-1", "tenant_id": "t1", "company_id": "c1", "key": "process-return:k-empty", "sale_id": "s1",
		"response_payload": map[string]any{},
	})
	out, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnRetry, IdempotencyKey: "k-empty", Amount: &small,
		ApprovalToken: offlineResolveToken(t, "k-empty", &small),
	})
	if out != nil || !apperr.IsConflict(err) {
		t.Fatalf("incomplete synced record = %+v, %v; want conflict", out, err)
	}
}

func TestResolveOfflineReturn_RetryApproved(t *testing.T) {
	small := 20.0
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	h := newReturnHarness(t, supervisorApproverAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	out, err := h.svc.ResolveOfflineReturn(ctx, ResolveOfflineReturnRequest{
		Action: OfflineReturnRetry, IdempotencyKey: "k3", Amount: &small, ApprovalToken: offlineResolveToken(t, "k3", &small),
	})
	if err != nil || out.Status != OfflineReturnRetryApproved || out.ApprovedBy != "sup-1" {
		t.Fatalf("retry = %+v, %v", out, err)
	}
	if rows, _, _ := h.repo.List(ctx, "IdempotencyRecord", map[string]any{"tenant_id": "t1"}, 10, 0); len(rows) != 0 {
		t.Fatalf("an approved retry wrote %v", rows)
	}
}
