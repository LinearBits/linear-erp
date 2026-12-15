package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestPreviewCreditNoteUsesIssuePlan(t *testing.T) {
	svc, _, finance, ctx, _ := creditNoteFixture(t)
	req := IssueCreditNoteRequest{InvoiceID: "inv-1"}
	full, err := svc.PreviewCreditNote(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if full.Estimate != (CreditNoteEstimate{Lines: 7900, Discount: 790, Total: 8105, LeftToCredit: 8105}) || full.Lines[0].Detail != "KN-1" || full.Lines[0].DefaultAmount != 2900 || finance.calls != 0 {
		t.Fatalf("full preview %+v", full)
	}
	req.Reason = "returned"
	for i, want := range []int64{967, 967, 966, 5000} {
		line := 0
		if i == 3 {
			line = 1
		}
		req.Lines = []CreditNoteLineInput{{Line: line, Quantity: 1}}
		got, err := svc.PreviewCreditNote(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if got.Lines[line].DefaultAmount != want || got.Estimate.Lines != want || finance.calls != i {
			t.Fatalf("part %d, preview %+v, writes %d", i, got, finance.calls)
		}
		if _, err := svc.IssueCreditNote(ctx, req); err != nil {
			t.Fatal(err)
		}
		if money.ToMinor(conv.ToFloat64(finance.got["discount"]), 2) != got.Estimate.Discount {
			t.Fatalf("part %d discount mismatch", i)
		}
	}
	req.Lines = nil
	done, err := svc.PreviewCreditNote(ctx, req)
	if err != nil || done.Estimate.LeftToCredit != 0 || done.Estimate.Total != 0 {
		t.Fatalf("done %+v, %v", done, err)
	}
}

func TestPreviewCreditNoteDoesNotReserveRestock(t *testing.T) {
	svc, repo, finance, ctx, _ := creditNoteFixture(t)
	lines := []map[string]any{{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0}, {"product_id": "p1", "quantity": 1.0, "unit_price": 20.0}}
	if _, err := repo.Update(ctx, "Invoice", "inv-1", map[string]any{"items": lines, "discount": 0}); err != nil {
		t.Fatal(err)
	}
	req := IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "return", Lines: []CreditNoteLineInput{{Line: 1, Quantity: 1, Restock: true, Amount: amountOf(15)}}}
	if _, err := svc.PreviewCreditNote(ctx, req); err != nil || finance.calls != 0 {
		t.Fatalf("preview wrote invoice or failed %v", err)
	}
	if _, err := svc.IssueCreditNote(ctx, req); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.IssueCreditNote(ctx, req); err == nil || !strings.Contains(err.Error(), "put back in stock") {
		t.Fatalf("stale preview accepted %v", err)
	}
	req.Lines = nil
	current, err := svc.PreviewCreditNote(ctx, req)
	if err != nil || current.Lines[0].CreditedNet != 0 || current.Lines[1].RestockedQty != 1 || current.Lines[1].DefaultAmount != 500 {
		t.Fatalf("updated %+v, %v", current, err)
	}
}

type creditBeforeInvoiceLock struct {
	plugincaps.CRUDPort
	before func()
}

func (p *creditBeforeInvoiceLock) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Invoice" && filters["id"] == "inv-1" && p.before != nil {
		before := p.before
		p.before = nil
		before()
	}
	return p.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func TestIssueCreditNoteRechecksPreviewWhenAnotherCreditWinsTheLock(t *testing.T) {
	first, _, finance, ctx, _ := creditNoteFixture(t)
	lock := &creditBeforeInvoiceLock{CRUDPort: first.Repo()}
	deps := first.deps
	deps.CRUD = lock
	second := newService(deps, first.salesRepo)
	second.orderInvoiceCreator = finance

	req := IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "return", Lines: []CreditNoteLineInput{{Line: 0, Quantity: 1}}}
	lock.before = func() {
		_, err := first.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "competing credit", Lines: []CreditNoteLineInput{{Line: 0, Quantity: 2, Amount: amountOf(19.34)}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	preview, err := second.PreviewCreditNote(ctx, req)
	if err != nil || preview.Lines[0].DefaultAmount != 967 || finance.calls != 0 {
		t.Fatalf("preview %+v, %v, writes %d", preview, err, finance.calls)
	}
	req.Lines[0].Amount = amountOf(money.FromMinor(preview.Lines[0].DefaultAmount, 2))
	issued, err := second.IssueCreditNote(ctx, req)
	if issued != nil || !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "only EUR 9.66 is left") || finance.calls != 1 {
		t.Fatalf("stale credit issued %+v, %v, writes %d", issued, err, finance.calls)
	}

	req.Lines[0].Amount = nil
	updated, err := second.PreviewCreditNote(ctx, req)
	if err != nil || updated.Lines[0].DefaultAmount != 966 || updated.Lines[0].CreditedNet != 1934 {
		t.Fatalf("refreshed preview %+v, %v", updated, err)
	}
	if _, err := second.IssueCreditNote(ctx, req); err != nil || finance.calls != 2 {
		t.Fatalf("retry %v, writes %d", err, finance.calls)
	}
}
