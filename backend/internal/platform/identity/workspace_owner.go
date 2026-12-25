package identity

// WorkspaceOwnableSQL holds for a tenant-less workspace_members row (aliased
// alias) that system.ProvisionTenant can make a new workspace's owner: no
// default workspace or company for AttachOwnerToTenant to conflict with,
// usable and, unless it is the one linked to the LinearBits user padProfileArg
// (a SQL expression, NULL for none), verified, and named by no row that keeps
// an account in its tenant (the workspace_members_*_scope_trg triggers; deleted
// rows count). The one role allowed is the tenant-less signup role
// ProvisionTenant retires.
func WorkspaceOwnableSQL(alias, padProfileArg string) string {
	u := alias
	return u + `.tenant_id IS NULL
	AND ` + u + `.default_tenant_id IS NULL
	AND NULLIF(BTRIM(COALESCE(` + u + `.default_company_id, '')), '') IS NULL
	AND ` + UsableAccountSQL(u) + `
	AND (` + u + `.user_id = (` + padProfileArg + `)::uuid OR COALESCE(` + u + `.is_verified, true))
	AND NOT EXISTS (SELECT 1 FROM user_roles ur
	                 WHERE ur.member_id = ` + u + `.id
	                   AND NOT (ur.tenant_id IS NULL AND ur.role_type = 'setup_admin'))
	AND NOT EXISTS (SELECT 1 FROM company_invitations ci WHERE ci.invited_by = ` + u + `.id)
	AND NOT EXISTS (SELECT 1 FROM company_api_keys k WHERE k.created_by = ` + u + `.id)
	AND NOT EXISTS (SELECT 1 FROM code_revisions cr
	                 WHERE cr.submitted_by_id = ` + u + `.id OR cr.approved_by_id = ` + u + `.id)`
}
