package rbac

import (
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

func TestCanonicalRolePermissionsKeepsOneRowPerPair(t *testing.T) {
	in := []authtypes.CustomRolePermissionEntry{
		{Resource: "HR", Action: "View", Granted: false},
		{Resource: "hr", Action: "view", Granted: true},
		{Resource: "employees", Action: "edit", Granted: true},
	}
	out := canonicalRolePermissions(in)
	seen := map[string]bool{}
	for _, p := range out {
		key := p.Resource + ":" + p.Action
		if seen[key] {
			t.Fatalf("duplicate pair %s in %+v", key, out)
		}
		seen[key] = true
		if p.Resource != platformauth.NormalizeResource(p.Resource) || p.Action != string(platformauth.NormalizeAction(p.Action)) {
			t.Fatalf("entry not canonical: %+v", p)
		}
	}
	hrView := platformauth.NormalizeResource("hr") + ":" + string(platformauth.NormalizeAction("view"))
	for _, p := range out {
		if p.Resource+":"+p.Action == hrView && !p.Granted {
			t.Fatalf("grant on a duplicate must win: %+v", out)
		}
	}
}
