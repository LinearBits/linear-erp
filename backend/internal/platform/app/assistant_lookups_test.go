package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	aiservice "github.com/LinearBits/linear-erp/internal/modules/ai/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// The assistant reads the ERP through a fixed list of read-only functions and
// hands each one inputs under names of its own choosing. Every one of them
// must still be what the list says: registered, read-only, behind a
// permission, declared by an app (the app's enablement gates it), and willing
// to decode the inputs the assistant sends. Functions decode strictly, so a
// renamed field would otherwise fail only when a person asks.
func TestAssistantLookupsMatchTheFunctionsTheyRun(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	wired, err := wireOfflineModuleServices(openAPICfg())
	if err != nil {
		t.Fatalf("wire modules: %v", err)
	}
	_, registry, err := registerModulesAndFunctions(wired.deps, wired.services)
	if err != nil {
		t.Fatalf("register modules: %v", err)
	}
	owners := map[string]string{}
	for _, manifest := range pluginkit.All() {
		for _, fn := range manifest.Functions {
			owners[fn] = manifest.ID
		}
	}
	samples := map[string]any{"string": "2026-01-31", "integer": 5, "number": 60.0, "boolean": true}

	lookups := aiservice.Lookups()
	if len(lookups) < 10 {
		t.Fatalf("%d lookups, want the assistant's whole list", len(lookups))
	}
	for _, lookup := range lookups {
		t.Run(lookup.Name, func(t *testing.T) {
			if !registry.Has(lookup.Function) {
				t.Fatalf("%s is not registered", lookup.Function)
			}
			if !registry.IsReadOnly(lookup.Function) {
				t.Fatalf("%s is not registered read-only", lookup.Function)
			}
			policy, ok := registry.GetPermission(lookup.Function)
			if !ok || policy.AllowAll || strings.TrimSpace(policy.Resource) == "" {
				t.Fatalf("%s must sit behind a permission, has %+v", lookup.Function, policy)
			}
			if owners[lookup.Function] == "" {
				t.Fatalf("no app's manifest declares %s", lookup.Function)
			}

			payload := map[string]any{}
			for name, kind := range lookup.Inputs {
				sample, known := samples[kind]
				if !known {
					t.Fatalf("input %s has JSON type %q, which this check cannot sample", name, kind)
				}
				payload[name] = sample
			}
			raw, _ := json.Marshal(payload)
			// Offline there is no workspace or database: the function fails
			// once it runs. Only its decoding of the inputs is under test.
			func() {
				defer func() { _ = recover() }()
				if _, err := registry.Dispatch(context.Background(), lookup.Function, raw); err != nil && strings.Contains(err.Error(), "invalid payload") {
					t.Fatalf("%s does not take the inputs %s: %v", lookup.Function, raw, err)
				}
			}()
		})
	}
}

// The report planner runs three functions of the dashboard app with inputs
// the model writes under the planner's schema. As for the assistant's
// lookups, each must be registered, read-only, behind a permission and
// declared by an app, and must decode every input the planner can send.
func TestReportPlannerCallsMatchTheFunctionsTheyRun(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	wired, err := wireOfflineModuleServices(openAPICfg())
	if err != nil {
		t.Fatalf("wire modules: %v", err)
	}
	_, registry, err := registerModulesAndFunctions(wired.deps, wired.services)
	if err != nil {
		t.Fatalf("register modules: %v", err)
	}
	owners := map[string]string{}
	for _, manifest := range pluginkit.All() {
		for _, fn := range manifest.Functions {
			owners[fn] = manifest.ID
		}
	}
	calls := aiservice.PlannerCalls()
	if len(calls) != 3 {
		t.Fatalf("%d planner calls, want 3", len(calls))
	}
	for function, payload := range calls {
		t.Run(function, func(t *testing.T) {
			if !registry.Has(function) || !registry.IsReadOnly(function) {
				t.Fatalf("%s must be registered read-only", function)
			}
			policy, ok := registry.GetPermission(function)
			if !ok || policy.AllowAll || strings.TrimSpace(policy.Resource) == "" {
				t.Fatalf("%s must sit behind a permission, has %+v", function, policy)
			}
			if owners[function] == "" {
				t.Fatalf("no app's manifest declares %s", function)
			}
			raw, _ := json.Marshal(payload)
			func() {
				defer func() { _ = recover() }()
				if _, err := registry.Dispatch(context.Background(), function, raw); err != nil && strings.Contains(err.Error(), "invalid payload") {
					t.Fatalf("%s does not take the inputs %s: %v", function, raw, err)
				}
			}()
		})
	}
}
