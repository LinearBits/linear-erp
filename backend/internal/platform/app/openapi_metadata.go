package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
)

// OpenAPIMetadata is consumed by scripts/backend/gen_openapi.py for tags and security.
type OpenAPIMetadata struct {
	Entities         []string `json:"entities"`
	ReadOnlyEntities []string `json:"read_only_entities,omitempty"`
	// SortFields are the fields each entity's list may be sorted by (any
	// other sort is refused with 400).
	SortFields map[string][]string `json:"sort_fields"`
	// FilterFields are the keys each entity's list may filter on by equality
	// (any other key is refused with 400).
	FilterFields map[string][]string `json:"filter_fields"`
	// EntitySuites maps each API entity to the domain suite that owns it
	// (its plugin's suite; kernel for an entity no plugin declares), so a
	// client built for some suites only ships those suites' metadata.
	EntitySuites      map[string]string `json:"entity_suites"`
	Functions         []string          `json:"functions"`
	ReadOnlyFunctions []string          `json:"read_only_functions"`
	// FunctionFields are the fields each function takes; any other is refused
	// with 400. A function that takes any field is not listed.
	FunctionFields      map[string][]string  `json:"function_fields"`
	AIFunctions         []string             `json:"ai_functions"`
	PublicRoutePrefixes []string             `json:"public_route_prefixes"`
	PluginRoutes        []OpenAPIPluginRoute `json:"plugin_routes"`
}

// OpenAPIPluginRoute maps a plugin module to its HTTP route prefix.
type OpenAPIPluginRoute struct {
	Module string `json:"module"`
	Prefix string `json:"prefix"`
	Public bool   `json:"public"`
}

// BuildOpenAPIMetadata collects runtime registry and route catalogue data for OpenAPI generation.
func BuildOpenAPIMetadata() (*OpenAPIMetadata, error) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_metadata_plugin_bootstrap_failed", "app.BuildOpenAPIMetadata", "bootstrap_plugins", err)
		return nil, err
	}

	entityNames := make([]string, 0)
	readOnlyEntityNames := make([]string, 0)
	sortFields := make(map[string][]string)
	filterFields := make(map[string][]string)
	for _, def := range entityregistry.GetAPIEntities() {
		if def.Name != "" {
			entityNames = append(entityNames, def.Name)
			sortFields[def.Name] = entitypolicy.AllowedSortFields(def.Name)
			filterFields[def.Name] = entitypolicy.AllowedFilterFields(def.Name)
			if def.ReadOnly {
				readOnlyEntityNames = append(readOnlyEntityNames, def.Name)
			}
		}
	}
	sort.Strings(entityNames)
	sort.Strings(readOnlyEntityNames)

	cfg := openAPICfg()
	w, err := wireOfflineModuleServices(cfg)
	deps, services := w.deps, w.services
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_metadata_module_wiring_failed", "app.BuildOpenAPIMetadata", "wire_module_services", err)
		return nil, err
	}
	_, funcRegistry, err := registerModulesAndFunctions(deps, services)
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_metadata_module_registration_failed", "app.BuildOpenAPIMetadata", "register_modules", err)
		return nil, err
	}
	functionNames := funcRegistry.Names()
	sort.Strings(functionNames)

	r, err := BuildOpenAPIRouter()
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_metadata_router_build_failed", "app.BuildOpenAPIMetadata", "build_openapi_router", err)
		return nil, err
	}
	publicPrefixes := collectPublicRoutePrefixes(r)

	host, _, err := bootstrapPlugins(context.Background(), nil)
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_metadata_plugin_host_failed", "app.BuildOpenAPIMetadata", "bootstrap_plugins", err)
		return nil, err
	}

	return &OpenAPIMetadata{
		Entities:            entityNames,
		ReadOnlyEntities:    readOnlyEntityNames,
		SortFields:          sortFields,
		FilterFields:        filterFields,
		EntitySuites:        collectEntitySuites(host, entityNames),
		Functions:           functionNames,
		ReadOnlyFunctions:   funcRegistry.ReadOnlyNames(),
		FunctionFields:      funcRegistry.PayloadFields(),
		AIFunctions:         platformhttp.AIFunctionNames(),
		PublicRoutePrefixes: publicPrefixes,
		PluginRoutes:        collectPluginRoutes(host),
	}, nil
}

// WriteOpenAPIMetadataFile writes backend/docs/openapi-metadata.json.
func WriteOpenAPIMetadataFile() error {
	meta, err := BuildOpenAPIMetadata()
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_metadata_build_failed", "app.WriteOpenAPIMetadataFile", "build_metadata", err)
		return err
	}
	out := filepath.Join("docs", "openapi-metadata.json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		logging.InfraEvent(
			logging.RootContext("server", "openapi"), slog.LevelError, "server.boot.openapi_metadata_mkdir_failed",
			logging.ErrorAttr(err),
			slog.String("path", filepath.Dir(out)),
			slog.String(logging.FieldFailureLocation, "app.WriteOpenAPIMetadataFile"),
			slog.String(logging.FieldFailureStep, "mkdir_all"),
		)
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		logging.InfraEvent(
			logging.RootContext("server", "openapi"), slog.LevelError, "server.boot.openapi_metadata_create_failed",
			logging.ErrorAttr(err),
			slog.String("path", out),
			slog.String(logging.FieldFailureLocation, "app.WriteOpenAPIMetadataFile"),
			slog.String(logging.FieldFailureStep, "create_file"),
		)
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(meta); err != nil {
		logging.InfraEvent(
			logging.RootContext("server", "openapi"), slog.LevelError, "server.boot.openapi_metadata_encode_failed",
			logging.ErrorAttr(err),
			slog.String("path", out),
			slog.String(logging.FieldFailureLocation, "app.WriteOpenAPIMetadataFile"),
			slog.String(logging.FieldFailureStep, "encode_json"),
		)
		return err
	}
	return nil
}

// BootstrapPluginsForOpenAPI bootstraps plugins for offline OpenAPI generators.
func BootstrapPluginsForOpenAPI() (*pluginkit.Host, pluginkit.EnablementReader, error) {
	return bootstrapPlugins(context.Background(), nil)
}

func collectPublicRoutePrefixes(r chi.Router) []string {
	prefixes := make(map[string]struct{})
	_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.Contains(route, "/public/") {
			return nil
		}
		prefixes[method+" "+route] = struct{}{}
		return nil
	})
	out := make([]string, 0, len(prefixes))
	for p := range prefixes {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// collectEntitySuites maps every entity to its owning plugin's suite.
func collectEntitySuites(host *pluginkit.Host, entities []string) map[string]string {
	out := make(map[string]string, len(entities))
	for _, name := range entities {
		suite := suites.SuiteKernel
		if host != nil {
			if owner, ok := host.EntityOwner(name); ok {
				if id, known := suites.SuiteForModule(owner); known {
					suite = id
				}
			}
		}
		out[name] = string(suite)
	}
	return out
}

func collectPluginRoutes(host *pluginkit.Host) []OpenAPIPluginRoute {
	if host == nil {
		return nil
	}
	var out []OpenAPIPluginRoute
	for _, m := range host.Manifests() {
		for _, route := range m.Routes {
			out = append(out, OpenAPIPluginRoute{Module: m.ID, Prefix: route, Public: false})
		}
		for _, route := range m.PublicRoutes {
			out = append(out, OpenAPIPluginRoute{Module: m.ID, Prefix: route, Public: true})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module == out[j].Module {
			return out[i].Prefix < out[j].Prefix
		}
		return out[i].Module < out[j].Module
	})
	return out
}
