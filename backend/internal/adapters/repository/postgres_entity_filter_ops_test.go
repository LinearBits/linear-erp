package repository

import (
	"context"
	"strings"
	"testing"
)

type stubTableColumnChecker map[string]bool

func (s stubTableColumnChecker) tableHasColumn(_ context.Context, _, column string) bool {
	if s == nil {
		return false
	}
	return s[column]
}

func TestBuildTextSearch_emptyQuery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"name": true}
	extra, args, err := buildTextSearch(ctx, ch, "product", "   ", []string{"name"}, 1, []any{"x"})
	if err != nil {
		t.Fatal(err)
	}
	if extra != "" {
		t.Fatalf("expected no SQL fragment, got %q", extra)
	}
	if len(args) != 1 || args[0] != "x" {
		t.Fatalf("args should be unchanged, got %#v", args)
	}
}

func TestBuildTextSearch_skipsUnsafeColumns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{"ok_col": true}
	extra, _, err := buildTextSearch(ctx, ch, "product", "needle", []string{"bad;drop", "ok_col"}, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "ok_col") || strings.Contains(extra, "bad") {
		t.Fatalf("unexpected SQL: %q", extra)
	}
}

func TestBuildTextSearch_noMatchingColumns_returnsEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ch := stubTableColumnChecker{}
	extra, args, err := buildTextSearch(ctx, ch, "product", "x", []string{"name"}, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if extra != "" {
		t.Fatalf("expected empty fragment, got %q", extra)
	}
	if len(args) != 0 {
		t.Fatalf("expected no args appended, got %#v", args)
	}
}

func TestBuildTextSearch_skipsSecretColumns(t *testing.T) {
	t.Parallel()
	ch := stubTableColumnChecker{"name": true, "pin_hash": true}
	extra, _, err := buildTextSearch(context.Background(), ch, "employees", "needle", []string{"pin_hash", "name"}, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(extra, "name") || strings.Contains(extra, "pin_hash") {
		t.Fatalf("unexpected SQL: %q", extra)
	}
}
