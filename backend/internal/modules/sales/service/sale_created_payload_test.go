package service

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

func TestSaleCreatedPayloadCarriesSubscriberContract(t *testing.T) {
	p := saleParams{
		SaleID:     "s1",
		CustomerID: "cust-1",
		CashierID:  "emp-1",
		Subtotal:   decimal.NewFromInt(100),
		Discount:   decimal.NewFromInt(10),
		Tax:        decimal.NewFromInt(9),
		Total:      decimal.NewFromInt(99),
	}
	got := saleCreatedPayload(p)
	if got["customer_id"] != "cust-1" || got["employee_id"] != "emp-1" {
		t.Fatalf("missing customer/employee: %#v", got)
	}
	if got["net_amount"] != 90.0 || got["total"] != 99.0 {
		t.Fatalf("amounts: %#v", got)
	}
	if !events.IsCheckoutSale(got) {
		t.Fatal("checkout payload must be marked so subscribers ignore generic creates")
	}
	if got["channel"] != "pos" {
		t.Fatalf("a sale at the till was sold on %v", got["channel"])
	}
	p.OnlineOrderID = "order-1"
	if online := saleCreatedPayload(p); online["channel"] != "web" {
		t.Fatalf("an order from the online page was sold on %v", online["channel"])
	}
}
