package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestEmptyStubManifestIDsSkipsCoreAndPopulatedManifests(t *testing.T) {
	got := emptyStubManifestIDs([]pluginkit.Manifest{
		{ID: "z_empty_feature"},
		{ID: "core_stub", Core: true},
		{ID: "a_empty_feature"},
		{ID: "with_route", Routes: []string{"/with-route"}},
		{ID: "with_public_route", PublicRoutes: []string{"/public"}},
		{ID: "with_function", Functions: []string{"doThing"}},
		{ID: "with_command", Commands: []pluginkit.CommandSpec{{Name: "doThing"}}},
		{ID: "with_entity", Entities: []pluginkit.Entity{{Name: "Thing", Table: "things"}}},
		{ID: "with_published_event", Events: pluginkit.Events{Publishes: []string{"thing.changed"}}},
		{ID: "with_subscribed_event", Events: pluginkit.Events{Subscribes: []string{"thing.changed"}}},
		{ID: "with_capability", Provides: []pluginkit.Capability{"thing.cap"}},
	})
	want := []string{"a_empty_feature", "z_empty_feature"}
	if len(got) != len(want) {
		t.Fatalf("emptyStubManifestIDs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("emptyStubManifestIDs = %v, want %v", got, want)
		}
	}
}

func TestManifestHasRuntimeSurface(t *testing.T) {
	cases := []struct {
		name string
		m    pluginkit.Manifest
		want bool
	}{
		{name: "empty", want: false},
		{name: "route", m: pluginkit.Manifest{Routes: []string{"/private"}}, want: true},
		{name: "public route", m: pluginkit.Manifest{PublicRoutes: []string{"/public"}}, want: true},
		{name: "function", m: pluginkit.Manifest{Functions: []string{"doThing"}}, want: true},
		{name: "command", m: pluginkit.Manifest{Commands: []pluginkit.CommandSpec{{Name: "doThing"}}}, want: true},
		{name: "entity", m: pluginkit.Manifest{Entities: []pluginkit.Entity{{Name: "Thing", Table: "things"}}}, want: true},
		{name: "published event", m: pluginkit.Manifest{Events: pluginkit.Events{Publishes: []string{"thing.changed"}}}, want: true},
		{name: "subscribed event", m: pluginkit.Manifest{Events: pluginkit.Events{Subscribes: []string{"thing.changed"}}}, want: true},
		{name: "capability", m: pluginkit.Manifest{Provides: []pluginkit.Capability{"thing.cap"}}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := manifestHasRuntimeSurface(tc.m); got != tc.want {
				t.Fatalf("manifestHasRuntimeSurface() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPluginLoadSummariesExposeBootstrapShape(t *testing.T) {
	got := pluginLoadSummaries([]pluginkit.Manifest{
		{
			ID:               "summary_plugin",
			Routes:           []string{"/private"},
			PublicRoutes:     []string{"/public"},
			Functions:        []string{"doThing", "undoThing"},
			Core:             true,
			EnabledByDefault: true,
		},
	})
	if len(got) != 1 {
		t.Fatalf("pluginLoadSummaries count = %d, want 1", len(got))
	}
	summary := got[0]
	if summary["plugin_id"] != "summary_plugin" ||
		summary["routes"] != 1 ||
		summary["public_routes"] != 1 ||
		summary["functions"] != 2 ||
		summary["core"] != true ||
		summary["enabled_default"] != true {
		t.Fatalf("unexpected summary: %#v", summary)
	}
}

func TestMissingRequiredConfigFieldsHonorsDefaultsAndLookup(t *testing.T) {
	manifests := []pluginkit.Manifest{
		{
			ID: "configured_plugin",
			ConfigSchema: []pluginkit.ConfigSchemaField{
				{Key: "MISSING_REQUIRED", Required: true},
				{Key: "HAS_DEFAULT", Required: true, Default: "fallback"},
				{Key: "BLANK_DEFAULT", Required: true, Default: "  "},
				{Key: "PRESENT_REQUIRED", Required: true},
				{Key: "BLANK_PRESENT", Required: true},
				{Key: "OPTIONAL_EMPTY"},
			},
		},
	}
	lookup := func(key string) string {
		if key == "PRESENT_REQUIRED" {
			return "set"
		}
		if key == "BLANK_PRESENT" {
			return "  "
		}
		return ""
	}
	got := missingRequiredConfigFields(manifests, lookup)
	want := []string{"configured_plugin.MISSING_REQUIRED", "configured_plugin.BLANK_DEFAULT", "configured_plugin.BLANK_PRESENT"}
	if len(got) != len(want) {
		t.Fatalf("missingRequiredConfigFields = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("missingRequiredConfigFields = %v, want %v", got, want)
		}
	}
}

func TestMissingRequiredConfigFieldsTreatsNilLookupAsMissing(t *testing.T) {
	got := missingRequiredConfigFields([]pluginkit.Manifest{
		{
			ID: "configured_plugin",
			ConfigSchema: []pluginkit.ConfigSchemaField{
				{Key: "MISSING_REQUIRED", Type: "string", Required: true},
				{Key: "HAS_DEFAULT", Type: "string", Required: true, Default: "fallback"},
			},
		},
	}, nil)
	if len(got) != 1 || got[0] != "configured_plugin.MISSING_REQUIRED" {
		t.Fatalf("missingRequiredConfigFields = %v, want [configured_plugin.MISSING_REQUIRED]", got)
	}
}

func TestPluginRegistrationFailuresAreSorted(t *testing.T) {
	got := pluginRegistrationFailures(map[string]error{
		"zeta":  errors.New("last"),
		"alpha": errors.New("first"),
	})
	if len(got) != 2 {
		t.Fatalf("pluginRegistrationFailures count = %d, want 2", len(got))
	}
	if got[0].pluginID != "alpha" || got[0].err != "first" ||
		got[1].pluginID != "zeta" || got[1].err != "last" {
		t.Fatalf("pluginRegistrationFailures = %#v", got)
	}
}

func TestFailedPluginRegistrationErrorIncludesCount(t *testing.T) {
	err := failedPluginRegistrationError(context.Background(), 2, map[string]error{
		"alpha": errors.New("first"),
	})
	if err == nil {
		t.Fatal("expected failed registration error")
	}
	if !strings.Contains(err.Error(), "2 plugin(s) failed manifest registration") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDefaultEntityRegistryDriftProblemsSkipsInjectedRegistry(t *testing.T) {
	if problems := defaultEntityRegistryDriftProblems(entityregistry.NewRegistry()); len(problems) != 0 {
		t.Fatalf("defaultEntityRegistryDriftProblems = %v, want none for injected registry", problems)
	}
}
