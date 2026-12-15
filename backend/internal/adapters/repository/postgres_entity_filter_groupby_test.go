package repository

import (
	"context"
	"testing"
)

func TestIsAllowedGroupByField_facetSidebarKeys(t *testing.T) {
	t.Parallel()
	facetKeys := []string{
		"register_name",
		"cashier_name",
		"approval_status",
		"color",
		"currency",
		"inspection_type",
		"payment_terms",
		"promotion_type",
		"template_type",
		"warehouse_name",
		"report_type",
		"category",
		"supplier_name",
	}
	for _, key := range facetKeys {
		if !isAllowedGroupByField(key) {
			t.Errorf("expected facet group_by key %q to be allowed", key)
		}
	}
}

func TestIsAllowedGroupByField_rejectsUnknown(t *testing.T) {
	t.Parallel()
	// The map is only the metadata/raw_payload fallback. Safe names that are
	// real columns are accepted by validateGroupedQueryField without this map.
	for _, key := range []string{"", "budget_type", "department", "raw_payload", "id;drop"} {
		if isAllowedGroupByField(key) {
			t.Errorf("expected %q to stay off the metadata allowlist", key)
		}
	}
}

func TestValidateGroupedQueryField_allowsExistingColumnOutsideAllowlist(t *testing.T) {
	t.Parallel()
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "employees", "employment_status")

	if err := repo.validateGroupedQueryField(context.Background(), "employees", "employment_status"); err != nil {
		t.Fatalf("expected existing column outside the allowlist to be accepted: %v", err)
	}
	if isAllowedGroupByField("employment_status") {
		t.Fatal("employment_status should stay off the metadata allowlist")
	}
}

func TestValidateGroupedQueryField_metadataAllowlist(t *testing.T) {
	t.Parallel()
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "expenses", "metadata")

	if err := repo.validateGroupedQueryField(context.Background(), "expenses", "department"); err == nil {
		t.Fatal("expected a non-column name off the allowlist to be rejected")
	}
	if err := repo.validateGroupedQueryField(context.Background(), "expenses", "status"); err != nil {
		t.Fatalf("expected allowlisted metadata key to be accepted: %v", err)
	}
}

func TestValidateGroupedQueryField_rawPayloadAllowlist(t *testing.T) {
	t.Parallel()
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "legacy", "raw_payload")

	if err := repo.validateGroupedQueryField(context.Background(), "legacy", "category"); err != nil {
		t.Fatalf("expected allowlisted raw_payload key to be accepted: %v", err)
	}
	if err := repo.validateGroupedQueryField(context.Background(), "legacy", "department"); err == nil {
		t.Fatal("expected a non-column name off the allowlist to be rejected")
	}
}

func TestValidateGroupedQueryField_rejectsAllowlistedNameWithoutJsonColumn(t *testing.T) {
	t.Parallel()
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "plain")

	if err := repo.validateGroupedQueryField(context.Background(), "plain", "status"); err == nil {
		t.Fatal("expected an allowlisted name to be rejected when it is not a column and the table has no json payload")
	}
}

func TestValidateGroupedQueryField_rejectsUnsafeIdentifier(t *testing.T) {
	t.Parallel()
	repo := &PostgresEntityRepository{}
	for _, key := range []string{"id;drop", "bad-field"} {
		if err := repo.validateGroupedQueryField(context.Background(), "employees", key); err == nil {
			t.Fatalf("expected %q to be rejected", key)
		}
	}
}

// A grouped page returns its group keys, so a stored secret is never one even
// though it is a real column.
func TestValidateGroupedQueryField_rejectsSecretColumn(t *testing.T) {
	t.Parallel()
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "employees", "pos_pin_hash", "department_id")

	if err := repo.validateGroupedQueryField(context.Background(), "employees", "pos_pin_hash"); err == nil {
		t.Fatal("expected a secret column to be rejected as a group key")
	}
	if err := repo.validateGroupedQueryField(context.Background(), "employees", "department_id"); err != nil {
		t.Fatalf("an ordinary column still groups: %v", err)
	}
}
