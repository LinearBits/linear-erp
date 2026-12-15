package repository

func insertNullCompanyTenantModulesSQL(moduleFilter string, matchNullCompany bool) string {
	notExists := `NOT EXISTS (
			  SELECT 1 FROM tenant_modules tm
			  WHERE tm.tenant_id = $1
			    AND tm.module_id = m.id
			    AND tm.deleted_at IS NULL`
	if matchNullCompany {
		notExists += `
			    AND tm.company_id IS NULL`
	}
	notExists += `
		  )`
	return `
		INSERT INTO tenant_modules (
			id, tenant_id, company_id, module_id, module_code,
			enabled, status, subscription_type, activated_date,
			created_by_id, created_at, updated_at, raw_payload
		)
		SELECT
			gen_random_uuid()::text, $1, NULL, m.id, m.code,
			NOT (m.code = ANY($3::text[])), 'active', 'included', NOW(),
			NULLIF($2, ''), NOW(), NOW(), '{}'
		FROM modules m
		WHERE ` + moduleFilter + `
		  AND ` + notExists
}
