// Package ownership maps every ERP table to the suite that owns it: the tables
// plugin manifests declare as entities, plus suites.UnlistedTables for the
// rest. Suite schemas, the cross-suite SQL gate and foreign-key decoupling all
// read this one map.
package suiteownership

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
)

// Owner is the module and suite a table belongs to.
type Owner struct {
	Module string
	Suite  suites.SuiteID
}

// Map is table name (lower case) → owner.
type Map map[string]Owner

// Build combines manifest entities with suites.UnlistedTables. It fails when a
// table has two owners or an owner module is missing from the suite catalog.
func Build(manifests []pluginkit.Manifest) (Map, error) {
	out := make(Map)
	add := func(table, module, source string) error {
		table = strings.ToLower(strings.TrimSpace(table))
		if table == "" {
			return nil
		}
		suite, ok := suites.SuiteForModule(module)
		if !ok {
			return fmt.Errorf("ownership: %s names table %q for module %q, which no suite lists", source, table, module)
		}
		if prev, dup := out[table]; dup && prev.Module != module {
			return fmt.Errorf("ownership: table %q is owned by both %q and %q", table, prev.Module, module)
		}
		out[table] = Owner{Module: module, Suite: suite}
		return nil
	}
	for _, m := range manifests {
		for _, e := range m.Entities {
			if err := add(e.Table, m.ID, "manifest "+m.ID); err != nil {
				return nil, err
			}
		}
	}
	for table, module := range suites.UnlistedTables() {
		if _, declared := out[table]; declared {
			return nil, fmt.Errorf("ownership: table %q is both a manifest entity and listed in suites.tableOwners", table)
		}
		if err := add(table, module, "suites.tableOwners"); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// TablesOf returns the tables owned by suite, sorted.
func (m Map) TablesOf(suite suites.SuiteID) []string {
	var out []string
	for t, o := range m {
		if o.Suite == suite {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// Suite returns the owning suite of table.
func (m Map) Suite(table string) (suites.SuiteID, bool) {
	o, ok := m[strings.ToLower(table)]
	return o.Suite, ok
}

// CrossSuite reports whether a reference from table to refTable crosses a
// suite boundary that decoupling cuts: different owning suites, and the
// referenced table is not the kernel's (tenants, companies and users stay
// referenced directly by every suite).
func (m Map) CrossSuite(table, refTable string) bool {
	from, okFrom := m.Suite(table)
	to, okTo := m.Suite(refTable)
	return okFrom && okTo && from != to && to != suites.SuiteKernel
}
