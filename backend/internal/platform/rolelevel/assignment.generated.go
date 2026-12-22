// The rank of every role. It is maintained by hand: the script and manifest it
// was first generated from are not in this repository.

package rolelevel

import "strings"

// AssignmentLevel returns role assignment rank (lower = higher privilege). Unknown → 999.
func AssignmentLevel(roleType string) int {
	if roleType == "" {
		return 999
	}
	key := strings.ToLower(strings.TrimSpace(roleType))
	if lvl, ok := generatedRoleHierarchy[key]; ok {
		return lvl
	}
	return 999
}

var generatedRoleHierarchy = map[string]int{
	"accountant":        5,
	"admin":             2,
	"cashier":           5,
	"company_admin":     2,
	"customer":          8,
	"inventory_clerk":   6,
	"inventory_manager": 4,
	"inventory_staff":   6,
	"kb_admin":          3,
	"kb_author":         5,
	"kb_editor":         4,
	"kb_reviewer":       5,
	"manager":           3,
	"owner":             1,
	"platform_admin":    0,
	"pos_cashier":       5,
	"pos_user":          5,
	"read_only":         7,
	"sales_rep":         5,
	"setup_admin":       0,
	"supervisor":        4,
	"tenant_admin":      1,
	"viewer":            7,
}
