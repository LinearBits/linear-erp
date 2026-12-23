package service

import (
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// importTarget is a kind of record a file can bring in.
type importTarget struct {
	// match are the fields that can tell that a row is about a record that is
	// already there.
	match []string
	// codes and contacts are the fields no two records may share. A record that
	// is archived instead of deleted gives them up, so the corrected file can
	// bring it in again.
	codes, contacts []string
	// close is what a record needs before it can be archived.
	close map[string]any
}

// importTargets are the lists of the import wizard. A record that moves money
// or stock is not among them: it has rules an import would go around.
var importTargets = map[string]importTarget{
	"Customer":       {match: []string{"email", "phone", "mobile", "tax_id", "full_name"}, contacts: []string{"phone"}},
	"Vendor":         {match: []string{"vendor_code", "email", "tax_id", "name"}, codes: []string{"vendor_code"}},
	"Employee":       {match: []string{"employee_number", "email", "phone", "full_name"}, codes: []string{"employee_number"}, contacts: []string{"email"}, close: map[string]any{"employment_status": "terminated"}},
	"Department":     {match: []string{"code", "name"}, codes: []string{"code"}},
	"Product":        {match: []string{"sku", "barcode", "name"}, codes: []string{"sku"}, contacts: []string{"barcode"}},
	"Category":       {match: []string{"code", "name"}},
	"Brand":          {match: []string{"code", "name"}, codes: []string{"code"}},
	"Warehouse":      {match: []string{"code", "name"}, codes: []string{"code"}},
	"CustomerGroup":  {match: []string{"name"}},
	"BookingService": {match: []string{"name"}},
	"Project":        {match: []string{"name"}},
}

// targetName returns the entity's own spelling, or "" when no import brings
// it in.
func targetName(entity string) string {
	for name := range importTargets {
		if strings.EqualFold(name, strings.TrimSpace(entity)) {
			return name
		}
	}
	return ""
}

func canMatchOn(entity, field string) bool {
	return slices.Contains(importTargets[entity].match, field)
}

// ownerOf is the module that serves the entity, or "" when none declares it.
func ownerOf(entity string) string {
	for _, manifest := range pluginkit.All() {
		for _, declared := range manifest.Entities {
			if entitypolicy.NormalizeEntity(declared.Name) == entitypolicy.NormalizeEntity(entity) {
				return manifest.ID
			}
		}
	}
	return ""
}
