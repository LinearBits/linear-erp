package authcore

import (
	"slices"
	"strings"
)

// CheckAPIScopePermission validates company API key scopes against resource:action.
func CheckAPIScopePermission(scopes []string, resource string, action Action) bool {
	if len(scopes) == 0 {
		return false
	}
	want := strings.ToLower(strings.TrimSpace(string(action)))
	if want == "view" {
		want = "read"
	}
	if want == "edit" || want == "create" || want == "delete" || want == "manage" {
		// write scope covers mutations; manage treated as write for integration keys.
		if want == "manage" {
			want = "write"
		}
	}
	res := strings.ToLower(strings.TrimSpace(resource))
	if want == string(ActionReceive) {
		// Receiving goods is a permission on the order, but only a key made to
		// write goods receipts may do it.
		return res == "purchaseorder" && slices.Contains(scopes, "write:goodsreceipt")
	}
	for _, s := range scopes {
		parts := strings.SplitN(strings.ToLower(strings.TrimSpace(s)), ":", 2)
		if len(parts) != 2 {
			continue
		}
		// A literal "<action>:<resource>" scope (APIKeyAreas) is honoured only
		// inside the api_key role's ceiling, so a stored scope like write:user
		// or write:role never grants more than integration keys may hold.
		literal := parts[1] == res && HasPermission("api_key", res, action)
		if !literal && !apiScopeFamilyContains(parts[1], res, action) {
			continue
		}
		if parts[0] == want {
			return true
		}
		if parts[0] == "write" && (want == "write" || want == "edit" || want == "create" || want == "delete") {
			return true
		}
	}
	return false
}

func apiScopeFamilyContains(family, resource string, action Action) bool {
	if !HasPermission("api_key", resource, action) {
		return false
	}
	switch family {
	case "inventory":
		switch resource {
		case "product", "productvariant", "stocklevel", "stockmovement", "purchaseorder":
			return true
		}
	case "sales":
		switch resource {
		case "sale", "salesorder", "customer", "return":
			return true
		}
	case "finance":
		switch resource {
		case "invoice", "payment":
			return true
		}
	case "reports":
		return resource == "report"
	}
	return false
}
