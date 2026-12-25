package dashboard

import "github.com/LinearBits/linear-bits/shared/erpcontract"

// PrivacyErasureRules declares member-reference erasure rules for dashboard-owned tables.
func PrivacyErasureRules() []erpcontract.ErasureRule {
	return []erpcontract.ErasureRule{
		{
			Table:  "erp.dashboard_definitions",
			Column: "user_id",
			Action: erpcontract.ErasureScrub,
			SQL:    `update dashboard_definitions set user_id = null where user_id = $1::text`,
			Reason: "Workspace dashboard definition stays with the tenant; clearing user_id removes personal attribution.",
		},
	}
}
