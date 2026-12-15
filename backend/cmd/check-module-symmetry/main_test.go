package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDeadCapabilitiesRecognizesProviderPatterns(t *testing.T) {
	root := t.TempDir()

	write := func(rel, body string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	write("internal/platform/plugincaps/caps.go", `
package plugincaps

const (
	CapProvidedByManifest = "provided.manifest"
	CapBoundByHelper = "provided.bound"
	CapRegisteredDirectly = "provided.register"
	CapProvidedByTypedRef = "provided.ref"
	CapDead = "dead.cap"
)
`)

	write("internal/modules/manifest/module.go", `
package manifest

import (
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var _ = pluginkit.New("manifest").Provides(pluginkit.Capability(plugincaps.CapProvidedByManifest)).Build()
`)

	write("internal/modules/bound/module.go", `
package bound

import (
)

func register(registry any) {
	pluginkit.RegisterCapabilityBindings(registry, nil,
		pluginkit.BindCapability(plugincaps.CapBoundByHelper, nil),
	)
}
`)

	write("internal/modules/raw/module.go", `
package raw


func register(reg interface{ Register(string, any) }) {
	reg.Register(plugincaps.CapRegisteredDirectly, struct{}{})
}
`)

	write("internal/modules/ref/module.go", `
package ref


func register(reg interface{ Register(string, any) }) {
	pluginkit.RegisterCapability(reg, pluginkit.ProvidedByTypedRefCapability, struct{}{})
}
`)

	violations := checkDeadCapabilities(root, nil)
	if len(violations) != 1 {
		t.Fatalf("got %d violations, want 1: %#v", len(violations), violations)
	}
	if !strings.Contains(violations[0].Detail, `CapDead ("dead.cap")`) {
		t.Fatalf("unexpected violation detail: %q", violations[0].Detail)
	}
}

func TestHandlerEnforcesAuth_HandleJSON(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "explicit CheckPermission",
			body: `{ if err := h.auth.CheckPermission(r.Context(), "product", "view"); err != nil { return } }`,
			want: true,
		},
		{
			name: "HandleJSON with Resource then Auth",
			body: `{
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "product", Action: plugincaps.ActionView,
		Auth: h.auth,
	}, func(ctx context.Context, req any) (any, error) { return nil, nil })(w, r)
}`,
			want: true,
		},
		{
			name: "HandleJSONNoBody with Auth then Resource",
			body: `{
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Auth: h.auth, Resource: "product", Action: plugincaps.ActionView,
	}, func(ctx context.Context, r *http.Request) (any, error) { return nil, nil })(w, r)
}`,
			want: true,
		},
		{
			name: "HandleJSON missing Resource",
			body: `{
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Auth: h.auth,
	}, func(ctx context.Context, req any) (any, error) { return nil, nil })(w, r)
}`,
			want: false,
		},
		{
			name: "HandleJSON missing Auth",
			body: `{
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "product", Action: plugincaps.ActionView,
	}, func(ctx context.Context, req any) (any, error) { return nil, nil })(w, r)
}`,
			want: false,
		},
		{
			name: "no auth at all",
			body: `{ platformhttp.RespondJSON(w, 200, nil) }`,
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := handlerEnforcesAuth(tc.body); got != tc.want {
				t.Fatalf("handlerEnforcesAuth() = %v, want %v", got, tc.want)
			}
		})
	}
}
