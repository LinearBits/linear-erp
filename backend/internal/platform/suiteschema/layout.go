// Package suiteschema reconciles the database with the suite layout: which
// domain suites keep their tables in their own Postgres schema, and whether
// foreign keys between suites are enforced by the database or by the entity
// API. It runs after the migrations, inside one transaction, and only moves or
// changes what differs, so it is safe on every boot.
//
// Every suite keeps its tables in its own schema, with cross-suite foreign keys
// enforced by the database, unless configuration says otherwise. The layout is
// configuration, not a migration, so a populated database can still move one
// suite per release after a backup (docs/DATABASE.md) and move a suite back by
// leaving it out of the list:
//
//	ERP_SUITE_SCHEMAS=automation,analytics   only these suites leave public ("none": every table stays in public; unset: all)
//	ERP_DECOUPLE_SUITE_FKS=1                 move cross-suite foreign keys to entity-API checks (unset: the database keeps them)
package suiteschema

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/suites"
)

const (
	// EnvSuiteSchemas lists the suites whose tables live in their own schema.
	EnvSuiteSchemas = "ERP_SUITE_SCHEMAS"
	// EnvDecoupleFKs turns database-enforced cross-suite foreign keys into
	// entity-API checks.
	EnvDecoupleFKs = "ERP_DECOUPLE_SUITE_FKS"
)

// Layout is the set of suites whose tables live in their own schema.
type Layout map[suites.SuiteID]bool

// ParseLayout reads an ERP_SUITE_SCHEMAS value: empty, "all" or "*" for every
// suite, "none" for no suite, or a comma-separated list of suite IDs (crm-ops,
// crm_ops and crmops all name the CRM suite).
func ParseLayout(raw string) (Layout, error) {
	out := Layout{}
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "none":
		return out, nil
	case "", "all", "*":
		for _, s := range suites.Catalog() {
			out[s.ID] = true
		}
		return out, nil
	}
	for _, part := range strings.Split(value, ",") {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		id := suites.SuiteID(strings.NewReplacer("-", "", "_", "").Replace(token))
		if _, ok := suites.Spec(id); !ok {
			return nil, fmt.Errorf("%s: unknown suite %q (expected all, none, or some of %s)", EnvSuiteSchemas, token, strings.Join(suiteIDs(), ", "))
		}
		out[id] = true
	}
	return out, nil
}

// LayoutFromEnv parses ERP_SUITE_SCHEMAS.
func LayoutFromEnv() (Layout, error) {
	return ParseLayout(os.Getenv(EnvSuiteSchemas))
}

// DecoupleFromEnv reads ERP_DECOUPLE_SUITE_FKS. Unset, the keys stay in the
// database whatever the layout: every suite shares one database, and refguard
// only checks entity-API writes, so module SQL (stock movements, sales,
// invoices) would otherwise write cross-suite references, company keys
// included, that nothing checks. Decoupling is an explicit opt-in.
func DecoupleFromEnv() (bool, error) {
	switch value := strings.ToLower(strings.TrimSpace(os.Getenv(EnvDecoupleFKs))); value {
	case "1", "true", "yes", "on":
		return true, nil
	case "", "0", "false", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("%s: %q is not a yes or no", EnvDecoupleFKs, value)
	}
}

// Full reports whether every suite has its own schema under l.
func (l Layout) Full() bool {
	for _, s := range suites.Catalog() {
		if !l[s.ID] {
			return false
		}
	}
	return true
}

// SchemaFor is where suite's tables belong under l: its own schema when the
// layout names it, otherwise public.
func (l Layout) SchemaFor(suite suites.SuiteID) string {
	if l[suite] {
		return suites.SchemaForSuite(suite)
	}
	return "public"
}

// String lists the suites in catalog order ("" for none).
func (l Layout) String() string {
	var ids []string
	for _, s := range suites.Catalog() {
		if l[s.ID] {
			ids = append(ids, string(s.ID))
		}
	}
	return strings.Join(ids, ",")
}

func suiteIDs() []string {
	var out []string
	for _, s := range suites.Catalog() {
		out = append(out, string(s.ID))
	}
	sort.Strings(out)
	return out
}
