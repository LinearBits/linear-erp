package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
)

func TestPaidOnlineIsNoMoneyTakenAtThisTill(t *testing.T) {
	if class := tender.Classify(prepaidOrderTender); class != tender.Other {
		t.Fatalf("a shift would count it as %v", class)
	}
	if got := saleTenderAccount(prepaidOrderTender); got != saleAcctCustomerCredit {
		t.Fatalf("the sale books it to %q: the card clearing account already has it", got)
	}
	if !checkoutTenderMethods[prepaidOrderTender] {
		t.Fatal("a checkout does not take it")
	}
	if !voidTenderGivenBack(prepaidOrderTender) {
		t.Fatal("a void would wait for somebody to refund it by hand")
	}
	lines := []sale.Tender{{Method: prepaidOrderTender, Amount: decimal.NewFromInt(80)}, {Method: "cash", Amount: decimal.NewFromInt(15)}}
	if got := storedValueTendered(lines); !got.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("held for the customer already: %s", got)
	}
	p := saleParams{Total: decimal.NewFromInt(95), Currency: "EGP", Tenders: lines}
	if got := checkoutDueByPaymentMethod(p); got != 15 {
		t.Fatalf("left to collect at the till: %v", got)
	}
}

func TestPaidOnlineNeedsItsOrder(t *testing.T) {
	s := &DefaultService{}
	err := s.finishOnlineOrder(context.Background(), saleParams{
		Tenders: []sale.Tender{{Method: prepaidOrderTender, Amount: decimal.NewFromInt(80)}},
	})
	if err == nil {
		t.Fatal("a sale took money paid online for no order")
	}
	if err := s.finishOnlineOrder(context.Background(), saleParams{Tenders: []sale.Tender{{Method: "cash", Amount: decimal.NewFromInt(80)}}}); err != nil {
		t.Fatalf("a sale without an online order: %v", err)
	}
}

func TestAllocateRefundTendersWithPrepaid(t *testing.T) {
	t.Parallel()
	saleRow := map[string]any{"id": "sale-1", "currency": "USD"}
	remaining := []voidTender{{Method: prepaidOrderTender, Amount: 45}}

	if _, err := allocateRefundTendersWithPrepaid(saleRow, remaining, refundOriginalPayment, 45, false); err == nil {
		t.Fatal("expected prepaid_order refund refused when online order is not confirmed paid")
	}
	got, err := allocateRefundTendersWithPrepaid(saleRow, remaining, refundOriginalPayment, 45, true)
	if err != nil {
		t.Fatalf("expected prepaid_order refund allowed when confirmed paid: %v", err)
	}
	if len(got) != 1 || got[0].Method != prepaidOrderTender || got[0].Amount != 45 {
		t.Fatalf("unexpected refund allocation: %+v", got)
	}
	gotCard, err := allocateRefundTendersWithPrepaid(saleRow, remaining, "card", 20, true)
	if err != nil || len(gotCard) != 1 || gotCard[0].Method != prepaidOrderTender || gotCard[0].Amount != 20 {
		t.Fatalf("expected card refund to allocate prepaid_order, got %+v err=%v", gotCard, err)
	}
}
