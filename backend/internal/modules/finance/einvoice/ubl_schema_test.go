package einvoice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
)

// The structure of the UBL 2.1 schemas (OASIS), for every element this package
// writes and those around it: children in their order, each with how often it
// may come ("1", "?", "*", "+"). The schemas themselves are not shipped here.
var ublStructure = map[string]string{
	"Invoice": `UBLExtensions? UBLVersionID? CustomizationID? ProfileID? ProfileExecutionID? ID CopyIndicator? UUID? IssueDate IssueTime? DueDate?
		InvoiceTypeCode? Note* TaxPointDate? DocumentCurrencyCode? TaxCurrencyCode? PricingCurrencyCode? PaymentCurrencyCode? PaymentAlternativeCurrencyCode?
		AccountingCostCode? AccountingCost? LineCountNumeric? BuyerReference? InvoicePeriod* OrderReference? BillingReference* DespatchDocumentReference*
		ReceiptDocumentReference* StatementDocumentReference* OriginatorDocumentReference* ContractDocumentReference* AdditionalDocumentReference* ProjectReference*
		Signature* AccountingSupplierParty AccountingCustomerParty PayeeParty? BuyerCustomerParty? SellerSupplierParty? TaxRepresentativeParty? Delivery* DeliveryTerms?
		PaymentMeans* PaymentTerms* PrepaidPayment* AllowanceCharge* TaxExchangeRate? PricingExchangeRate? PaymentExchangeRate? PaymentAlternativeExchangeRate?
		TaxTotal* WithholdingTaxTotal* LegalMonetaryTotal InvoiceLine+`,
	"CreditNote": `UBLExtensions? UBLVersionID? CustomizationID? ProfileID? ProfileExecutionID? ID CopyIndicator? UUID? IssueDate IssueTime? TaxPointDate?
		CreditNoteTypeCode? Note* DocumentCurrencyCode? TaxCurrencyCode? PricingCurrencyCode? PaymentCurrencyCode? PaymentAlternativeCurrencyCode?
		AccountingCostCode? AccountingCost? LineCountNumeric? BuyerReference? InvoicePeriod* DiscrepancyResponse* OrderReference? BillingReference*
		DespatchDocumentReference* ReceiptDocumentReference* ContractDocumentReference* AdditionalDocumentReference* StatementDocumentReference*
		OriginatorDocumentReference* Signature* AccountingSupplierParty AccountingCustomerParty PayeeParty? BuyerCustomerParty? SellerSupplierParty?
		TaxRepresentativeParty? Delivery* DeliveryTerms* PaymentMeans* PaymentTerms* TaxExchangeRate? PricingExchangeRate? PaymentExchangeRate?
		PaymentAlternativeExchangeRate? AllowanceCharge* TaxTotal* LegalMonetaryTotal CreditNoteLine+`,
	"BillingReference": `InvoiceDocumentReference? SelfBilledInvoiceDocumentReference? CreditNoteDocumentReference? SelfBilledCreditNoteDocumentReference?
		DebitNoteDocumentReference? ReminderDocumentReference? AdditionalDocumentReference? BillingReferenceLine*`,
	"InvoiceDocumentReference": `ID CopyIndicator? UUID? IssueDate? IssueTime? DocumentTypeCode? DocumentType? XPath* LanguageID? LocaleCode? VersionID?
		DocumentStatusCode? DocumentDescription* Attachment? ValidityPeriod? IssuerParty? ResultOfVerification?`,
	"AccountingSupplierParty": `CustomerAssignedAccountID? AdditionalAccountID* DataSendingCapability? Party? DespatchContact? AccountingContact? SellerContact?`,
	"AccountingCustomerParty": `CustomerAssignedAccountID? SupplierAssignedAccountID? AdditionalAccountID* Party? DeliveryContact? AccountingContact? BuyerContact?`,
	"Party": `MarkCareIndicator? MarkAttentionIndicator? WebsiteURI? LogoReferenceID? EndpointID? IndustryClassificationCode? PartyIdentification* PartyName*
		Language? PostalAddress? PhysicalLocation? PartyTaxScheme* PartyLegalEntity* Contact? Person* AgentParty? ServiceProviderParty* PowerOfAttorney* FinancialAccount?`,
	"PartyName": `Name`,
	"PostalAddress": `ID? AddressTypeCode? AddressFormatCode? Postbox? Floor? Room? StreetName? AdditionalStreetName? BlockName? BuildingName? BuildingNumber?
		InhouseMail? Department? MarkAttention? MarkCare? PlotIdentification? CitySubdivisionName? CityName? PostalZone? CountrySubentity? CountrySubentityCode?
		Region? District? TimezoneOffset? AddressLine* Country? LocationCoordinate*`,
	"Country":            `IdentificationCode? Name?`,
	"OriginCountry":      `IdentificationCode? Name?`,
	"PartyTaxScheme":     `RegistrationName? CompanyID? TaxLevelCode? ExemptionReasonCode? ExemptionReason* RegistrationAddress? TaxScheme`,
	"TaxScheme":          `ID? Name? TaxTypeCode? CurrencyCode? JurisdictionRegionAddress*`,
	"PartyLegalEntity":   `RegistrationName? CompanyID? RegistrationDate? RegistrationExpirationDate? CompanyLegalFormCode? CompanyLegalForm? SoleProprietorshipIndicator?`,
	"Contact":            `ID? Name? Telephone? Telefax? ElectronicMail? Note* OtherCommunication*`,
	"PaymentTerms":       `ID? PaymentMeansID* PrepaidPaymentReferenceID? Note* ReferenceEventCode?`,
	"AllowanceCharge":    `ID? ChargeIndicator AllowanceChargeReasonCode? AllowanceChargeReason* MultiplierFactorNumeric? PrepaidIndicator? SequenceNumeric? Amount BaseAmount? AccountingCostCode? AccountingCost? PerUnitAmount? TaxCategory* TaxTotal? PaymentMeans*`,
	"TaxCategory":        `ID? Name? Percent? BaseUnitMeasure? PerUnitAmount? TaxExemptionReasonCode? TaxExemptionReason* TierRange? TierRatePercent? TaxScheme`,
	"TaxTotal":           `TaxAmount RoundingAmount? TaxEvidenceIndicator? TaxIncludedIndicator? TaxSubtotal*`,
	"TaxSubtotal":        `TaxableAmount? TaxAmount CalculationSequenceNumeric? TransactionCurrencyTaxAmount? Percent? BaseUnitMeasure? PerUnitAmount? TierRange? TierRatePercent? TaxCategory`,
	"LegalMonetaryTotal": `LineExtensionAmount? TaxExclusiveAmount? TaxInclusiveAmount? AllowanceTotalAmount? ChargeTotalAmount? PrepaidAmount? PayableRoundingAmount? PayableAmount PayableAlternativeAmount?`,
	"InvoiceLine": `ID UUID? Note* InvoicedQuantity? LineExtensionAmount TaxPointDate? AccountingCostCode? AccountingCost? PaymentPurposeCode? FreeOfChargeIndicator?
		InvoicePeriod* OrderLineReference* DespatchLineReference* ReceiptLineReference* BillingReference* DocumentReference* PricingReference? OriginatorParty? Delivery*
		PaymentTerms* AllowanceCharge* TaxTotal* WithholdingTaxTotal* Item Price? DeliveryTerms? SubInvoiceLine* ItemPriceExtension?`,
	"CreditNoteLine": `ID UUID? Note* CreditedQuantity? LineExtensionAmount? TaxPointDate? AccountingCostCode? AccountingCost? PaymentPurposeCode? FreeOfChargeIndicator?
		InvoicePeriod* OrderLineReference* DiscrepancyResponse* DespatchLineReference* ReceiptLineReference* BillingReference* DocumentReference* PricingReference?
		OriginatorParty? Delivery* PaymentTerms* TaxTotal* AllowanceCharge* Item? Price? DeliveryTerms* SubCreditNoteLine* ItemPriceExtension?`,
	"Item": `Description* PackQuantity? PackSizeNumeric? CatalogueIndicator? Name? HazardousRiskIndicator? AdditionalInformation* Keyword* BrandName* ModelName*
		BuyersItemIdentification? SellersItemIdentification? ManufacturersItemIdentification* StandardItemIdentification? CatalogueItemIdentification?
		AdditionalItemIdentification* CatalogueDocumentReference? ItemSpecificationDocumentReference* OriginCountry? CommodityClassification* TransactionConditions*
		HazardousItem* ClassifiedTaxCategory* AdditionalItemProperty* ManufacturerParty* InformationContentProviderParty? OriginAddress* ItemInstance* Certificate* Dimension*`,
	"SellersItemIdentification":  `ID ExtendedID? BarcodeSymbologyID? PhysicalAttribute* MeasurementDimension* IssuerParty?`,
	"StandardItemIdentification": `ID ExtendedID? BarcodeSymbologyID? PhysicalAttribute* MeasurementDimension* IssuerParty?`,
	"CommodityClassification":    `NatureCode? CargoTypeCode? CommodityCode? ItemClassificationCode?`,
	"ClassifiedTaxCategory":      `ID? Name? Percent? BaseUnitMeasure? PerUnitAmount? TaxExemptionReasonCode? TaxExemptionReason* TierRange? TierRatePercent? TaxScheme`,
	"Price":                      `PriceAmount BaseQuantity? PriceChangeReason* PriceTypeCode? PriceType? OrderableUnitFactorRate? ValidityPeriod* PriceList? AllowanceCharge* PricingExchangeRate?`,
}

var (
	decimalText = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	dayText     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// xmlNode is an element as it was read back.
type xmlNode struct {
	space, name, text string
	attrs             map[string]string
	children          []*xmlNode
}

func parseXML(t *testing.T, content []byte) *xmlNode {
	t.Helper()
	decoder, stack := xml.NewDecoder(bytes.NewReader(content)), []*xmlNode{{}}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("not well formed: %v\n%s", err, content)
		}
		top := stack[len(stack)-1]
		switch token := token.(type) {
		case xml.StartElement:
			node := &xmlNode{space: token.Name.Space, name: token.Name.Local, attrs: map[string]string{}}
			for _, a := range token.Attr {
				node.attrs[a.Name.Local] = a.Value
			}
			top.children, stack = append(top.children, node), append(stack, node)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.text += string(token)
		}
	}
	if len(stack[0].children) != 1 {
		t.Fatalf("want one root element, got %d", len(stack[0].children))
	}
	return stack[0].children[0]
}

// all are the elements at a path under the node.
func (n *xmlNode) all(path string) []*xmlNode {
	found := []*xmlNode{n}
	for _, name := range strings.Split(path, "/") {
		var next []*xmlNode
		for _, node := range found {
			for _, child := range node.children {
				if child.name == name {
					next = append(next, child)
				}
			}
		}
		found = next
	}
	return found
}

func (n *xmlNode) value(path string) string {
	var said []string
	for _, node := range n.all(path) {
		said = append(said, strings.TrimSpace(node.text))
	}
	return strings.Join(said, "|")
}

// structureProblems checks an element and all in it against ublStructure.
func structureProblems(n *xmlNode, at string) []string {
	var out []string
	fail := func(format string, args ...any) { out = append(out, at+": "+fmt.Sprintf(format, args...)) }
	structure, known := ublStructure[n.name]
	if !known {
		if n.space != nsBasic {
			fail("%s is not an element of UBL we know", n.space)
		}
		if len(n.children) > 0 {
			fail("holds elements")
		}
		text := strings.TrimSpace(n.text)
		switch {
		case text == "":
			fail("is empty")
		case strings.HasSuffix(n.name, "Amount"):
			if !decimalText.MatchString(text) || len(n.attrs["currencyID"]) != 3 {
				fail("%q %v is no amount with a currency", text, n.attrs)
			}
		case strings.HasSuffix(n.name, "Quantity"):
			if !decimalText.MatchString(text) || n.attrs["unitCode"] == "" {
				fail("%q %v is no quantity with a unit", text, n.attrs)
			}
		case n.name == "Percent" && !decimalText.MatchString(text):
			fail("%q is no number", text)
		case strings.HasSuffix(n.name, "Indicator") && text != "true" && text != "false":
			fail("%q is not true or false", text)
		case strings.HasSuffix(n.name, "Date") && !dayText.MatchString(text):
			fail("%q is no date", text)
		}
		return out
	}
	if strings.TrimSpace(n.text) != "" {
		fail("holds text")
	}
	next := 0
	for _, part := range strings.Fields(structure) {
		name := strings.TrimRight(part, "?*+")
		often, count := strings.TrimPrefix(part, name), 0
		for ; next < len(n.children) && n.children[next].name == name; next++ {
			count++
			out = append(out, structureProblems(n.children[next], at+"/"+name)...)
		}
		if count == 0 && (often == "" || often == "+") {
			fail("%s is missing", name)
		}
		if count > 1 && (often == "" || often == "?") {
			fail("%s comes %d times", name, count)
		}
	}
	if next < len(n.children) {
		fail("%s is unknown here or out of order", n.children[next].name)
	}
	return out
}

// readUBL writes the document, checks its structure and reads it back.
func readUBL(t *testing.T, d *Document) *xmlNode {
	t.Helper()
	content := d.UBL()
	root := parseXML(t, content)
	want := nsInvoice
	if d.Credit {
		want = nsCreditNote
	}
	if root.space != want {
		t.Fatalf("namespace %q, want %q", root.space, want)
	}
	for _, problem := range structureProblems(root, root.name) {
		t.Errorf("%s", problem)
	}
	if t.Failed() {
		t.Fatalf("%s", content)
	}
	return root
}

// TestStructureCheckSeesMistakes keeps the check above honest.
func TestStructureCheckSeesMistakes(t *testing.T) {
	good := string(sampleInvoice().UBL())
	for name, broken := range map[string]string{
		"a missing element":     strings.Replace(good, "<cbc:ID>INV-7</cbc:ID>", "", 1),
		"elements out of order": strings.NewReplacer("cbc:IssueDate", "cbc:DueDate", "cbc:DueDate", "cbc:IssueDate").Replace(good),
		"an amount in words":    strings.Replace(good, ">210.00<", ">two hundred<", 1),
		"no currency":           strings.Replace(good, ` currencyID="EUR"`, "", 1),
		"an unknown element":    strings.Replace(good, "cbc:DocumentCurrencyCode", "cbc:Currency", 2),
		"an empty element":      strings.Replace(good, ">INV-7<", "><", 1),
	} {
		if broken == good {
			t.Fatalf("%s: nothing was broken", name)
		}
		if root := parseXML(t, []byte(broken)); len(structureProblems(root, root.name)) == 0 {
			t.Errorf("%s was not seen", name)
		}
	}
}
