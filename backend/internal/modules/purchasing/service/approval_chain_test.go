package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// seedChain stores an active purchase order chain from 5 up, decided by
// supervisors.
func (f *purchasingFixture) seedChain(active bool) {
	f.repo.Seed(approvalchain.Entity, map[string]any{
		"id": "chain-1", "name": "Big orders", "record_type": approvalchain.RecordPurchaseOrder,
		"min_amount": 5.0, "is_active": active, "company_id": "c1",
		"stages": []any{map[string]any{"name": "Supervisor", "approver": map[string]any{"type": "role", "role": "supervisor"}, "required_approvals": 1}},
	})
}

func (f *purchasingFixture) requests(t *testing.T) []map[string]any {
	t.Helper()
	rows, err := crud.NewCRUDPort(f.repo).ListData(context.Background(), approvalchain.RequestEntity, map[string]any{"entity_id": "po-1"}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func buyerCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "buyer", Role: "inventory_manager"})
}

// Before chains routed anything, a purchase order an approval chain covered
// was submitted and approved like any other: the chain was never asked.
func TestPurchaseOrderChain_SubmitRoutesTheOrderAndOnlyTheChainDecidesIt(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.seedChain(true)

	// Approving a draft the chain covers submits it to the chain.
	out, err := f.act(buyerCtx(), "approve")
	if err != nil {
		t.Fatalf("approving a covered draft: %v", err)
	}
	if out["message"] != "Purchase order sent for approval" || f.status(t) != "submitted" {
		t.Fatalf("approve of a covered draft = %#v, stored %q", out, f.status(t))
	}
	requests := f.requests(t)
	if len(requests) != 1 || !approvalchain.IsChainRequest(requests[0]) || requests[0]["status"] != "pending" {
		t.Fatalf("requests after submit = %#v", requests)
	}
	if _, err := f.act(buyerCtx(), "approve"); !apperr.IsConflict(err) {
		t.Fatalf("approving around the chain: err = %v", err)
	}
	if _, err := f.act(buyerCtx(), "reject"); !apperr.IsConflict(err) {
		t.Fatalf("rejecting around the chain: err = %v", err)
	}

	approver := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "sup-1", Role: "supervisor"})
	closed := map[string]any{"entity_type": approvalchain.RecordPurchaseOrder, "entity_id": "po-1",
		"approvals": []any{map[string]any{"decision": "rejected", "reason": "Wrong supplier"}}}
	if err := approvalchain.ApplyOutcome(approver, closed, approvalchain.StatusRejected); err != nil {
		t.Fatalf("chain rejection: %v", err)
	}
	po, _ := crud.NewCRUDPort(f.repo).Get(context.Background(), "PurchaseOrder", "po-1")
	if po["status"] != "rejected" || po["rejection_reason"] != "Wrong supplier" {
		t.Fatalf("rejected order = %#v", po)
	}
}

func TestPurchaseOrderChain_LastApprovalApprovesTheOrder(t *testing.T) {
	f := newPurchasingFixture(t, "submitted")
	approver := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "admin-1", Role: "company_admin"})
	if err := approvalchain.ApplyOutcome(approver, map[string]any{"entity_type": approvalchain.RecordPurchaseOrder, "entity_id": "po-1"}, approvalchain.StatusApproved); err != nil {
		t.Fatalf("chain approval: %v", err)
	}
	po, _ := crud.NewCRUDPort(f.repo).Get(context.Background(), "PurchaseOrder", "po-1")
	if po["status"] != "approved" || po["approved_by"] != "admin-1" {
		t.Fatalf("approved order = %#v", po)
	}
}

// An order no active chain covers is routed by the approval rules: a request
// for the approver they name, decided in the inbox, never around it.
func TestPurchaseOrderChain_UncoveredOrdersAreRoutedByTheApprovalRules(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.seedChain(false)
	if _, err := f.act(buyerCtx(), "submit"); err != nil {
		t.Fatalf("submit: %v", err)
	}
	got := f.requests(t)
	if len(got) != 1 || approvalchain.IsChainRequest(got[0]) {
		t.Fatalf("an order no chain covers was not routed by the rules: %#v", got)
	}
	if _, err := f.act(buyerCtx(), "approve"); err == nil {
		t.Fatal("an order waiting for its approval request was approved around it")
	}
}

func TestPurchaseOrderChain_CancellingTheOrderWithdrawsItsRequest(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.seedChain(true)
	if _, err := f.act(buyerCtx(), "submit"); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := f.act(buyerCtx(), "cancel"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if got := f.requests(t); len(got) != 1 || got[0]["status"] != "cancelled" {
		t.Fatalf("request after cancel = %#v", got)
	}
}

type fixedRateFinance struct {
	plugincaps.FinancePostPort
	rate float64
}

func (f fixedRateFinance) BaseCurrencyRate(_ context.Context, req plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	if req.Currency == "USD" {
		return plugincaps.BaseCurrencyRate{Rate: 1, Base: "USD"}, nil
	}
	return plugincaps.BaseCurrencyRate{Rate: f.rate, Base: "USD", Foreign: true}, nil
}

// Chain amounts are base-currency amounts: an order of 4 EUR at 2 USD each
// is an 8 USD order, which the chain from 5 up covers.
func TestPurchaseOrderChain_RoutesOnTheBaseCurrencyAmount(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.seedChain(true)
	f.registry.Register(plugincaps.CapFinancePost, plugincaps.FinancePostPort(fixedRateFinance{rate: 2}))
	f.repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "order_number": "PO-1", "supplier_id": "v-1", "status": "draft", "currency": "EUR",
		"total": 4.0, "company_id": "c1",
	})
	f.repo.Seed("PurchaseOrderItem",
		map[string]any{"id": "poi-1", "purchase_order_id": "po-1", "product_id": "p-1", "quantity": 1.0, "unit_price": 4.0},
		map[string]any{"id": "poi-2", "purchase_order_id": "po-1", "product_id": "p-2", "quantity": 1.0, "unit_price": 0.0},
	)
	if _, err := f.act(buyerCtx(), "submit"); err != nil {
		t.Fatalf("submit: %v", err)
	}
	requests := f.requests(t)
	if len(requests) != 1 || !approvalchain.IsChainRequest(requests[0]) {
		t.Fatalf("an 8 USD order was not routed to the chain from 5 up: %#v", requests)
	}
}

// The approve button's preview matches the chain on the amount the order is
// routed on: an 8 USD order (4 EUR) waits for the chain from 5 up, not for the
// approvers the rules name below it.
func TestApproverStages_PreviewOnTheBaseCurrencyAmount(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.seedChain(true)
	f.registry.Register(plugincaps.CapFinancePost, plugincaps.FinancePostPort(fixedRateFinance{rate: 2}))
	order := map[string]any{"id": "po-1", "status": "draft", "currency": "EUR", "total": 4.0, "company_id": "c1"}
	stages, err := f.domain.approverStages(buyerCtx(), order)
	if err != nil {
		t.Fatal(err)
	}
	if len(stages) != 1 || len(stages[0]) != 1 || stages[0][0] != "supervisor" {
		t.Fatalf("stages of an 8 USD order = %v, want the chain's supervisor stage", stages)
	}
}
