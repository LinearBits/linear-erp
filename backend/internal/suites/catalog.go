// Package suites defines the canonical partition of the 56 ERP domain
// modules into 7 composable business suites plus the mandatory platform kernel.
//
// Each suite owns its Go registration package (internal/suites/<suite>) and its
// Postgres schema mapping, allowing Linear ERP to compile, boot, and evolve as
// modular building blocks without microservices overhead.
package suites

import (
	"slices"
)

// SuiteID identifies one of the 7 domain suites or the mandatory kernel.
type SuiteID string

const (
	SuiteKernel     SuiteID = "kernel"
	SuiteCommerce   SuiteID = "commerce"
	SuiteSupply     SuiteID = "supply"
	SuiteFinance    SuiteID = "finance"
	SuitePeople     SuiteID = "people"
	SuiteCRMOps     SuiteID = "crmops"
	SuiteAnalytics  SuiteID = "analytics"
	SuiteAutomation SuiteID = "automation"
)

// SuiteSpec describes a suite's identity, Postgres schema name, and owned modules.
type SuiteSpec struct {
	ID      SuiteID  `json:"id"`
	Title   string   `json:"title"`
	Schema  string   `json:"schema"`
	Core    bool     `json:"core"`
	Modules []string `json:"modules"`
}

var catalog = []SuiteSpec{
	{
		ID:     SuiteKernel,
		Title:  "Platform Kernel",
		Schema: "kernel",
		Core:   true,
		Modules: []string{
			"apikeys",
			"attachments",
			"auth",
			"billing",
			"invitations",
			"observability",
			"platformadmin",
			"system",
		},
	},
	{
		ID:     SuiteCommerce,
		Title:  "Commerce & POS",
		Schema: "commerce",
		Modules: []string{
			"b2b",
			"catalog",
			"giftcards",
			"loyalty",
			"pos",
			"pos_session",
			"promotions",
			"returns",
			"rma",
			"sales",
		},
	},
	{
		ID:     SuiteSupply,
		Title:  "Supply Chain & Inventory",
		Schema: "supply",
		Modules: []string{
			"forecasting",
			"inventory",
			"purchasing",
			"receiving",
			"vendors",
		},
	},
	{
		ID:     SuiteFinance,
		Title:  "Finance & Accounting",
		Schema: "finance",
		Modules: []string{
			"assets",
			"budgeting",
			"finance",
			"tax",
		},
	},
	{
		ID:     SuitePeople,
		Title:  "People & HR",
		Schema: "people",
		Modules: []string{
			"benefits",
			"commissions",
			"hr",
			"payroll",
			"performance",
			"recruitment",
			"scheduling",
			"timesheets",
			"tips",
			"training",
		},
	},
	{
		ID:     SuiteCRMOps,
		Title:  "CRM & Service Operations",
		Schema: "crm_ops",
		Modules: []string{
			"bookings",
			"collaboration",
			"customers",
			"events",
			"knowledge",
			"memberships",
			"reservations",
			"subscriptions",
			"support",
			"ticketing",
			"tickets",
		},
	},
	{
		ID:     SuiteAnalytics,
		Title:  "Analytics & Reporting",
		Schema: "analytics",
		Modules: []string{
			"dashboard",
			"export",
			"reports",
		},
	},
	{
		ID:     SuiteAutomation,
		Title:  "Automation & AI",
		Schema: "automation",
		Modules: []string{
			"ai",
			"edge_functions",
			"templates",
			"webhooks",
			"workflow",
		},
	},
}

var (
	suiteByID      map[SuiteID]SuiteSpec
	suiteByModule  map[string]SuiteID
	schemaByModule map[string]string
)

func init() {
	suiteByID = make(map[SuiteID]SuiteSpec, len(catalog))
	suiteByModule = make(map[string]SuiteID, 64)
	schemaByModule = make(map[string]string, 64)
	for _, spec := range catalog {
		suiteByID[spec.ID] = spec
		for _, mod := range spec.Modules {
			suiteByModule[mod] = spec.ID
			schemaByModule[mod] = spec.Schema
		}
	}
}

// Catalog returns a copy of all configured suite definitions.
func Catalog() []SuiteSpec {
	out := make([]SuiteSpec, len(catalog))
	for i, s := range catalog {
		out[i] = cloneSpec(s)
	}
	return out
}

// Spec returns the suite metadata for id.
func Spec(id SuiteID) (SuiteSpec, bool) {
	s, ok := suiteByID[id]
	return cloneSpec(s), ok
}

func cloneSpec(spec SuiteSpec) SuiteSpec {
	spec.Modules = slices.Clone(spec.Modules)
	return spec
}

// SuiteForModule returns the owning SuiteID for a backend module ID.
func SuiteForModule(moduleID string) (SuiteID, bool) {
	id, ok := suiteByModule[moduleID]
	return id, ok
}

// SchemaForSuite returns the designated Postgres schema name for id.
func SchemaForSuite(id SuiteID) string {
	if s, ok := suiteByID[id]; ok {
		return s.Schema
	}
	return ""
}

// SchemaForModule returns the designated Postgres schema name for a module ID.
func SchemaForModule(moduleID string) string {
	return schemaByModule[moduleID]
}
