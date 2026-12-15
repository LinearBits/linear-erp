package pluginkit

import "testing"

func TestFilterManifestsBySurface_UnknownSurfaceReturnsAll(t *testing.T) {
	manifests := []Manifest{{ID: "crm"}, {ID: "webhooks"}}
	got := FilterManifestsBySurface(manifests, "unknown-surface")
	if len(got) != len(manifests) {
		t.Fatalf("unknown surface should return all manifests, got %d", len(got))
	}
}

func TestFilterManifestsBySurface_EmptyInputs(t *testing.T) {
	if got := FilterManifestsBySurface(nil, "tenant"); len(got) != 0 {
		t.Fatalf("nil manifests: got %v", got)
	}
	if got := FilterOrderBySurface(nil, "tenant"); len(got) != 0 {
		t.Fatalf("nil order: got %v", got)
	}
	if got := FilterOrderBySurface([]string{}, "platform"); len(got) != 0 {
		t.Fatalf("empty order: got %v", got)
	}
}

func TestFilterManifestsBySurface_PlatformAndTenantSlices(t *testing.T) {
	manifests := []Manifest{
		{ID: "crm"},
		{ID: "auth"},
		{ID: "webhooks"},
	}
	tenant := FilterManifestsBySurface(manifests, "tenant")
	platform := FilterManifestsBySurface(manifests, "platform")
	ids := map[string]int{}
	for _, m := range tenant {
		ids[m.ID]++
	}
	for _, m := range platform {
		ids[m.ID]++
	}
	for id, count := range ids {
		if count > 1 {
			t.Fatalf("plugin %q appeared in multiple surface slices", id)
		}
	}
}

func TestSurfaceCatalog_IsInstanceScoped(t *testing.T) {
	defaultHasCRM := IsPlatformSurfacePlugin("crm")

	catalog := NewSurfaceCatalog("crm")
	if !catalog.IsPlatform("crm") {
		t.Fatal("instance catalog should classify crm as platform")
	}
	if got := IsPlatformSurfacePlugin("crm"); got != defaultHasCRM {
		t.Fatalf("default surface classification changed unexpectedly: got %v want %v", got, defaultHasCRM)
	}
}

func TestFilterManifestsBySurface(t *testing.T) {
	manifests := []Manifest{
		{ID: "crm"},
		{ID: "auth"},
		{ID: "webhooks"},
		{ID: "system"},
	}

	tenant := FilterManifestsBySurface(manifests, "tenant")
	if len(tenant) != 2 {
		t.Fatalf("tenant surface: want 2, got %d", len(tenant))
	}

	platform := FilterManifestsBySurface(manifests, "platform")
	if len(platform) != 2 {
		t.Fatalf("platform surface: want 2, got %d", len(platform))
	}

	all := FilterManifestsBySurface(manifests, "")
	if len(all) != 4 {
		t.Fatalf("all surface: want 4, got %d", len(all))
	}
	all[0].ID = "mutated"
	if manifests[0].ID != "crm" {
		t.Fatal("default surface filter should return a copy, not alias the input slice")
	}
}

func TestIsPlatformSurfacePlugin(t *testing.T) {
	if !IsPlatformSurfacePlugin("webhooks") {
		t.Fatal("webhooks should be platform surface")
	}
	if !IsPlatformSurfacePlugin("observability") {
		t.Fatal("observability should be platform surface")
	}
	if IsPlatformSurfacePlugin("crm") {
		t.Fatal("crm should not be platform surface")
	}
}

func TestFilterOrderBySurface(t *testing.T) {
	order := []string{"crm", "auth", "webhooks", "system"}

	tenant := FilterOrderBySurface(order, "tenant")
	if len(tenant) != 2 || tenant[0] != "crm" || tenant[1] != "auth" {
		t.Fatalf("tenant order: got %v", tenant)
	}

	platform := FilterOrderBySurface(order, "platform")
	if len(platform) != 2 || platform[0] != "webhooks" || platform[1] != "system" {
		t.Fatalf("platform order: got %v", platform)
	}

	all := FilterOrderBySurface(order, "")
	if len(all) != 4 {
		t.Fatalf("all order: got %v", all)
	}
	all[0] = "mutated"
	if order[0] != "crm" {
		t.Fatal("default surface order filter should return a copy, not alias the input slice")
	}
}
