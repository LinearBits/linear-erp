package salessettings

import (
	"context"
	"testing"
)

type fakeCRUD struct {
	rows      []map[string]any
	customers map[string]map[string]any
}

func (f fakeCRUD) List(_ context.Context, _ string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for _, r := range f.rows {
		if r["company_id"] == filters["company_id"] {
			out = append(out, r)
		}
	}
	return out, int64(len(out)), nil
}

func (f fakeCRUD) Get(_ context.Context, _ string, id string) (map[string]any, error) {
	return f.customers[id], nil
}

func row(key string, value any) map[string]any {
	return map[string]any{"company_id": "c1", "category": Category, "setting_key": key, "setting_value": value}
}

func TestLoad_NothingSavedReadsTheDefaults(t *testing.T) {
	got, err := Load(context.Background(), fakeCRUD{}, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if got != Defaults() || got.PaymentTerms != "net_30" || got.QuotationValidityDays != 30 ||
		got.QuotationPrefix != "QT" || got.SalesOrderPrefix != "SO" || got.CreditLimitAction != "approval" ||
		got.OrderInvoiceStatus != "sent" || got.ShareLinks || got.ShareLinkDays != 30 || got.PaymentInstructions != "" ||
		got.OrderInvoiceStatus != "sent" || got.Layaway || got.LayawayDays != 30 || got.LayawayKeepPercent != 0 {
		t.Fatalf("defaults = %+v", got)
	}
}

func TestLoad_ReadsSavedValuesAndIgnoresGarbage(t *testing.T) {
	crud := fakeCRUD{rows: []map[string]any{
		row(KeyPaymentTerms, `"net_60"`),
		row(KeyQuotationValidityDays, "14"),
		row(KeyOverdueHoldDays, []byte(`"10"`)),
		row(KeyCreditLimitAction, "block"),
		row(KeyOrderInvoiceStatus, `"draft"`),
		row(KeyQuotationPrefix, `"QUO"`),
		row(KeyInvoiceFooter, `"Thank you"`),
		row(KeyCreditCheckInvoices, `true`),
		row(KeyGiftCardValidity, `"24"`),
		row(KeyGiftCardAutoBreakage, `true`),
		row(KeyShareLinks, `true`),
		row(KeyShareLinkDays, `"7"`),
		row(KeyPaymentInstructions, `"Bank of Nile\nIBAN EG12"`),
		row(KeyLayaway, `true`),
		row(KeyLayawayDays, `60`),
		row(KeyLayawayKeepPercent, `10`),
		row(KeyLayawayKeepAccountID, `"acc-1"`),
		// Garbage keeps the default.
		row(KeySalesOrderPrefix, `"S O!"`),
		row(KeyCreditNoteWindowDays, `-4`),
	}}
	got, err := Load(context.Background(), crud, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if got.PaymentTerms != "net_60" || got.QuotationValidityDays != 14 || got.OverdueHoldDays != 10 ||
		got.CreditLimitAction != "block" || got.OrderInvoiceStatus != "draft" || got.QuotationPrefix != "QUO" ||
		got.InvoiceFooter != "Thank you" || !got.CreditCheckInvoices || got.SalesOrderPrefix != "SO" || got.CreditNoteWindowDays != 0 ||
		got.GiftCardValidityMonths != 24 || !got.GiftCardAutoBreakage ||
		!got.ShareLinks || got.ShareLinkDays != 7 || got.PaymentInstructions != "Bank of Nile\nIBAN EG12" ||
		!got.Layaway || got.LayawayDays != 60 || got.LayawayFirstPercent != 20 || got.LayawayKeepPercent != 10 || got.LayawayKeepAccountID != "acc-1" {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestValidateRow_RefusesBadSalesValuesOnly(t *testing.T) {
	bad := []struct{ key, value string }{
		{KeyPaymentTerms, `"net 3x"`},
		{KeyQuotationValidityDays, `400`},
		{KeyQuotationValidityDays, `2.5`},
		{KeyCreditLimitAction, `"warn"`},
		{KeyOrderInvoiceStatus, `"paid"`},
		{KeyDefaultWarehouseID, `"main"`},
		{KeyShareLinks, `"maybe"`},
		{KeyShareLinkDays, `0`},
		{KeyShareLinkDays, `366`},
		{KeyQuotationPrefix, `""`},
		{"unknown_key", `true`},
		{KeyCreditCheckInvoices, `"yes"`},
		{"default_price_list_id", `""`},
		{KeyGiftCardValidity, `121`},
		{KeyGiftCardValidity, `-1`},
		{KeyGiftCardValidity, `1.5`},
		{KeyGiftCardAutoBreakage, `"on"`},
		{KeyLayaway, `"yes"`},
		{KeyLayawayDays, `0`},
		{KeyLayawayDays, `731`},
		{KeyLayawayFirstPercent, `101`},
		{KeyLayawayKeepPercent, `-1`},
		{KeyLayawayKeepAccountID, `7`},
	}
	for _, c := range bad {
		if err := ValidateRow("sales", c.key, c.value); err == nil {
			t.Errorf("%s=%s accepted", c.key, c.value)
		}
	}
	good := []struct{ key, value string }{
		{KeyPaymentTerms, `"immediate"`},
		{KeyQuotationValidityDays, `0`},
		{KeyDefaultWarehouseID, `""`},
		{KeyDefaultWarehouseID, `"6f1c2c0e-8a39-4a4f-9d38-0d1d0d7a3c11"`},
		{KeyQuotationPrefix, `"QT"`},
		{KeyGiftCardValidity, `0`},
		{KeyGiftCardValidity, `12`},
		{KeyGiftCardAutoBreakage, `false`},
		{KeyLayaway, `true`},
		{KeyLayawayDays, `730`},
		{KeyLayawayFirstPercent, `0`},
		{KeyLayawayKeepPercent, `100`},
		{KeyLayawayKeepAccountID, `""`},
	}
	for _, c := range good {
		if err := ValidateRow("sales", c.key, c.value); err != nil {
			t.Errorf("%s=%s refused: %v", c.key, c.value, err)
		}
	}
	if err := ValidateRow("pos", "anything", `"x"`); err != nil {
		t.Errorf("another category was validated: %v", err)
	}
}

func TestResolvePaymentTerms_CustomerThenCompanyThenNet30(t *testing.T) {
	ctx := context.Background()
	crud := fakeCRUD{
		rows:      []map[string]any{row(KeyPaymentTerms, `"net_15"`)},
		customers: map[string]map[string]any{"own": {"payment_terms": "net_60"}, "none": {}},
	}
	for _, c := range []struct{ company, customer, want string }{
		{"c1", "own", "net_60"},
		{"c1", "none", "net_15"},
		{"c1", "", "net_15"},
		{"c2", "none", "net_30"},
	} {
		got, err := ResolvePaymentTerms(ctx, crud, c.company, c.customer)
		if err != nil || got != c.want {
			t.Errorf("company %s customer %q: %q, %v; want %q", c.company, c.customer, got, err, c.want)
		}
	}
}

func TestElectronicInvoiceSettingsAreOffUntilTurnedOn(t *testing.T) {
	if d := Defaults(); d.InvoiceQR || d.EInvoiceAttach {
		t.Fatalf("on by default: %+v", d)
	}
	got, err := Load(context.Background(), fakeCRUD{rows: []map[string]any{row(KeyInvoiceQR, `true`), row(KeyEInvoiceAttach, true)}}, "c1")
	if err != nil || !got.InvoiceQR || !got.EInvoiceAttach {
		t.Fatalf("turned on: %+v, %v", got, err)
	}
	for _, key := range []string{KeyInvoiceQR, KeyEInvoiceAttach} {
		if Validate(key, "yes") == nil {
			t.Errorf("%s takes a word", key)
		}
	}
}

func TestPaymentTermsLabel(t *testing.T) {
	for terms, want := range map[string]string{"net_30": "Net 30", "immediate": "Due on receipt", "Half now": "Half now", "": ""} {
		if got := PaymentTermsLabel(terms); got != want {
			t.Errorf("%q reads %q, want %q", terms, got, want)
		}
	}
}
