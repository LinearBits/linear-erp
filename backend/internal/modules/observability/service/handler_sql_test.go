package service

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRedactObservabilitySQL(t *testing.T) {
	if got := redactObservabilitySQL("  select 1  "); got != "select 1" {
		t.Fatalf("short = %q", got)
	}
	long := make([]byte, 220)
	for i := range long {
		long[i] = 'a'
	}
	got := redactObservabilitySQL(string(long))
	if len(got) <= 200 || got[:200] != string(long[:200]) {
		t.Fatalf("preview = %q", got)
	}
}

func TestObservabilityQueryPage(t *testing.T) {
	window := observabilityQueryPage("2", "10", "")
	if window.Page != 2 || window.PageSize != 10 || window.Offset != 10 || window.FetchLimit != 11 {
		t.Fatalf("window = %+v", window)
	}
	fallback := observabilityQueryPage("bad", "0", "50")
	if fallback.Page != 1 || fallback.PageSize != 50 || fallback.Offset != 0 {
		t.Fatalf("fallback = %+v", fallback)
	}
	huge := observabilityQueryPage(strconv.Itoa(int(^uint(0)>>1)), "200", "")
	if huge.Offset != int(^uint32(0)>>1) || huge.Page != int(^uint32(0)>>1) {
		t.Fatalf("overflowing page must clamp: %+v", huge)
	}
	rows, more := trimObservabilityPage([]int{1, 2, 3}, 2)
	if !more || len(rows) != 2 {
		t.Fatalf("trim = %v more=%v", rows, more)
	}
	if !pgStatStatementsMissing(errString("relation does not exist")) {
		t.Fatal("expected missing extension")
	}
	if parseOptionalRFC3339("") != nil || parseOptionalRFC3339("not-a-time") != nil {
		t.Fatal("invalid timestamps should be ignored")
	}
	parsed := parseOptionalRFC3339("2026-01-02T03:04:05Z")
	if parsed == nil || parsed.UTC().Format(time.RFC3339) != "2026-01-02T03:04:05Z" {
		t.Fatal("expected parsed timestamp")
	}
	query, args := appendLastAnalyzeWindow("SELECT 1", nil, parsed, parsed)
	if !strings.Contains(query, "last_analyze") || len(args) != 2 {
		t.Fatalf("window = %s %#v", query, args)
	}
	boundQuery, boundArgs := appendLastAnalyzeWindow("SELECT 1 WHERE schema = $1", []any{"public"}, parsed, parsed)
	if !strings.Contains(boundQuery, "last_analyze > $2 AND last_analyze < $3") || len(boundArgs) != 3 || boundArgs[0] != "public" {
		t.Fatalf("existing query bindings changed: %s %#v", boundQuery, boundArgs)
	}
	plain, plainArgs := appendLastAnalyzeWindow("SELECT 1", nil, nil, parsed)
	if plain != "SELECT 1" || plainArgs != nil {
		t.Fatal("incomplete window should stay unchanged")
	}
	if deadRowPercent(30, 70) != 30 || deadRowPercent(0, 0) != 0 {
		t.Fatal("dead row percent")
	}
	if bloatSeverity(31) != "critical" || bloatSeverity(30) != "warning" {
		t.Fatal("bloat severity")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
