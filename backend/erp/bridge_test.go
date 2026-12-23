package erp

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	trainingservice "github.com/LinearBits/linear-erp/internal/modules/training/service"
)

func TestClientErrorAndPermissionsHash(t *testing.T) {
	ce := &ClientError{Status: http.StatusConflict, Message: "host taken"}
	if ce.Error() != "host taken" {
		t.Fatalf("ClientError.Error() = %q, want %q", ce.Error(), "host taken")
	}
	h1 := shortPermissionsHash("tenant_admin", "tenant_admin", "r1")
	h2 := shortPermissionsHash("tenant_admin", "tenant_admin", "r2")
	if len(h1) != 8 || h1 == h2 {
		t.Fatalf("unexpected permissions hashes: %q vs %q", h1, h2)
	}
}

func TestResolveMigrationsDirExplicitAndFallback(t *testing.T) {
	dir := t.TempDir()
	if got := ResolveMigrationsDir("  " + dir + "  "); got != dir {
		t.Fatalf("explicit dir = %q, want %q", got, dir)
	}
	if _, err := os.Stat(ResolveMigrationsDir("")); err != nil {
		t.Fatalf("auto-resolved migrations dir does not exist: %v (cwd=%s)", err, filepath.Clean("."))
	}
}

func TestStrongestRoleRanksByPrivilege(t *testing.T) {
	cases := []struct {
		roles    []string
		fallback string
		want     string
	}{
		{[]string{"viewer", "tenant_admin"}, "viewer", "tenant_admin"},
		{[]string{"manager", "company_admin"}, "", "company_admin"},
		{[]string{"cashier"}, "tenant_admin", "cashier"},
		{nil, "manager", "manager"},
		{[]string{"", " "}, "viewer", "viewer"},
	}
	for _, tc := range cases {
		if got := strongestRole(tc.roles, tc.fallback); got != tc.want {
			t.Errorf("strongestRole(%v, %q) = %q, want %q", tc.roles, tc.fallback, got, tc.want)
		}
	}
}

func TestSelectSearchCompanies_PrioritizesDefaultAndCaps(t *testing.T) {
	ws := WorkspaceSummary{
		TenantID:         "t1",
		DefaultCompanyID: "c4",
		Companies: []CompanySummary{
			{ID: "c1"}, {ID: "c2"}, {ID: "c3"}, {ID: "c4"}, {ID: "c5"},
		},
	}
	got := selectSearchCompanies(ws, 3)
	want := []string{"c4", "c1", "c2"}
	if !slices.Equal(got, want) {
		t.Fatalf("selectSearchCompanies = %v, want %v", got, want)
	}
}

func TestLearnLinkedProfileIDsQuery_UsesUnionAndKeysetLimit(t *testing.T) {
	if strings.Contains(trainingservice.LearnLinkedProfileIDsQuery, "u.employee_id = emp.id OR emp.user_id = u.id") {
		t.Fatal("LearnLinkedProfileIDs must not use index-defeating OR join")
	}
	for _, want := range []string{"UNION", "u.employee_id = emp.id", "u.id = emp.user_id", "u.pad_profile_id::text > $2::text", "LIMIT $3"} {
		if !strings.Contains(trainingservice.LearnLinkedProfileIDsQuery, want) {
			t.Fatalf("LearnLinkedProfileIDsQuery missing %q", want)
		}
	}
}
