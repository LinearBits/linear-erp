package commands

// StandardBusConfig bundles handler wiring and middleware policy into one
// composition helper so app bootstrap does not assemble command buses ad hoc.
type StandardBusConfig struct {
	Wire       WireDeps
	Middleware StandardMiddlewareConfig
}

// NewStandardBus creates a command bus with typed handlers and the canonical
// middleware chain already attached.
func NewStandardBus(cfg StandardBusConfig) *Bus {
	bus := NewBus(cfg.Middleware.Audit)
	WireBus(bus, cfg.Wire)
	bus.UseStandardMiddleware(cfg.Middleware)
	return bus
}
