package workflow

import "github.com/LinearBits/linear-bits/shared/erpcontract"

// PrivacyErasureRules declares member-reference erasure rules for workflow-owned tables.
func PrivacyErasureRules() []erpcontract.ErasureRule {
	return []erpcontract.ErasureRule{
		{
			Table:  "erp.workflow_collaborators",
			Column: "user_id",
			Action: erpcontract.ErasureDelete,
		},
		{
			Table:  "erp.workflow_feedback",
			Column: "user_id",
			Action: erpcontract.ErasureScrub,
			SQL:    `update workflow_feedback set user_id = null where user_id = $1::text`,
			Reason: "Workflow quality feedback stays with the workspace; clearing user_id removes personal attribution.",
		},
	}
}
