package service

import "testing"

func TestNormalizeCustomerPaymentTerms(t *testing.T) {
	for _, c := range []struct {
		in   any
		want any
		bad  bool
	}{
		{in: "net_45", want: "net_45"},
		{in: " immediate ", want: "immediate"},
		{in: "", want: nil},
		{in: "default", want: nil},
		{in: nil, want: nil},
		{in: "Net 30", bad: true},
		{in: "net_31", bad: true},
	} {
		data := map[string]any{"payment_terms": c.in}
		err := normalizeCustomerPaymentTerms(data)
		if c.bad {
			if err == nil {
				t.Errorf("%v accepted", c.in)
			}
			continue
		}
		if err != nil || data["payment_terms"] != c.want {
			t.Errorf("%v: got %v, %v; want %v", c.in, data["payment_terms"], err, c.want)
		}
	}
	untouched := map[string]any{"full_name": "Ada"}
	if err := normalizeCustomerPaymentTerms(untouched); err != nil {
		t.Fatal(err)
	}
	if _, ok := untouched["payment_terms"]; ok {
		t.Fatal("a save without terms set them")
	}
}
