package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateJournalAccountLabels(t *testing.T) {
	root := t.TempDir()
	financeDir := filepath.Join(root, "development", "finance")
	if err := os.MkdirAll(financeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(financeDir, "chart_of_accounts.json"), []byte(`[{"id":"account-1","tenant_id":"tenant-1","company_id":"company-1","account_code":"1000","account_name":"Cash on Hand"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(financeDir, "journals.json")
	for _, tc := range []struct {
		name, line, want string
	}{
		{"matching account", `{"account_id":"account-1","account_code":"1000","account_name":"Cash on Hand"}`, ""},
		{"wrong code", `{"account_id":"account-1","account_code":"1010","account_name":"Cash on Hand"}`, "account_code"},
		{"wrong name", `{"account_id":"account-1","account_code":"1000","account_name":"Bank Account"}`, "account_name"},
		{"missing account", `{"account_id":"missing","account_code":"1000","account_name":"Cash on Hand"}`, "not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			journal := `[{"id":"journal-1","tenant_id":"tenant-1","company_id":"company-1","entries":[` + tc.line + `]}]`
			if err := os.WriteFile(path, []byte(journal), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateJournalAccountLabels(root, "development")
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q error, got %v", tc.want, err)
			}
		})
	}
}
