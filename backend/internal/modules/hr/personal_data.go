package hr

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what the staff file, attendance and leave keep about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "employees", Of: pluginkit.PersonEmployee, Label: "Staff file",
		Person: true,
		Names:  []string{"full_name"},
		Clear: []string{
			"first_name", "last_name", "email", "phone", "mobile", "personal_email", "address", "city", "state",
			"postal_code", "country", "emergency_contact_name", "emergency_contact_phone", "emergency_contact_relationship",
			"bank_account_number", "bank_name", "tax_id", "social_security_number", "date_of_birth", "gender", "nationality",
			"skills", "certifications", "tags", "notes", "badge_id", "barcode", "pos_pin_hash", "pos_pin_fingerprint",
			"user_id", "profile_id", "allowed_warehouse_ids", "allowed_register_ids", "custom_fields",
		},
		Files:    []string{"photo_url"},
		Internal: []string{"notes"},
		Set: map[string]string{
			"archived":      "true",
			"archived_at":   "COALESCE(t.archived_at, now())",
			"anonymized_at": "now()",
		},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.employment_status NOT IN ('terminated', 'resigned')", Reason: "This person still works here. End their employment first."},
			{Where: "EXISTS (SELECT 1 FROM employees e WHERE e.tenant_id = $1 AND e.deleted_at IS NULL AND e.company_id <> $4 AND ((t.user_id IS NOT NULL AND e.user_id = t.user_id) OR e.user_id::text = ANY ($3)))", Reason: "This account is still linked to an employee in another company. Remove their access there before erasing it."},
		},
	},
	{
		Table: "attendance", Of: pluginkit.PersonEmployee, Label: "Attendance",
		Clear: []string{"notes"},
	},
	{
		Table: "leave_requests", Of: pluginkit.PersonEmployee, Label: "Leave requests",
		Clear: []string{"reason", "rejection_reason", "custom_fields"},
	},
	{
		Table: "leave_balances", Of: pluginkit.PersonEmployee, Label: "Leave balances",
	},
	{
		Table: "leave_balance_adjustments", Of: pluginkit.PersonEmployee, Label: "Leave balance changes",
		Clear: []string{"reason"},
	},
	{
		Table: "employee_certifications", Of: pluginkit.PersonEmployee, Label: "Certificates",
		Clear: []string{"verification_code", "metadata"},
	},
	{
		Table: "employee_documents", Of: pluginkit.PersonEmployee, Label: "Papers",
		Clear: []string{"id_number", "notes"},
		Set: map[string]string{
			"title":            "CASE WHEN t.doc_type = 'other' THEN 'Document' END",
			"rejection_reason": "CASE WHEN t.status = 'rejected' THEN '' END",
		},
		Internal: []string{"notes"},
	},
	{
		Table: "employment_contracts", Of: pluginkit.PersonEmployee, Label: "Contracts",
		Clear:    []string{"reference", "notes"},
		Internal: []string{"notes"},
	},
	{
		Table: "employee_changes", Of: pluginkit.PersonEmployee, Label: "Changes of pay and job",
		Clear: []string{"reason", "problem"},
	},
}
