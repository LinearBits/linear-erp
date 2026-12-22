package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestAuditSalaryEnumsRejectWrongTypes(t *testing.T) {
	for _, tc := range []struct {
		field     string
		normalize func(map[string]any, bool) error
	}{
		{"component_type", normalizeSalaryComponentType},
		{"calculation_type", normalizeSalaryCalculationType},
		{"applies_to", normalizeSalaryComponentScope},
	} {
		for _, raw := range []any{true, 12, []any{"fixed"}} {
			if err := tc.normalize(map[string]any{tc.field: raw}, true); err == nil {
				t.Fatalf("%s accepted %v", tc.field, raw)
			}
		}
	}
	for _, raw := range []any{nil, " "} {
		if err := normalizeSalaryComponentScope(map[string]any{"applies_to": raw}, false); err == nil {
			t.Fatalf("blank update changed selected component scope: %v", raw)
		}
	}
}

type auditAssignmentCRUD struct {
	plugincaps.CRUDPort
	errEntity string
	err       error
}

func (p auditAssignmentCRUD) Get(_ context.Context, entity, _ string) (map[string]any, error) {
	if entity == p.errEntity {
		return nil, p.err
	}
	return map[string]any{"company_id": "C1", "calculation_type": "fixed"}, nil
}

func (auditAssignmentCRUD) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func TestAuditSalaryAssignmentPreservesLookupErrors(t *testing.T) {
	want := errors.New("database unavailable")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "T1", CompanyID: "C1"})
	for _, entity := range []string{"SalaryComponent", "Employee"} {
		s := &Service{deps: pluginkit.ServiceDeps{CRUD: auditAssignmentCRUD{errEntity: entity, err: want}}}
		err := s.checkSalaryAssignment(ctx, "", map[string]any{"salary_component_id": "SC1", "employee_id": "E1"})
		if !errors.Is(err, want) {
			t.Fatalf("%s lookup = %v", entity, err)
		}
	}
}

func TestAuditSalaryAssignmentPersistsNormalizedIdentifiers(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "T1", CompanyID: "C1"})
	s := &Service{deps: pluginkit.ServiceDeps{CRUD: auditAssignmentCRUD{}}}
	data := map[string]any{"salary_component_id": " SC1 ", "employee_id": " E1 "}
	if err := s.checkSalaryAssignment(ctx, "", data); err != nil {
		t.Fatal(err)
	}
	if data["salary_component_id"] != "SC1" || data["employee_id"] != "E1" {
		t.Fatalf("persisted identities: %v", data)
	}
}
