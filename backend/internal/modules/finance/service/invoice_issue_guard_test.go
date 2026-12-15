package service

import "testing"

func TestInvoiceLeavesIssue(t *testing.T) {
	cases := []struct {
		old, next string
		want      bool
	}{
		{"sent", "draft", true},
		{"partially_paid", "draft", true},
		{"overdue", "draft", true},
		{"draft", "draft", false},
		{"", "draft", false},
		{"sent", "cancelled", false},
		{"draft", "sent", false},
	}
	for _, c := range cases {
		if got := invoiceLeavesIssue(c.old, c.next); got != c.want {
			t.Errorf("invoiceLeavesIssue(%q, %q) = %v, want %v", c.old, c.next, got, c.want)
		}
	}
}
