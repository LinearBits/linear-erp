package payroll

import (
	"testing"

	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_approvePayrollRun_hasPermissionPolicy(t *testing.T) {
	reg := functions.NewRegistry()
	payrollservice.RegisterFunctions(reg, nil, NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{})))

	p, ok := reg.GetPermission("approvePayrollRun")
	if !ok {
		t.Fatal("approvePayrollRun not registered")
	}
	if p.Resource != "payrollrun" || p.Action != string(platformauth.ActionApprove) {
		t.Fatalf("permission=%+v want payroll_runs:approve", p)
	}
}

func TestRegisterFunctions_payPayrollRun_hasPermissionPolicy(t *testing.T) {
	reg := functions.NewRegistry()
	payrollservice.RegisterFunctions(reg, nil, NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{})))

	p, ok := reg.GetPermission("payPayrollRun")
	if !ok {
		t.Fatal("payPayrollRun not registered")
	}
	// Paying an approved run is its own duty.
	if p.Resource != "payrollrun" || p.Action != string(platformauth.ActionEdit) {
		t.Fatalf("permission=%+v want payroll_runs:edit", p)
	}
}
