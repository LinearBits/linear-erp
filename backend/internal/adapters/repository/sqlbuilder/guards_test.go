package sqlbuilder

import "testing"

func TestValidateGroupByCount(t *testing.T) {
	if err := ValidateGroupByCount(nil); err != nil {
		t.Fatal(err)
	}
	if err := ValidateGroupByCount([]string{"status"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateGroupByCount([]string{"status", "id"}); err == nil {
		t.Fatal("expected error for multiple group fields")
	}
}
