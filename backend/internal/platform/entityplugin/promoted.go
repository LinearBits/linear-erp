package entityplugin

import (
	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type EntityConfigMutator func(*crud.EntityConfig)

func WithCreateUpdateNormalizers(create, update crud.Hook) EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = create
		cfg.NormalizeUpdate = crud.UpdateHookFromHook(update)
	}
}

func WithFunctionRegistry(register func(*functions.Registry)) func(any) {
	return functions.WithRegistry(register)
}

type PromotedOptions struct {
	Configurers  map[string]EntityConfigMutator
	StatusPath   string
	Routes       func(chi.Router)
	PublicRoutes func(any)
	Functions    func(any)
	Subscribers  func(*events.Bus)
	Jobs         func(pluginkit.BackgroundJobDeps, func(pluginkit.BackgroundJobSpec))
}

type promotedModule struct {
	manifest pluginkit.Manifest
	spec     Spec
	deps     pluginkit.ServiceDeps
	status   *StatusHandler
	options  PromotedOptions
}

func NewPromotedModule(
	deps pluginkit.ServiceDeps,
	spec Spec,
	manifest pluginkit.Manifest,
	options PromotedOptions,
) pluginkit.Plugin {
	if options.StatusPath == "" {
		options.StatusPath = "/status"
	}
	return &promotedModule{
		manifest: manifest,
		spec:     spec,
		deps:     deps,
		status:   NewStatusHandler(spec.ID, spec.Title),
		options:  options,
	}
}

func (m *promotedModule) Name() string                 { return m.spec.ID }
func (m *promotedModule) Manifest() pluginkit.Manifest { return m.manifest }

func (m *promotedModule) RegisterRoutes(r any) {
	for _, e := range m.spec.Entities {
		cfg := crud.EntityConfigFor(e.Name, m.spec.ID)
		if configure, ok := m.options.Configurers[e.Name]; ok && configure != nil {
			configure(&cfg)
		}
		crud.RegisterConfiguredEntity(cfg, m.deps)
	}

	pluginkit.ApplyChiRouter(r, func(router chi.Router) {
		router.Get(m.options.StatusPath, m.status.ServeHTTP)
		if m.options.Routes != nil {
			m.options.Routes(router)
		}
	})
}

func (m *promotedModule) RegisterPublicRoutes(r any) {
	if m.options.PublicRoutes != nil {
		m.options.PublicRoutes(r)
	}
}

func (m *promotedModule) RegisterFunctions(r any) {
	if m.options.Functions != nil {
		m.options.Functions(r)
	}
}

func (m *promotedModule) RegisterSubscribers(bus *events.Bus) {
	if m.options.Subscribers != nil {
		m.options.Subscribers(bus)
	}
}

func (m *promotedModule) RegisterJobs(deps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	if m.options.Jobs != nil {
		m.options.Jobs(deps, register)
	}
}

var _ pluginkit.Plugin = (*promotedModule)(nil)
