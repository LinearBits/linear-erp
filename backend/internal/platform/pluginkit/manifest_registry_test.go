package pluginkit

import (
	"strings"
	"testing"
)

func TestRegistry_RegisterRejectsDuplicatePluginID(t *testing.T) {
	reg := NewRegistry()
	reg.Register(New("dup_plugin").Title("First").Build())
	reg.Register(New("dup_plugin").Title("Second").Build())

	failed := reg.Failed()
	if len(failed) != 1 {
		t.Fatalf("failed count=%d want 1", len(failed))
	}
	if err := failed["dup_plugin"]; err == nil || !strings.Contains(err.Error(), "duplicate plugin id") {
		t.Fatalf("expected duplicate id error, got %v", err)
	}
	if len(reg.All()) != 1 {
		t.Fatalf("expected one manifest retained, got %d", len(reg.All()))
	}
}

func TestRegistry_RegisterValidatesDirectManifest(t *testing.T) {
	reg := NewRegistry()
	reg.Register(Manifest{ID: "bad_plugin", Version: "1.0.0", Title: "Bad Plugin", Routes: []string{"bad/route"}})

	failed := reg.Failed()
	if len(failed) != 1 {
		t.Fatalf("failed count=%d want 1", len(failed))
	}
	if err := failed["bad_plugin"]; err == nil || !strings.Contains(err.Error(), "must start with /") {
		t.Fatalf("expected direct manifest validation error, got %v", err)
	}
	if got := len(reg.All()); got != 0 {
		t.Fatalf("registered manifest count = %d, want 0", got)
	}
}

func TestNormalizeRouteShape_TrailingSlashAndDuplicateSeparators(t *testing.T) {
	cases := map[string]string{
		"/a/b/":      "/a/b",
		"a/b/c":      "/a/b/c",
		"//x/{id}//": "/x/{}",
		"/a//b/":     "/a//b",
	}
	for in, want := range cases {
		if got := NormalizeRouteShape(in); got != want {
			t.Errorf("NormalizeRouteShape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeRouteShape(t *testing.T) {
	cases := map[string]string{
		"/companies/{companyId}/keys": "/companies/{}/keys",
		"/companies/{orgId}/keys":     "/companies/{}/keys",
		"/a/b/c":                      "/a/b/c",
		"/x/{id}":                     "/x/{}",
	}
	for in, want := range cases {
		if got := NormalizeRouteShape(in); got != want {
			t.Errorf("NormalizeRouteShape(%q) = %q, want %q", in, got, want)
		}
	}
	// Two routes differing only in placeholder name share one shape, so the
	// registry must treat them as colliding.
	if NormalizeRouteShape("/companies/{companyId}/keys") != NormalizeRouteShape("/companies/{orgId}/keys") {
		t.Fatal("placeholder-only difference should normalize to the same shape")
	}
}

func TestRegistry_IsInstanceScoped(t *testing.T) {
	before := len(DefaultRegistry().All())

	reg := NewRegistry()
	reg.Register(New("instance_only").Title("Instance Only").Build())

	if got := len(reg.All()); got != 1 {
		t.Fatalf("instance registry count = %d, want 1", got)
	}
	if got := len(DefaultRegistry().All()); got != before {
		t.Fatalf("default registry count = %d, want %d", got, before)
	}
}

func TestRegistry_RegisterRejectsRouteCollisionAcrossPublicAndPrivateRoutes(t *testing.T) {
	reg := NewRegistry()
	reg.Register(New("private_plugin").Title("Private Plugin").Routes("/conflict").Build())
	reg.Register(New("public_plugin").Title("Public Plugin").PublicRoutes("/conflict").Build())

	failed := reg.Failed()
	if len(failed) != 1 {
		t.Fatalf("failed count=%d want 1", len(failed))
	}
	if err := failed["public_plugin"]; err == nil {
		t.Fatal("expected public_plugin registration failure")
	}
}

func TestRegistry_RegisterRejectsFunctionCollision(t *testing.T) {
	reg := NewRegistry()
	reg.Register(New("first_plugin").Title("First Plugin").Functions("sharedFunction").Build())
	reg.Register(New("second_plugin").Title("Second Plugin").Functions("sharedFunction").Build())

	failed := reg.Failed()
	if len(failed) != 1 {
		t.Fatalf("failed count=%d want 1", len(failed))
	}
	if err := failed["second_plugin"]; err == nil {
		t.Fatal("expected second_plugin registration failure")
	}
}
