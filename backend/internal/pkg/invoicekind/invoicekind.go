// Package invoicekind names the four invoice types and the ledger shape each
// posts (sales invoice, sales credit note, purchase bill, purchase credit
// note), so finance, reports and budgets read invoices the same way.
package invoicekind

// Kind is the ledger shape of an invoice.
type Kind int

const (
	Sales Kind = iota
	SalesCredit
	Purchase
	PurchaseCredit
)

// The invoice_type values; a CHECK constraint allows only these.
const (
	TypeSales              = "sales"
	TypeCreditNote         = "credit_note"
	TypePurchase           = "purchase"
	TypePurchaseCreditNote = "purchase_credit_note"
)

var typeOf = map[Kind]string{
	Sales:          TypeSales,
	SalesCredit:    TypeCreditNote,
	Purchase:       TypePurchase,
	PurchaseCredit: TypePurchaseCreditNote,
}

// Type is the invoice_type value of kind k.
func Type(k Kind) string { return typeOf[k] }

// Parse maps an invoice_type value onto its kind; ok is false for anything
// but the four types.
func Parse(invoiceType string) (k Kind, ok bool) {
	for kind, t := range typeOf {
		if t == invoiceType {
			return kind, true
		}
	}
	return Sales, false
}

// Classify maps a stored invoice_type onto its kind (an empty type, never
// written since the constraint, reads as a sales invoice).
func Classify(invoiceType string) Kind {
	k, _ := Parse(invoiceType)
	return k
}

// IsPurchase reports a purchase bill or purchase credit note.
func (k Kind) IsPurchase() bool { return k == Purchase || k == PurchaseCredit }

// IsCredit reports a credit note (it reverses its party's balance).
func (k Kind) IsCredit() bool { return k == SalesCredit || k == PurchaseCredit }

// SQLIs is a SQL condition that an invoice_type column (col, e.g.
// "invoice_type" or "i.invoice_type") is of kind k.
func SQLIs(col string, k Kind) string {
	if k == Sales {
		return "(COALESCE(" + col + ", '" + TypeSales + "') = '" + TypeSales + "')"
	}
	return "(" + col + " = '" + Type(k) + "')"
}
