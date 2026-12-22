package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSalaryAssignmentChecks(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seed := func(entity string, row map[string]any) {
		if row["company_id"] == nil {
			row["company_id"] = "c1"
		}
		row["tenant_id"] = "t1"
		repo.Seed(entity, row)
	}
	seed("SalaryComponent", map[string]any{"id": "housing", "calculation_type": "fixed"})
	seed("SalaryComponent", map[string]any{"id": "pension", "calculation_type": "percentage"})
	seed("Employee", map[string]any{"id": "e1"})
	seed("Employee", map[string]any{"id": "e-other", "company_id": "c2"})
	reg := pluginkit.NewServiceRegistry()
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	for _, tc := range []struct {
		name string
		data map[string]any
		ok   bool
	}{
		{"plain assignment", map[string]any{"salary_component_id": "housing", "employee_id": "e1"}, true},
		{"fixed override", map[string]any{"salary_component_id": "housing", "employee_id": "e1", "amount": "750"}, true},
		{"percentage override", map[string]any{"salary_component_id": "pension", "employee_id": "e1", "rate": 7.5}, true},
		{"rate on a fixed component", map[string]any{"salary_component_id": "housing", "employee_id": "e1", "rate": 5.0}, false},
		{"amount on a percentage component", map[string]any{"salary_component_id": "pension", "employee_id": "e1", "amount": 5.0}, false},
		{"rate above 100", map[string]any{"salary_component_id": "pension", "employee_id": "e1", "rate": 101.0}, false},
		{"another company's employee", map[string]any{"salary_component_id": "housing", "employee_id": "e-other"}, false},
		{"unknown component", map[string]any{"salary_component_id": "nope", "employee_id": "e1"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := svc.checkSalaryAssignment(ctx, "", tc.data); (err == nil) != tc.ok {
				t.Fatalf("err=%v want ok=%v", err, tc.ok)
			}
		})
	}

	scoped := map[string]any{"name": "Car", "applies_to": "Selected"}
	if err := NormalizeSalaryComponentCreate(ctx, scoped); err != nil || scoped["applies_to"] != "selected" {
		t.Fatalf("applies_to = %v (%v)", scoped["applies_to"], err)
	}
	defaulted := map[string]any{"name": "Car"}
	if err := NormalizeSalaryComponentCreate(ctx, defaulted); err != nil || defaulted["applies_to"] != "all" {
		t.Fatalf("applies_to default = %v (%v)", defaulted["applies_to"], err)
	}
	if err := NormalizeSalaryComponentCreate(ctx, map[string]any{"name": "Car", "applies_to": "some"}); err == nil {
		t.Fatal("invalid applies_to accepted")
	}
}

func TestSalaryComponentDeleteRefusedWhileAssigned(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("SalaryComponent", map[string]any{"id": "housing", "company_id": "c1", "tenant_id": "t1"})
	repo.Seed("SalaryComponent", map[string]any{"id": "unused", "company_id": "c1", "tenant_id": "t1"})
	repo.Seed("EmployeeSalaryComponent", map[string]any{"id": "a1", "salary_component_id": "housing", "employee_id": "e1", "company_id": "c1", "tenant_id": "t1"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry()}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	cfg := &crud.EntityConfig{}
	svc.SalaryComponentConfig()(cfg)
	if err := cfg.BeforeDelete(ctx, "housing"); err == nil {
		t.Fatal("deleting an assigned salary component was allowed")
	}
	if err := cfg.BeforeDelete(ctx, "unused"); err != nil {
		t.Fatalf("deleting an unassigned salary component: %v", err)
	}
	if cfg.NormalizeCreate == nil || cfg.NormalizeUpdate == nil {
		t.Fatal("salary component normalizers not wired")
	}
}
