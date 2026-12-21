package service

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func TestApproverTokensReadEveryShape(t *testing.T) {
	cases := []struct {
		raw  any
		want []string
	}{
		{[]any{"manager", "user:u9"}, []string{"manager", "user:u9"}},
		{json.RawMessage(`["supervisor"]`), []string{"supervisor"}},
		{`["company_admin"]`, []string{"company_admin"}},
		{nil, nil},
	}
	for i, c := range cases {
		if got := approverTokens(c.raw); !slices.Equal(got, c.want) {
			t.Fatalf("case %d: got %v want %v", i, got, c.want)
		}
	}
}

func TestApprovalWording(t *testing.T) {
	if got := approvalReference(map[string]any{"record_type": "purchase_order", "reference": "PO-12"}); got != "PO-12" {
		t.Fatalf("got %q", got)
	}
	if got := approvalReference(map[string]any{"record_type": "LeaveRequest"}); got != "Leave request" {
		t.Fatalf("got %q", got)
	}
	if got := humanizeRecordType("purchase_order"); got != "Purchase order" {
		t.Fatalf("got %q", got)
	}
	if got := humanizeRecordType(""); got != "A request" {
		t.Fatalf("got %q", got)
	}
	for in, want := range map[string]string{
		"POSApproval": "POS approval", "pos_approval": "POS approval", "PurchaseOrder": "Purchase order",
		"workflow_run": "Workflow run", "LeaveRequest": "Leave request",
	} {
		if got := humanizeRecordType(in); got != want {
			t.Fatalf("humanizeRecordType(%q) = %q, want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		recordType string
		amount     float64
		currency   string
		want       string
	}{
		{"POSApproval", 1234.5, "EGP", "EGP 1,234.50"},
		{"purchase_order", 950, "", "950.00"},
		{"leave_request", 3, "EGP", "3 days"},
		{"timesheet", 1, "EGP", "1 hour"},
	} {
		if got := approvalAmountLabel(c.recordType, c.amount, c.currency); got != c.want {
			t.Fatalf("approvalAmountLabel(%q, %v) = %q, want %q", c.recordType, c.amount, got, c.want)
		}
	}
}

func TestApprovalRequestersPreferChainSnapshot(t *testing.T) {
	if got := approvalRequesters(map[string]any{"created_by_id": "u1"}); !slices.Equal(got, []string{"u1"}) {
		t.Fatalf("got %v", got)
	}
	// A rule request records who submitted it and who entered its record;
	// both hear how it was decided, not only the row's creator.
	rule := map[string]any{"created_by_id": "u1", "raw_payload": map[string]any{"requester_ids": []any{"u1", "u-clerk", " "}}}
	if got := approvalRequesters(rule); !slices.Equal(got, []string{"u1", "u-clerk"}) {
		t.Fatalf("rule request requesters = %v", got)
	}
}

// Every approval notification links to its request in the inbox and carries
// the keys and parameters the client translates it from; the English text
// stays as the fallback.
func TestApprovalNotificationCopyIsTranslatable(t *testing.T) {
	if got := approvalLink("PurchaseOrder", "apr-9"); got != "/operations/approvals?record=apr-9" {
		t.Fatalf("link = %q", got)
	}
	if got := approvalLink("POSApproval", "apr-9"); got != "/pos/approvals?record=apr-9" {
		t.Fatalf("till request link = %q", got)
	}
	text := approvalNotifier{}.approvalCopy(context.Background(), map[string]any{
		"record_type": "PurchaseOrder", "reference": "PO-12", "amount": 1500.0,
	})
	if text.record != "Purchase order" || text.message != "PO-12 · 1,500.00" {
		t.Fatalf("copy = %+v", text)
	}
	want := map[string]any{"record_type": "purchase_order", "record": "Purchase order", "reference": "PO-12",
		"amount": "1,500.00", "amount_value": 1500.0, "amount_kind": "money"}
	if !reflect.DeepEqual(text.params, want) {
		t.Fatalf("params = %#v, want %#v", text.params, want)
	}
	if text.messageKey("") != "notifications.approval.message" || text.messageKey("late") != "notifications.approval.messageWithReason" {
		t.Fatalf("message keys = %q / %q", text.messageKey(""), text.messageKey("late"))
	}
	till := approvalNotifier{}.approvalCopy(context.Background(), map[string]any{
		"record_type": "POSApproval", "reference": "Discount · Register 1 · Karim", "amount": 62.5,
	})
	if till.record != "Discount of 62.50" || till.params["record"] != till.record || till.message != "Discount · Register 1 · Karim · 62.50" {
		t.Fatalf("till copy = %+v", till)
	}
	leave := approvalNotifier{}.approvalCopy(context.Background(), map[string]any{"record_type": "leave_request", "amount": 3.0})
	if leave.params["amount_kind"] != "days" || leave.message != "Leave request · 3 days" {
		t.Fatalf("leave copy = %+v", leave)
	}
}
