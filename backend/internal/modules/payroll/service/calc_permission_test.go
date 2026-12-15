package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

// Calculating a payroll run is payrollrun:create, apart from approving it.
func TestPayrollStartUsesCatalogCreatePermission(t *testing.T) {
	registry := functions.NewRegistry()
	RegisterFunctions(registry, (*Service)(nil), nil)
	permission, ok := registry.GetPermission("processPayroll")
	if !ok || permission.Resource != authcore.NormalizeResource("payroll_runs") || permission.Action != string(authcore.ActionCreate) {
		t.Fatalf("payroll start permission = %+v, want payroll_runs create", permission)
	}
}
