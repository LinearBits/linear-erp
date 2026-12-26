package customers

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a customer record and its history keep about the customer.
var personalData = []pluginkit.PersonalTable{
	cardOf(pluginkit.PersonalTable{
		Label:  "Customer details",
		Person: true,
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.account_balance <> 0", Reason: "The customer has an open account balance. Settle it first."},
			{Where: "t.store_credit_balance <> 0", Reason: "The customer still has store credit. Pay it out or use it first."},
			{Where: "t.merged_into_id IS NOT NULL", Reason: "This card was merged into another customer. Erase that customer; this card is erased with them."},
			{Where: "EXISTS (SELECT 1 FROM customers o WHERE o.tenant_id = $1 AND o.deleted_at IS NULL AND o.company_id <> $4 AND o.user_id IS NOT NULL AND o.user_id::text = ANY ($3))", Reason: "This account is still linked to a customer in another company. Remove their access there before erasing it."},
		},
	}),
	cardOf(pluginkit.PersonalTable{Label: "Cards merged into this customer", Where: "t.merged_into_id = $2"}),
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
		Table: "customer_contacts", Of: pluginkit.PersonCustomer, Label: "People to speak to at the customer",
		Names: []string{"name"},
		Clear: []string{"role", "phone"},
		Set:   map[string]string{"email": "''", "gets_invoices": "false"},
	},
	{
		Table: "customer_enquiries", Of: pluginkit.PersonCustomer, Label: "Enquiries",
		Where: `t.customer_id = $2 OR (t.customer_id IS NULL AND EXISTS (SELECT 1 FROM customers c
			WHERE c.tenant_id = t.tenant_id AND c.company_id = t.company_id AND (c.id = $2 OR c.merged_into_id = $2)
			  AND ((btrim(c.email) <> '' AND lower(btrim(c.email)) = lower(t.email)) OR (length(btrim(c.phone)) > 6 AND btrim(c.phone) = t.phone))))`,
		Names: []string{"person_name"},
		Clear: []string{"organisation", "email", "phone", "next_step", "notes"},
		Set: map[string]string{
			"title":       "'Enquiry'",
			"lost_reason": "CASE WHEN t.status = 'lost' THEN 'Erased' ELSE '' END",
		},
		Internal: []string{"notes"},
	},
	{
		Table: "customer_segment_members", Of: pluginkit.PersonCustomer, Label: "Segments they were placed in",
		Set: map[string]string{"orders": "0", "spent": "0", "last_purchase_on": "NULL"},
	},
	{
		Table: "customer_campaign_people", Of: pluginkit.PersonCustomer, Label: "Email campaigns they were sent",
		Where: "t.customer_id = $2 OR t.customer_id IN (SELECT c.id FROM customers c WHERE c.tenant_id = t.tenant_id AND c.merged_into_id = $2)",
		// Without the hashes neither the link that stops the mail nor its image
		// and links find the person again; that they read it goes too, and the
		// campaign keeps only how many did.
		Clear: []string{"unsubscribe_hash", "tracking_hash"},
		Set: map[string]string{
			"first_opened_at": "NULL", "last_opened_at": "NULL", "open_count": "0",
			"first_clicked_at": "NULL", "last_clicked_at": "NULL", "click_count": "0", "clicked_link_ids": "'{}'",
		},
		Internal: []string{"unsubscribe_hash", "tracking_hash", "clicked_link_ids"},
	},
	{
		Table: "customer_page_visits", Of: pluginkit.PersonCustomer, Label: "Visits to the customer page",
		Clear:    []string{"ip_address", "device"},
		Set:      map[string]string{"email": "''", "ended_at": "COALESCE(t.ended_at, now())"},
		Internal: []string{"link_hash", "session_hash", "created_by_id"},
	},
}

// cardOf is what a customer card holds about the person.
func cardOf(t pluginkit.PersonalTable) pluginkit.PersonalTable {
	t.Table, t.Of = "customers", pluginkit.PersonCustomer
	t.Names = []string{"full_name"}
	t.Clear = []string{
		"first_name", "last_name", "email", "phone", "mobile", "other_mobile", "whatsapp", "address", "address_line_2",
		"postal_code", "country", "billing_address", "billing_city", "billing_country", "shipping_address",
		"shipping_city", "shipping_country", "date_of_birth", "gender", "tax_id", "company", "job_title", "notes", "tags",
		"preferred_language", "preferred_contact_method", "barcode", "referral_code", "referred_by", "custom_offers",
		"ai_segment", "ai_segment_name", "ai_segment_confidence", "ai_last_analyzed", "user_id", "profile_id", "custom_fields",
	}
	t.Files = []string{"photo_url", "attachments"}
	t.Internal = []string{"notes", "ai_segment", "ai_segment_name", "ai_segment_confidence", "ai_last_analyzed"}
	t.Set = map[string]string{
		"status":                  "'inactive'",
		"archived":                "true",
		"archived_at":             "COALESCE(t.archived_at, now())",
		"consent_marketing":       "false",
		"consent_data_processing": "false",
		"anonymized_at":           "now()",
	}
	return t
}
