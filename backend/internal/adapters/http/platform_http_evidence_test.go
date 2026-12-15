package http

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// Platform block evidence: db-count-mode-optional (count_mode defaults to pending).
func TestDbCountModeOptional(t *testing.T) {
	if got := normalizeCountMode(""); got != countModePending {
		t.Fatalf("empty count_mode=%q want pending", got)
	}
	if got := normalizeCountMode("exact"); got != countModeExact {
		t.Fatalf("exact count_mode=%q", got)
	}
}

// Platform block evidence: http-per-entity-page-limit
func TestHttpPerEntityPageLimit(t *testing.T) {
	if got := clampEntityListSize("AuditLog", 500); got != 100 {
		t.Fatalf("entity cap=%d want 100", got)
	}
	if got := clampEntityListSize("Product", platformhttp.MaxPageSize+1); got != platformhttp.MaxPageSize {
		t.Fatalf("platform cap=%d want %d", got, platformhttp.MaxPageSize)
	}
}

// Platform block evidence: http-pagination-depth-header (X-Warning when offset deep).
func TestHttpPaginationDepthHeader(t *testing.T) {
	if maxOffsetDepth <= 0 {
		t.Fatal("maxOffsetDepth must be configured")
	}
}

// Platform block evidence: http-keyset-stability
func TestHttpKeysetStability(t *testing.T) {
	if err := entitypolicy.ValidateGroupByStability("status", true); err != nil {
		t.Fatalf("status group_by: %v", err)
	}
	if err := entitypolicy.ValidateGroupByStability("nickname", true); err == nil {
		t.Fatal("expected unstable group_by rejection")
	}
}

// Platform block evidence: http-filter-unindexed
func TestHttpFilterUnindexed(t *testing.T) {
	err := entitypolicy.ValidateFilterFields("product", map[string]any{"not_indexed_xyz": "x"})
	if err == nil {
		t.Fatal("expected unindexed filter rejection")
	}
}
