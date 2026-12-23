package customers

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a customer record and its history keep about the customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "customers", Of: pluginkit.PersonCustomer, Label: "Customer details",
		Person: true,
		Names:  []string{"full_name"},
		Clear: []string{
			"first_name", "last_name", "email", "phone", "mobile", "other_mobile", "whatsapp", "address", "address_line_2",
			"postal_code", "country", "billing_address", "billing_city", "billing_country", "shipping_address",
			"shipping_city", "shipping_country", "date_of_birth", "gender", "tax_id", "company", "job_title", "notes", "tags",
			"preferred_language", "preferred_contact_method", "barcode", "referral_code", "referred_by", "custom_offers",
			"ai_segment", "ai_segment_name", "ai_segment_confidence", "ai_last_analyzed", "user_id", "profile_id", "custom_fields",
		},
		Files:    []string{"photo_url", "attachments"},
		Internal: []string{"notes", "ai_segment", "ai_segment_name", "ai_segment_confidence", "ai_last_analyzed"},
		Set: map[string]string{
			"status":                  "'inactive'",
			"archived":                "true",
			"archived_at":             "COALESCE(t.archived_at, now())",
			"consent_marketing":       "false",
			"consent_data_processing": "false",
			"anonymized_at":           "now()",
		},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.account_balance <> 0", Reason: "The customer has an open account balance. Settle it first."},
			{Where: "t.store_credit_balance <> 0", Reason: "The customer still has store credit. Pay it out or use it first."},
		},
	},
	{
		Table: "customer_interactions", Of: pluginkit.PersonCustomer, Label: "Calls, messages and notes",
		Where:    "t.customer_target_id = $2",
		Clear:    []string{"subject", "body", "outcome", "metadata"},
		Internal: []string{"performed_by", "performed_by_name"},
	},
	{
		Table: "customer_interactions", Of: pluginkit.PersonEmployee, Label: "Calls, messages and notes about the employee",
		Where:    "t.employee_target_id = $2",
		Clear:    []string{"subject", "body", "outcome", "metadata"},
		Internal: []string{"performed_by", "performed_by_name"},
	},
	{
		Table: "customer_interactions", Of: pluginkit.PersonEmployee, Label: "Notes the employee wrote",
		OnlyNamed: true,
		Where:     "t.performed_by = ANY ($3)",
		Names:     []string{"performed_by_name"},
	},
	{
		Table: "customer_transactions", Of: pluginkit.PersonCustomer, Label: "Account movements",
		Clear: []string{"notes"},
	},
	{
		Table: "customer_consents", Of: pluginkit.PersonCustomer, Label: "Consent",
	},
	{
		Table: "customer_page_visits", Of: pluginkit.PersonCustomer, Label: "Visits to the customer page",
		Clear:    []string{"ip_address", "device"},
		Set:      map[string]string{"email": "''", "ended_at": "COALESCE(t.ended_at, now())"},
		Internal: []string{"link_hash", "session_hash", "created_by_id"},
	},
}
