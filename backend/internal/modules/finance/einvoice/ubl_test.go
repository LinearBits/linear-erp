package einvoice

import (
	"bytes"
	"testing"
	"time"
)

func date(day string) time.Time {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return t
}

// sampleInvoice sells coffee at 20% and books at 5%, with a discount of 10 on
// the coffee and 20 on the whole: 210 less 20, and 31.21 of tax.
func sampleInvoice() *Document {
	return &Document{
		ID: "7f9d5a1e-0000-4000-8000-000000000007", Number: "INV-7", Issued: date("2026-12-20"), Due: date("2027-01-19"),
		Currency: "EUR", Decimals: 2, Note: "Leave at the desk <reception> & ring", Reference: "PO-11", Terms: "Net 30",
		Seller: Party{
			Name: "Roast & Co", LegalName: "Roast and Company Ltd", TaxID: "GB123456789", RegistrationID: "0099881",
			Street: "1 Mill Lane", City: "Leeds", PostalCode: "LS1 1AA", State: "West Yorkshire", Country: "United Kingdom", Phone: "+44 113 000", Email: "books@roast.example",
		},
		Buyer: Party{Name: "Café Nord", TaxID: "DE811111111", Street: "Hafenstraße 2", Street2: "2. OG", City: "Hamburg", PostalCode: "20359", Country: "Germany"},
		Lines: []Line{
			{
				Name: "Espresso beans", Description: "Dark roast", SKU: "COF-1", Barcode: "4006381333931", Code: "0901.21", CodeList: "hs", Origin: "Brazil",
				Quantity: 10, Unit: "kg", UnitPrice: 17, Gross: 17000, Discount: 1000, Net: 16000, Share: 1524, Tax: 2895,
				Taxes: []Tax{{Name: "VAT 20%", Rate: 20, Amount: 2895}},
			},
			{Name: "Brewing guide", Quantity: 2, UnitPrice: 25, Gross: 5000, Net: 5000, Share: 476, Tax: 226, Taxes: []Tax{{Name: "Reduced", Rate: 5, Amount: 226}}},
		},
		Discount: 2000, Tax: 3121, Total: 22121,
	}
}

func expect(t *testing.T, n *xmlNode, want map[string]string) {
	t.Helper()
	for path, value := range want {
		if got := n.value(path); got != value {
			t.Errorf("%s = %q, want %q", path, got, value)
		}
	}
}

func TestInvoiceUBL(t *testing.T) {
	d := sampleInvoice()
	if found := d.Check(); Refusal(found) != nil {
		t.Fatalf("a complete invoice is refused: %v", found)
	}
	root := readUBL(t, d)
	expect(t, root, map[string]string{
		"UBLVersionID": "2.1", "ID": "INV-7", "UUID": d.ID, "IssueDate": "2026-12-20", "DueDate": "2027-01-19", "InvoiceTypeCode": "380",
		"Note": "Leave at the desk <reception> & ring", "DocumentCurrencyCode": "EUR", "BuyerReference": "PO-11", "PaymentTerms/Note": "Net 30",

		"AccountingSupplierParty/Party/PartyName/Name":                           "Roast & Co",
		"AccountingSupplierParty/Party/PartyLegalEntity/RegistrationName":        "Roast and Company Ltd",
		"AccountingSupplierParty/Party/PartyLegalEntity/CompanyID":               "0099881",
		"AccountingSupplierParty/Party/PartyTaxScheme/CompanyID":                 "GB123456789",
		"AccountingSupplierParty/Party/PartyTaxScheme/TaxScheme/ID":              "VAT",
		"AccountingSupplierParty/Party/PostalAddress/Country/IdentificationCode": "GB",
		"AccountingCustomerParty/Party/PartyLegalEntity/RegistrationName":        "Café Nord",
		"AccountingCustomerParty/Party/PostalAddress/Country/IdentificationCode": "DE",
		"AccountingCustomerParty/Party/PostalAddress/AdditionalStreetName":       "2. OG",

		// The discount of 20 is taken off each rate by its own part.
		"AllowanceCharge/Amount":                                          "15.24|4.76",
		"AllowanceCharge/TaxCategory/Percent":                             "20|5",
		"TaxTotal/TaxAmount":                                              "31.21",
		"TaxTotal/TaxSubtotal/TaxableAmount":                              "144.76|45.24",
		"TaxTotal/TaxSubtotal/TaxAmount":                                  "28.95|2.26",
		"TaxTotal/TaxSubtotal/TaxCategory/ID":                             "S|S",
		"LegalMonetaryTotal/LineExtensionAmount":                          "210.00",
		"LegalMonetaryTotal/TaxExclusiveAmount":                           "190.00",
		"LegalMonetaryTotal/TaxInclusiveAmount":                           "221.21",
		"LegalMonetaryTotal/AllowanceTotalAmount":                         "20.00",
		"LegalMonetaryTotal/PayableAmount":                                "221.21",
		"InvoiceLine/ID":                                                  "1|2",
		"InvoiceLine/InvoicedQuantity":                                    "10|2",
		"InvoiceLine/LineExtensionAmount":                                 "160.00|50.00",
		"InvoiceLine/AllowanceCharge/Amount":                              "10.00",
		"InvoiceLine/AllowanceCharge/BaseAmount":                          "170.00",
		"InvoiceLine/Price/PriceAmount":                                   "17|25",
		"InvoiceLine/Item/ClassifiedTaxCategory/Percent":                  "20|5",
		"InvoiceLine/Item/Name":                                           "Espresso beans|Brewing guide",
		"InvoiceLine/Item/SellersItemIdentification/ID":                   "COF-1",
		"InvoiceLine/Item/StandardItemIdentification/ID":                  "4006381333931",
		"InvoiceLine/Item/OriginCountry/IdentificationCode":               "BR",
		"InvoiceLine/Item/CommodityClassification/ItemClassificationCode": "0901.21",
	})
	line := root.all("InvoiceLine")[0]
	if unit := line.all("InvoicedQuantity")[0].attrs["unitCode"]; unit != "KGM" {
		t.Errorf("unit %q", unit)
	}
	if list := line.all("Item/CommodityClassification/ItemClassificationCode")[0].attrs["listID"]; list != "HS" {
		t.Errorf("list %q", list)
	}
	if !bytes.Equal(d.UBL(), sampleInvoice().UBL()) {
		t.Error("the same invoice gave different files")
	}
}

func TestCreditNoteUBL(t *testing.T) {
	d := sampleInvoice()
	d.Credit, d.Number, d.CreditsNumber, d.CreditsIssued = true, "CN-3", "INV-7", date("2026-12-20")
	d.Lines = d.Lines[:1]
	d.Lines[0].Share, d.Discount, d.Tax, d.Total = 0, 0, 3200, 19200
	d.Lines[0].Tax, d.Lines[0].Taxes[0].Amount = 3200, 3200
	if found := d.Check(); Refusal(found) != nil {
		t.Fatalf("a complete credit note is refused: %v", found)
	}
	expect(t, readUBL(t, d), map[string]string{
		"ID": "CN-3", "CreditNoteTypeCode": "381", "DueDate": "", "BuyerReference": "",
		"BillingReference/InvoiceDocumentReference/ID":        "INV-7",
		"BillingReference/InvoiceDocumentReference/IssueDate": "2026-12-20",
		"CreditNoteLine/CreditedQuantity":                     "10",
		"CreditNoteLine/AllowanceCharge/Amount":               "10.00",
		"LegalMonetaryTotal/PayableAmount":                    "192.00",
		"LegalMonetaryTotal/AllowanceTotalAmount":             "",
	})
}

// With tax in the prices the price of one rarely comes to the line's net: 3 at
// 9.99 with 14% inside is 26.29 before tax.
func TestPriceOfTheWholeQuantity(t *testing.T) {
	d := sampleInvoice()
	d.Lines = []Line{{Name: "Tea", Quantity: 3, Unit: "box", UnitPrice: 9.99, Gross: 2629, Net: 2629, Tax: 368, Taxes: []Tax{{Name: "VAT", Rate: 14, Amount: 368}}}}
	d.Discount, d.Tax, d.Total = 0, 368, 2997
	if err := Refusal(d.Check()); err != nil {
		t.Fatal(err)
	}
	root := readUBL(t, d)
	expect(t, root, map[string]string{"InvoiceLine/Price/PriceAmount": "26.29", "InvoiceLine/Price/BaseQuantity": "3"})
	if unit := root.all("InvoiceLine/Price/BaseQuantity")[0].attrs["unitCode"]; unit != "XBX" {
		t.Errorf("unit %q", unit)
	}
}

func TestUntaxedLines(t *testing.T) {
	untaxed := func(change func(*Document)) *xmlNode {
		d := sampleInvoice()
		d.Lines = []Line{{Name: "Visit", Quantity: 1, UnitPrice: 50, Gross: 5000, Net: 5000}}
		d.Discount, d.Tax, d.Total = 0, 0, 5000
		change(d)
		if err := Refusal(d.Check()); err != nil {
			t.Fatal(err)
		}
		return readUBL(t, d)
	}
	for name, tc := range map[string]struct {
		change              func(*Document)
		id, percent, reason string
	}{
		"zero rated":                    {func(*Document) {}, "Z", "0", ""},
		"an exempt product":             {func(d *Document) { d.Lines[0].Exempt = true }, "E", "0", "Exempt from tax"},
		"an exempt customer":            {func(d *Document) { d.BuyerExempt = true }, "E", "0", "The customer is exempt from tax"},
		"a seller without a tax number": {func(d *Document) { d.Seller.TaxID = "" }, "O", "", "Not subject to tax"},
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, untaxed(tc.change), map[string]string{
				"TaxTotal/TaxAmount": "0.00", "TaxTotal/TaxSubtotal/TaxableAmount": "50.00",
				"TaxTotal/TaxSubtotal/TaxCategory/ID": tc.id, "TaxTotal/TaxSubtotal/TaxCategory/Percent": tc.percent,
				"TaxTotal/TaxSubtotal/TaxCategory/TaxExemptionReason": tc.reason,
				"InvoiceLine/Item/ClassifiedTaxCategory/ID":           tc.id,
			})
		})
	}
}

// A second tax on a line gets a total of its own, and one charged on top of the
// first says what it was charged on.
func TestTwoTaxesOnALine(t *testing.T) {
	d := sampleInvoice()
	d.Lines = []Line{{
		Name: "Perfume", Quantity: 1, UnitPrice: 100, Gross: 10000, Net: 10000, Tax: 2540,
		Taxes: []Tax{{Name: "Table tax", Rate: 10, Amount: 1000}, {Name: "VAT", Rate: 14, Amount: 1540}},
	}}
	d.Discount, d.Tax, d.Total = 0, 2540, 12540
	if err := Refusal(d.Check()); err != nil {
		t.Fatal(err)
	}
	expect(t, readUBL(t, d), map[string]string{
		"TaxTotal/TaxAmount":                              "10.00|15.40",
		"TaxTotal/TaxSubtotal/TaxableAmount":              "100.00|110.00",
		"TaxTotal/TaxSubtotal/TaxCategory/TaxScheme/ID":   "OTH|VAT",
		"TaxTotal/TaxSubtotal/TaxCategory/TaxScheme/Name": "Table tax",
		"InvoiceLine/Item/ClassifiedTaxCategory/Percent":  "10|14",
	})
}

func TestCurrencyDecimals(t *testing.T) {
	d := sampleInvoice()
	d.Currency, d.Decimals = "KWD", 3
	d.Lines = []Line{{Name: "Dates", Quantity: 1.5, Unit: "kg", UnitPrice: 2.5, Gross: 3750, Net: 3750}}
	d.Discount, d.Tax, d.Total = 0, 0, 3750
	expect(t, readUBL(t, d), map[string]string{"LegalMonetaryTotal/PayableAmount": "3.750", "InvoiceLine/InvoicedQuantity": "1.5", "InvoiceLine/Price/PriceAmount": "2.5"})
	d.Currency, d.Decimals = "JPY", 0
	expect(t, readUBL(t, d), map[string]string{"LegalMonetaryTotal/PayableAmount": "3750"})
}
