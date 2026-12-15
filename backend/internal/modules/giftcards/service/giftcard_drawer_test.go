package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type fakePOSOps struct {
	plugincaps.POSSessionOpsPort
	requests []plugincaps.AdjustRegisterCashOpsRequest
	failWith error
}

func (f *fakePOSOps) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	f.requests = append(f.requests, req)
	return map[string]any{"id": "mv-1"}, nil
}

func TestCashFundingRecordsDrawerPayIn(t *testing.T) {
	sessions := map[string]map[string]any{
		"CashierSession/sess-1":  {"id": "sess-1", "company_id": "company-1", "register_id": "reg-1", "status": "open"},
		"CashierSession/sess-x":  {"id": "sess-x", "company_id": "company-2", "register_id": "reg-9", "status": "open"},
		"CashierSession/sess-nr": {"id": "sess-nr", "company_id": "company-1", "status": "open"},
	}
	tests := []struct {
		name       string
		authz      fakeAuthz
		funding    types.Funding
		posErr     error
		wantErr    string
		wantPayIn  bool
		wantStatus func(error) bool
	}{
		{name: "cash into an open session", funding: types.Funding{Mode: "payment", PaymentMethod: "cash", SessionID: "sess-1"}, wantPayIn: true},
		{name: "cash without a session is refused", funding: types.Funding{Mode: "payment", PaymentMethod: "cash"}, wantErr: "open POS drawer", wantStatus: apperr.IsBadRequest},
		{name: "card needs no session", funding: types.Funding{Mode: "payment", PaymentMethod: "card"}},
		{name: "card with a session is refused", funding: types.Funding{Mode: "payment", PaymentMethod: "card", SessionID: "sess-1"}, wantErr: "only for cash"},
		{name: "goodwill with a session is refused", authz: fakeAuthz{manager: true}, funding: types.Funding{Mode: "goodwill", Reason: "sorry", SessionID: "sess-1"}, wantErr: "only for cash"},
		{name: "unknown session", funding: types.Funding{Mode: "payment", PaymentMethod: "cash", SessionID: "nope"}, wantStatus: apperr.IsNotFound},
		{name: "another company's session", funding: types.Funding{Mode: "payment", PaymentMethod: "cash", SessionID: "sess-x"}, wantStatus: apperr.IsNotFound},
		{name: "session without a register", funding: types.Funding{Mode: "payment", PaymentMethod: "cash", SessionID: "sess-nr"}, wantErr: "no register"},
		{name: "closed session refused by POS", funding: types.Funding{Mode: "payment", PaymentMethod: "cash", SessionID: "sess-1"}, posErr: apperr.Conflict("cash adjustments require an open session"), wantStatus: apperr.IsConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newReviewHarness(t, tt.authz)
			h.crud.rows = sessions
			pos := &fakePOSOps{failWith: tt.posErr}
			h.svc.posOps = pos
			card := giftCardForCompany("CODE", 10, "ACTIVE")
			h.repo.put("tenant-1", card)
			req := types.LoadRequest{Code: "CODE", Amount: 40, ReferenceType: "MANUAL_TOPUP", ReferenceID: "t-1", Funding: tt.funding}
			res, err := h.svc.LoadCard(userCtx("user-1"), "tenant-1", req)
			if tt.wantErr != "" || tt.wantStatus != nil {
				if err == nil || (tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr)) || (tt.wantStatus != nil && !tt.wantStatus(err)) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				if len(h.finance.requests) != 0 {
					t.Fatalf("refused top-up posted a journal: %+v", h.finance.requests)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadCard() = %v", err)
			}
			if !tt.wantPayIn {
				if len(pos.requests) != 0 {
					t.Fatalf("pay-ins = %+v, want none", pos.requests)
				}
				return
			}
			if len(pos.requests) != 1 {
				t.Fatalf("pay-ins = %d, want 1", len(pos.requests))
			}
			mv := pos.requests[0]
			if mv.Type != "pay_in" || mv.Amount != 40 || mv.RegisterID != "reg-1" || mv.SessionID != "sess-1" ||
				mv.CompanyID != "company-1" || mv.TenantID != "tenant-1" || mv.ReferenceType != "gift_card" ||
				mv.ReferenceID != card.ID || mv.IdempotencyKey != "giftcard-cash:"+res.PaymentID {
				t.Fatalf("pay-in = %+v", mv)
			}
			if je := h.finance.requests[0]; je.Lines[0].AccountID != "cash" || je.ReferenceType != "gift_card" || je.ReferenceID != card.ID {
				t.Fatalf("journal = %+v", je)
			}
			again, err := h.svc.LoadCard(userCtx("user-1"), "tenant-1", req)
			if err != nil || !again.Idempotent || len(pos.requests) != 1 {
				t.Fatalf("replay = %+v, %v; pay-ins %d", again, err, len(pos.requests))
			}
		})
	}
}

func TestCashIssueRecordsDrawerPayIn(t *testing.T) {
	h := newReviewHarness(t, fakeAuthz{})
	h.crud.rows = map[string]map[string]any{
		"CashierSession/sess-1": {"id": "sess-1", "company_id": "company-1", "register_id": "reg-1"},
	}
	pos := &fakePOSOps{}
	h.svc.posOps = pos
	req := types.ManualIssueRequest{Amount: 25, IdempotencyKey: "k-1", Funding: types.Funding{Mode: "payment", PaymentMethod: "cash", SessionID: "sess-1"}}
	res, err := h.svc.IssueCard(userCtx("cashier-1"), "tenant-1", req)
	if err != nil {
		t.Fatalf("IssueCard() = %v", err)
	}
	if len(pos.requests) != 1 || pos.requests[0].Amount != 25 || pos.requests[0].ReferenceID != res.Card.ID {
		t.Fatalf("pay-ins = %+v", pos.requests)
	}
	if _, err := h.svc.IssueCard(userCtx("cashier-1"), "tenant-1", req); err != nil || len(pos.requests) != 1 {
		t.Fatalf("replay = %v; pay-ins %d", err, len(pos.requests))
	}
}
