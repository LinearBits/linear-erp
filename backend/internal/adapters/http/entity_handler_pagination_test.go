package http

import (
	"testing"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func TestClampEntityListSize(t *testing.T) {
	t.Parallel()
	cases := []struct {
		entity string
		size   int
		want   int
	}{
		{"Product", 200, 200},
		{"Product", 9999, platformhttp.MaxPageSize},
		{"AuditLog", 250, 100},
		{"AuditLog", 0, platformhttp.DefaultPageSize},
	}
	for _, tc := range cases {
		if got := clampEntityListSize(tc.entity, tc.size); got != tc.want {
			t.Fatalf("clampEntityListSize(%q, %d) = %d, want %d", tc.entity, tc.size, got, tc.want)
		}
	}
}

func TestNormalizeCountMode(t *testing.T) {
	t.Parallel()
	if got := normalizeCountMode("exact"); got != countModeExact {
		t.Fatalf("exact mode = %q", got)
	}
	if got := normalizeCountMode(""); got != countModePending {
		t.Fatalf("empty mode = %q", got)
	}
	if got := normalizeCountMode("unknown"); got != countModePending {
		t.Fatalf("unknown mode = %q", got)
	}
}
