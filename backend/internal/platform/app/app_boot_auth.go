package app

import (
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

func configurePlatformAuthLoaders(db dbpkg.Pool, auditWriter platformaudit.Writer) {
	customRoleDB := platformauth.NewPoolDBTX(db)
	customRoleLoader := platformauth.NewCustomRoleLoader(customRoleDB)
	platformauth.SetCustomRoleLoader(customRoleLoader)
	rolePolicyLoader := platformauth.NewRolePolicyLoader(customRoleDB)
	platformauth.SetRolePolicyLoader(rolePolicyLoader)
	platformauth.SetABACEvaluator(platformauth.NewRolePolicyABACEvaluator())
	platformauth.SetUserStatusChecker(platformauth.NewDBUserStatusChecker(customRoleDB))
	platformauth.SetPermissionAuditWriter(auditWriter)
}
