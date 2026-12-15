package entitypolicy

import "testing"

func TestIsAllowedSortField_Defaults(t *testing.T) {
	if !IsAllowedSortField("product", "created_at") {
		t.Fatal("created_at should be allowed")
	}
	if IsAllowedSortField("product", "custom_attr") {
		t.Fatal("custom_attr should be rejected")
	}
}

func TestValidateFilterFields_RejectsUnknown(t *testing.T) {
	err := ValidateFilterFields("product", map[string]any{"foo_bar": "x"})
	if err == nil {
		t.Fatal("expected unindexed filter rejection")
	}
}

func TestValidateGroupByStability(t *testing.T) {
	if err := ValidateGroupByStability("status", true); err != nil {
		t.Fatal(err)
	}
	if err := ValidateGroupByStability("nickname", true); err == nil {
		t.Fatal("expected unstable group_by rejection")
	}
}

func TestValidateFilterFields_UserRole_allowsAuthUserAndActive(t *testing.T) {
	Register("userrole", Behavior{
		TenantScoped:  true,
		CompanyScoped: false,
		AllowedFilterFields: MergeDefaultFilterFields(
			"auth_user_id", "user_id", "is_active", "role_id", "role_type", "role_name", "base_role_type",
		),
	})
	err := ValidateFilterFields("UserRole", map[string]any{
		"auth_user_id": map[string]any{"$in": []string{"u1"}},
		"is_active":    true,
	})
	if err != nil {
		t.Fatalf("expected auth_user_id and is_active to be allowed for UserRole: %v", err)
	}
	allowed := AllowedFilterFields("UserRole")
	for _, field := range []string{"auth_user_id", "is_active", "role_name", "base_role_type", "status"} {
		found := false
		for _, a := range allowed {
			if a == field {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected %q in UserRole AllowedFilterFields, got %v", field, allowed)
		}
	}
}

func TestValidateFilterFields_skipsJSONBPathKeys(t *testing.T) {
	err := ValidateFilterFields("document", map[string]any{
		"raw_payload.is_rfq":           true,
		"metadata.suspicious_activity": true,
		"metadata":                     map[string]any{"key": "val"},
		"raw_payload->>'product_id'":   "x",
	})
	if err != nil {
		t.Fatalf("expected JSONB path keys to be skipped: %v", err)
	}
}

func TestMergeDefaultFilterFields_dedupes(t *testing.T) {
	got := MergeDefaultFilterFields("tenant_id", "auth_user_id", "auth_user_id")
	if len(got) != len(DefaultIndexedFilterFields)+1 {
		t.Fatalf("expected defaults plus one extra, got %d fields", len(got))
	}
}

// BWC-109: finance invoice list paths reject unindexed filter fields fail-closed.
func TestValidateFilterFields_Invoice_RejectsUnindexedField(t *testing.T) {
	Register("invoice", Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		AllowedFilterFields: MergeDefaultFilterFields(
			"supplier_id", "customer_id", "invoice_date", "invoice_number", "invoice_type", "sale_id",
		),
	})
	err := ValidateFilterFields("Invoice", map[string]any{"custom_metadata_tag": "urgent"})
	if err == nil {
		t.Fatal("expected unindexed invoice filter rejection")
	}
}
