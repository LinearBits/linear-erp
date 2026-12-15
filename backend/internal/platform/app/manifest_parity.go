package app

import (
	"context"
	"fmt"
	"log/slog"
	"sort"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// ValidateManifestParity cross-checks declared plugin manifests against runtime
// registrations after modules have wired capabilities and functions. This closes
// the gap that caused inventory (20→1 functions) and sales (missing checkout cap)
// regressions documented in MODULE_REFACTOR_LOG Runs 101–103.
//
// Checks:
//  1. Forward — every declared Provides/Functions/Requires is registered at runtime
//  2. Reverse — every capability registered with a module origin is declared in
//     that module's Provides (catches sales.discount-style undeclared bindings)
//
// Every plugin is compiled in, so any mismatch fails boot.
func ValidateManifestParity(
	ctx context.Context,
	host *pluginkit.Host,
	funcReg *functions.Registry,
	svcReg pluginkit.ServiceRegistry,
) error {
	if host == nil || funcReg == nil || svcReg == nil {
		return nil
	}

	registeredFns := toSet(funcReg.Names())
	registeredCaps := toSet(svcReg.RegisteredCapabilities())

	manifestByID := make(map[string]pluginkit.Manifest, len(host.Manifests()))
	for _, m := range host.Manifests() {
		manifestByID[m.ID] = m
	}

	var (
		warnCount int
		fatal     []string
	)

	for _, m := range host.Manifests() {
		const level = slog.LevelError

		for _, cap := range m.Provides {
			capStr := string(cap)
			if registeredCaps[capStr] {
				continue
			}
			warnCount++
			logging.InfraEvent(
				ctx, level, "server.manifest.provides_not_registered",
				slog.String("plugin", m.ID),
				slog.String("capability", capStr),
				slog.Bool("core", m.Core),
			)
			fatal = append(fatal, fmt.Sprintf("%s provides %q but capability is not registered at runtime", m.ID, capStr))
		}

		for _, fn := range m.Functions {
			if registeredFns[fn] {
				continue
			}
			warnCount++
			logging.InfraEvent(
				ctx, level, "server.manifest.function_not_registered",
				slog.String("plugin", m.ID),
				slog.String("function", fn),
				slog.Bool("core", m.Core),
			)
			fatal = append(fatal, fmt.Sprintf("%s declares function %q but it is not registered at runtime", m.ID, fn))
		}

		for _, req := range m.Requires {
			capStr := string(req)
			if registeredCaps[capStr] {
				continue
			}
			warnCount++
			logging.InfraEvent(
				ctx, level, "server.manifest.requires_not_registered",
				slog.String("plugin", m.ID),
				slog.String("capability", capStr),
				slog.Bool("core", m.Core),
			)
			fatal = append(fatal, fmt.Sprintf("%s requires %q but capability is not registered at runtime", m.ID, capStr))
		}
	}

	// Reverse: registered-with-origin ⊆ that origin's Provides.
	for _, info := range svcReg.ListProviders() {
		if info.OriginID == "" {
			continue
		}
		m, known := manifestByID[info.OriginID]
		if !known {
			continue
		}
		declared := false
		for _, cap := range m.Provides {
			if string(cap) == info.Capability {
				declared = true
				break
			}
		}
		if declared {
			continue
		}
		warnCount++
		logging.InfraEvent(
			ctx, slog.LevelError, "server.manifest.registered_not_declared",
			slog.String("plugin", info.OriginID),
			slog.String("capability", info.Capability),
			slog.Bool("core", m.Core),
		)
		fatal = append(fatal, fmt.Sprintf("%s registers %q but does not declare it in Provides", info.OriginID, info.Capability))
	}

	if warnCount > 0 {
		level := slog.LevelInfo
		if len(fatal) > 0 {
			level = slog.LevelWarn
		}
		logging.InfraEvent(
			ctx, level, "server.manifest.parity.summary",
			slog.Int("mismatch_count", warnCount),
		)
	}

	if len(fatal) > 0 {
		sort.Strings(fatal)
		return fmt.Errorf("manifest/runtime parity: %d mismatch(es): %v", len(fatal), fatal)
	}
	return nil
}

func toSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, item := range items {
		out[item] = true
	}
	return out
}
