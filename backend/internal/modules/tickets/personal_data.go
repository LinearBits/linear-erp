package tickets

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a support ticket keeps about the customer and the people who answered.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "tickets", Of: pluginkit.PersonCustomer, Label: "Support tickets",
		Clear: []string{
			"name", "description", "subject", "resolution", "contact_email", "context", "user_agent", "client_ip",
			"csat_comment", "admin_note", "target_label",
		},
		Internal: []string{"admin_note"},
	},
	{
		Table: "ticket_comments", Of: pluginkit.PersonCustomer, Label: "Messages on support tickets",
		Where: "t.ticket_id IN (SELECT k.id FROM tickets k WHERE k.tenant_id = $1 AND k.customer_id = $2)",
		Clear: []string{"name", "description", "body", "author_name", "email_to", "email_error"},
	},
	{
		Table: "ticket_comments", Of: pluginkit.PersonEmployee, Label: "Answers the employee gave",
		OnlyNamed: true,
		Where:     "t.author_id = ANY ($3)",
		Names:     []string{"author_name"},
	},
}
