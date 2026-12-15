package types

import (
	"strings"
	"testing"
)

func TestValidateScopes_RequiresAtLeastOne(t *testing.T) {
	_, err := ValidateScopes(nil)
	if err == nil || !strings.Contains(err.Error(), "at least one scope is required") {
		t.Fatalf("expected required scope error, got %v", err)
	}
	_, err = ValidateScopes([]string{"", "  "})
	if err == nil {
		t.Fatal("expected error for blank-only scopes")
	}
}

func TestValidateScopes_RejectsUnknown(t *testing.T) {
	_, err := ValidateScopes([]string{ScopeReadSales, "write:unknown"})
	if err == nil || !strings.Contains(err.Error(), "unknown scope") {
		t.Fatalf("expected unknown scope error, got %v", err)
	}
}

func TestValidateScopes_NormalizesAndDedupes(t *testing.T) {
	got, err := ValidateScopes([]string{" READ:sales ", ScopeReadSales, ScopeWriteSales})
	if err != nil {
		t.Fatalf("ValidateScopes: %v", err)
	}
	if len(got) != 2 || got[0] != ScopeReadSales || got[1] != ScopeWriteSales {
		t.Fatalf("unexpected normalized scopes: %#v", got)
	}
}
