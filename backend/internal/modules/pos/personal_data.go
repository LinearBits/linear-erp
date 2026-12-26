package pos

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what the tills keep about the people who worked on them and the customers they served.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "cashier_sessions", Of: pluginkit.PersonEmployee, Label: "Till shifts",
		Where: "(t.cashier_id = $2 OR t.cashier_id = ANY ($3))",
		Names: []string{"cashier_name"},
		Work:  true,
	},
	{
		Table: "cashier_sessions", Of: pluginkit.PersonEmployee, Label: "Till shifts the employee closed",
		OnlyNamed: true,
		Where:     "(t.closed_by = $2 OR t.closed_by = ANY ($3))",
		Names:     []string{"closed_by_name"},
	},
	{
		Table: "cash_movements", Of: pluginkit.PersonEmployee, Label: "Cash moved at the till",
		OnlyNamed: true,
		Where:     "(t.cashier_id = $2 OR t.cashier_id = ANY ($3))",
		Names:     []string{"cashier_name"},
	},
	{
		Table: "cashier_ledgers", Of: pluginkit.PersonEmployee, Label: "Till ledger lines",
		OnlyNamed: true,
		Where:     "(t.cashier_id = $2 OR t.cashier_id = ANY ($3))",
		Names:     []string{"cashier_name"},
	},
	{
		Table: "cashier_ledgers", Of: pluginkit.PersonCustomer, Label: "Till ledger lines",
		OnlyNamed: true,
		Names:     []string{"customer_name"},
		Clear:     []string{"notes"},
	},
	{
		Table: "pos_audit_log", Of: pluginkit.PersonEmployee, Label: "Till security events",
		Where: "(t.actor = $2 OR t.actor = ANY ($3))",
		Clear: []string{"client_ip"},
	},
	{
		Table: "pos_user_activity", Of: pluginkit.PersonEmployee, Label: "Till searches",
		Where: "t.user_id::text = ANY ($3)",
		Clear: []string{"query"},
	},
	{
		Table: "pos_kitchen_tickets", Of: pluginkit.PersonEmployee, Label: "Kitchen tickets",
		OnlyNamed: true,
		Where:     "t.session_id IN (SELECT s.id FROM cashier_sessions s WHERE s.tenant_id = $1 AND (s.cashier_id = $2 OR s.cashier_id = ANY ($3)))",
		Names:     []string{"fired_by_name"},
	},
	{
		Table: "pos_kitchen_tickets", Of: pluginkit.PersonCustomer, Label: "Kitchen tickets",
		OnlyNamed: true,
		Where:     "t.id IN (SELECT o.kitchen_ticket_id FROM online_orders o WHERE o.tenant_id = $1 AND o.customer_id = $2)",
		Clear:     []string{"notes"},
	},
	{
		// An order names its customer only once a till sale to them paid for it.
		// Every other guest's details go 90 days after the order (online.ForgetGuests).
		Table: "online_orders", Of: pluginkit.PersonCustomer, Label: "Online orders",
		Names:    []string{"guest_name"},
		Clear:    []string{"phone", "email", "address", "note", "link_token_sealed"},
		Set:      map[string]string{"lines": "(SELECT COALESCE(jsonb_agg(l - 'note'), '[]'::jsonb) FROM jsonb_array_elements(t.lines) l)"},
		Internal: []string{"link_token_sealed"},
	},
	{
		Table: "pos_push_subscriptions", Of: pluginkit.PersonEmployee, Label: "Online order push subscriptions",
		Where: "t.user_id = ANY ($3)",
		Clear: []string{"p256dh", "auth", "user_agent"},
		Set: map[string]string{
			"endpoint":   "'revoked:' || t.id",
			"revoked_at": "COALESCE(t.revoked_at, now())",
		},
	},
}
