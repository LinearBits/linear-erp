package pluginkit

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EnablementReader reports which plugins are enabled for a tenant. It maps a
// tenant to the set of enabled plugin IDs (== modules.code). A nil/empty result
// for a tenant means "no explicit configuration", and the host falls back to
// EffectiveEnabledByDefault. Implemented over the tenant_modules table.
//
// Company overrides take precedence over tenant defaults.
type EnablementReader interface {
	EnabledPlugins(ctx context.Context, tenantID string) (map[string]bool, error)
	// CompanyEnabledPlugins returns company-level plugin overrides, or (nil, nil)
	// if the implementation does not support per-company gating.
	CompanyEnabledPlugins(ctx context.Context, tenantID, companyID string) (map[string]bool, error)
}

// IsEnabled reports whether pluginID is active for tenantID. Core plugins are
// always enabled. Otherwise the reader is consulted; when the reader has no
// opinion for that tenant (no row), EffectiveEnabledByDefault decides.
func (h *Host) IsEnabled(ctx context.Context, reader EnablementReader, tenantID, pluginID string) (bool, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == tenantID && scope.CompanyID != "" {
		return h.IsEnabledForCompany(ctx, reader, tenantID, scope.CompanyID, pluginID)
	}
	return h.isEnabledForTenant(ctx, reader, tenantID, pluginID)
}

func (h *Host) isEnabledForTenant(ctx context.Context, reader EnablementReader, tenantID, pluginID string) (bool, error) {
	m, ok := h.byID[pluginID]
	if !ok {
		return false, fmt.Errorf("plugin host: unknown plugin %q", pluginID)
	}
	if m.Core {
		return true, nil
	}
	if reader == nil || tenantID == "" {
		return false, nil
	}
	enabled, err := reader.EnabledPlugins(ctx, tenantID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "host.enablement_read_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "Host.IsEnabled"),
			slog.String(logging.FieldFailureStep, "enabled_plugins"),
			slog.String("plugin", pluginID),
			slog.String("tenant_id", tenantID),
		)
		return false, err
	}
	if len(enabled) == 0 {
		return EffectiveEnabledByDefault(m), nil
	}
	if v, present := enabled[pluginID]; present {
		return v, nil
	}
	return EffectiveEnabledByDefault(m), nil
}

// IsEnabledForCompany reports whether pluginID is active for a specific company within
// a tenant. Core plugins are always enabled. When the reader returns company-level
// overrides via CompanyEnabledPlugins those take precedence; otherwise the call
// falls back to the tenant-level IsEnabled decision.
func (h *Host) IsEnabledForCompany(ctx context.Context, reader EnablementReader, tenantID, companyID, pluginID string) (bool, error) {
	m, ok := h.byID[pluginID]
	if !ok {
		return false, fmt.Errorf("plugin host: unknown plugin %q", pluginID)
	}
	if m.Core {
		return true, nil
	}
	if reader == nil || tenantID == "" {
		return false, nil
	}
	if companyID != "" {
		companySet, err := reader.CompanyEnabledPlugins(ctx, tenantID, companyID)
		if err != nil {
			return false, err
		}
		if len(companySet) > 0 {
			if v, present := companySet[pluginID]; present {
				return v, nil
			}
		}
	}
	// No company-level override; fall back to tenant-level check.
	return h.isEnabledForTenant(ctx, reader, tenantID, pluginID)
}

// ValidateDisable checks whether disabling pluginID would break any currently-enabled
// plugin that depends on a capability it provides. isEnabled reports whether each
// plugin is currently enabled (before the proposed disable). Core plugins are always
// considered enabled regardless of isEnabled.
//
// Unlike ValidateEnabledSet (which validates an already-computed prospective set),
// ValidateDisable identifies the specific dependent plugin so the error message can
// name both parties: "Cannot disable 'sales': 'pos' requires it".
//
// Returns nil if the disable is safe (no enabled plugin requires a capability
// provided exclusively by pluginID).
func (h *Host) ValidateDisable(pluginID string, isEnabled func(string) bool) error {
	target, ok := h.byID[pluginID]
	if !ok || len(target.Provides) == 0 {
		return nil
	}
	provided := make(map[Capability]struct{}, len(target.Provides))
	for _, c := range target.Provides {
		provided[c] = struct{}{}
	}

	enabled := func(id string) bool {
		if m, ok := h.byID[id]; ok && m.Core {
			return true
		}
		return isEnabled(id)
	}

	for _, id := range h.order {
		if id == pluginID {
			continue
		}
		if !enabled(id) {
			continue
		}
		m := h.byID[id]
		for _, req := range m.Requires {
			if _, hit := provided[req]; !hit {
				continue
			}
			return fmt.Errorf("cannot disable %q: %q requires it", pluginID, id)
		}
	}
	return nil
}

// ValidateEnabledSet checks that the prospective enabled set is dependency-
// consistent: every enabled plugin's required capabilities are provided by some
// enabled  Core plugins always count as enabled regardless of isEnabled.
//
// For each capability a plugin Requires, the provider is resolved via the
// capability index. If the provider is a known plugin in byID but is NOT enabled
// (and no other enabled plugin provides the same capability — capabilities have a
// single provider, so the resolved provider is the only candidate), the set is
// rejected with an error naming the dependent plugin and the unmet capability.
//
// It returns the first violation it finds (plugins scanned in startup order for
// determinism). A nil error means disabling/enabling to reach this set is safe.
func (h *Host) ValidateEnabledSet(isEnabled func(pluginID string) bool) error {
	enabled := func(id string) bool {
		if m, ok := h.byID[id]; ok && m.Core {
			return true
		}
		return isEnabled(id)
	}

	for _, id := range h.order {
		if !enabled(id) {
			continue
		}
		m := h.byID[id]
		// Validate DependsOn: every plugin dependency must also be enabled. (be-plugin-010)
		for _, dep := range m.DependsOn {
			if !enabled(dep) {
				return fmt.Errorf("plugin %q depends on plugin %q, which is not enabled", id, dep)
			}
		}
		// Validate Requires: every capability must be provided by an enabled
		for _, req := range m.Requires {
			if providerID := h.provider[req]; !enabled(providerID) {
				return fmt.Errorf("plugin %q requires capability %q provided by plugin %q, which is not enabled", id, req, providerID)
			}
		}
	}
	return nil
}
