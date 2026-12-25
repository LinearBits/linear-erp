package auth

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the sign-in account of a customer. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{
		Table: "workspace_members", Label: "Sign-in account",
		Blockers: []pluginkit.CustomerBlocker{{
			When: "(SELECT count(DISTINCT u.customer_id) FROM workspace_members u WHERE u.tenant_id = @tenant AND u.customer_id IN (@keep, @joined)" +
				" AND COALESCE(u.status, 'active') <> 'deleted') > 1",
			Reason: "Both customers can sign in to the customer portal. Remove the access of one of them first.",
		}},
	},
}
