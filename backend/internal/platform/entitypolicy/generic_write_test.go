package entitypolicy

import (
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestPrepareGenericCreate(t *testing.T) {
	payload := map[string]any{
		"name": "C", "tenant_id": "t-other", "created_by": "u-forged",
		"account_balance": 500, "store_credit_balance": 20,
	}
	if err := PrepareGenericCreate("Customer", payload); err != nil {
		t.Fatalf("customer create: %v", err)
	}
	for _, f := range []string{"tenant_id", "created_by", "account_balance", "store_credit_balance"} {
		if _, ok := payload[f]; ok {
			t.Errorf("%s must be stripped from a generic create", f)
		}
	}
	if payload["name"] != "C" {
		t.Fatal("business fields must be kept")
	}
	if err := PrepareGenericCreate("LeaveRequest", map[string]any{"status": "approved"}); err == nil {
		t.Fatal("a leave request cannot be created approved")
	}
}

func TestPrepareGenericUpdate(t *testing.T) {
	stored := map[string]any{"status": "pending", "company_id": "c1"}
	patch := map[string]any{"status": "pending", "company_id": "c2", "reason": "x"}
	if err := PrepareGenericUpdate("LeaveRequest", stored, patch); err != nil {
		t.Fatalf("echoed status must pass: %v", err)
	}
	if _, ok := patch["company_id"]; ok {
		t.Fatal("company_id must be stripped from a generic update")
	}
	if err := PrepareGenericUpdate("LeaveRequest", stored, map[string]any{"status": "approved"}); err == nil {
		t.Fatal("approving through a generic update must be refused")
	}
	if err := PrepareGenericUpdate("Customer", map[string]any{"account_balance": 0}, map[string]any{"account_balance": 99}); err == nil {
		t.Fatal("a receivable balance cannot be edited directly")
	}
}

func TestCheckGenericDelete(t *testing.T) {
	cases := []struct {
		entity, status string
		wantErr        bool
	}{
		{"PurchaseOrder", "draft", false},
		{"PurchaseOrder", "cancelled", true},
		{"PurchaseOrder", "submitted", true},
		{"PurchaseOrder", "approved", true},
		{"PurchaseOrder", "received", true},
		{"LeaveRequest", "approved", true},
		{"PayrollRun", "draft", true},
		{"Product", "active", false},
		{"Budget", "", false},
		{"FiscalPeriod", "open", false},
		{"FiscalPeriod", "closed", true},
		{"FiscalPeriod", "locked", true},
		{"Invoice", "cancelled", true},
	}
	for _, tc := range cases {
		err := CheckGenericDelete(tc.entity, map[string]any{"status": tc.status})
		if (err != nil) != tc.wantErr {
			t.Errorf("%s in %q: err=%v wantErr=%v", tc.entity, tc.status, err, tc.wantErr)
		}
	}
}

func TestCheckGenericArchive(t *testing.T) {
	for _, status := range []string{"active", "suspended"} {
		if err := CheckGenericArchive("Vendor", map[string]any{"status": status}); err != nil {
			t.Errorf("archiving a %s vendor: %v", status, err)
		}
		if err := CheckGenericDelete("Vendor", map[string]any{"status": status}); err == nil {
			t.Errorf("deleting a %s vendor must stay refused", status)
		}
	}
	err := CheckGenericArchive("PurchaseOrder", map[string]any{"status": "approved"})
	if !apperr.IsConflict(err) || !strings.Contains(err.Error(), "cannot be archived") {
		t.Fatalf("archiving an approved order: %v, want an archive conflict", err)
	}
}

func TestCheckGenericStatusChangeCreateShapes(t *testing.T) {
	payload := map[string]any{"status": "  "}
	if err := CheckGenericStatusChange("PurchaseOrder", nil, payload); err != nil {
		t.Fatalf("blank status: %v", err)
	}
	if _, ok := payload["status"]; ok {
		t.Fatal("a blank status must be dropped so the default applies")
	}
	if err := CheckGenericStatusChange("PurchaseOrder", nil, map[string]any{"status": true}); err == nil {
		t.Fatal("a non-string status must be refused")
	}
}

func TestHasStateDependentWriteRules(t *testing.T) {
	for entity, want := range map[string]bool{"PurchaseOrder": true, "Customer": true, "Coupon": true, "Product": false} {
		if got := HasStateDependentWriteRules(entity); got != want {
			t.Errorf("%s: got %v want %v", entity, got, want)
		}
	}
}
