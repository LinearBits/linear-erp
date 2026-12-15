package plugincaps_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestInventoryAccounts_ReadsTheProductsAccount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seed := func(id, account, company string) {
		mock.Seed("Product", map[string]any{"id": id, "tenant_id": "t1", "company_id": company, "inventory_account": account})
	}
	seed("chair", plugincaps.FinishedGoodsInventoryAccount, "c1")
	seed("wood", plugincaps.RawMaterialsInventoryAccount, "c1")
	seed("mug", "", "c1")
	seed("odd", "prepaid", "c1")
	seed("pen", plugincaps.FinishedGoodsInventoryAccount, "c2")

	got, err := plugincaps.InventoryAccounts(context.Background(), crud.NewCRUDPort(mock), "t1", "c1",
		[]string{"chair", "wood", "mug", "odd", "pen", "missing", ""})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"chair":   plugincaps.FinishedGoodsInventoryAccount,
		"wood":    plugincaps.RawMaterialsInventoryAccount,
		"mug":     plugincaps.InventoryAccount,
		"odd":     plugincaps.InventoryAccount,
		"pen":     plugincaps.InventoryAccount, // another company's product
		"missing": plugincaps.InventoryAccount,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("accounts = %v, want %v", got, want)
	}
}

func TestInventoryAccounts_LoadsBeyondOnePage(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	ids := make([]string, 1001)
	for i := range ids {
		id := fmt.Sprintf("p-%04d", i)
		ids[i] = id
		account := plugincaps.InventoryAccount
		if i == len(ids)-1 {
			account = plugincaps.RawMaterialsInventoryAccount
		}
		mock.Seed("Product", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "inventory_account": account})
	}
	got, err := plugincaps.InventoryAccounts(context.Background(), crud.NewCRUDPort(mock), "t1", "c1", ids)
	if err != nil {
		t.Fatal(err)
	}
	if got[ids[len(ids)-1]] != plugincaps.RawMaterialsInventoryAccount {
		t.Fatalf("last product account = %q, want raw materials", got[ids[len(ids)-1]])
	}
}

func TestDefaultInventoryAccount(t *testing.T) {
	for in, want := range map[string]string{
		"":              plugincaps.InventoryAccount,
		"standard":      plugincaps.InventoryAccount,
		"Raw Material":  plugincaps.RawMaterialsInventoryAccount,
		"component":     plugincaps.RawMaterialsInventoryAccount,
		"finished-good": plugincaps.FinishedGoodsInventoryAccount,
		"manufactured":  plugincaps.FinishedGoodsInventoryAccount,
	} {
		if got := plugincaps.DefaultInventoryAccount(in); got != want {
			t.Errorf("DefaultInventoryAccount(%q) = %q, want %q", in, got, want)
		}
	}
	if _, ok := plugincaps.NormalizeInventoryAccount("cash"); ok {
		t.Fatal("cash is not an inventory account")
	}
	if got, ok := plugincaps.NormalizeInventoryAccount(" Finished_Goods_Inventory "); !ok || got != plugincaps.FinishedGoodsInventoryAccount {
		t.Fatalf("normalize = %q %v", got, ok)
	}
}

func TestReceiptAccrualLines_CreditsGoodsReceivedNotInvoiced(t *testing.T) {
	accounts := map[string]string{"wood": plugincaps.RawMaterialsInventoryAccount}
	got, err := plugincaps.ReceiptAccrualLines([]plugincaps.ProductValue{{"wood", 30}, {"mug", 10}}, map[string]float64{"wood": 30, "mug": 10}, accounts, 40, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []plugincaps.JournalLine{
		{AccountID: plugincaps.RawMaterialsInventoryAccount, Debit: 30, Description: "Goods received"},
		{AccountID: plugincaps.InventoryAccount, Debit: 10, Description: "Goods received"},
		{AccountID: plugincaps.GoodsReceivedNotInvoicedAccount, Credit: 40, Description: "Goods received not invoiced"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("lines = %+v, want %+v", got, want)
	}
	if got, err := plugincaps.ReceiptAccrualLines(nil, nil, nil, 0, 2); err != nil || got != nil {
		t.Fatal("a zero-value receipt books nothing")
	}
}

func TestReceiptAccrualLinesBooksValuationDifference(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value float64
		total float64
		want  []plugincaps.JournalLine
	}{
		{"rounding loss", 10, 10.01, []plugincaps.JournalLine{
			{AccountID: plugincaps.InventoryAccount, Debit: 10, Description: "Goods received"},
			{AccountID: plugincaps.PurchasePriceVarianceAccount, Debit: 0.01, Description: "Receipt cost variance"},
			{AccountID: plugincaps.GoodsReceivedNotInvoicedAccount, Credit: 10.01, Description: "Goods received not invoiced"},
		}},
		{"rounding gain", 10.02, 10.01, []plugincaps.JournalLine{
			{AccountID: plugincaps.InventoryAccount, Debit: 10.02, Description: "Goods received"},
			{AccountID: plugincaps.PurchasePriceVarianceAccount, Credit: 0.01, Description: "Receipt cost variance"},
			{AccountID: plugincaps.GoodsReceivedNotInvoicedAccount, Credit: 10.01, Description: "Goods received not invoiced"},
		}},
		{"free receipt revaluation", -0.01, 0, []plugincaps.JournalLine{
			{AccountID: plugincaps.InventoryAccount, Credit: 0.01, Description: "Goods received"},
			{AccountID: plugincaps.PurchasePriceVarianceAccount, Debit: 0.01, Description: "Receipt cost variance"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := plugincaps.ReceiptAccrualLines([]plugincaps.ProductValue{{ProductID: "p", Value: tc.total}}, map[string]float64{"p": tc.value}, nil, tc.total, 2)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("lines = %+v, err = %v, want %+v", got, err, tc.want)
			}
		})
	}
	if _, err := plugincaps.ReceiptAccrualLines([]plugincaps.ProductValue{{ProductID: "p"}}, nil, nil, 1, 2); err == nil {
		t.Fatal("missing valuation was accepted")
	}
}

func TestInventoryJournalLines_SplitsByAccountAndKeepsTotal(t *testing.T) {
	accounts := map[string]string{"wood": plugincaps.RawMaterialsInventoryAccount, "chair": plugincaps.FinishedGoodsInventoryAccount}
	values := []plugincaps.ProductValue{{"wood", 10.004}, {"mug", 3.333}, {"wood", 5.003}, {"chair", 0}, {"glue", 3.333}}
	lines := plugincaps.InventoryJournalLines(values, accounts, 21.67, 2, false, "COGS")
	want := []plugincaps.JournalLine{
		{AccountID: plugincaps.RawMaterialsInventoryAccount, Credit: 15, Description: "COGS"},
		{AccountID: plugincaps.InventoryAccount, Credit: 6.67, Description: "COGS"},
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines = %+v, want %+v", lines, want)
	}

	if got := plugincaps.InventoryJournalLines(nil, nil, 5, 2, true, "x"); len(got) != 1 || got[0].AccountID != plugincaps.InventoryAccount || got[0].Debit != 5 {
		t.Fatalf("no values: %+v", got)
	}
	if got := plugincaps.InventoryJournalLines(values, accounts, 0, 2, true, "x"); got != nil {
		t.Fatalf("zero total: %+v", got)
	}

	// A total below the valued sum (a discounted receipt) is shared out, so
	// no line goes negative and the lines still balance the total.
	scaled := plugincaps.InventoryJournalLines(
		[]plugincaps.ProductValue{{"wood", 80}, {"mug", 20}}, accounts, 50, 2, true, "GR")
	wantScaled := []plugincaps.JournalLine{
		{AccountID: plugincaps.RawMaterialsInventoryAccount, Debit: 40, Description: "GR"},
		{AccountID: plugincaps.InventoryAccount, Debit: 10, Description: "GR"},
	}
	if !reflect.DeepEqual(scaled, wantScaled) {
		t.Fatalf("scaled = %+v, want %+v", scaled, wantScaled)
	}
}
