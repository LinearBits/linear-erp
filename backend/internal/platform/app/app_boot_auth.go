package app

import (
	"context"

	"github.com/redis/go-redis/v9"

	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func configurePlatformAuthLoaders(db dbpkg.Pool, rdb *redis.Client, auditWriter platformaudit.Writer) {
	customRoleDB := platformauth.NewPoolDBTX(db)
	customRoleLoader := platformauth.NewCustomRoleLoader(customRoleDB)
	platformauth.SetCustomRoleLoader(customRoleLoader)
	rolePolicyLoader := platformauth.NewRolePolicyLoader(customRoleDB)
	platformauth.SetRolePolicyLoader(rolePolicyLoader)
	platformauth.SetABACEvaluator(platformauth.NewRolePolicyABACEvaluator())
	platformauth.SetUserStatusChecker(platformauth.NewDBUserStatusChecker(customRoleDB))
	platformauth.SetRBACInvalidationPublisher(func(ctx context.Context, roleID string) {
		platformhttp.PublishRBACCacheInvalidation(ctx, rdb, roleID)
	})
	platformauth.SetPermissionAuditWriter(auditWriter)
}
