package app

import (
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func validateBootRegistries(services *ModuleServices, funcRegistry *functions.Registry) error {
	if err := pluginkit.ValidateManifestRegistry(
		logging.RootContext("server", "registry"),
		services.Plugins,
		services.ServiceRegistry,
	); err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.service_registry_validation_failed", "app.New", "validate_service_registry", err)
		return fmt.Errorf("service registry validation failed: %w", err)
	}
	if err := ValidateManifestParity(
		logging.RootContext("server", "manifest"),
		services.Plugins,
		funcRegistry,
		services.ServiceRegistry,
	); err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.manifest_parity_validation_failed", "app.New", "validate_manifest_parity", err)
		return fmt.Errorf("manifest parity validation failed: %w", err)
	}
	return nil
}
