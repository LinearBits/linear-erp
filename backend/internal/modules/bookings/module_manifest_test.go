package bookings_test

import (
	"testing"

	_ "github.com/LinearBits/linear-erp/internal/modules/bookings"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestModuleIntegrationManifestRegistered(t *testing.T) {
	assertModuleManifestRegistered(t, "bookings")
}

func assertModuleManifestRegistered(t *testing.T, moduleID string) {
	t.Helper()
	for _, manifest := range pluginkit.All() {
		if manifest.ID != moduleID {
			continue
		}
		if manifest.Title == "" || manifest.Version == "" {
			t.Fatalf("manifest %q missing title or version", moduleID)
		}
		return
	}
	t.Fatalf("manifest %q not registered", moduleID)
}

// The appointments calendar loads a date range by appointment_start.
func TestAppointmentsCanBeFilteredByStart(t *testing.T) {
	for _, manifest := range pluginkit.All() {
		if manifest.ID != "bookings" {
			continue
		}
		for _, entity := range manifest.Entities {
			if entity.Table != "appointments" {
				continue
			}
			for _, field := range entity.AllowedFilterFields {
				if field == "appointment_start" {
					return
				}
			}
			t.Fatalf("appointment filters = %v, want appointment_start", entity.AllowedFilterFields)
		}
	}
	t.Fatal("appointments entity not declared")
}
