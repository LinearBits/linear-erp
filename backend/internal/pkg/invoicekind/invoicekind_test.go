package invoicekind

import "testing"

func TestParse(t *testing.T) {
	for _, k := range []Kind{Sales, SalesCredit, Purchase, PurchaseCredit} {
		if got, ok := Parse(Type(k)); !ok || got != k {
			t.Errorf("Parse(%q) = %v/%v, want %v", Type(k), got, ok, k)
		}
	}
	for _, bad := range []string{"", "bill", "Sales", "debit_note"} {
		if _, ok := Parse(bad); ok {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
	if Classify("") != Sales {
		t.Error("an empty type is a sales invoice")
	}
}

func TestSQLIs(t *testing.T) {
	if got := SQLIs("i.invoice_type", Purchase); got != "(i.invoice_type = 'purchase')" {
		t.Fatalf("purchase sql = %s", got)
	}
	if got := SQLIs("invoice_type", Sales); got != "(COALESCE(invoice_type, 'sales') = 'sales')" {
		t.Fatalf("sales sql = %s", got)
	}
}
