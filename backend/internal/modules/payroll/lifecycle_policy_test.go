package payroll_test

import (
	"context"
	"testing"

	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteCannotMovePayrollRun(t *testing.T) {
	for _, status := range []string{"processing", "calculated", "approved", "paid", "error", "cancelled"} {
		if err := entitypolicy.PrepareGenericCreate("PayrollRun", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
		next := "cancelled"
		if status == "cancelled" {
			next = "calculated"
		}
		if err := entitypolicy.PrepareGenericUpdate("PayrollRun", map[string]any{"status": status}, map[string]any{"status": next}); err == nil {
			t.Fatalf("expected a direct update from %s to %s to fail", status, next)
		}
		if err := entitypolicy.CheckGenericDelete("PayrollRun", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected deleting a %s run to fail", status)
		}
	}
	if err := payrollservice.RejectGenericPayrollRunWrite(context.Background(), map[string]any{}); err == nil {
		t.Fatal("expected a generic payroll run write with no status to fail")
	}
	var cfg crud.EntityConfig
	payrollservice.LockCalculatedPayrollDocument("a payslip's amounts change only through payroll")(&cfg)
	if err := cfg.NormalizeCreate(context.Background(), map[string]any{"net_pay": 100}); err == nil {
		t.Fatal("a generic save must not rewrite a payslip")
	}
	if cfg.BeforeDelete == nil || cfg.BeforeDelete(context.Background(), "slip-1") == nil {
		t.Fatal("a generic delete must not remove a payslip")
	}
	if !cfg.NoArchivable || !cfg.NoVoidable {
		t.Fatal("a payslip must not be archived or voided through a generic action")
	}
	var liability crud.EntityConfig
	payrollservice.LockCalculatedPayrollDocument("a payroll liability changes only through payroll")(&liability)
	if err := liability.NormalizeUpdate(context.Background(), "tax", map[string]any{"amount": 1, "status": "paid"}); err == nil {
		t.Fatal("a generic save must not mark a liability paid or rewrite what is owed")
	}
	var remittance crud.EntityConfig
	payrollservice.LockCalculatedPayrollDocument("a remittance is recorded by payroll")(&remittance)
	if err := remittance.NormalizeCreate(context.Background(), map[string]any{"amount": 50}); err == nil {
		t.Fatal("a generic save must not record a remittance")
	}
}
