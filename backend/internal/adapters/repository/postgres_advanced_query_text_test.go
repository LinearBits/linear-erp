package repository

import (
	"context"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type allColumnsChecker struct{}

func (allColumnsChecker) tableHasColumn(context.Context, string, string) bool { return true }

// starts_with/ends_with compare text, never a LIKE pattern built from the
// value: "50%" must not match "500".
func TestBuildCustomRuleFragment_PrefixSuffixAreLiteral(t *testing.T) {
	for _, op := range []string{"starts_with", "ends_with"} {
		frag, args, ok := buildCustomRuleFragment("name", op, "50%", "", 1, nil)
		if !ok || strings.Contains(frag, "LIKE") || len(args) != 1 || args[0] != "50%" {
			t.Fatalf("%s: frag=%q args=%v ok=%v", op, frag, args, ok)
		}
	}
}

func TestCheckValueListSize(t *testing.T) {
	vals := make([]any, maxRuleListValues+1)
	for i := range vals {
		vals[i] = i
	}
	if err := checkValueListSize("status", vals); err == nil {
		t.Fatal("an in-list over the cap must be refused")
	}
	if err := checkValueListSize("status", vals[:maxRuleListValues]); err != nil {
		t.Fatalf("an in-list at the cap is fine: %v", err)
	}
}

// A rule or facet the server cannot apply used to be skipped, and the list
// came back whole as if it had been filtered.
func TestAdvancedQueryRefusesARuleItCannotApply(t *testing.T) {
	ctx := context.Background()
	for name, query := range map[string]map[string]any{
		"field that is not a column name": {"custom_rules": []any{map[string]any{"field": "name) OR 1=1--", "operator": "equals", "value": "x"}}},
		"secret field":                    {"custom_rules": []any{map[string]any{"field": "password_hash", "operator": "equals", "value": "x"}}},
		"unknown operator":                {"custom_rules": []any{map[string]any{"field": "name", "operator": "frobnicate", "value": "x"}}},
		"facet that is not a column name": {"facets": map[string]any{"a b": []any{"x"}}},
	} {
		if _, _, err := buildAdvancedQuerySQL(ctx, allColumnsChecker{}, "products", query, 1, nil); !apperr.IsBadRequest(err) {
			t.Errorf("%s: err = %v, want a bad request", name, err)
		}
	}
	// A blank rule row of the filter builder is no rule.
	sql, _, err := buildAdvancedQuerySQL(ctx, allColumnsChecker{}, "products",
		map[string]any{"custom_rules": []any{map[string]any{"field": "", "operator": "equals"}}}, 1, nil)
	if err != nil || sql != "" {
		t.Errorf("blank rule: sql = %q, err = %v", sql, err)
	}
}
