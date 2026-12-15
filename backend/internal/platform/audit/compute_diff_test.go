package audit

import "testing"

func TestComputeDiff_DetectsChanges(t *testing.T) {
	before := map[string]any{"a": 1, "b": "old"}
	after := map[string]any{"a": 2, "b": "old"}
	cs := computeDiff(before, after)
	if len(cs) != 1 || cs[0].Field != "a" {
		t.Fatalf("%+v", cs)
	}
}

func TestComputeDiff_NoChangesEmpty(t *testing.T) {
	m := map[string]any{"x": 1}
	if len(computeDiff(m, m)) != 0 {
		t.Fatal("expected empty diff")
	}
}

// A patch names only the fields it sets: the stored fields it leaves alone
// are not changes, and must not carry the stored row into the log.
func TestComputeDiff_UntouchedStoredFieldsAreNotChanges(t *testing.T) {
	before := map[string]any{"phone": "1", "salary": 9100.5, "pos_role": "cashier"}
	cs := computeDiff(before, map[string]any{"phone": "2"})
	if len(cs) != 1 || cs[0].Field != "phone" {
		t.Fatalf("only the patched field is a change, got %+v", cs)
	}
}

func TestRedactEntry_KeepsNoPayValues(t *testing.T) {
	entry := RedactEntry(Entry{
		EntityType: "Employee",
		Metadata:   map[string]any{"full_name": "Tarek", "salary": 9100.5, "bank_name": "CIB", "hourly_rate": nil, "salary_type": "monthly"},
		Changes: []ChangeSet{
			{Field: "salary", OldValue: 8000, NewValue: 9100.5},
			{Field: "bank_name", OldValue: nil, NewValue: "CIB"},
			{Field: "social_security_number", OldValue: "29001011234567", NewValue: ""},
			{Field: "job_title", OldValue: "Clerk", NewValue: "Stock clerk"},
		},
	})
	for _, field := range []string{"salary", "bank_name", "salary_type"} {
		if entry.Metadata[field] != redactedValue {
			t.Errorf("metadata %s = %v, want redacted", field, entry.Metadata[field])
		}
	}
	if entry.Metadata["hourly_rate"] != nil {
		t.Errorf("an unset rate stays unset, got %v", entry.Metadata["hourly_rate"])
	}
	if entry.Metadata["full_name"] == redactedValue && entry.Changes[3].NewValue != "Stock clerk" {
		t.Errorf("other fields are kept as before")
	}
	want := [][2]any{{redactedValue, redactedValue}, {nil, redactedValue}, {redactedValue, ""}, {"Clerk", "Stock clerk"}}
	for i, change := range entry.Changes {
		if change.OldValue != want[i][0] || change.NewValue != want[i][1] {
			t.Errorf("%s: got %v -> %v, want %v -> %v", change.Field, change.OldValue, change.NewValue, want[i][0], want[i][1])
		}
	}
}

func TestRedactEntry_PayrollAmountsAndOtherEntities(t *testing.T) {
	assigned := RedactEntry(Entry{EntityType: "EmployeeSalaryComponent", Metadata: map[string]any{"amount": 500, "employee_id": "e1"}})
	if assigned.Metadata["amount"] != redactedValue || assigned.Metadata["employee_id"] != "e1" {
		t.Errorf("assignment amount must be redacted and the employee kept: %+v", assigned.Metadata)
	}
	product := RedactEntry(Entry{EntityType: "Product", Metadata: map[string]any{"amount": 5, "rate": 2}})
	if product.Metadata["amount"] != 5 || product.Metadata["rate"] != 2 {
		t.Errorf("other entities keep their figures: %+v", product.Metadata)
	}
}
