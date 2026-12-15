package openapicontract

import "testing"

func TestResolvePathParamReusesCreatedSnakeCaseID(t *testing.T) {
	r := NewRegistry(nil)
	r.RecordCreatedID("Sale", "sale-123")

	if got := r.ResolvePathParam("sale_id", ""); got != "sale-123" {
		t.Fatalf("ResolvePathParam(sale_id) = %q, want sale-123", got)
	}
}

func TestResolvePathParamNormalizesCompoundForeignKey(t *testing.T) {
	r := NewRegistry(nil)
	r.RecordCreatedID("PurchaseOrder", "po-123")

	if got := r.ResolvePathParam("purchase_order_id", ""); got != "po-123" {
		t.Fatalf("ResolvePathParam(purchase_order_id) = %q, want po-123", got)
	}
}

func TestResolveReferenceIDUsesSeedAliases(t *testing.T) {
	r := NewRegistry(map[string]string{
		"userID":     "user-123",
		"employeeID": "employee-123",
	})

	if got, ok := r.ResolveReferenceID("user"); !ok || got != "user-123" {
		t.Fatalf("ResolveReferenceID(user) = %q, %v", got, ok)
	}
	if got, ok := r.ResolveReferenceID("employee"); !ok || got != "employee-123" {
		t.Fatalf("ResolveReferenceID(employee) = %q, %v", got, ok)
	}
}

func TestReferenceIDIsNotUsedForEntityItemPath(t *testing.T) {
	r := NewRegistry(nil)
	r.RecordReferenceID("user", "fixture-user")

	if got := r.ResolvePathParam("id", "user"); got != fallbackPlaceholderID {
		t.Fatalf("fixture reference leaked into entity mutation path: %q", got)
	}
	if got, ok := r.ResolveReferenceID("user"); !ok || got != "fixture-user" {
		t.Fatalf("ResolveReferenceID(user) = %q, %v", got, ok)
	}
}
