package system

import "testing"

func TestSystemManifest_SettingsWriteContract(t *testing.T) {
	var sawSetting, sawCompany, sawIdempotency, sawModule, sawTenantModule bool
	for _, entity := range systemManifest.Entities {
		switch entity.Name {
		case "systemsetting":
			sawSetting = true
			want := map[string]bool{"is_encrypted": false, "is_system": false, "is_public": false}
			for _, field := range entity.RestrictedFields {
				if _, ok := want[field]; ok {
					want[field] = true
				}
			}
			for field, seen := range want {
				if !seen {
					t.Fatalf("systemsetting restricted fields = %v, missing %s", entity.RestrictedFields, field)
				}
			}
		case "companysettings":
			sawCompany = true
			if !entity.ReadOnly {
				t.Fatal("companysettings generic writes must stay disabled; a save would change a feature flag")
			}
		case "module":
			sawModule = true
			if !entity.ReadOnly {
				t.Fatal("module generic writes must stay disabled; plugin sync owns the catalog")
			}
		case "tenantmodule":
			sawTenantModule = true
			if !entity.ReadOnly {
				t.Fatal("tenantmodule generic writes must stay disabled; the module toggle owns enablement")
			}
		case "idempotencyrecord":
			sawIdempotency = true
			if !entity.ReadOnly {
				t.Fatal("idempotencyrecord generic writes must stay disabled; a sale or return writes the record")
			}
		}
	}
	if !sawSetting || !sawCompany || !sawIdempotency || !sawModule || !sawTenantModule {
		t.Fatal("system settings, company settings, idempotency records, modules and tenant modules must be declared")
	}
}
