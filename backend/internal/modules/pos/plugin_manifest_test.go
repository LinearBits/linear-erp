package pos

import "testing"

func TestPOSTerminalConfigManifestRequiresRegister(t *testing.T) {
	for _, entity := range posManifest.Entities {
		if entity.Name != "posterminalconfig" {
			continue
		}
		requiresRegister := false
		for _, field := range entity.RequiredFields {
			if field == "register_id" {
				requiresRegister = true
				break
			}
		}
		if !requiresRegister {
			t.Fatalf("posterminalconfig required fields = %#v, want register_id", entity.RequiredFields)
		}
		for _, field := range entity.AllowedFilterFields {
			if field == "register_id" {
				return
			}
		}
		t.Fatalf("posterminalconfig filter fields = %#v, want register_id", entity.AllowedFilterFields)
	}
	t.Fatal("posterminalconfig missing from POS manifest")
}
