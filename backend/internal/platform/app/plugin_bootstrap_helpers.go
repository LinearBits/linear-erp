package app

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
)

func emptyStubManifestIDs(manifests []pluginkit.Manifest) []string {
	var out []string
	for _, m := range manifests {
		if m.Core || manifestHasRuntimeSurface(m) {
			continue
		}
		out = append(out, m.ID)
	}
	sort.Strings(out)
	return out
}

func manifestHasRuntimeSurface(m pluginkit.Manifest) bool {
	return len(m.Routes) > 0 ||
		len(m.PublicRoutes) > 0 ||
		len(m.Functions) > 0 ||
		len(m.Commands) > 0 ||
		len(m.Entities) > 0 ||
		len(m.Events.Publishes) > 0 ||
		len(m.Events.Subscribes) > 0 ||
		len(m.Provides) > 0
}

func pluginLoadSummaries(manifests []pluginkit.Manifest) []map[string]any {
	out := make([]map[string]any, 0, len(manifests))
	for _, m := range manifests {
		out = append(out, map[string]any{
			"plugin_id":       m.ID,
			"routes":          len(m.Routes),
			"public_routes":   len(m.PublicRoutes),
			"functions":       len(m.Functions),
			"core":            m.Core,
			"enabled_default": pluginkit.EffectiveEnabledByDefault(m),
		})
	}
	return out
}

func missingRequiredConfigFields(manifests []pluginkit.Manifest, lookup func(string) string) []string {
	var out []string
	for _, m := range manifests {
		for _, field := range m.ConfigSchema {
			if field.Required && configValue(lookup, field.Key) == "" && strings.TrimSpace(field.Default) == "" {
				out = append(out, fmt.Sprintf("%s.%s", m.ID, field.Key))
			}
		}
	}
	return out
}

func configValue(lookup func(string) string, key string) string {
	if lookup == nil {
		return ""
	}
	return strings.TrimSpace(lookup(key))
}

type pluginRegistrationFailure struct {
	pluginID string
	err      string
}

func pluginRegistrationFailures(failed map[string]error) []pluginRegistrationFailure {
	ids := make([]string, 0, len(failed))
	for id := range failed {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make([]pluginRegistrationFailure, 0, len(ids))
	for _, id := range ids {
		out = append(out, pluginRegistrationFailure{
			pluginID: id,
			err:      failed[id].Error(),
		})
	}
	return out
}

func failedPluginRegistrationError(ctx context.Context, count int, failed map[string]error) error {
	failures := pluginRegistrationFailures(failed)
	logging.InfraEvent(
		ctx, slog.LevelError, "server.plugins.registration_failures",
		slog.Int("count", count),
		slog.Any("failures", failures),
		slog.String(logging.FieldFailureLocation, "app.failedPluginRegistrationError"),
		slog.String(logging.FieldFailureStep, "registry_log_failed"),
	)
	for _, failure := range failures {
		observability.CapturePostHogEvent(ctx, "server", "plugin_boot_failed", map[string]any{
			"plugin_id": failure.pluginID,
			"error":     failure.err,
		})
	}
	return fmt.Errorf("bootstrap plugins: %d plugin(s) failed manifest registration (duplicate id / route or function collision / invalid manifest)", count)
}

// builtinInitEntitySuites maps pre-registered entitypolicy init defaults owned
// by optional (non-kernel) suites so custom build-tag profiles skip only the
// suites they explicitly omitted while still catching drift in active suites.
var builtinInitEntitySuites = map[string]suites.SuiteID{
	"cashtransactionreason":    suites.SuiteCommerce,
	"unitofmeasure":            suites.SuiteCommerce,
	"sale":                     suites.SuiteCommerce,
	"taxrule":                  suites.SuiteFinance,
	"serverlessfunction":       suites.SuiteAutomation,
	"platformlogictemplate":    suites.SuiteAutomation,
	"platformworkflowtemplate": suites.SuiteAutomation,
	"workflow":                 suites.SuiteAutomation,
	"workflowexecution":        suites.SuiteAutomation,
	"tenantlogictemplate":      suites.SuiteAutomation,
	"tasktemplate":             suites.SuiteCRMOps,
}

func defaultEntityRegistryDriftProblems(registry *entityregistry.Registry) []string {
	if registry != entityregistry.DefaultRegistry() {
		return nil
	}
	var ignoreInit func(string) bool
	if !profile.HasAllSuites() {
		ignoreInit = func(name string) bool {
			suiteID, knownOptional := builtinInitEntitySuites[name]
			return knownOptional && !profile.HasSuite(suiteID)
		}
	}
	return entitypolicy.ReconcileRegistriesWithFilter(func(e string) bool {
		_, ok := entityregistry.Get(e)
		return ok
	}, ignoreInit)
}
