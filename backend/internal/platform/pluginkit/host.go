package pluginkit

import (
	"log/slog"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func logHostValidation(event string, err error, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "NewHost"),
		slog.String(logging.FieldFailureStep, "validate"),
	}, attrs...)
	logging.InfraEvent(
		logging.RootContext("platform", "plugin"),
		slog.LevelWarn,
		event,
		all...,
	)
}

// Host resolves a set of plugin manifests into a validated, ordered system. It
// checks that every dependency and required capability is satisfied, rejects
// cycles, and exposes the startup order plus per-tenant enablement.
type Host struct {
	byID           map[string]Manifest
	order          []string              // topologically sorted plugin IDs
	provider       map[Capability]string // capability -> providing plugin ID
	funcByPlugin   map[string]string     // functionName -> plugin ID
	routeByPlugin  map[string]string     // routePrefix -> plugin ID
	entityByPlugin map[string]string     // normalized entity name -> plugin ID

	// registry is the runtime capability registry this Host's plugins resolve
	// their dependencies through. Attached after construction (AttachRegistry)
	// once the composition root has built it, since registry construction and
	// manifest validation are independent steps that can happen in either order.
	registry ServiceRegistry

	// enablementGate is the per-tenant gate Resolve applies once this Host is
	// installed via SetActiveHost (see resolve.go).
	enablementGate atomic.Pointer[enablementGateFunc]
}

// AttachRegistry associates the runtime capability registry with this Host.
// Call once from the composition root after both the Host and the registry
// have been built. Registry returns nil until this is called.
func (h *Host) AttachRegistry(reg ServiceRegistry) { h.registry = reg }

// Registry returns the capability registry attached via AttachRegistry, or
// nil if none has been attached (e.g. Hosts built for manifest-only
// validation in tests).
func (h *Host) Registry() ServiceRegistry { return h.registry }

// Order returns plugin IDs in dependency order (dependencies first).
func (h *Host) Order() []string {
	out := make([]string, len(h.order))
	copy(out, h.order)
	return out
}

// Manifests returns all manifests in dependency order.
func (h *Host) Manifests() []Manifest {
	out := make([]Manifest, 0, len(h.order))
	for _, id := range h.order {
		out = append(out, h.byID[id])
	}
	return out
}

// Get returns a manifest by id.
func (h *Host) Get(id string) (Manifest, bool) {
	m, ok := h.byID[id]
	return m, ok
}

// Provider returns the plugin id that provides a capability.
func (h *Host) Provider(c Capability) (string, bool) {
	id, ok := h.provider[c]
	return id, ok
}
