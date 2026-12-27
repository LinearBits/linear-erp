package recordfields

import "testing"

func TestPhrase(t *testing.T) {
	for name, want := range map[string]string{
		"PurchaseOrder":     "Purchase order",
		"purchase_order":    "Purchase order",
		"approveSalesOrder": "Approve sales order",
		"POSKitchenTicket":  "POS kitchen ticket",
		"pos_approval":      "POS approval",
		"RmaRequest":        "RMA request",
		"RFQ":               "RFQ",
		"B2bContract":       "B2B contract",
		"changeEmployeePIN": "Change employee PIN",
		"expense":           "Expense",
		"":                  "",
	} {
		if got := Phrase(name); got != want {
			t.Errorf("Phrase(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestNoun(t *testing.T) {
	for name, want := range map[string]string{
		"SalesOrder":    "a sales order",
		"expense":       "an expense",
		"RFQ":           "an RFQ",
		"RmaRequest":    "an RMA request",
		"POSOrder":      "a POS order",
		"User":          "a user",
		"UnitOfMeasure": "a unit of measure",
		"Appointment":   "an appointment",
	} {
		if got := Noun(name); got != want {
			t.Errorf("Noun(%q) = %q, want %q", name, got, want)
		}
	}
}
