package auth

import (
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// EnsureExtension bootstraps auth on the module container when it is not yet
// registered. System initializes before auth in init() order but needs the
// auth extension during module registration.
func EnsureExtension(deps pluginkit.ServiceDeps, ms pluginkit.ModuleServices) *Services {
	if svc, found := pluginkit.MustExtensionAs[*Services](ms, "auth", pluginkit.ModuleServiceAuth); found {
		return svc
	}
	userRepo := authrepo.NewUserRepository(deps.DB)
	svc := BootstrapService(deps, userRepo)
	pluginkit.BindModuleService(ms, pluginkit.ModuleServiceAuth, svc)
	RegisterGlobalCRUDEntities(deps, svc)
	return svc
}

// BootstrapService builds the auth services from platform deps, with the
// Redis-backed login lockout and refresh store when Redis is configured.
func BootstrapService(deps pluginkit.ServiceDeps, userRepo authrepo.UserRepository) *Services {
	var loginLockout LoginLockout
	if deps.Redis != nil && deps.Config.MaxLoginAttempts > 0 {
		loginLockout = platformauth.NewRedisLoginLockout(
			deps.Redis,
			deps.Config.MaxLoginAttempts,
			deps.Config.LoginLockoutWindow,
			deps.Config.LoginLockoutDuration,
		)
	}
	var refreshStore platformauth.RefreshTokenStore
	if deps.Redis != nil {
		refreshStore = platformauth.NewRedisRefreshTokenStore(deps.Redis)
	}
	return NewServices(deps, userRepo,
		WithLockout(loginLockout),
		WithRefreshStore(refreshStore),
		WithEmailService(deps.EmailSvc),
	)
}

// RegisterGlobalCRUDEntities registers auth-owned entities on the EntityCRUD binder
// (or process-wide default when deps.EntityCRUD is nil).
func RegisterGlobalCRUDEntities(deps pluginkit.ServiceDeps, svc *Services) {
	RegisterCRUDServices(deps.EntityCRUD, svc)
}
