package suiteownership

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
)

func manifest(id string, tables ...string) pluginkit.Manifest {
	m := pluginkit.Manifest{ID: id}
	for _, t := range tables {
		m.Entities = append(m.Entities, pluginkit.Entity{Name: strings.ReplaceAll(t, "_", ""), Table: t})
	}
	return m
}

func TestBuildCombinesManifestsWithUnlistedTables(t *testing.T) {
	owners, err := Build([]pluginkit.Manifest{
		manifest("sales", "sales", "sale_items"),
		manifest("customers", "customers"),
		manifest("auth", "users"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := owners["sale_items"]; got != (Owner{Module: "sales", Suite: suites.SuiteCommerce}) {
		t.Fatalf("sale_items owner = %+v", got)
	}
	if got, ok := owners.Suite("WORKFLOW_SECRETS"); !ok || got != suites.SuiteAutomation {
		t.Fatalf("an unlisted table resolves through suites.tableOwners, got %q %v", got, ok)
	}
	if !owners.CrossSuite("sales", "customers") {
		t.Fatal("commerce → crm-ops is a cross-suite reference")
	}
	if owners.CrossSuite("sales", "users") {
		t.Fatal("a reference to a kernel table is never cut")
	}
	if owners.CrossSuite("sale_items", "sales") {
		t.Fatal("a reference inside one suite is not cross-suite")
	}
	commerce := owners.TablesOf(suites.SuiteCommerce)
	if len(commerce) < 3 || commerce[0] > commerce[len(commerce)-1] {
		t.Fatalf("TablesOf(commerce) = %v, want sorted and including unlisted tables", commerce)
	}
}

func TestBuildRefusesAmbiguousOrUnknownOwners(t *testing.T) {
	if _, err := Build([]pluginkit.Manifest{manifest("sales", "sales"), manifest("pos", "sales")}); err == nil ||
		!strings.Contains(err.Error(), "owned by both") {
		t.Fatalf("two owners must fail, got %v", err)
	}
	if _, err := Build([]pluginkit.Manifest{manifest("not_a_module", "x")}); err == nil ||
		!strings.Contains(err.Error(), "no suite lists") {
		t.Fatalf("an unknown module must fail, got %v", err)
	}
	if _, err := Build([]pluginkit.Manifest{manifest("workflow", "workflow_secrets")}); err == nil ||
		!strings.Contains(err.Error(), "both a manifest entity and listed") {
		t.Fatalf("a table both declared and listed must fail, got %v", err)
	}
}

func TestSearchPathListsPublicThenEverySuiteSchema(t *testing.T) {
	if got := suites.SearchPath(); got != "public, kernel, commerce, supply, finance, people, crm_ops, analytics, automation" {
		t.Fatalf("SearchPath() = %q", got)
	}
	if !suites.IsPinnedPublicTable("erp_schema_migrations") || !suites.IsPinnedPublicTable("schema_migrations") {
		t.Fatal("migration ledgers must stay in public")
	}
	if suites.IsPinnedPublicTable("sales") {
		t.Fatal("a domain table is not pinned")
	}
}
