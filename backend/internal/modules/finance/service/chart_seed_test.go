package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Every posting symbol defaults to an account of the standard chart of its type.
func TestStandardAccountSymbolsAreInTheChart(t *testing.T) {
	codes := map[string]bool{}
	prev := ""
	for _, a := range standardChart {
		if codes[a.Code] || a.Code <= prev {
			t.Fatalf("codes must be unique and ascending: %s after %s", a.Code, prev)
		}
		codes[a.Code], prev = true, a.Code
	}
	for _, p := range postingSymbols {
		found := false
		for _, a := range standardChart {
			if a.Code == p.Code {
				found = a.Type == p.Type
			}
		}
		if !found {
			t.Fatalf("posting symbol %q defaults to %s, which is not a %s account of the standard chart", p.Symbol, p.Code, p.Type)
		}
	}
}

// Loading the chart adds every standard account once, fills the posting
// profile from it without replacing what the company set, and a second load
// adds nothing.
func TestSeedChartOfAccounts(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{"id": "own", "tenant_id": "t1", "company_id": "c1", "account_code": "1000", "account_name": "Till", "account_type": "asset", "account_subtype": "cash"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"bank": "own"}}
	svc, ctx := newHookTestService(t, mock, finance)

	out, err := svc.SeedChartOfAccounts(ctx, types.SeedChartOfAccountsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Created != len(standardChart)-1 || out.Skipped != 1 {
		t.Fatalf("created %d skipped %d, want %d/1", out.Created, out.Skipped, len(standardChart)-1)
	}
	rows, _, err := crud.NewCRUDPort(mock).List(ctx, "Account", map[string]any{"company_id": "c1", "account_code": "2200"}, 5, 0)
	if err != nil || len(rows) != 1 || rows[0]["account_subtype"] != "tax_payable" {
		t.Fatalf("sales tax payable = %+v, %v", rows, err)
	}
	if finance.accountsByType["sales_tax_payable"] != rows[0]["id"] || finance.accountsByType["cash"] != "own" || finance.accountsByType["bank"] != "own" {
		t.Fatalf("posting profile = %v", finance.accountsByType)
	}
	for _, p := range postingSymbols {
		if finance.accountsByType[p.Symbol] == "" {
			t.Fatalf("symbol %s is not mapped", p.Symbol)
		}
	}
	again, err := svc.SeedChartOfAccounts(ctx, types.SeedChartOfAccountsRequest{})
	if err != nil || again.Created != 0 {
		t.Fatalf("second load = %+v, %v", again, err)
	}
}

// The Egypt pack's chart has a system account of every subtype the standard
// chart's system accounts have, pairs each subtype with its standard type, and
// maps every posting symbol to an account of the symbol's type.
func TestEgyptChartCoversThePostingEngine(t *testing.T) {
	eg := localepack.Egypt()
	byCode := map[string]localepack.Account{}
	systemSubtypes := map[string]bool{}
	for _, a := range eg.Accounts {
		byCode[a.Code] = a
		if a.System {
			systemSubtypes[a.Subtype] = true
		}
		if want, known := accountSubtypeTypes[a.Subtype]; !known || want != a.Type {
			t.Errorf("account %s: subtype %s is not a %s subtype of the chart", a.Code, a.Subtype, a.Type)
		}
	}
	for _, a := range standardChart {
		if a.System && !systemSubtypes[a.Subtype] {
			t.Errorf("no system account of subtype %s", a.Subtype)
		}
	}
	codes := map[string]string{}
	for _, p := range eg.PostingAccounts {
		codes[p.Symbol] = p.Code
	}
	for _, p := range postingSymbols {
		if a, ok := byCode[codes[p.Symbol]]; !ok || a.Type != p.Type {
			t.Errorf("posting symbol %s maps to %q, not a %s account of the chart", p.Symbol, codes[p.Symbol], p.Type)
		}
	}
}

// An Egyptian company loads the Egypt pack's bilingual chart and posting
// accounts; a second load adds nothing.
func TestSeedChartOfAccountsForAnEgyptianCompany(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "country": "Egypt", "currency": "EGP"})
	finance := &stubFinanceRepo{}
	svc, ctx := newHookTestService(t, mock, finance)

	out, err := svc.SeedChartOfAccounts(ctx, types.SeedChartOfAccountsRequest{})
	eg := localepack.Egypt()
	if err != nil || out.Created != len(eg.Accounts) || out.Skipped != 0 {
		t.Fatalf("load = %+v, %v; want %d accounts", out, err, len(eg.Accounts))
	}
	port := crud.NewCRUDPort(mock)
	for _, code := range []string{"1000", "2200"} {
		rows, _, err := port.List(ctx, "Account", map[string]any{"company_id": "c1", "account_code": code}, 5, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("account %s = %+v, %v", code, rows, err)
		}
		for _, a := range eg.Accounts {
			if a.Code == code && rows[0]["account_name"] != a.Name() {
				t.Fatalf("account %s is named %v, want %s", code, rows[0]["account_name"], a.Name())
			}
		}
		if code == "2200" && finance.accountsByType["sales_tax_payable"] != rows[0]["id"] {
			t.Fatalf("sales tax payable maps to %s, want %v", finance.accountsByType["sales_tax_payable"], rows[0]["id"])
		}
	}
	for _, p := range postingSymbols {
		if finance.accountsByType[p.Symbol] == "" {
			t.Fatalf("symbol %s is not mapped", p.Symbol)
		}
	}
	again, err := svc.SeedChartOfAccounts(ctx, types.SeedChartOfAccountsRequest{})
	if err != nil || again.Created != 0 || again.Skipped != len(eg.Accounts) {
		t.Fatalf("second load = %+v, %v", again, err)
	}
}

// An account is linked to its parent even when the chart lists the parent
// after it: parents are created first.
func TestLoadChartLinksParentsListedLater(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	account := func(code, parent string) chartAccount {
		return chartAccount{standardAccount: standardAccount{Code: code, Name: "Cash " + code, Type: "asset", Subtype: "cash"}, Parent: parent}
	}
	chart := []chartAccount{account("1111", "1110"), account("1110", "1100"), account("1100", ""), account("1120", "1100")}

	out, err := svc.loadChart(ctx, "t1", "c1", chart, nil)
	if err != nil || out.Created != len(chart) {
		t.Fatalf("load = %+v, %v", out, err)
	}
	port := crud.NewCRUDPort(mock)
	ids := map[string]string{}
	parents := map[string]any{}
	for _, a := range chart {
		rows, _, err := port.List(ctx, "Account", map[string]any{"company_id": "c1", "account_code": a.Code}, 5, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("account %s = %+v, %v", a.Code, rows, err)
		}
		ids[a.Code], parents[a.Code] = crud.Stringify(rows[0]["id"]), rows[0]["parent_id"]
	}
	for _, a := range chart {
		if a.Parent == "" {
			if parents[a.Code] != nil {
				t.Errorf("top-level account %s has parent %v", a.Code, parents[a.Code])
			}
			continue
		}
		if parents[a.Code] != ids[a.Parent] {
			t.Errorf("account %s has parent %v, want %s (%s)", a.Code, parents[a.Code], a.Parent, ids[a.Parent])
		}
	}
}
