package repository

import "testing"

func TestApplyDefaultCompanyLogo(t *testing.T) {
	data := map[string]any{"name": "Noor Shop"}
	applyDefaultCompanyLogo(data)
	if data["logo_url"] != "default:logo/hexagon-indigo" {
		t.Fatalf("logo_url = %v", data["logo_url"])
	}
	kept := map[string]any{"name": "Noor Shop", "logo_url": "/api/v1/files/logo.png"}
	applyDefaultCompanyLogo(kept)
	if kept["logo_url"] != "/api/v1/files/logo.png" {
		t.Fatalf("an uploaded logo was replaced: %v", kept["logo_url"])
	}
}
