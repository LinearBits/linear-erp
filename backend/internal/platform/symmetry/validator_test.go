package symmetry_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/symmetry"
)

func TestValidate_MissingCapFails(t *testing.T) {
	t.Parallel()
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{
			ID:       "crm",
			Version:  "1.0.0",
			Title:    "CRM",
			Provides: []pluginkit.Capability{"crm.leads"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := pluginkit.NewServiceRegistry()
	report := symmetry.Validate(host, reg)
	if report.OK() {
		t.Fatal("expected MISSING_CAPABILITY when the provider did not register")
	}
}
