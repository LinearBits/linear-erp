package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateLoyaltyCompanyRefsRejectsCrossCompanyReferences(t *testing.T) {
	seedDataDir := t.TempDir()
	writeScopedSeedFile(t, seedDataDir, "crm/customers.json", `[
		{"id":"foreign-customer","tenant_id":"tenant-1","company_id":"company-2"}
	]`)
	writeScopedSeedFile(t, seedDataDir, loyaltyAccountsFile, `[
		{"id":"account-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"foreign-customer"}
	]`)
	err := validateLoyaltyCompanyRefs(seedDataDir, "development")
	if err == nil || !strings.Contains(err.Error(), "customer_id") || !strings.Contains(err.Error(), "does not resolve") {
		t.Fatalf("expected a cross-company customer_id error, got: %v", err)
	}
}

func TestValidateLoyaltyCompanyRefsRejectsLedgerOnAnotherCompanysAccount(t *testing.T) {
	seedDataDir := t.TempDir()
	writeScopedSeedFile(t, seedDataDir, "crm/customers.json", `[
		{"id":"customer-1","tenant_id":"tenant-1","company_id":"company-1"}
	]`)
	writeScopedSeedFile(t, seedDataDir, loyaltyAccountsFile, `[
		{"id":"account-2","tenant_id":"tenant-1","company_id":"company-2"}
	]`)
	writeScopedSeedFile(t, seedDataDir, loyaltyLedgersFile, `[
		{"id":"row-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","account_id":"account-2"}
	]`)
	err := validateLoyaltyCompanyRefs(seedDataDir, "development")
	if err == nil || !strings.Contains(err.Error(), "account_id") {
		t.Fatalf("expected a cross-company account_id error, got: %v", err)
	}
}

func TestValidateMemberCompanyRefs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		customers string
		tiers     string
		members   string
		wantErr   string
	}{
		{
			name:    "missing customer",
			members: `[{"id":"member-1","tenant_id":"tenant-1","company_id":"company-1","status":"active"}]`,
			wantErr: "customer_id are required",
		},
		{
			name:      "tier in another company",
			customers: `[{"id":"customer-1","tenant_id":"tenant-1","company_id":"company-1"}]`,
			tiers:     `[{"id":"tier-2","tenant_id":"tenant-1","company_id":"company-2"}]`,
			members:   `[{"id":"member-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","membership_tier_id":"tier-2"}]`,
			wantErr:   "membership_tier_id",
		},
		{
			name:      "duplicate normalized member number",
			customers: `[{"id":"customer-1","tenant_id":"tenant-1","company_id":"company-1"},{"id":"customer-2","tenant_id":"tenant-1","company_id":"company-1"}]`,
			members:   `[{"id":"member-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","member_number":"M-1"},{"id":"member-2","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-2","member_number":" m-1 "}]`,
			wantErr:   "duplicate member_number",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seedDataDir := t.TempDir()
			writeScopedSeedFile(t, seedDataDir, membersFile, tc.members)
			if tc.customers != "" {
				writeScopedSeedFile(t, seedDataDir, "crm/customers.json", tc.customers)
			}
			if tc.tiers != "" {
				writeScopedSeedFile(t, seedDataDir, membershipTiersFile, tc.tiers)
			}
			err := validateMemberCompanyRefs(seedDataDir, "development")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateLoyaltyLedgerContinuity(t *testing.T) {
	account := `[{"id":"account-1","tenant_id":"tenant-1","company_id":"company-1","total_points":15}]`
	cases := map[string]struct {
		ledgers string
		wantErr string
	}{
		"continuous, out of order": {ledgers: `[
			{"id":"second","tenant_id":"tenant-1","company_id":"company-1","account_id":"account-1","created_at":"2026-01-02T00:00:00Z","points":5,"balance_after":15},
			{"id":"first","tenant_id":"tenant-1","company_id":"company-1","account_id":"account-1","created_at":"2026-01-01T00:00:00Z","points":10,"balance_after":10}
		]`},
		"broken chain": {ledgers: `[
			{"id":"first","tenant_id":"tenant-1","company_id":"company-1","account_id":"account-1","created_at":"2026-01-01T00:00:00Z","points":10,"balance_after":10},
			{"id":"second","tenant_id":"tenant-1","company_id":"company-1","account_id":"account-1","created_at":"2026-01-02T00:00:00Z","points":5,"balance_after":5}
		]`, wantErr: "does not continue"},
		"account total off its ledger": {ledgers: `[
			{"id":"first","tenant_id":"tenant-1","company_id":"company-1","account_id":"account-1","created_at":"2026-01-01T00:00:00Z","points":10,"balance_after":10}
		]`, wantErr: "does not match its ledger"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			seedDataDir := t.TempDir()
			writeScopedSeedFile(t, seedDataDir, loyaltyAccountsFile, account)
			writeScopedSeedFile(t, seedDataDir, loyaltyLedgersFile, tc.ledgers)
			err := validateLoyaltyLedgerContinuity(seedDataDir, "development")
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateLoyaltyEntryContract(t *testing.T) {
	account := `[{"id":"account-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","status":"active","total_points":10,"total_earned":10,"total_redeemed":0}]`
	base := `{"id":"entry-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","account_id":"account-1","transaction_type":"EARN","points":10,"balance_after":10,"reference_type":"SALE","reference_id":"sale-1"}`
	cases := []struct {
		name    string
		ledgers string
		wantErr string
	}{
		{"valid earn", `[` + base + `]`, ""},
		{"void marker without account", `[{"id":"void-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","transaction_type":"VOID","points":0,"balance_after":0,"reference_type":"SALE","reference_id":"sale-2"}]`, ""},
		{"wrong customer", `[{"id":"entry-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-2","account_id":"account-1","transaction_type":"EARN","points":10,"balance_after":10,"reference_type":"SALE","reference_id":"sale-1"}]`, "account_id must belong"},
		{"bad sign", `[{"id":"entry-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","account_id":"account-1","transaction_type":"REDEEM","points":10,"balance_after":10,"reference_type":"SALE","reference_id":"sale-1"}]`, "REDEEM points must be negative"},
		{"unsupported type", `[{"id":"entry-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","account_id":"account-1","transaction_type":"ADJUST","points":10,"balance_after":10,"reference_type":"SALE","reference_id":"sale-1"}]`, "unsupported transaction_type"},
		{"duplicate canonical reference", `[` + base + `,{"id":"entry-2","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","account_id":"account-1","transaction_type":"EARN","points":5,"balance_after":15,"reference_type":" sale ","reference_id":" sale-1 "}]`, "duplicate logical loyalty reference"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seedDataDir := t.TempDir()
			writeScopedSeedFile(t, seedDataDir, loyaltyAccountsFile, account)
			writeScopedSeedFile(t, seedDataDir, loyaltyLedgersFile, tc.ledgers)
			err := validateLoyaltyEntryContract(seedDataDir, "development")
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateLoyaltyProgramContract(t *testing.T) {
	const active = `{"id":"program-1","tenant_id":"tenant-1","company_id":"company-1","name":"Points","status":"active","is_active":true,"points_per_unit":1,"redemption_rate":0.01}`
	for _, tc := range []struct {
		name     string
		programs string
		wantErr  string
	}{
		{"one active and one inactive", `[` + active + `,{"id":"program-2","tenant_id":"tenant-1","company_id":"company-1","name":"VIP","status":"inactive","is_active":false}]`, ""},
		{"two active in one company", `[` + active + `,{"id":"program-2","tenant_id":"tenant-1","company_id":"company-1","name":"VIP","status":"active","is_active":true}]`, "share one company"},
		{"status flag mismatch", `[{"id":"program-1","tenant_id":"tenant-1","company_id":"company-1","name":"Points","status":"inactive","is_active":true}]`, "is_active must match"},
		{"negative earn rate", `[{"id":"program-1","tenant_id":"tenant-1","company_id":"company-1","name":"Points","status":"active","is_active":true,"points_per_unit":-1}]`, "points_per_unit must be nonnegative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seedDataDir := t.TempDir()
			writeScopedSeedFile(t, seedDataDir, loyaltyProgramsFile, tc.programs)
			err := validateLoyaltyProgramContract(seedDataDir, "development")
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateLoyaltyCustomerBalances(t *testing.T) {
	for name, tc := range map[string]struct {
		customerPoints string
		wantErr        bool
	}{"matches the account": {"15", false}, "differs from the account": {"0", true}} {
		t.Run(name, func(t *testing.T) {
			seedDataDir := t.TempDir()
			writeScopedSeedFile(t, seedDataDir, "crm/customers.json", `[
				{"id":"customer-1","tenant_id":"tenant-1","company_id":"company-1","loyalty_points":`+tc.customerPoints+`},
				{"id":"customer-2","tenant_id":"tenant-1","company_id":"company-1","loyalty_points":0}
			]`)
			writeScopedSeedFile(t, seedDataDir, loyaltyAccountsFile, `[
				{"id":"account-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","total_points":15}
			]`)
			err := validateLoyaltyCustomerBalances(seedDataDir, "development")
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}

func writeScopedSeedFile(t *testing.T, seedDataDir, filename, contents string) {
	t.Helper()
	path := filepath.Join(seedDataDir, "development", filepath.FromSlash(filename))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, path, contents)
}
