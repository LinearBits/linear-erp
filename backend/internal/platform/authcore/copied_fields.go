package authcore

import "maps"

// recordField names a field of a record type.
type recordField struct{ resource, field string }

// copiedFields are the fields that keep a copy of what another record says,
// by canonical resource: where a reply or an order was emailed to. A role that
// hides the original does not read it off the copy. A key of a record's JSON
// column counts as a field of it (see nestedRecordColumns).
var copiedFields = map[string]map[string]recordField{
	"ticketcomments": {"email_to": {"customer", "email"}},
	"purchaseorder":  {"last_email": {"vendor", "email"}},
}

// withCopies adds to the rules of canon on reading its fields the copies whose
// originals the role hides.
func (p *RolePolicy) withCopies(canon string, rules map[string]bool) map[string]bool {
	var out map[string]bool
	for field, original := range copiedFields[canon] {
		if allowed, named := p.FieldPermissions[original.resource][original.field]; !named || allowed {
			continue
		}
		if out == nil {
			if out = maps.Clone(rules); out == nil {
				out = map[string]bool{}
			}
		}
		out[field] = false
	}
	if out == nil {
		return rules
	}
	return out
}
