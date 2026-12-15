package postgres

import "testing"

func TestSanitizeColumnName(t *testing.T) {
	if sanitizeColumnName("valid_col") != "valid_col" {
		t.Fatal()
	}
	if sanitizeColumnName("  valid_col  ") != "valid_col" {
		t.Fatal()
	}
	if sanitizeColumnName("bad;drop") != "" {
		t.Fatal()
	}
	if sanitizeColumnName("") != "" {
		t.Fatal()
	}
}
