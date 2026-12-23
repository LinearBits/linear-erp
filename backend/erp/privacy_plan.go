package erp

import "github.com/LinearBits/linear-bits/shared/erpcontract"

// PrivacyPlan declares what account erasure does with member references in
// ERP-owned tables. Registered with shared/erpcontract from init() so the host
// runs these rules inside its erasure transaction without referencing ERP
// tables directly.
func PrivacyPlan() erpcontract.PrivacyPlan {
	return erpcontract.PrivacyPlan{
		ErasureRules: []erpcontract.ErasureRule{
			{Table: "kernel.users", Column: "pad_profile_id", Action: erpcontract.ErasureRetain,
				Reason: "The ERP's member accounts (unified kernel.users). The closure's ERP step " +
					"(ERPDetachHook, erp.Runtime.DetachPadProfile) deactivates and retires them and clears " +
					"this link under the ERP's row-level security; the accounts stay as the " +
					"authors of the business records they wrote."},
			{Table: "kernel.tenants", Column: "owner_profile_id", Action: erpcontract.ErasureScrub,
				SQL: `update kernel.tenants
   set owner_profile_id = null,
       name = case when tenant_type = 'personal' then 'Deleted Workspace' else name end,
       is_active = case when tenant_type = 'personal' then false else is_active end,
       deleted_at = case when tenant_type = 'personal' then coalesce(deleted_at, now()) else deleted_at end,
       updated_at = now()
 where owner_profile_id = $1`,
				Reason: "Personal or organization workspace tenant rows may retain accounting/ERP ledgers; " +
					"clearing owner_profile_id detaches ownership while anonymizing and deactivating personal workspaces."},
			{Table: "people.employees", Column: "profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Employer HR record belongs to the organization under labor/payroll retention obligations; " +
					"clearing profile_id detaches the LinearBits profile link."},
			{Table: "people.employee_certifications", Column: "profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Synced HR compliance certification record belongs to the employee record; " +
					"clearing profile_id detaches the personal profile link."},
			{Table: "crm_ops.customers", Column: "profile_id", Action: erpcontract.ErasureScrub,
				Reason: "Tenant CRM customer ledger stays for invoicing/accounting retention; " +
					"clearing profile_id detaches the personal profile link."},
		},
	}
}
