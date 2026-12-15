package service

import "testing"

// A voided bank-transfer sale owes the customer the transfer back, like a
// card: the reversal stays pending in the refunds list until it is marked.
func TestVoidBankTransferSale_PendingRefund(t *testing.T) {
	f := newRefundFixture(t, "s1", "bank_transfer", nil)
	f.void(t, "s1")
	rows := f.reversals(t, "s1")
	if len(rows) != 1 {
		t.Fatalf("reversals = %d", len(rows))
	}
	if rows[0]["status"] != "pending" || rows[0]["refund_status"] != refundStatusPending {
		t.Fatalf("bank reversal = %v %v, want pending", rows[0]["status"], rows[0]["refund_status"])
	}
	list, err := f.svc.ListPendingRefunds(f.ctx, ListPendingRefundsRequest{})
	if err != nil || list.Total != 1 || list.Items[0].PaymentMethod != "bank_transfer" {
		t.Fatalf("pending refunds = %+v, %v", list, err)
	}
}

func TestVoidTenderGivenBack(t *testing.T) {
	for method, want := range map[string]bool{
		"cash": true, "store_credit": true, "account_credit": true, "gift_card": true,
		"loyalty_points": true, exchangeCreditTender: true,
		"card": false, "mobile_payment": false, "bank_transfer": false, "cheque": false,
	} {
		if got := voidTenderGivenBack(method); got != want {
			t.Errorf("voidTenderGivenBack(%q) = %v, want %v", method, got, want)
		}
	}
}
