package types

// Sides of tax deducted at source: held back from a supplier by the company,
// or from the company by a customer.
const (
	WithholdingSupplier = "supplier"
	WithholdingCustomer = "customer"
)

// WithholdingType is a tax the company deducts from suppliers, or its
// customers deduct from it. The company enters every rate.
type WithholdingType struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	// Rate is a percentage of the amount before tax.
	Rate float64 `json:"rate"`
	// MinimumAmount is the smallest amount before tax it is deducted from, in
	// the company currency.
	MinimumAmount float64 `json:"minimum_amount"`
}

// PaymentWithholdingRequest asks what tax a payment being recorded should have
// deducted (getPaymentWithholding).
type PaymentWithholdingRequest struct {
	// PaymentType is disbursement or receipt.
	PaymentType string  `json:"payment_type"`
	Amount      float64 `json:"amount"`
	Currency    string  `json:"currency"`
	// InvoiceID is the bill or invoice paid, if one is.
	InvoiceID  string `json:"invoice_id"`
	SupplierID string `json:"supplier_id"`
	CustomerID string `json:"customer_id"`
	// WithholdingTypeID asks for one type. Left out, it is the one of the
	// supplier or customer.
	WithholdingTypeID *string `json:"withholding_type_id"`
}

// PaymentWithholding answers getPaymentWithholding, in the payment's currency.
type PaymentWithholding struct {
	// Types are the ones the payment may use. Empty: the company deducts none.
	Types []WithholdingType `json:"types"`
	// WithholdingTypeID is empty when nothing is to be deducted.
	WithholdingTypeID string  `json:"withholding_type_id"`
	WithholdingBase   float64 `json:"withholding_base"`
	WithholdingAmount float64 `json:"withholding_amount"`
	// NetAmount is what moves as cash.
	NetAmount float64 `json:"net_amount"`
	// BelowMinimum: the type has a minimum this payment does not reach.
	BelowMinimum bool `json:"below_minimum"`
}

// WithholdingCertificateRequest records the certificate a customer sent for
// the tax it deducted (recordWithholdingCertificate). An empty number takes it
// off again.
type WithholdingCertificateRequest struct {
	PaymentID         string `json:"payment_id"`
	CertificateNumber string `json:"certificate_number"`
	// CertificateDate is YYYY-MM-DD, optional.
	CertificateDate string `json:"certificate_date"`
}

// WithholdingReportRequest names a period (YYYY-MM-DD, both days included) and
// a side (getWithholdingReport).
type WithholdingReportRequest struct {
	CompanyID string `json:"company_id"`
	Side      string `json:"side"`
	DateFrom  string `json:"date_from"`
	DateTo    string `json:"date_to"`
}

// WithholdingReportRow is the tax of one payment as it was posted, in the
// company currency. Voiding the payment is a row of its own, below zero, on
// the day it was voided.
type WithholdingReportRow struct {
	PaymentID         string  `json:"payment_id"`
	PaymentNumber     string  `json:"payment_number"`
	Date              string  `json:"date"`
	PartyID           string  `json:"party_id"`
	PartyName         string  `json:"party_name"`
	PartyTaxID        string  `json:"party_tax_id"`
	DocumentNumber    string  `json:"document_number"`
	TypeCode          string  `json:"type_code"`
	TypeName          string  `json:"type_name"`
	Rate              float64 `json:"rate"`
	Base              float64 `json:"base"`
	Withheld          float64 `json:"withheld"`
	CertificateNumber string  `json:"certificate_number"`
	CertificateDate   string  `json:"certificate_date"`
	// Voided: the payment was voided, on this row or on a later one.
	Voided bool `json:"voided"`
	// Reversal is the row of the void.
	Reversal bool `json:"reversal"`
}

// WithholdingReport answers getWithholdingReport.
type WithholdingReport struct {
	Side     string                 `json:"side"`
	DateFrom string                 `json:"date_from"`
	DateTo   string                 `json:"date_to"`
	Rows     []WithholdingReportRow `json:"rows"`
	Base     float64                `json:"base"`
	Withheld float64                `json:"withheld"`
	// MissingCertificates counts the customer payments whose certificate has
	// not come.
	MissingCertificates int `json:"missing_certificates"`
}
