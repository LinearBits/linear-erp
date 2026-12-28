package repository

import (
	"context"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestBuildAdvancedQuerySQL_empty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"name": true}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", nil, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if extra != "" {
		t.Fatalf("expected no SQL, got %q", extra)
	}
	if len(args) != 0 {
		t.Fatalf("expected no args, got %v", args)
	}
}

func TestBuildAdvancedQuerySQL_customRules_contains(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"name": true}
	advQuery := map[string]any{
		"custom_rules": []any{
			map[string]any{"field": "name", "operator": "contains", "value": "apple"},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "strpos") {
		t.Fatalf("expected strpos fragment, got %q", extra)
	}
	if len(args) != 1 || args[0] != "apple" {
		t.Fatalf("expected args=[apple], got %v", args)
	}
}

func TestBuildAdvancedQuerySQL_customRules_equals_null(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"status": true}
	advQuery := map[string]any{
		"custom_rules": []any{
			map[string]any{"field": "status", "operator": "equals", "value": ""},
		},
	}
	extra, _, err := buildAdvancedQuerySQL(ctx, ch, "orders", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "IS NULL") {
		t.Fatalf("expected IS NULL for empty value equals, got %q", extra)
	}
}

func TestBuildAdvancedQuerySQL_customRules_isSet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"archived_at": true}
	advQuery := map[string]any{
		"custom_rules": []any{
			map[string]any{"field": "archived_at", "operator": "is_set", "value": nil},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "IS NOT NULL") {
		t.Fatalf("expected IS NOT NULL for is_set, got %q", extra)
	}
	if len(args) != 0 {
		t.Fatalf("is_set should add no args, got %v", args)
	}
}

func TestBuildAdvancedQuerySQL_customRules_in(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"status": true}
	advQuery := map[string]any{
		"custom_rules": []any{
			map[string]any{"field": "status", "operator": "in", "value": []any{"active", "pending"}},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "orders", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "status IN ($1, $2)") {
		t.Fatalf("expected one placeholder per value for the in operator, got %q", extra)
	}
	if len(args) != 2 || args[0] != "active" || args[1] != "pending" {
		t.Fatalf("expected one arg per value, got %v", args)
	}
}

func TestBuildAdvancedQuerySQL_facets(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"category_id": true, "status": true}
	advQuery := map[string]any{
		"facets": map[string]any{
			"status":      []any{"active", "pending"},
			"category_id": []any{"cat-1"},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	// Keys in order; the placeholders carry no cast, so each takes its column's type.
	if !strings.Contains(extra, "category_id IN ($1) AND status IN ($2, $3)") {
		t.Fatalf("expected one placeholder per facet value, got %q", extra)
	}
	if len(args) != 3 || args[0] != "cat-1" || args[1] != "active" || args[2] != "pending" {
		t.Fatalf("expected one arg per facet value, got %v", args)
	}
}

// A facet names no type: "1" is a number on a numeric column, a flag on a
// boolean one and text on a text one. The value goes out as it came and the
// column it is compared with types it.
func TestBuildAdvancedQuerySQL_facets_valuesAreTypedByTheirColumn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"archived": true, "discount_percentage": true}
	advQuery := map[string]any{
		"facets": map[string]any{
			"archived":            []any{true},
			"discount_percentage": []any{"1", 10.0},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "customer_groups", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(extra, "[]") || !strings.Contains(extra, "archived IN ($1) AND discount_percentage IN ($2, $3)") {
		t.Fatalf("expected untyped placeholders, got %q", extra)
	}
	if len(args) != 3 || args[0] != "true" || args[1] != "1" || args[2] != "10" {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildAdvancedQuerySQL_customRules_equalsBoolean_nativeJSON(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"track_inventory": true}
	advQuery := map[string]any{
		"custom_rules": []any{
			map[string]any{
				"field":    "track_inventory",
				"operator": "equals",
				"value":    true,
			},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "track_inventory = $") {
		t.Fatalf("expected boolean equals fragment, got %q", extra)
	}
	b, ok := args[0].(bool)
	if !ok || b != true {
		t.Fatalf("expected bool placeholder arg true, got %T %v", args[0], args[0])
	}
}

func TestBuildAdvancedQuerySQL_customRules_numCompare_withHint(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"stock_quantity": true}
	advQuery := map[string]any{
		"custom_rules": []any{
			map[string]any{
				"field":     "stock_quantity",
				"operator":  "less_than_or_equal",
				"value":     float64(0),
				"fieldType": "number",
			},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "stock_quantity <= $") {
		t.Fatalf("expected numeric lte fragment, got %q", extra)
	}
	if len(args) != 1 || args[0] != float64(0) {
		t.Fatalf("expected [0 float64], got %v", args)
	}
}

func TestBuildAdvancedQuerySQL_facets_unknownColumn_skipped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"status": true}
	advQuery := map[string]any{
		"facets": map[string]any{
			"status":      []any{"active"},
			"nonexistent": []any{"x"},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 1 {
		t.Fatalf("expected 1 arg (only status), got %v", args)
	}
	_ = extra
}

func TestBuildAdvancedQuerySQL_autocompleteFilters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"customer_id": true}
	advQuery := map[string]any{
		"autocomplete_filters": []any{
			map[string]any{"field": "customer_id", "value": "cust-42"},
		},
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "sales", advQuery, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "customer_id = $1") {
		t.Fatalf("expected customer_id = $1, got %q", extra)
	}
	if len(args) != 1 || args[0] != "cust-42" {
		t.Fatalf("expected [cust-42], got %v", args)
	}
}

func TestBuildAdvancedQuerySQL_unsafeColumn_refused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"name": true}
	advQuery := map[string]any{
		"custom_rules": []any{
			map[string]any{"field": "name; DROP TABLE products;--", "operator": "contains", "value": "x"},
		},
	}
	extra, _, err := buildAdvancedQuerySQL(ctx, ch, "products", advQuery, 1, []any{})
	if !apperr.IsBadRequest(err) || extra != "" {
		t.Fatalf("an unsafe column must be refused, got %q, %v", extra, err)
	}
}

func TestSortStrings(t *testing.T) {
	t.Parallel()
	ss := []string{"c", "a", "b"}
	sortStrings(ss)
	if ss[0] != "a" || ss[1] != "b" || ss[2] != "c" {
		t.Fatalf("unexpected sort result: %v", ss)
	}
}

func TestToStringSlice(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in  any
		out []string
	}{
		{[]string{"a", "b"}, []string{"a", "b"}},
		{[]any{"x", "y"}, []string{"x", "y"}},
		{"hello", []string{"hello"}},
		{"", nil},
		{nil, nil},
	}
	for _, c := range cases {
		got := toStringSlice(c.in)
		if len(got) != len(c.out) {
			t.Fatalf("toStringSlice(%v) = %v; want %v", c.in, got, c.out)
		}
		for i := range got {
			if got[i] != c.out[i] {
				t.Fatalf("toStringSlice(%v)[%d] = %q; want %q", c.in, i, got[i], c.out[i])
			}
		}
	}
}

// Rules, facets and autocomplete filters name their column in the request.
// A rule or facet on a secret column is refused; an autocomplete filter on one
// is skipped.
func TestBuildAdvancedQuerySQL_secretColumn_neverReachesSQL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"name": true, "password_hash": true, "token": true, "secret": true}
	for name, advQuery := range map[string]map[string]any{
		"rule":  {"custom_rules": []any{map[string]any{"field": "password_hash", "operator": "starts_with", "value": "x"}}},
		"facet": {"facets": map[string]any{"token": []any{"x"}}},
	} {
		if extra, _, err := buildAdvancedQuerySQL(ctx, ch, "users", advQuery, 1, []any{}); !apperr.IsBadRequest(err) || extra != "" {
			t.Fatalf("%s on a secret column must be refused, got %q, %v", name, extra, err)
		}
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "users", map[string]any{
		"custom_rules":         []any{map[string]any{"field": "name", "operator": "contains", "value": "pat"}},
		"autocomplete_filters": []any{map[string]any{"field": "secret", "value": "x"}},
	}, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(extra, "secret") {
		t.Fatalf("an autocomplete filter on a secret column must be skipped, got %q", extra)
	}
	if !strings.Contains(extra, "name") || len(args) != 1 || args[0] != "pat" {
		t.Fatalf("the rule on an ordinary column must stay: %q %v", extra, args)
	}
}

// The "Ungrouped" bucket of a grouped count is the rows with no value; picking it in a
// facet used to compare the column with the word (a uuid column answered 400/500).
func TestBuildAdvancedQuerySQL_facets_emptyBucketSelectsEmptyRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"brand_id": true}

	only := map[string]any{"facets": map[string]any{"brand_id": []any{"Ungrouped"}}}
	extra, args, err := buildAdvancedQuerySQL(ctx, ch, "products", only, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "NULLIF(brand_id::text, '') IS NULL") || strings.Contains(extra, " IN (") {
		t.Fatalf("expected an empty-value test only, got %q", extra)
	}
	if len(args) != 0 {
		t.Fatalf("the bucket name must not be bound as a value, got %v", args)
	}

	mixed := map[string]any{"facets": map[string]any{"brand_id": []any{"b-1", "Ungrouped"}}}
	extra, args, err = buildAdvancedQuerySQL(ctx, ch, "products", mixed, 1, []any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "(brand_id IN ($1) OR NULLIF(brand_id::text, '') IS NULL)") {
		t.Fatalf("expected value-or-empty, got %q", extra)
	}
	if len(args) != 1 || args[0] != "b-1" {
		t.Fatalf("expected args=[b-1], got %v", args)
	}
}
