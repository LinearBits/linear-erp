package erp

import (
	"slices"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard"
	"github.com/LinearBits/linear-erp/internal/modules/workflow"
)

// PrivacyPlan declares what account erasure does with member references in
// ERP-owned tables. Registered with shared/erpcontract from init() so the host
// runs these rules inside its erasure transaction without referencing ERP
// tables directly.
func PrivacyPlan() erpcontract.PrivacyPlan {
	return erpcontract.PrivacyPlan{
		ErasureRules: slices.Concat([]erpcontract.ErasureRule{
			{Table: "erp.auth_tokens", Column: "user_id", Action: erpcontract.ErasureDelete},
			{Table: "erp.auth_totp_used_steps", Column: "user_id", Action: erpcontract.ErasureDelete},
			{Table: "erp.user_sessions", Column: "user_id", Action: erpcontract.ErasureDelete,
				SQL: `delete from erp.user_sessions where user_id = $1::text`},
			{Table: "erp.user_preferences", Column: "user_id", Action: erpcontract.ErasureDelete},
			{Table: "erp.extension_storage", Column: "account_id", Action: erpcontract.ErasureDelete,
				SQL: `delete from erp.extension_storage where account_id = $1::text`},
			{Table: "erp.pos_push_subscriptions", Column: "user_id", Action: erpcontract.ErasureDelete},
			{Table: "erp.notifications", Column: "profile_id", Action: erpcontract.ErasureDelete},
			{Table: "erp.workspace_members", Column: "user_id", Action: erpcontract.ErasureRetain,
				Reason: "The ERP's member accounts (unified erp.workspace_members). The closure's ERP step " +
					"(ERPDetachHook, erp.Runtime.DetachPadProfile) deactivates and retires them and clears " +
					"this link under the ERP's row-level security; the accounts stay as the " +
					"authors of the business records they wrote."},
			{Table: "erp.user_roles", Column: "user_id", Action: erpcontract.ErasureScrub,
				Reason: "DetachPadProfile deactivates workspace member roles; clearing user_id detaches the " +
					"LinearBits identity link while keeping historical role rows for workspace audit."},
			{Table: "erp.pos_user_activity", Column: "user_id", Action: erpcontract.ErasureRetain,
				Reason: "POS drawer and shift user activity is part of the workspace financial audit trail and " +
					"is keyed with NOT NULL user attribution."},
			{Table: "erp.tenants", Column: "owner_profile_id", Action: erpcontract.ErasureScrub,
				SQL: `update erp.tenants
   set owner_profile_id = null,
       name = case when tenant_type = 'personal' then 'Deleted Workspace' else name end,
       is_active = case when tenant_type = 'personal' then false else is_active end,
       deleted_at = case when tenant_type = 'personal' then coalesce(deleted_at, now()) else deleted_at end,
       updated_at = now()
 where owner_profile_id = $1`,
				Reason: "Personal or organization workspace tenant rows may retain accounting/ERP ledgers; " +
					"clearing owner_profile_id detaches ownership while anonymizing and deactivating personal workspaces."},
			{Table: "erp.employees", Column: "profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Employer HR record belongs to the organization under labor/payroll retention obligations; " +
					"clearing profile_id detaches the LinearBits profile link."},
			{Table: "erp.employees", Column: "user_id", Action: erpcontract.ErasureScrub,
				Reason: "Employer HR record belongs to the organization under labor/payroll retention obligations; " +
					"clearing user_id detaches the LinearBits identity link."},
			{Table: "erp.employee_certifications", Column: "profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Synced HR compliance certification record belongs to the employee record; " +
					"clearing profile_id detaches the personal profile link."},
			{Table: "erp.customers", Column: "profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Tenant CRM customer ledger stays for invoicing/accounting retention; " +
					"clearing profile_id detaches the personal profile link."},
			{Table: "erp.customers", Column: "user_id", Action: erpcontract.ErasureScrub,
				Reason: "Tenant CRM customer ledger stays for invoicing/accounting retention; " +
					"clearing user_id detaches the personal identity link."},
			{Table: "erp.appointments", Column: "booker_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Tenant booking calendar slot remains in workspace records; clearing booker_profile_id detaches the person."},
			{Table: "erp.appointments", Column: "owner_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Tenant booking calendar record stays with the workspace; clearing owner_profile_id detaches the person."},
			{Table: "erp.audit_logs", Column: "actor_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Workspace audit trail is retained under Art. 17(3)(b) and (e); clearing actor_profile_id detaches the person."},
			{Table: "erp.audit_logs", Column: "user_id", Action: erpcontract.ErasureScrub,
				SQL:    `update erp.audit_logs set user_id = null where user_id = $1::text`,
				Reason: "Workspace audit trail is retained under Art. 17(3)(b) and (e); clearing user_id detaches personal attribution."},
			{Table: "erp.audit_logs_archive", Column: "actor_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Archived workspace audit trail is retained under Art. 17(3)(b) and (e); clearing actor_profile_id detaches the person."},
			{Table: "erp.audit_logs_archive", Column: "user_id", Action: erpcontract.ErasureScrub,
				SQL:    `update erp.audit_logs_archive set user_id = null where user_id = $1::text`,
				Reason: "Archived workspace audit trail is retained under Art. 17(3)(b) and (e); clearing user_id detaches personal attribution."},
			{Table: "erp.document_versions", Column: "author_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Workspace document version history stays with the tenant; clearing author_profile_id removes personal attribution."},
			{Table: "erp.documents", Column: "author_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Workspace documents stay with the tenant; clearing author_profile_id removes personal attribution."},
			{Table: "erp.ticket_comments", Column: "author_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Support ticket conversation stays in the workspace thread; clearing author_profile_id removes personal attribution."},
			{Table: "erp.tickets", Column: "assignee_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Support ticket stays in the workspace queue; clearing assignee_profile_id removes personal attribution."},
			{Table: "erp.tickets", Column: "reporter_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Support ticket stays for issue tracking; clearing reporter_profile_id removes personal attribution."},
			{Table: "erp.tickets", Column: "resolved_by_profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Support ticket stays for resolution history; clearing resolved_by_profile_id removes personal attribution."},
		}, dashboard.PrivacyErasureRules(), workflow.PrivacyErasureRules()),
		ExportQueries: []erpcontract.ExportQuery{
			{
				Key:      "erp_extension_storage",
				Table:    "erp.extension_storage",
				Optional: true,
				SQL: `select extension_id, storage_key, value, updated_at
  from erp.extension_storage
 where account_id = $1::text
 order by extension_id, storage_key`,
			},
		},
		//nolint:gosec // G101: table documentation map, not credentials.
		ExportExempt: map[string]string{
			"erp.auth_tokens":            "Single-use ERP sign-in and reset tokens; never exported.",
			"erp.auth_totp_used_steps":   "Single-use TOTP replay-prevention state; never exported.",
			"erp.user_sessions":          "Transient ERP session state; never exported.",
			"erp.user_preferences":       "Per-member ERP UI preferences; workspace settings are exported through ERP workspace portability.",
			"erp.pos_push_subscriptions": "Browser push endpoints and delivery keys are transient device credentials.",
			"erp.notifications":          "In-app ERP workspace notification inbox; underlying business records stay in workspace storage.",
			"erp.workflow_collaborators": "Internal workspace workflow collaborator assignment.",
		},
	}
}
