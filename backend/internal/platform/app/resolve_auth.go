package app

import (
	"log/slog"

	authmodule "github.com/LinearBits/linear-erp/internal/modules/auth"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// resolveUserCompanies returns the auth users service from the auth module's
// BindModuleService extension, or nil when auth is not installed.
func resolveUserCompanies(services *ModuleServices) userCompanies {
	if services == nil {
		return nil
	}
	svc, ok, err := pluginkit.GetExtensionAs[*authmodule.Services](services, pluginkit.ModuleServiceAuth)
	if err != nil {
		logging.InfraEvent(
			logging.RootContext("app", "resolve_auth"),
			slog.LevelWarn,
			"app.resolve_auth.unexpected_extension_type",
			logging.ErrorAttr(err),
			slog.String("extension", pluginkit.ModuleServiceAuth),
			slog.String(logging.FieldFailureLocation, "app.resolveUserCompanies"),
		)
		return nil
	}
	if !ok {
		return nil
	}
	return svc.Users
}
