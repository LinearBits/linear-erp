package auth

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// staffAccount tells a team member's account from one that only serves a
// customer. A team member can be a customer too.
const staffAccount = `(t.employee_id IS NOT NULL OR EXISTS (
	SELECT 1 FROM user_roles r
	 WHERE r.member_id = t.id AND r.deleted_at IS NULL AND r.is_active
	   AND lower(COALESCE(NULLIF(r.base_role_type, ''), r.role_type, '')) <> 'customer'))`

// accountOpen is an account that can still sign in.
const accountOpen = `t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND lower(btrim(t.status)) NOT IN (
	'suspended', 'disabled', 'deleted', 'banned', 'inactive', 'locked', 'terminated', 'deactivated')`

// sharedAccountOtherCompany detects workspace_members rows still linked to
// active roles in a different company ($4). Employee/customer cross-company
// links are blocked by their owning modules (hr, customers) to keep suite
// boundaries clean.
const sharedAccountOtherCompany = `EXISTS (
	SELECT 1 FROM user_roles r
	 WHERE r.tenant_id = $1 AND r.member_id = t.id AND r.deleted_at IS NULL AND r.is_active
	   AND r.company_id IS NOT NULL AND r.company_id <> $4)`

// personalData is what a sign-in account and its sessions keep about the person.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "workspace_members", Of: pluginkit.PersonEmployee, Label: "Sign-in account",
		Account: true,
		Where:   "t.employee_id = $2",
		Names:   []string{"full_name"},
		Clear: []string{
			"mobile", "position", "department_name", "badge_id", "barcode", "address", "city", "state", "zip_code", "country",
			"emergency_contact_name", "emergency_contact_phone", "emergency_contact_relation", "bio", "social_links",
			"skills", "password_hash", "pos_pin_hash", "invitation_token", "password_reset_token", "oidc_issuer",
			"oidc_subject", "current_session", "page_visits", "user_id", "last_login", "last_login_at",
		},
		Files:    []string{"avatar_url"},
		Internal: []string{"page_visits", "current_session"},
		Set: map[string]string{
			"email":      "'erased-' || t.id || '@erased.invalid'",
			"status":     "'deactivated'",
			"is_active":  "false",
			"deleted_at": "COALESCE(t.deleted_at, now())",
		},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: accountOpen, Reason: "This person can still sign in. Remove their access first."},
			{Where: sharedAccountOtherCompany, Reason: "This account is still linked to another company. Remove its access there before erasing it."},
		},
	},
	{
		Table: "workspace_members", Of: pluginkit.PersonCustomer, Label: "Sign-in account",
		Account: true,
		Where:   "t.customer_id = $2 AND NOT " + staffAccount,
		Names:   []string{"full_name"},
		Clear: []string{
			"mobile", "position", "department_name", "badge_id", "barcode", "address", "city", "state", "zip_code", "country",
			"emergency_contact_name", "emergency_contact_phone", "emergency_contact_relation", "bio", "social_links",
			"skills", "password_hash", "pos_pin_hash", "invitation_token", "password_reset_token", "oidc_issuer",
			"oidc_subject", "current_session", "page_visits", "user_id", "last_login", "last_login_at",
		},
		Files:    []string{"avatar_url"},
		Internal: []string{"page_visits", "current_session"},
		Set: map[string]string{
			"email":      "'erased-' || t.id || '@erased.invalid'",
			"status":     "'deactivated'",
			"is_active":  "false",
			"deleted_at": "COALESCE(t.deleted_at, now())",
		},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: accountOpen, Reason: "This customer can still sign in. Remove their access first."},
			{Where: sharedAccountOtherCompany, Reason: "This account is still linked to another company. Remove its access there before erasing it."},
		},
	},
	{
		Table: "workspace_members", Of: pluginkit.PersonCustomer, Label: "Link to a team member's account",
		OnlyNamed: true,
		Where:     "t.customer_id = $2 AND " + staffAccount,
		Set: map[string]string{
			"customer_id": "NULL",
		},
	},
	{
		Table: "user_sessions", Of: pluginkit.PersonEmployee, Label: "Sign-ins",
		Where: "t.user_id = $2 OR t.user_id = ANY ($3) OR t.raw_payload->>'auth_user_id' = ANY ($3)",
		Clear: []string{"ip_address", "user_agent", "browser", "location", "os", "device_type", "session_token", "raw_payload"},
	},
	{
		Table: "user_sessions", Of: pluginkit.PersonCustomer, Label: "Sign-ins",
		Where: "t.user_id = ANY ($3) OR t.raw_payload->>'auth_user_id' = ANY ($3)",
		Clear: []string{"ip_address", "user_agent", "browser", "location", "os", "device_type", "session_token", "raw_payload"},
	},
	{
		Table: "access_reviews", Of: pluginkit.PersonEmployee, Label: "Reviews of who has access",
		OnlyNamed: true,
		Where:     "EXISTS (SELECT 1 FROM jsonb_path_query(t.people, '$[*]') e WHERE e->>'user_id' = ANY ($3))",
		Set: map[string]string{
			"people": "(SELECT jsonb_agg(CASE WHEN e->>'user_id' = ANY ($3) THEN e - 'last_sign_in' ELSE e END ORDER BY n) FROM jsonb_path_query(t.people, '$[*]') WITH ORDINALITY AS x(e, n))",
		},
	},
}
