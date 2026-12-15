package tax

import "testing"

func TestTaxManifestZoneIsActiveOrInactive(t *testing.T) {
	t.Parallel()
	for _, entity := range pluginManifest.Entities {
		if entity.Name != "TaxZone" {
			continue
		}
		if entity.DefaultStatus != "active" {
			t.Fatalf("DefaultStatus = %q", entity.DefaultStatus)
		}
		if len(entity.AllowedStatuses) != 2 || entity.AllowedStatuses[0] != "active" || entity.AllowedStatuses[1] != "inactive" {
			t.Fatalf("AllowedStatuses = %#v", entity.AllowedStatuses)
		}
		return
	}
	t.Fatal("TaxZone missing from the tax manifest")
}
