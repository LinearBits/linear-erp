package repository

const insertTenantModulesSQL = `
	INSERT INTO tenant_modules (
		id, tenant_id, company_id, module_id, module_code,
		enabled, status, subscription_type, activated_date,
		created_by_id, created_at, updated_at, raw_payload
	)
	SELECT gen_random_uuid()::text, $1, NULL, m.id, m.code,
	       m.enabled, CASE WHEN m.enabled THEN 'active' ELSE 'cancelled' END,
	       'included', CASE WHEN m.enabled THEN NOW() END,
	       NULLIF($2, ''), NOW(), NOW(), '{}'
	  FROM selected_modules m`

const seedCoreTenantModulesSQL = `
	WITH selected_modules AS (
		SELECT m.id, m.code, true AS enabled
		  FROM modules m
		 WHERE m.is_core AND m.deleted_at IS NULL AND COALESCE(m.is_active, true)
		   AND NOT EXISTS (
			SELECT 1 FROM tenant_modules tm
			 WHERE tm.tenant_id = $1 AND tm.module_id = m.id AND tm.deleted_at IS NULL)
	)` + insertTenantModulesSQL

const seedOptionalTenantModulesSQL = `
	WITH selected_modules AS (
		SELECT m.id, m.code, m.code = ANY($4::text[]) AS enabled
		  FROM modules m
		 WHERE m.code = ANY($3::text[]) AND m.deleted_at IS NULL AND COALESCE(m.is_active, true)
		   AND NOT EXISTS (
			SELECT 1 FROM tenant_modules tm
			 WHERE tm.tenant_id = $1 AND tm.module_id = m.id
			   AND tm.company_id IS NULL AND tm.deleted_at IS NULL)
	)` + insertTenantModulesSQL
