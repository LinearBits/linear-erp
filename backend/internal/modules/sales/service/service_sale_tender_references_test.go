package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestSaleTenderReferences(t *testing.T) {
	t.Parallel()
	ref := func(method, reference string) types.SaleTenderReference {
		return types.SaleTenderReference{Method: method, Amount: decimal.NewFromInt(10), Reference: reference}
	}
	cases := []struct {
		name    string
		method  string
		refs    []types.SaleTenderReference
		wantErr string
		want    string
	}{
		{name: "a wallet payment without a reference is still taken", method: "mobile_payment"},
		{name: "a bank transfer without a reference is still taken", method: "bank_transfer"},
		{name: "a bank reference is kept trimmed", method: "bank_transfer", refs: []types.SaleTenderReference{ref("bank_transfer", " TRX-9 ")}, want: "TRX-9"},
		{name: "two cheques keep both numbers", method: "check", refs: []types.SaleTenderReference{ref("check", "001"), ref("check", "002")}, want: "001, 002"},
		{name: "a cheque needs its number", method: "check", wantErr: "cheque number"},
		{name: "a reference needs its payment", method: "cash", refs: []types.SaleTenderReference{ref("bank_transfer", "TRX-9")}, wantErr: "no bank_transfer payment"},
		{name: "an empty reference is refused", method: "check", refs: []types.SaleTenderReference{ref("check", "  ")}, wantErr: "cannot be empty"},
		{name: "a card is referenced elsewhere", method: "card", refs: []types.SaleTenderReference{ref("card", "A1")}, wantErr: "tender reference needs"},
		{name: "a long reference is refused", method: "check", refs: []types.SaleTenderReference{ref("check", strings.Repeat("9", 65))}, wantErr: "at most 64"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			raw, err := salePaymentDetails(types.ProcessSaleRequest{PaymentDetails: types.SalePaymentDetails{TenderReferences: tc.refs}})
			if err == nil {
				err = checkTenderReferences(saleParams{PaymentDetails: raw, Tenders: []sale.Tender{{Method: tc.method, Amount: decimal.NewFromInt(10)}}})
			}
			if tc.wantErr != "" {
				if err == nil || !apperr.IsClientStatus(err) || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one naming %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var details map[string]any
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &details); err != nil {
					t.Fatal(err)
				}
			}
			got := saleTenderReferences(map[string]any{"raw_payload": map[string]any{"payment_details": details}})
			if got[tc.method] != tc.want {
				t.Fatalf("references = %v, want %q", got, tc.want)
			}
		})
	}
}

// A till deployed before tender references sends the same request as before,
// so its retry after an upgrade still finds the sale it booked.
func TestRequestHashIgnoresAbsentTenderReferences(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(types.ProcessSaleRequest{IdempotencyKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "tender_references") {
		t.Fatalf("an empty field changes the request fingerprint: %s", raw)
	}
}
